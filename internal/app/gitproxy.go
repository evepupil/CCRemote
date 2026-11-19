package app

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// git 反向代理：Mac 上的 Claude 敲 git → Mac 上的替身（同名 git，PATH 里排第一）
// → 通过 ssh -R 反向隧道回到本机这段小服务 → 在本机对应目录执行真 git。
//
// 这样凭证、gh 登录、签名配置全留在本机；共享 Mac 上一个 token 都没有。
// 每次 ccr 会话一个临时端口 + 一次性 token，Mac 上别的用户接不进来。
const (
	shimEnvEndpoint = "CCR_GIT_ENDPOINT"
	shimEnvToken    = "CCR_GIT_TOKEN"
)

type gitReq struct {
	Token string   `json:"token"`
	Argv  []string `json:"argv"`
	Cwd   string   `json:"cwd"`
	Stdin string   `json:"stdin,omitempty"` // base64
}

type gitResp struct {
	Stdout string `json:"stdout,omitempty"`
	Stderr string `json:"stderr,omitempty"`
	Code   int    `json:"code"`
	Error  string `json:"error,omitempty"`
}

type GitProxy struct {
	ln         net.Listener
	Token      string
	LocalPort  int
	RemotePort int

	cfg  *Config
	reg  *registry
	logf func(string, ...any)

	mu     sync.Mutex
	closed bool
}

// StartGitProxy 在本机起一个只听 127.0.0.1 的一次性服务。
func StartGitProxy(cfg *Config, reg *registry, logf func(string, ...any)) (*GitProxy, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	g := &GitProxy{
		ln:         ln,
		Token:      randToken(),
		LocalPort:  ln.Addr().(*net.TCPAddr).Port,
		RemotePort: 45000 + rand.Intn(2000), // 远端监听端口，ssh -R 用
		cfg:        cfg,
		reg:        reg,
		logf:       logf,
	}
	go g.loop()
	return g, nil
}

func (g *GitProxy) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return
	}
	g.closed = true
	_ = g.ln.Close()
}

// Forward 是给 ssh 用的 -R 参数。
func (g *GitProxy) Forward() string {
	return fmt.Sprintf("127.0.0.1:%d:127.0.0.1:%d", g.RemotePort, g.LocalPort)
}

// EnvExport 是注入远端 shell 的环境变量，顺带把替身目录放到 PATH 最前面。
func (g *GitProxy) EnvExport() string {
	bin := joinRemote(g.cfg.RemoteRoot, "bin")
	return fmt.Sprintf("export %s=127.0.0.1:%d %s=%s PATH=%s:$PATH;",
		shimEnvEndpoint, g.RemotePort, shimEnvToken, g.Token, shq(bin))
}

func (g *GitProxy) loop() {
	for {
		conn, err := g.ln.Accept()
		if err != nil {
			return
		}
		go g.handle(conn)
	}
}

func (g *GitProxy) handle(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Minute))

	var req gitReq
	if err := readFrame(conn, &req); err != nil {
		return
	}
	resp := g.run(&req)
	_ = writeFrame(conn, resp)
}

func (g *GitProxy) run(req *gitReq) (resp gitResp) {
	if req.Token != g.Token {
		resp.Error = "ccr: token 不匹配（隧道建立异常）"
		resp.Code = 128
		return
	}
	if len(req.Argv) == 0 {
		resp.Error = "ccr: 空命令"
		resp.Code = 128
		return
	}
	p, dir, err := g.mapCwd(req.Cwd)
	if err != nil {
		resp.Error = "ccr: " + err.Error()
		resp.Code = 128
		return
	}

	// 先把 Mac 上刚改的文件拉平，git 才能看到最新内容
	m, merr := NewMutagen(g.cfg)
	if merr == nil {
		_ = m.FlushProject(g.cfg, p)
	}

	cmd := exec.Command("git", req.Argv...)
	cmd.Dir = dir
	if req.Stdin != "" {
		if b, e := base64.StdEncoding.DecodeString(req.Stdin); e == nil {
			cmd.Stdin = strings.NewReader(string(b))
		}
	}
	var out, errb strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errb
	err = cmd.Run()
	resp.Stdout = base64.StdEncoding.EncodeToString([]byte(out.String()))
	resp.Stderr = base64.StdEncoding.EncodeToString([]byte(errb.String()))
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			resp.Code = ee.ExitCode()
		} else {
			resp.Error = "ccr: 本机执行 git 失败：" + err.Error()
			resp.Code = 128
		}
	}

	// 再把 git 改过的文件（checkout/reset 等）推回 Mac
	if merr == nil {
		_ = m.FlushProject(g.cfg, p)
	}
	return
}

// mapCwd 把远端工作区路径映射成本机项目目录。
func (g *GitProxy) mapCwd(remoteCwd string) (*Project, string, error) {
	remoteCwd = strings.TrimSuffix(remoteCwd, "/")
	var best *Project
	for _, p := range g.reg.Projects {
		if remoteCwd == p.Remote || strings.HasPrefix(remoteCwd, p.Remote+"/") {
			if best == nil || len(p.Remote) > len(best.Remote) {
				best = p
			}
		}
	}
	if best == nil {
		return nil, "", fmt.Errorf("远端目录 %s 不在任何已登记的项目里", remoteCwd)
	}
	rel := strings.TrimPrefix(strings.TrimPrefix(remoteCwd, best.Remote), "/")
	dir := best.Local
	if rel != "" {
		dir = filepath.Join(best.Local, filepath.FromSlash(rel))
	}
	return best, dir, nil
}

// ---------- 远端替身侧 ----------

// GitShim 是远端 `git` 的入口：把 argv/cwd/stdin 交给本机执行。
func GitShim(argv []string) int {
	endpoint := os.Getenv(shimEnvEndpoint)
	token := os.Getenv(shimEnvToken)
	if endpoint == "" || token == "" {
		fmt.Fprintln(os.Stderr, "ccr: 这个 git 只在 ccr 会话里生效（没找到隧道）。直接敲 git 请用系统路径里的那个。")
		return 127
	}
	cwd, _ := os.Getwd()

	var stdinB64 string
	if st, err := os.Stdin.Stat(); err == nil && st.Mode()&os.ModeCharDevice == 0 {
		if b, err := io.ReadAll(os.Stdin); err == nil && len(b) > 0 {
			stdinB64 = base64.StdEncoding.EncodeToString(b)
		}
	}

	conn, err := net.DialTimeout("tcp", endpoint, 5*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ccr: 连不上本机隧道 %s：%v\n", endpoint, err)
		return 128
	}
	defer conn.Close()
	if err := writeFrame(conn, &gitReq{Token: token, Argv: argv, Cwd: cwd, Stdin: stdinB64}); err != nil {
		fmt.Fprintf(os.Stderr, "ccr: 发请求失败：%v\n", err)
		return 128
	}
	var resp gitResp
	if err := readFrame(conn, &resp); err != nil {
		fmt.Fprintf(os.Stderr, "ccr: 等本机结果失败：%v\n", err)
		return 128
	}
	if resp.Stdout != "" {
		if b, e := base64.StdEncoding.DecodeString(resp.Stdout); e == nil {
			_, _ = os.Stdout.Write(b)
		}
	}
	if resp.Stderr != "" {
		if b, e := base64.StdEncoding.DecodeString(resp.Stderr); e == nil {
			_, _ = os.Stderr.Write(b)
		}
	}
	if resp.Error != "" {
		fmt.Fprintln(os.Stderr, resp.Error)
	}
	return resp.Code
}

// ---------- 分帧 ----------

func writeFrame(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(b)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

func readFrame(r io.Reader, v any) error {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n > 64<<20 {
		return fmt.Errorf("frame too large: %d", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return err
	}
	return json.Unmarshal(buf, v)
}

func randToken() string {
	const hex = "0123456789abcdef"
	b := make([]byte, 32)
	for i := range b {
		b[i] = hex[rand.Intn(16)]
	}
	return string(b)
}
