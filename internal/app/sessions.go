package app

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// 会话（历史对话）按「机器 + 工作目录」存放：
//   ~/.claude/projects/<编码(cwd)>/<session-uuid>.jsonl
// 所以跨机器搬会话 = 搬 jsonl 到对端「另一个编码名」的目录，并把每行的 cwd 字段改写。
//
// 这里只做一次性 import/export，不做实时同步：jsonl 是追加写文件，两头同时写会串。

func sessionsLocalDir(p *Project) string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".claude", "projects", encodeClaudeDir(p.Local))
}

func sessionsRemoteDir(cfg *Config, p *Project) string {
	return joinRemote(cfg.ClaudeDir(), "projects/"+encodeClaudeDir(p.Remote))
}

func cmdSessions(args []string) int {
	if len(args) == 0 || (args[0] != "import" && args[0] != "export") {
		fmt.Println("用法: ccr sessions import <项目> [--dry-run] [--force] [--since 7d] [--no-rewrite]")
		fmt.Println("      ccr sessions export <项目> [--dry-run] [--force] [--since 7d] [--no-rewrite]")
		return 2
	}
	dir := args[0]
	fs := flag.NewFlagSet("sessions", flag.ExitOnError)
	dry := fs.Bool("dry-run", false, "只列出要搬的东西，不动文件")
	force := fs.Bool("force", false, "覆盖对端已存在的同名文件（默认跳过）")
	since := fs.String("since", "", "只要这个时间之后改过的会话，如 7d、24h、2026-11-01")
	noRewrite := fs.Bool("no-rewrite", false, "不改写 cwd 字段（默认把本地路径改成远端路径，反之亦然）")
	_ = fs.Parse(reorderArgs(args[1:], "--since"))

	if fs.NArg() == 0 {
		fmt.Println("要指定项目名")
		return 2
	}
	name := fs.Arg(0)

	cfg, err := LoadConfig()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	reg, err := loadRegistry()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	p := reg.find(name)
	if p == nil {
		fmt.Println("没有这个项目：" + name)
		return 1
	}

	cutoff, err := parseSince(*since)
	if err != nil {
		fmt.Println(err)
		return 2
	}

	if dir == "import" {
		return moveSessions(cfg, p, true, *dry, *force, cutoff, !*noRewrite)
	}
	return moveSessions(cfg, p, false, *dry, *force, cutoff, !*noRewrite)
}

// moveSessions 两端对搬；toRemote=false 表示从远端拉回本地。
func moveSessions(cfg *Config, p *Project, toRemote, dry, force bool, cutoff time.Time, rewrite bool) int {
	from := sessionsLocalDir(p)
	to := sessionsRemoteDir(cfg, p)
	fromCwd, toCwd := p.Local, p.Remote
	if !toRemote {
		from, to = to, from
		fromCwd, toCwd = p.Remote, p.Local
	}

	src, err := readSessionFiles(from, !toRemote, cfg)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	if len(src) == 0 {
		fmt.Printf("没有找到会话文件（%s）\n", from)
		return 0
	}
	dst, _ := readSessionFiles(to, toRemote, cfg)

	var names []string
	for n := range src {
		names = append(names, n)
	}
	sort.Strings(names)

	dirLabel := "本机 → 远端"
	if !toRemote {
		dirLabel = "远端 → 本机"
	}
	fmt.Printf("会话 %s：%s\n", dirLabel, from)
	fmt.Printf("目标目录：%s\n\n", to)

	moved, skipped, total := 0, 0, int64(0)
	for _, n := range names {
		f := src[n]
		if !cutoff.IsZero() && f.mod.Before(cutoff) {
			continue
		}
		if _, ok := dst[n]; ok && !force {
			fmt.Printf("  跳过 %s（对面已存在；--force 覆盖）\n", n)
			skipped++
			continue
		}
		if f.mod.After(time.Now().Add(-2*time.Minute)) && !force {
			fmt.Printf("  跳过 %s（%s 刚改过，可能正在写；--force 强制）\n", n, f.mod.Format("15:04"))
			skipped++
			continue
		}
		data, err := f.read()
		if err != nil {
			fmt.Printf("  失败 %s：%v\n", n, err)
			skipped++
			continue
		}
		rewritten := 0
		if rewrite {
			data, rewritten = rewriteCwdField(data, fromCwd, toCwd)
		}
		how := "原样"
		if rewrite {
			how = fmt.Sprintf("改 cwd %d 行", rewritten)
		}
		fmt.Printf("  %s  %s  %s  (%s, %s)\n", boolMark(dry, "将", "已"), n, humanSize(int64(len(data))), how, f.mod.Format("2006-01-02 15:04"))
		if dry {
			moved++
			total += int64(len(data))
			continue
		}
		if err := writeSession(to, n, data, toRemote, cfg); err != nil {
			fmt.Printf("  失败 %s：%v\n", n, err)
			skipped++
			continue
		}
		moved++
		total += int64(len(data))
	}

	fmt.Println()
	if dry {
		fmt.Printf("试运行：会搬 %d 个会话（%s），跳过 %d 个\n", moved, humanSize(total), skipped)
		return 0
	}
	fmt.Printf("完成：搬了 %d 个会话（%s），跳过 %d 个\n", moved, humanSize(total), skipped)
	if moved > 0 && toRemote {
		fmt.Println("到 Mac 上对这个项目跑 claude，/resume 就能看到它们。")
	}
	return 0
}

type sessionFile struct {
	name string
	mod  time.Time
	size int64
	// read 是延迟读取：dry-run 时不需要真的把内容拿回来
	read func() ([]byte, error)
}

func readSessionFiles(dir string, remote bool, cfg *Config) (map[string]sessionFile, error) {
	out := map[string]sessionFile{}
	if remote {
		s := NewSSH(cfg)
		script := "cd " + shq(dir) + " 2>/dev/null || exit 0; for f in *.jsonl; do [ -e \"$f\" ] || continue; " +
			"printf '%s %s %s\\n' \"$f\" \"$(wc -c < \"$f\")\" \"$(date -r \"$f\" +%s 2>/dev/null || stat -c %Y \"$f\")\"; done"
		txt, err := s.Exec(script)
		if err != nil {
			return out, nil // 目录不存在就是空
		}
		for _, line := range strings.Split(strings.TrimSpace(txt), "\n") {
			f := strings.Fields(line)
			if len(f) != 3 {
				continue
			}
			size, _ := strconv.ParseInt(f[1], 10, 64)
			ts, _ := strconv.ParseInt(f[2], 10, 64)
			name := f[0]
			remotePath := joinRemote(dir, name)
			out[name] = sessionFile{
				name: name,
				size: size,
				mod:  time.Unix(ts, 0),
				read: func() ([]byte, error) {
					out, err := s.Exec("cat " + shq(remotePath))
					return []byte(out), err
				},
			}
		}
		return out, nil
	}

	ents, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return out, err
	}
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		path := filepath.Join(dir, e.Name())
		out[e.Name()] = sessionFile{
			name: e.Name(),
			size: info.Size(),
			mod:  info.ModTime(),
			read: func() ([]byte, error) { return os.ReadFile(path) },
		}
	}
	return out, nil
}

func writeSession(dir, name string, data []byte, remote bool, cfg *Config) error {
	if remote {
		s := NewSSH(cfg)
		return s.WriteRemote(joinRemote(dir, name), data)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, name), data, 0o644)
}

// rewriteCwdField 只改每行的 cwd 字段，其余字节尽量保持不变。
// UseNumber + SetEscapeHTML(false) 是为了不让数字和 <>& 被顺手改写。
func rewriteCwdField(data []byte, from, to string) ([]byte, int) {
	lines := bytes.Split(data, []byte("\n"))
	n := 0
	for i, line := range lines {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		dec := json.NewDecoder(bytes.NewReader(line))
		dec.UseNumber()
		var m map[string]any
		if err := dec.Decode(&m); err != nil {
			continue
		}
		if v, ok := m["cwd"].(string); !ok || v != from {
			continue
		}
		m["cwd"] = to
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(m); err != nil {
			continue
		}
		lines[i] = bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
		n++
	}
	return bytes.Join(lines, []byte("\n")), n
}

func parseSince(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	if d, err := time.ParseDuration(s); err == nil {
		return time.Now().Add(-d), nil
	}
	for _, layout := range []string{"2006-01-02", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("看不懂 --since %q（用 7d、24h 或 2026-11-01）", s)
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func boolMark(dry bool, a, b string) string {
	if dry {
		return a
	}
	return b
}
