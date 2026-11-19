package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// SSH 走系统 ssh（复用用户已有的密钥、agent、known_hosts）。
//
// 关于「隧道」：本机实测 Windows 的 ssh 9.9p1 的 ControlMaster 复用是坏的
// （每条命令都报 mux_client_request_session failed 然后偷偷退回直连），
// 所以 v1 不做连接复用：每条命令一个短连接，长命令（ccr open）期间起一个
// 后台保活探测，掉线能发现并自动重连。远端会话本身交给 tmux，
// 断了再敲一次 ccr 就接回同一个会话 —— 这比维护一条常驻隧道更简单也更可靠。
type SSH struct {
	cfg *Config

	mu         sync.Mutex
	lastOK     time.Time
	lastProbe  error
	reconnects int
}

func NewSSH(cfg *Config) *SSH { return &SSH{cfg: cfg} }

// targetArgs 只连别名：端口、密钥、known_hosts、ProxyJump 全在 ~/.ccr/ssh_config 里（init 生成）。
func (s *SSH) targetArgs() []string {
	return []string{
		"-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=3",
		"-o", "ControlMaster=no", "-o", "ConnectTimeout=10",
		s.cfg.Alias(),
	}
}

// Ensure 探一次活连接；断了就在这里重试（最多 3 次，退避 1s/2s）。
func (s *SSH) Ensure() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.lastOK) < 3*time.Second && s.lastProbe == nil {
		return nil
	}
	var err error
	for i := 0; i < 3; i++ {
		if i > 0 {
			time.Sleep(time.Duration(i) * time.Second)
			s.reconnects++
		}
		if err = s.probe(); err == nil {
			s.lastOK, s.lastProbe = time.Now(), nil
			return nil
		}
	}
	s.lastProbe = err
	return err
}

func (s *SSH) probe() error {
	c := exec.Command("ssh", append(s.targetArgs(), "true")...)
	var stderr bytes.Buffer
	c.Stderr = &stderr
	c.Stdout = nil
	if err := c.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("ssh 连不上 %s：%s", s.cfg.SSHHost, firstLines(msg, 2))
	}
	return nil
}

func (s *SSH) Mode() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastOK.IsZero() {
		return "未连接"
	}
	return "直连"
}

func (s *SSH) Reconnects() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reconnects
}

func (s *SSH) SessionAlive() bool {
	return exec.Command("ssh", append(s.targetArgs(), "true")...).Run() == nil
}

// Exec 在远端跑一条 shell 命令，返回合并后的输出。断了会重连一次再试。
func (s *SSH) Exec(cmdline string) (string, error) {
	out, err := s.exec(false, cmdline)
	if err != nil && reconnectable(err) {
		s.mu.Lock()
		s.lastOK = time.Time{}
		s.mu.Unlock()
		if e2 := s.Ensure(); e2 == nil {
			return s.exec(false, cmdline)
		}
	}
	return out, err
}

func (s *SSH) exec(tty bool, cmdline string) (string, error) {
	args := s.targetArgs()
	if tty {
		args = append(args, "-tt")
	}
	args = append(args, cmdline)
	c := exec.Command("ssh", args...)
	var buf bytes.Buffer
	c.Stdout = &buf
	c.Stderr = &buf
	err := c.Run()
	return buf.String(), err
}

// Interactive 把本地终端接到远端命令上（跑 claude 用）。
// forwards 里的条目会变成 -R（反向端口转发，git 替身靠它回连本机）。
func (s *SSH) Interactive(cmdline string, forwards ...string) error {
	if err := s.Ensure(); err != nil {
		return err
	}
	args := append([]string{}, s.targetArgs()...)
	for _, f := range forwards {
		args = append(args, "-R", f)
	}
	args = append(args, "-tt", cmdline)
	c := exec.Command("ssh", args...)
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	return c.Run()
}

// KeepAlive 后台探测连接：掉了记一笔，恢复了报一句。只报不管会话。
func (s *SSH) KeepAlive(ctx context.Context, every time.Duration, logf func(string, ...any)) {
	if every <= 0 {
		every = 20 * time.Second
	}
	t := time.NewTicker(every)
	defer t.Stop()
	down := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			err := s.probe()
			switch {
			case err != nil && !down:
				down = true
				if logf != nil {
					logf("[隧道] 断开了：%v", err)
				}
			case err == nil && down:
				down = false
				s.mu.Lock()
				s.lastOK = time.Now()
				s.mu.Unlock()
				if logf != nil {
					logf("[隧道] 已恢复")
				}
			}
		}
	}
}

func reconnectable(err error) bool {
	if err == nil {
		return false
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 255 {
		return true
	}
	m := strings.ToLower(err.Error())
	for _, k := range []string{"connection", "broken pipe", "timed out", "reset by peer"} {
		if strings.Contains(m, k) {
			return true
		}
	}
	return false
}

func firstLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, " / ")
}

// shq 把命令安全地塞进远端 shell（单引号包裹）。
func shq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func (s *SSH) SSHHostDisplay() string { return s.cfg.SSHHost + " (别名 " + s.cfg.Alias() + ")" }

// RunWithForwards 在带反向端口转发的连接上跑一条命令（非交互，返回合并输出）。
// 转发必须和命令在同一条 ssh 连接上，所以不能复用 Exec。
func (s *SSH) RunWithForwards(cmdline string, forwards []string) (string, error) {
	if err := s.Ensure(); err != nil {
		return "", err
	}
	args := append([]string{}, s.targetArgs()...)
	for _, f := range forwards {
		args = append(args, "-R", f)
	}
	args = append(args, cmdline)
	c := exec.Command("ssh", args...)
	var buf bytes.Buffer
	c.Stdout, c.Stderr = &buf, &buf
	err := c.Run()
	return buf.String(), err
}

// WriteRemote 把字节写到远端文件（走 ssh 的 stdin，不落本地临时文件）。
func (s *SSH) WriteRemote(path string, data []byte) error {
	if err := s.Ensure(); err != nil {
		return err
	}
	dir := path[:strings.LastIndex(path, "/")]
	cmdline := "mkdir -p " + shq(dir) + " && cat > " + shq(path)
	c := exec.Command("ssh", append(s.targetArgs(), cmdline)...)
	c.Stdin = bytes.NewReader(data)
	var errb bytes.Buffer
	c.Stderr = &errb
	if err := c.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}
