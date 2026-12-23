package plan

import (
	"os"
	"path/filepath"
	"testing"
)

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
