package app

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// 供应商模式：远端那个 Claude 用什么后端。
//
//	login  —— 远端自己登录 Claude 账号（默认，出口在远端机器）
//	local  —— 走本机的某个 API 端点（magpie / 自建网关 / 任何 Anthropic 兼容端点），
//	          经 ssh -R 反向隧道接过去；Mac 上不需要登录任何账号
//	direct —— 远端能直接访问的端点（公网 API），不开隧道，原样注入
//
// 三种模式都只是往远端会话里注入环境变量，不碰远端代码。
type ProviderConfig struct {
	Mode    string            `json:"mode"`               // login | local | direct
	BaseURL string            `json:"base_url,omitempty"` // local: 本机地址；direct: 远端可用地址
	Env     map[string]string `json:"env,omitempty"`      // 追加注入（token、模型映射等）
	Source  string            `json:"source,omitempty"`   // 例如 from-claude-settings
}

func (c *Config) provider() *ProviderConfig {
	if c.Provider == nil || c.Provider.Mode == "" {
		return &ProviderConfig{Mode: "login"}
	}
	return c.Provider
}

// providerEnv 返回要注入远端会话的环境变量；remoteBaseURL 非空时替换 BASE_URL。
func (p *ProviderConfig) providerEnv(remoteBaseURL string) []string {
	var out []string
	if p.BaseURL != "" {
		u := p.BaseURL
		if remoteBaseURL != "" {
			u = remoteBaseURL
		}
		out = append(out, "ANTHROPIC_BASE_URL="+u)
	}
	for k, v := range p.Env {
		if strings.EqualFold(k, "ANTHROPIC_BASE_URL") {
			continue
		}
		out = append(out, k+"="+v)
	}
	return out
}

func (p *ProviderConfig) exportLine(remoteBaseURL string) string {
	kv := p.providerEnv(remoteBaseURL)
	if len(kv) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("export")
	for _, e := range kv {
		b.WriteString(" " + shq(e))
	}
	b.WriteString(";")
	return b.String()
}

// localPort 解析本机端点端口；local 模式只接受回环地址。
func (p *ProviderConfig) localPort() (int, error) {
	u, err := url.Parse(p.BaseURL)
	if err != nil || u.Host == "" {
		return 0, fmt.Errorf("base_url 不合法：%q", p.BaseURL)
	}
	host := u.Hostname()
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return 0, fmt.Errorf("local 模式只能指向本机（127.0.0.1/localhost），现在是 %s", host)
	}
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		return 0, fmt.Errorf("端口不合法：%q", port)
	}
	return n, nil
}

// ---------- 命令 ----------

func cmdProvider(args []string) int {
	cfg, err := LoadConfig()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	sub := ""
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "", "show":
		showProvider(cfg)
		return 0
	case "login":
		cfg.Provider = &ProviderConfig{Mode: "login"}
		if err := cfg.Save(); err != nil {
			fmt.Println(err)
			return 1
		}
		fmt.Println("已切回 login：远端用它自己登录的 Claude 账号（出口在远端）。")
		return 0
	case "local":
		return setProviderLocal(cfg, args[1:])
	case "direct":
		return setProviderDirect(cfg, args[1:])
	case "test":
		return testProvider(cfg)
	default:
		fmt.Println("用法: ccr provider [show|login|local|direct|test]")
		return 2
	}
}

func showProvider(cfg *Config) {
	p := cfg.provider()
	switch p.Mode {
	case "login":
		fmt.Println("供应商: login（远端自己登录 Claude 账号）")
	case "local":
		fmt.Printf("供应商: local（本机端点 %s，经 ssh -R 隧道）\n", p.BaseURL)
	case "direct":
		fmt.Printf("供应商: direct（远端直连 %s）\n", p.BaseURL)
	default:
		fmt.Printf("供应商: %s（未知）\n", p.Mode)
	}
	if p.Source != "" {
		fmt.Println("  来源:", p.Source)
	}
	if len(p.Env) > 0 {
		var ks []string
		for k := range p.Env {
			ks = append(ks, k)
		}
		fmt.Println("  注入的变量:", strings.Join(ks, ", "))
	}
	if p.Mode == "local" {
		if port, err := p.localPort(); err == nil {
			ok := DialLocal(port) == nil
			fmt.Printf("  本机端点 %d 是否在听: %s\n", port, map[bool]string{true: "是", false: "否（先把那个网关起起来）"}[ok])
		}
	}
}

// tmOn 只做一次本地 TCP 探测（名称沿用 tm 前缀，避免和 tunnel 概念混淆）。

func setProviderLocal(cfg *Config, args []string) int {
	fs := newFlagSet("provider local")
	fromSettings := fs.Bool("from-claude-settings", false, "从本机 ~/.claude/settings.json 的 env 里抄一套（含 token、模型映射）")
	baseURL := fs.String("url", "", "本机端点，如 http://127.0.0.1:3425")
	token := fs.String("token", "", "ANTHROPIC_AUTH_TOKEN（也可 --env 传别的）")
	envs := multiFlag{}
	fs.Var(&envs, "env", "额外环境变量 K=V，可重复")
	_ = fs.Parse(reorderArgs(args, "--url", "--token", "--env"))

	p := &ProviderConfig{Mode: "local"}
	switch {
	case *fromSettings:
		sp, err := providerFromClaudeSettings()
		if err != nil {
			fmt.Println(err)
			return 1
		}
		p = sp
		p.Mode = "local"
		p.Source = "from-claude-settings"
	case *baseURL != "":
		p.BaseURL = *baseURL
		p.Source = "manual"
	default:
		fmt.Println("要给一个端点：--url http://127.0.0.1:3425（或者 --from-claude-settings）")
		return 2
	}
	if *baseURL != "" {
		p.BaseURL = *baseURL
	}
	if *token != "" {
		if p.Env == nil {
			p.Env = map[string]string{}
		}
		p.Env["ANTHROPIC_AUTH_TOKEN"] = *token
	}
	for _, e := range envs {
		k, v, ok := strings.Cut(e, "=")
		if !ok {
			fmt.Printf("--env 要写 K=V：%q\n", e)
			return 2
		}
		if p.Env == nil {
			p.Env = map[string]string{}
		}
		if strings.EqualFold(k, "ANTHROPIC_BASE_URL") {
			p.BaseURL = v
			continue
		}
		p.Env[k] = v
	}
	if p.BaseURL == "" {
		fmt.Println("缺 base_url")
		return 2
	}
	if _, err := p.localPort(); err != nil {
		fmt.Println(err)
		return 2
	}
	cfg.Provider = p
	if err := cfg.Save(); err != nil {
		fmt.Println(err)
		return 1
	}
	fmt.Printf("已切到 local：本机端点 %s，会话时开 ssh -R 隧道过去。\n", p.BaseURL)
	fmt.Println("远端不需要登录任何 Claude 账号。")
	return 0
}

func setProviderDirect(cfg *Config, args []string) int {
	fs := newFlagSet("provider direct")
	baseURL := fs.String("url", "", "远端能直接访问的端点，如 https://api.anthropic.com")
	token := fs.String("token", "", "ANTHROPIC_AUTH_TOKEN")
	key := fs.String("key", "", "ANTHROPIC_API_KEY")
	envs := multiFlag{}
	fs.Var(&envs, "env", "额外环境变量 K=V，可重复")
	_ = fs.Parse(reorderArgs(args, "--url", "--token", "--key", "--env"))
	if *baseURL == "" {
		fmt.Println("要给 --url")
		return 2
	}
	p := &ProviderConfig{Mode: "direct", BaseURL: *baseURL, Env: map[string]string{}, Source: "manual"}
	if *token != "" {
		p.Env["ANTHROPIC_AUTH_TOKEN"] = *token
	}
	if *key != "" {
		p.Env["ANTHROPIC_API_KEY"] = *key
	}
	for _, e := range envs {
		k, v, ok := strings.Cut(e, "=")
		if !ok {
			fmt.Printf("--env 要写 K=V：%q\n", e)
			return 2
		}
		p.Env[k] = v
	}
	cfg.Provider = p
	if err := cfg.Save(); err != nil {
		fmt.Println(err)
		return 1
	}
	fmt.Printf("已切到 direct：远端直连 %s（不开隧道）。\n", p.BaseURL)
	return 0
}

// providerFromClaudeSettings 把本机 claude 的 env 抄过来：
// BASE_URL 单独存，其余 ANTHROPIC_* / CLAUDE_CODE_* 原样注入。
func providerFromClaudeSettings() (*ProviderConfig, error) {
	home, _ := os.UserHomeDir()
	path := filepath.Join(home, ".claude", "settings.json")
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读不到 %s：%v", path, err)
	}
	var raw struct {
		Env map[string]any `json:"env"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("%s 解析失败：%v", path, err)
	}
	if len(raw.Env) == 0 {
		return nil, fmt.Errorf("%s 里没有 env，没法抄", path)
	}
	p := &ProviderConfig{Env: map[string]string{}}
	for k, v := range raw.Env {
		s := fmt.Sprint(v)
		switch {
		case strings.EqualFold(k, "ANTHROPIC_BASE_URL"):
			p.BaseURL = s
		case strings.HasPrefix(k, "ANTHROPIC_"), strings.HasPrefix(k, "CLAUDE_CODE_"):
			p.Env[k] = s
		}
	}
	if p.BaseURL == "" {
		return nil, fmt.Errorf("%s 的 env 里没有 ANTHROPIC_BASE_URL", path)
	}
	return p, nil
}

func testProvider(cfg *Config) int {
	p := cfg.provider()
	s := NewSSH(cfg)
	switch p.Mode {
	case "login":
		fmt.Println("login 模式不用测，远端跑 claude 时自己登录。")
		return 0
	case "direct":
		line := p.exportLine("") + " " + `curl -s -o /dev/null -w "%{http_code}" --max-time 8 ` + shq(strings.TrimSuffix(p.BaseURL, "/")+"/v1/models")
		out, err := s.RunWithForwards(line, nil)
		fmt.Printf("远端直连 %s → %s\n", p.BaseURL, strings.TrimSpace(out))
		if err != nil || strings.TrimSpace(out) == "000" {
			fmt.Println("不通。检查远端能不能访问这个地址。")
			return 1
		}
		return 0
	case "local":
		lport, err := p.localPort()
		if err != nil {
			fmt.Println(err)
			return 2
		}
		if err := DialLocal(lport); err != nil {
			fmt.Printf("本机端点 %d 连不上：%v\n", lport, err)
			return 1
		}
		rport := 42000 + randInt(2000)
		fwd := fmt.Sprintf("127.0.0.1:%d:127.0.0.1:%d", rport, lport)
		remote := "http://127.0.0.1:" + strconv.Itoa(rport)
		u, _ := url.Parse(p.BaseURL)
		probe := "http://127.0.0.1:" + strconv.Itoa(rport) + strings.TrimSuffix(u.Path, "/") + "/v1/models"
		line := p.exportLine(remote) + ` curl -s -o /dev/null -w "%{http_code}" --max-time 8 ` + shq(probe)
		out, err := s.RunWithForwards(line, []string{fwd})
		code := strings.TrimSpace(out)
		fmt.Printf("本机 %d → 隧道 %d → 远端：HTTP %s\n", lport, rport, code)
		if err != nil || code == "000" || code == "" {
			fmt.Println("不通。可能原因：隧道端口被占、本机网关只监听别的地址、或路径不是 /v1/models。")
			return 1
		}
		fmt.Println("通道是通的。远端 claude 会用这套环境变量跑，不需要登录。")
		return 0
	}
	return 0
}

// multiFlag 支持重复的 --env。
type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}
