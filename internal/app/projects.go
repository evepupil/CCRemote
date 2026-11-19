package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// Project 是一条「本地目录 ↔ 远端工作区目录」的映射。工作区隔离靠它：
// 每个用户在远端独占 <remote_root>，项目都在 <remote_root>/workspace/<name>，
// Claude 配置在 <remote_root>/claude，所以两个人的会话、记忆、代码互不可见。
type Project struct {
	Name    string `json:"name"`
	Local   string `json:"local"`
	Remote  string `json:"remote"`
	Created string `json:"created,omitempty"`

	cfg *Config
}

func (p *Project) MemoryLocal() string {
	// 本地 Claude 记忆目录：~/.claude/projects/<编码>/memory
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".claude", "projects", encodeClaudeDir(p.Local), "memory")
}

func (p *Project) MemoryRemote(cfg *Config) string {
	return joinRemote(cfg.ClaudeDir(), "projects/"+encodeClaudeDir(p.Remote)+"/memory")
}

type registry struct {
	Projects []*Project `json:"projects"`
}

func loadRegistry() (*registry, error) {
	b, err := os.ReadFile(projectsPath())
	if err != nil {
		if os.IsNotExist(err) {
			return &registry{}, nil
		}
		return nil, err
	}
	var r registry
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("项目表损坏 %s: %w", projectsPath(), err)
	}
	return &r, nil
}

func (r *registry) save() error {
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return err
	}
	sort.Slice(r.Projects, func(i, j int) bool { return r.Projects[i].Name < r.Projects[j].Name })
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(projectsPath(), append(b, '\n'), 0o600)
}

func (r *registry) find(name string) *Project {
	for _, p := range r.Projects {
		if p.Name == name {
			return p
		}
	}
	return nil
}

func (r *registry) findByLocal(dir string) *Project {
	dir = filepath.Clean(dir)
	for _, p := range r.Projects {
		if strings.EqualFold(filepath.Clean(p.Local), dir) {
			return p
		}
	}
	return nil
}

// normName 把目录名变成安全的项目名：远端路径里不能有空格和斜杠。
func normName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	s := strings.Trim(b.String(), "-.")
	if s == "" {
		s = "project"
	}
	return s
}

// resolveLocal 处理 Windows 和 Git-Bash 两种路径写法（/d/dev/x 与 D:\dev\x）。
func resolveLocal(in string) (string, error) {
	if in == "" {
		in = "."
	}
	if runtime.GOOS == "windows" {
		if len(in) >= 3 && in[0] == '/' && in[2] == '/' && isAlpha(in[1]) {
			in = strings.ToUpper(in[1:2]) + ":\\" + filepath.FromSlash(in[3:])
		} else if len(in) >= 2 && in[0] == '/' && isAlpha(in[1]) && (len(in) == 2 || in[2] == '/') {
			in = strings.ToUpper(in[1:2]) + ":\\" + filepath.FromSlash(strings.TrimPrefix(in[2:], "/"))
		}
	}
	abs, err := filepath.Abs(in)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("目录不存在：%s", abs)
	}
	if !st.IsDir() {
		return "", fmt.Errorf("不是目录：%s", abs)
	}
	return abs, nil
}

func isAlpha(b byte) bool { return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') }

func newProject(cfg *Config, name, local string) *Project {
	return &Project{
		Name:    name,
		Local:   local,
		Remote:  joinRemote(cfg.WorkspaceDir(), name),
		Created: time.Now().Format(time.RFC3339),
		cfg:     cfg,
	}
}
