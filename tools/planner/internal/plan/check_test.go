package plan

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCountTasks(t *testing.T) {
	cases := []struct {
		content          string
		total, unchecked int
	}{
		{"- [ ] open", 1, 1},
		{"- [x] done", 1, 0},
		{"* [X] done", 1, 0},
		{"+ [ x ] padded", 1, 0},
		{"  1. [ ] nested", 1, 1},
		{"2) [x] ordered", 1, 0},
		{"- [] empty box", 1, 1},
		{"- [~] other marker", 1, 1},
		{"- [x]done", 1, 0},
		{"- [ ](https://example.com) blank box before a link", 1, 1},
		{"- [A](https://example.com) link bullet", 0, 0},
		{"- [](https://example.com) empty label", 0, 0},
		{"- [1][one] reference link", 0, 0},
		{"- [WIP] label", 0, 0},
		{"- plain bullet", 0, 0},
		{"[ ] no list marker", 0, 0},
		{"## 1. Build\r\n\r\n- [x] 1.1 Write\r\n- [ ] 1.2 Pilot\r\n", 2, 1},
	}
	for _, tc := range cases {
		unchecked, total := countTasks(tc.content)
		if total != tc.total || unchecked != tc.unchecked {
			t.Errorf("countTasks(%q) = %d unchecked of %d, want %d of %d", tc.content, unchecked, total, tc.unchecked, tc.total)
		}
	}
}

func TestMissingRelativeTarget(t *testing.T) {
	directory := t.TempDir()
	for _, file := range []string{"design.md", "notes/a b.md", "specs/client/spec.md"} {
		path := filepath.Join(directory, file)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cases := map[string]bool{
		"design.md":                   false,
		"./design.md#section":         false,
		"notes/a%20b.md":              false,
		"<design.md>":                 false,
		"specs":                       false,
		"specs/client/":               false,
		"gone.md":                     true,
		"gone.md?raw=1":               true,
		"<gone.md>":                   true,
		"../gone/design.md":           true,
		"design.md/inside":            true,
		"<notes/a":                    false,
		"https://example.com/gone.md": false,
		"mailto:owner@example.com":    false,
		"#heading":                    false,
		"/gone.md":                    false,
		"~/gone.md":                   false,
		"[[gone]]":                    false,
	}
	for link, want := range cases {
		if got := missingRelativeTarget(directory, link); got != want {
			t.Errorf("missingRelativeTarget(%q) = %v, want %v", link, got, want)
		}
	}
}
