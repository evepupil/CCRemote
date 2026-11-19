package app

import (
	"path/filepath"
	"strings"
	"testing"
)

// 这些期望值来自本机真实的 ~/.claude/projects 目录名，编码错一个字符记忆就同步不到地方。
func TestEncodeClaudeDir(t *testing.T) {
	cases := map[string]string{
		`D:\dev\golfjoy-play`:                     "D--dev-golfjoy-play",
		`C:\Users\admin`:                          "C--Users-admin",
		`D:\project\CCRemote`:                     "D--project-CCRemote",
		"/Users/golfjoy/sync/golfjoy-play":        "-Users-golfjoy-sync-golfjoy-play",
		"/Users/alice/ccr/alice/workspace/my-app": "-Users-alice-ccr-alice-workspace-my-app",
	}
	for in, want := range cases {
		if got := encodeClaudeDir(in); got != want {
			t.Errorf("encode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormName(t *testing.T) {
	cases := map[string]string{
		"my project":   "my-project",
		"golfjoy-play": "golfjoy-play",
		"a/b:c":        "a-b-c",
		"...":          "project",
	}
	for in, want := range cases {
		if got := normName(in); got != want {
			t.Errorf("normName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRemoteLayout(t *testing.T) {
	cfg := &Config{User: "alice", RemoteRoot: "/Users/x/ccr/alice"}
	if got := cfg.WorkspaceDir(); got != "/Users/x/ccr/alice/workspace" {
		t.Errorf("workspace = %q", got)
	}
	if got := cfg.ClaudeDir(); got != "/Users/x/ccr/alice/claude" {
		t.Errorf("claude dir = %q", got)
	}
	p := newProject(cfg, "demo", filepath.Join("D:", "dev", "demo"))
	if p.Remote != "/Users/x/ccr/alice/workspace/demo" {
		t.Errorf("remote = %q", p.Remote)
	}
	want := cfg.ClaudeDir() + "/projects/-Users-x-ccr-alice-workspace-demo/memory"
	if got := p.MemoryRemote(cfg); got != want {
		t.Errorf("memory remote = %q, want %q", got, want)
	}
}

func TestRewriteCwdField(t *testing.T) {
	in := `{"type":"user","cwd":"D:\\dev\\x","n":1,"big":12345678901234}
{"type":"assistant","cwd":"D:\\dev\\x","ok":true,"f":1.5}
{"type":"user","cwd":"/somewhere/else"}`
	raw, n := rewriteCwdField([]byte(in), `D:\dev\x`, `/Users/a/ccr/a/workspace/x`)
	out := string(raw)
	if n != 2 {
		t.Fatalf("改了 %d 行，期望 2", n)
	}
	if !strings.Contains(out, `"cwd":"/Users/a/ccr/a/workspace/x"`) {
		t.Fatalf("没改写：%s", out)
	}
	// 数字和布尔必须原样保留，不能被换成 1.2345678901234e+13
	for _, want := range []string{"12345678901234", `"f":1.5`, `"ok":true`, `/somewhere/else`} {
		if !strings.Contains(out, want) {
			t.Errorf("丢了 %s：%s", want, out)
		}
	}
	if !strings.HasSuffix(out, "/somewhere/else\"}") {
		t.Errorf("最后一行被动了：%q", out)
	}
}

func TestIsAuthErr(t *testing.T) {
	cases := []struct {
		msg  string
		want bool
	}{
		{"ssh 连不上 x：Permission denied (publickey).", true},
		{"ssh 连不上 x：no supported authentication methods available", true},
		{"ssh 连不上 x：Connection timed out", false},
		{"ssh 连不上 x：Could not resolve hostname", false},
	}
	for _, c := range cases {
		if got := isAuthErr(errString(c.msg)); got != c.want {
			t.Errorf("isAuthErr(%q) = %v, want %v", c.msg, got, c.want)
		}
	}
}

func TestIdentityFiles(t *testing.T) {
	c := &Config{Block: []string{"  User u", "  IdentityFile ~/.ssh/id_ed25519", "  IdentityFile /tmp/k"}}
	got := c.IdentityFiles()
	if len(got) != 2 || got[0] != "~/.ssh/id_ed25519" || got[1] != "/tmp/k" {
		t.Fatalf("got %v", got)
	}
}

type errString string

func (e errString) Error() string { return string(e) }
