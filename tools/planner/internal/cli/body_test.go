package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func TestBodyRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		name, path, eol, tail string
	}{
		{"standalone", "261201000000-body.md", "\n", ""},
		{"directory", "openspec/changes/change/plan.md", "\r\n", "  ## Progress LOG ###\n\n" + strings.Repeat("Old entry.\n", 180) + "\n## Risks\nKeep this too."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "github.com/acme/widgets", tc.path)
			front := strings.Replace(logFront, "InProgress", "Implemented", 1)
			if tc.name == "directory" {
				front = strings.Replace(front, "Type: plan", "ID: 261201000000-body\nType: plan # preserved", 1)
			}
			body := "\n# Original\n\n~~~~md\n~~~\n~~~~ text\n## Progress log\n~~~~\n\nLast line."
			if tc.tail != "" {
				body += "\n\n"
			}
			front = strings.ReplaceAll(front, "\n", tc.eol)
			body = strings.ReplaceAll(body, "\n", tc.eol)
			tail := strings.ReplaceAll(tc.tail, "\n", tc.eol)
			original := front + body + tail
			writeFile(t, path, original)
			if err := os.Chmod(path, 0o600); err != nil {
				t.Fatal(err)
			}
			before, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			deps, streams := testDependencies("", false, 0)
			if err := run(t, deps, "--root", root, "get", "body", "body"); err != nil || streams.stdout.String() != body {
				t.Fatalf("get body = %q, %v; want %q", streams.stdout, err, body)
			}
			deps, _ = testDependencies(streams.stdout.String(), false, 0)
			if err := run(t, deps, "--root", root, "set", "body", "body", "--body-file", "-"); err != nil {
				t.Fatal(err)
			}
			after, err := os.Stat(path)
			if err != nil || !os.SameFile(before, after) || readFile(t, path) != original {
				t.Fatalf("round trip replaced the file or changed its bytes: %v", err)
			}
			input := filepath.Join(t.TempDir(), "new.md")
			replacement := "# Revised\n\n~~~md\n## Progress log\n~~~"
			writeFile(t, input, replacement)
			if err := run(t, deps, "--root", root, "set", "body", "[[261201000000-body]]", "--body-file", input); err != nil {
				t.Fatal(err)
			}
			if tail != "" {
				replacement += tc.eol
			}
			if got := readFile(t, path); got != front+replacement+tail {
				t.Fatalf("unexpected replacement or changed protected bytes: %q", got)
			}
			after, err = os.Stat(path)
			if err != nil || after.Mode().Perm() != 0o600 {
				t.Fatalf("changed permissions: %v, %v", after, err)
			}
			deps, streams = testDependencies("", false, 0)
			if err := run(t, deps, "--root", root, "get", "261201000000-body"); err != nil || !strings.Contains(streams.stdout.String(), "Revised") {
				t.Fatalf("metadata lookup after retitling = %q, %v", streams.stdout, err)
			}
		})
	}
}

func TestBodyBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, original, want string
	}{
		{"legacy", "# Legacy\n\nBody", "# Legacy\n\nBody"},
		{"legacy with history", "# Legacy\n## Progress log\nOld\n", "# Legacy\n"},
		{"metadata only", strings.TrimSuffix(logFront, "\n"), ""},
		{"empty before history", logFront + "## Progress log\n", ""},
		{"invalid yaml with delimiters", "---\nType: [\n---\nbody\n", "body\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, path := logRoot(t, "")
			writeFile(t, path, tc.original)
			deps, streams := testDependencies("", false, 0)
			if err := run(t, deps, "get", "body", "--root", root, path); err != nil || streams.stdout.String() != tc.want {
				t.Fatalf("get body = %q, %v; want %q", streams.stdout, err, tc.want)
			}
		})
	}
}

func TestBodyNameCompletion(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "261201000000-body.md"), logFront+"# Body plan\n")
	deps, streams := testDependencies("", false, 0)
	if err := run(t, deps, "__complete", "get", "--root", root, ""); err != nil {
		t.Fatal(err)
	}
	out := streams.stdout.String()
	if !strings.Contains(out, "261201000000-body\tBody plan\n") || strings.Contains(out, "\nbody\tBody plan\n") {
		t.Fatalf("plan completion collides with the body subcommand: %q", out)
	}
}

func TestBodyRejectsUnsafeChanges(t *testing.T) {
	for _, tc := range []struct {
		name, original, replacement, problem string
	}{
		{"empty", logFront + "Body\n", "", "empty"},
		{"heading", logFront + "Body", "New\n## Progress log\nEntry", "Progress log"},
		{"unclosed fence", logFront + "# Old\n## Progress log\nHistory", "New\n~~~~\n~~~", "fence"},
		{"legacy", "# Old", "# New", "front matter"},
		{"unclosed front matter", "---\nType: plan\n", "# New", "closing ---"},
		{"invalid yaml", "---\nType: [\n---\n# Old", "# New", "front matter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, path := logRoot(t, "")
			writeFile(t, path, tc.original)
			deps, streams := testDependencies(tc.replacement, false, 0)
			err := run(t, deps, "set", "body", "--root", root, path, "--body-file", "-")
			if err == nil || !strings.Contains(err.Error(), tc.problem) || streams.stdout.Len() != 0 {
				t.Fatalf("stdout = %q, err = %v; want %q", streams.stdout, err, tc.problem)
			}
			if got := readFile(t, path); got != tc.original {
				t.Fatalf("rejected write changed the file: %q", got)
			}
		})
	}
}

func TestBodyWritesAtAnEmptyBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, original, input, want string
	}{
		{"empty before log", logFront + "## Progress log\nHistory", "", logFront + "## Progress log\nHistory"},
		{"metadata ends at EOF", strings.TrimSuffix(logFront, "\n"), "# First", logFront + "# First"},
		{"fence through EOF without history", logFront, "~~~\n## Progress log", logFront + "~~~\n## Progress log"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, path := logRoot(t, "")
			writeFile(t, path, tc.original)
			deps, _ := testDependencies(tc.input, false, 0)
			if err := run(t, deps, "set", "body", path, "--root", root, "--body-file", "-"); err != nil {
				t.Fatal(err)
			}
			if got := readFile(t, path); got != tc.want {
				t.Fatalf("updated file = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBodyRequiresOnePlanAndReadableInput(t *testing.T) {
	root, path := logRoot(t, "# Original\n")
	original := readFile(t, path)
	writeFile(t, filepath.Join(root, "261201000000-widgets-plan.md"), original)
	for _, args := range [][]string{
		{"get", "body"}, {"get", "body", path, path}, {"get", "body", "widgets-plan"}, {"get", "body", "missing"},
		{"set", "body", path}, {"set", "body", "widgets-plan", "--body-file", "-"},
		{"set", "body", path, "--body-file", filepath.Join(root, "missing")}, {"set", "body", path, "--body-file", "-"},
	} {
		deps, streams := testDependencies("", false, 0)
		deps.stdin = iotest.ErrReader(errors.New("cannot read input"))
		err := run(t, deps, append([]string{"--root", root}, args...)...)
		if err == nil || streams.stdout.Len() != 0 || readFile(t, path) != original {
			t.Fatalf("%v: expected failure with no output or write, got %q, %v", args, streams.stdout, err)
		}
	}
}
