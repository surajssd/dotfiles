package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCodexSharedServer(t *testing.T) {
	const second = "01234567-89ab-4cde-8fab-0123456789ac"
	const third = "01234567-89ab-4cde-8fab-0123456789ad"
	const inactive = "01234567-89ab-4cde-8fab-0123456789ae"
	root := t.TempDir()
	t.Setenv("CODEX_HOME", root)
	dir := filepath.Join(root, "sessions", "2026", "12", "10")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	files := "p42\nf3\nar\nn" + filepath.Join(dir, "rollout-2026-12-10T01-02-03-"+inactive+".jsonl") + "\np99\n"
	for id, cwd := range map[string]string{testSession: "/repo", second: "/same", third: "/same"} {
		path := filepath.Join(dir, "rollout-2026-12-10T01-02-03-"+id+".jsonl")
		header := `{"type":"session_meta","payload":{"id":"` + id + `","cwd":"` + cwd + `"}}`
		if err := os.WriteFile(path, []byte(header+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		files += "f10\nau\nn" + filepath.Join(root, "thread-writer-locks", id+".lock") + "\nf11\nau\nn" + path + "\n"
	}
	names := `{"id":"` + third + `","thread_name":"Review API"}
{"id":"` + third + `","thread_name":"Other"}
{"id":"` + second + `","thread_name":"Review API"}
`
	if err := os.WriteFile(filepath.Join(root, "session_index.jsonl"), []byte(names), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(name string, args ...string) ([]byte, error) {
		if name != "lsof" {
			t.Fatalf("unexpected command %s", name)
		}
		return []byte(files), nil
	}
	for _, tc := range []struct{ name, cwd, title, explicit, want string }{
		{"unique directory during approval", "/repo", "[ ! ] Action Required", "", testSession},
		{"same directory with title", "/same", "⠋ Review API | same", "", second},
		{"switched session", "/same", "Review API | same", third, second},
		{"same directory with launch ID", "/same", "[ ! ] Action Required", third, third},
		{"resumed from another directory", "/repo", "", second, second},
		{"ambiguous directory", "/same", "", "", ""},
		{"unrelated directory", "/missing", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var info terminal
			info.Title = tc.title
			info.Foreground.PID, info.Foreground.Cwd = 42, tc.cwd
			info.Foreground.Argv = []string{"codex", "--profile", "work"}
			if tc.explicit != "" {
				info.Foreground.Argv = append(info.Foreground.Argv, "resume", tc.explicit)
			}
			got, err := info.resume(run)
			if tc.want == "" {
				if err == nil || got != nil {
					t.Fatalf("expected unresolved session, got %v, %v", got, err)
				}
				return
			}
			if err != nil || !slices.Equal(got, agent{"codex", "--profile", "work", "resume", tc.want}) {
				t.Fatalf("resume = %v, %v", got, err)
			}
		})
	}
}

func TestCodexForegroundLockIdentifiesCurrentSession(t *testing.T) {
	var info terminal
	info.Foreground.PID = 42
	info.Foreground.Argv = []string{"codex", "resume", "01234567-89ab-4cde-8fab-0123456789ac"}
	run := func(string, ...string) ([]byte, error) {
		return []byte("p42\nf3\nau\nn/custom/thread-writer-locks/" + testSession + ".lock\n"), nil
	}
	got, err := info.resume(run)
	if err != nil || !slices.Equal(got, agent{"codex", "resume", testSession}) {
		t.Fatalf("resume = %v, %v", got, err)
	}
}

func TestClaudeCodeHerdrLabel(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", root)
	if err := os.Mkdir(filepath.Join(root, "sessions"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sessions", "42.json"), []byte(`{"sessionId":"`+testSession+`"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var info terminal
	info.Status.App = "claude-code"
	info.Foreground.PID = 42
	info.Foreground.Argv = []string{"claude", "--remote-control"}
	got, err := info.resume(nil)
	if err != nil || !slices.Equal(got, agent{"claude", "--remote-control", "--resume", testSession}) {
		t.Fatalf("resume = %v, %v", got, err)
	}
}
