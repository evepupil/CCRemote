package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Config 是 ccr 的唯一本地配置。首版没有服务端，所有字段都由 `ccr init` 手动填。
// 接服务端以后，服务端下发的设备/工作区只需要覆盖 HostBlock / RemoteRoot。
type Config struct {
	User       string          `json:"user"`        // CCRemote 用户名（首版只当标识，用来隔离远端工作区）
	SSHHost    string          `json:"ssh_host"`    // 用户填的原始目标，只用于显示
	RemoteRoot string          `json:"remote_root"` // 远端每用户根目录（绝对路径）
	Mutagen    string          `json:"mutagen_path,omitempty"`
	Block      []string        `json:"ssh_block,omitempty"` // 写进 ~/.ssh/config 的 Host 内容
	Provider   *ProviderConfig `json:"provider,omitempty"`  // 远端 Claude 用哪个后端
	CreatedAt  string          `json:"created_at,omitempty"`
}

var errNotInitialized = errors.New("还没初始化：先跑 ccr init --user <名字> --host <user@host>")

func Dir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		h = "."
	}
	return filepath.Join(h, ".ccr")
}

func configPath() string    { return filepath.Join(Dir(), "config.json") }
func projectsPath() string  { return filepath.Join(Dir(), "projects.json") }
func sshConfigPath() string { return filepath.Join(Dir(), "ssh_config") }

// Alias 是写进 ~/.ssh/config 的别名。ccr 自己和 mutagen 都只连这个别名，
// 这样端口、密钥、known_hosts、ProxyJump 这些细节只在一处定义。
func (c *Config) Alias() string { return "ccr-" + c.User }

func (c *Config) WorkspaceDir() string { return joinRemote(c.RemoteRoot, "workspace") }
func (c *Config) ClaudeDir() string    { return joinRemote(c.RemoteRoot, "claude") }

func LoadConfig() (*Config, error) {
	b, err := os.ReadFile(configPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, errNotInitialized
		}
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("配置损坏 %s: %w", configPath(), err)
	}
	if c.User == "" || len(c.Block) == 0 {
		return nil, fmt.Errorf("配置不完整 %s：重跑 ccr init", configPath())
	}
	return &c, nil
}

func (c *Config) Save() error {
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(configPath(), append(b, '\n'), 0o600)
}

// resolveHostBlock 把用户给的目标变成一段 ssh 配置。
// 支持三种写法：user@host、纯 IP/域名、~/.ssh/config 里已有的别名。
// 别名会被 `ssh -G` 展开，并把影响连接方式的几项原样抄过来 —— 否则
// 自定义的 known_hosts / ProxyJump 都会丢，接着就是 Host key verification failed。
func resolveHostBlock(raw string, portOverride int, identityOverride string) ([]string, error) {
	var out []string
	add := func(k, v string) {
		v = strings.TrimSpace(v)
		if v != "" {
			out = append(out, "  "+k+" "+v)
		}
	}

	if strings.Contains(raw, "@") || !looksLikeAlias(raw) {
		host := raw
		if user, h, ok := strings.Cut(raw, "@"); ok {
			add("User", user)
			host = h
		}
		add("HostName", host)
		if portOverride > 0 {
			add("Port", strconv.Itoa(portOverride))
		}
		if identityOverride != "" {
			add("IdentityFile", filepath.ToSlash(identityOverride))
		}
	} else {
		g, err := exec.Command("ssh", "-G", raw).Output()
		if err != nil {
			return nil, fmt.Errorf("ssh 解析不了别名 %q：%v", raw, err)
		}
		key := map[string]string{
			"user": "User", "hostname": "HostName", "port": "Port",
			"identityfile": "IdentityFile", "userknownhostsfile": "UserKnownHostsFile",
			"proxyjump": "ProxyJump", "proxycommand": "ProxyCommand",
			"certificatefile": "CertificateFile",
		}
		seen := map[string]bool{}
		for _, line := range strings.Split(string(g), "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(line), " ")
			if !ok {
				continue
			}
			name, want := key[k]
			if !want {
				continue
			}
			multi := k == "identityfile" || k == "userknownhostsfile"
			if seen[k] && !multi {
				continue
			}
			seen[k] = true
			if k == "port" {
				if n, e := strconv.Atoi(v); e != nil || n == 22 {
					continue
				}
			}
			add(name, v)
		}
		if portOverride > 0 {
			add("Port", strconv.Itoa(portOverride))
		}
		if identityOverride != "" {
			add("IdentityFile", filepath.ToSlash(identityOverride))
		}
	}
	out = append(out, "  ServerAliveInterval 15", "  ServerAliveCountMax 3")
	return out, nil
}

// looksLikeAlias：不含 @、也不完全是 IP/数字端口的，都当别名。
func looksLikeAlias(raw string) bool {
	if raw == "" {
		return false
	}
	for _, r := range raw {
		switch {
		case r >= '0' && r <= '9', r == '.', r == ':':
			continue
		default:
			return true
		}
	}
	return false
}

// writeSSHConfig 把 Host 块直接写进 ~/.ssh/config 的受管区间（顶部）。
//
// 为什么不用 Include：实测 Windows 的 ssh 9.9p1 里，Include 紧跟在某个 Host 块
// 后面时，被包含文件里的 Host 匹配会失效（ssh -G 显示 hostname 没被替换）。
// 白掉一小时后放弃那条更优雅的路，直接插区块最笨也最稳。
func (c *Config) writeSSHConfig() error {
	const begin = "# >>> ccr managed (ccr init) >>>"
	const end = "# <<< ccr managed <<<"

	var b strings.Builder
	b.WriteString(begin + "\n")
	fmt.Fprintf(&b, "Host %s\n", c.Alias())
	// 用 ccr 自己的 known_hosts：用户那份有可能被策略/加密软件挡着写不进去
	// （实测这台 Windows 上 ssh 报 hostfile_replace_entries failed: Permission denied）。
	b.WriteString("  UserKnownHostsFile ~/.ccr/known_hosts\n")
	for _, line := range c.Block {
		b.WriteString(line + "\n")
	}
	b.WriteString(end + "\n")
	block := b.String()

	// 留一份独立副本，方便排查
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(sshConfigPath(), []byte(block), 0o600); err != nil {
		return err
	}

	home, _ := os.UserHomeDir()
	main := filepath.Join(home, ".ssh", "config")
	cur, err := os.ReadFile(main)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var kept []string
	inside := false
	for _, line := range strings.Split(strings.ReplaceAll(string(cur), "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		switch {
		case t == begin:
			inside = true
		case t == end:
			inside = false
		case !inside:
			kept = append(kept, line)
		}
	}
	rest := strings.Trim(strings.Join(kept, "\n"), "\n")
	out := block
	if rest != "" {
		out += "\n" + rest + "\n"
	}
	if err := os.MkdirAll(filepath.Dir(main), 0o700); err != nil {
		return err
	}
	return os.WriteFile(main, []byte(out), 0o600)
}

func joinRemote(a, b string) string {
	return strings.TrimSuffix(a, "/") + "/" + strings.TrimPrefix(b, "/")
}

// encodeClaudeDir 复刻 Claude Code 的项目目录编码：路径里非字母数字一律变 '-'。
// D:\dev\golfjoy-play        -> D--dev-golfjoy-play
// /Users/g/ccr/a/workspace/x -> -Users-g-ccr-a-workspace-x
func encodeClaudeDir(p string) string {
	var b strings.Builder
	for _, r := range p {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	return b.String()
}

// IdentityFiles 从受管 Host 块里取回 IdentityFile，供装公钥和 doctor 用。
func (c *Config) IdentityFiles() []string {
	var out []string
	for _, line := range c.Block {
		f := strings.Fields(strings.TrimSpace(line))
		if len(f) == 2 && strings.EqualFold(f[0], "IdentityFile") {
			out = append(out, f[1])
		}
	}
	return out
}

// PathBootstrap 远端命令前要加的 PATH。非交互 ssh 的 PATH 只有 /usr/bin:/bin:/usr/sbin:/sbin，
// 而 claude 原生安装器落在 ~/.local/bin、Homebrew 在 /opt/homebrew/bin —— 不补就"找不到 claude"。
func (c *Config) PathBootstrap() string {
	return `export PATH="$HOME/.local/bin:/opt/homebrew/bin:/usr/local/bin:$HOME/.npm-global/bin:$PATH";`
}
