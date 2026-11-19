package app

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Mutagen 负责代码和记忆的双向同步。为什么是它（而不是 git/rsync/自研）：
// 原型 mac-remote 已经用它跑了大半年 —— 双向实时、同一文件两边都改时记冲突而不是覆盖
// （--mode=two-way-safe）、按 ignore 规则跳过依赖和构建产物、Windows 侧当主控、远端不用装东西。
type Mutagen struct{ Path string }

func NewMutagen(cfg *Config) (*Mutagen, error) {
	cands := []string{}
	if cfg.Mutagen != "" {
		cands = append(cands, cfg.Mutagen)
	}
	if v := os.Getenv("MUTAGEN_PATH"); v != "" {
		cands = append(cands, v)
	}
	if la := os.Getenv("LOCALAPPDATA"); la != "" {
		cands = append(cands, filepath.Join(la, "Programs", "mutagen", "mutagen.exe"))
	}
	if p, err := exec.LookPath("mutagen"); err == nil {
		cands = append(cands, p)
	}
	for _, c := range cands {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return &Mutagen{Path: c}, nil
		}
	}
	return nil, fmt.Errorf("找不到 mutagen，装一个（winget install Mutagen.Mutagen）或用 ccr init --mutagen <路径> 指定")
}

func (m *Mutagen) run(args ...string) (string, error) {
	c := exec.Command(m.Path, args...)
	var buf bytes.Buffer
	c.Stdout = &buf
	c.Stderr = &buf
	err := c.Run()
	return buf.String(), err
}

func (m *Mutagen) ok() (string, error) {
	v, err := m.run("version")
	return strings.TrimSpace(firstLine(v)), err
}

func (m *Mutagen) startDaemon() {
	_, _ = m.run("daemon", "start")
}

func (m *Mutagen) exists(name string) bool {
	_, err := m.run("sync", "list", name)
	return err == nil
}

// 默认不同步的东西：各机器自己装/生成，同步过去只会互相打脸。
var defaultIgnores = []string{
	"node_modules", ".next", ".next-*", ".turbo", ".swc", ".vercel",
	"dist", "build", "coverage", "test-results", "playwright-report",
	".venv", "venv", "__pycache__", ".mypy_cache", ".pytest_cache",
	".gradle", ".cxx", "target/debug", "target/release",
	"*.tsbuildinfo", "*.log", ".DS_Store", "Thumbs.db", ".idea", ".vscode/ipch",
}

func projectIgnores(local string) []string {
	ig := append([]string{}, defaultIgnores...)
	if b, err := os.ReadFile(filepath.Join(local, ".ccrignore")); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			ig = append(ig, line)
		}
	}
	return ig
}

func sessionName(user, project, kind string) string {
	n := "ccr-" + user + "-" + project
	if kind != "" {
		n += "-" + kind
	}
	return n
}

func (m *Mutagen) labels(cfg *Config, project string) []string {
	l := []string{"--label=ccr=1", "--label=ccr-user=" + cfg.User}
	if project != "" {
		l = append(l, "--label=ccr-project="+project)
	}
	return l
}

// EnsureProject 建好某个项目的两路同步（代码 / Claude 记忆），已存在就跳过。
func (m *Mutagen) EnsureProject(cfg *Config, p *Project, logf func(string, ...any)) error {
	m.startDaemon()
	beta := cfg.Alias() + ":" + p.Remote
	alpha := p.Local

	if !m.exists(sessionName(cfg.User, p.Name, "")) {
		args := []string{"sync", "create",
			"--name=" + sessionName(cfg.User, p.Name, ""),
			"--mode=two-way-safe", "--ignore-vcs",
			"--default-file-mode=0644", "--default-directory-mode=0755",
		}
		args = append(args, m.labels(cfg, p.Name)...)
		for _, ig := range projectIgnores(alpha) {
			args = append(args, "--ignore="+ig)
		}
		args = append(args, alpha, beta)
		if out, err := m.run(args...); err != nil {
			return fmt.Errorf("建代码同步失败：%s", strings.TrimSpace(out))
		}
		if logf != nil {
			logf("代码同步已建：%s ⇄ %s", alpha, beta)
		}
	}

	if memA, memB := p.MemoryLocal(), p.MemoryRemote(cfg); memA != "" {
		if err := os.MkdirAll(memA, 0o755); err != nil {
			return err
		}
		name := sessionName(cfg.User, p.Name, "mem")
		if !m.exists(name) {
			args := []string{"sync", "create", "--name=" + name,
				"--mode=two-way-safe",
				"--default-file-mode=0644", "--default-directory-mode=0755"}
			args = append(args, m.labels(cfg, p.Name)...)
			args = append(args, memA, cfg.Alias()+":"+memB)
			if out, err := m.run(args...); err != nil {
				return fmt.Errorf("建记忆同步失败：%s", strings.TrimSpace(out))
			}
			if logf != nil {
				logf("记忆同步已建：%s ⇄ %s", memA, memB)
			}
		}
	}
	return nil
}

func (m *Mutagen) Flush(sessions ...string) error {
	for _, s := range sessions {
		if !m.exists(s) {
			continue
		}
		if out, err := m.run("sync", "flush", s); err != nil {
			return fmt.Errorf("flush %s 失败：%s", s, strings.TrimSpace(out))
		}
	}
	return nil
}

func (m *Mutagen) FlushProject(cfg *Config, p *Project) error {
	return m.Flush(sessionName(cfg.User, p.Name, ""), sessionName(cfg.User, p.Name, "mem"))
}

func (m *Mutagen) TerminateProject(cfg *Config, p *Project) {
	for _, k := range []string{"", "mem"} {
		name := sessionName(cfg.User, p.Name, k)
		if m.exists(name) {
			_, _ = m.run("sync", "terminate", name)
		}
	}
}

func (m *Mutagen) ListUser(cfg *Config) (string, error) {
	return m.run("sync", "list", "--label-selector=ccr-user="+cfg.User)
}

func (m *Mutagen) Pause(cfg *Config, pause bool) (string, error) {
	verb := "resume"
	if pause {
		verb = "pause"
	}
	return m.run("sync", verb, "--label-selector=ccr-user="+cfg.User)
}

// Conflicts 返回有冲突的会话名（两路 safe 模式不会覆盖，只是记下来等人选）。
func (m *Mutagen) Conflicts(cfg *Config, project string) ([]string, error) {
	sel := "--label-selector=ccr-user=" + cfg.User
	if project != "" {
		sel = sessionName(cfg.User, project, "")
	}
	out, err := m.run("sync", "list", "--long", sel)
	if err != nil {
		return nil, fmt.Errorf("%s", strings.TrimSpace(out))
	}
	var cur string
	var hits []string
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "Name:") {
			cur = strings.TrimSpace(strings.TrimPrefix(t, "Name:"))
		}
		if strings.HasPrefix(t, "Conflicts:") && cur != "" && !seen[cur] {
			// 形如 "Conflicts: 3 conflict(s)"
			if !strings.HasPrefix(t, "Conflicts: 0") {
				seen[cur] = true
				hits = append(hits, cur)
			}
		}
	}
	return hits, nil
}

// Resolve 冲突：删掉「不要的那一边」，mutagen 自然把留下的那份推过去（原型同款做法）。
func (m *Mutagen) Resolve(cfg *Config, p *Project, rel, keep string) error {
	rel = strings.TrimPrefix(filepath.ToSlash(rel), "/")
	switch keep {
	case "local":
		if _, err := sshExec(cfg, "rm -rf "+shq(joinRemote(p.Remote, rel))); err != nil {
			return err
		}
	case "remote":
		if err := os.RemoveAll(filepath.Join(p.Local, filepath.FromSlash(rel))); err != nil {
			return err
		}
	default:
		return fmt.Errorf("keep 只能是 local 或 remote")
	}
	return m.FlushProject(cfg, p)
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
