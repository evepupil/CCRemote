package app

import (
	"path/filepath"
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
