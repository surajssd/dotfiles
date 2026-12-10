package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func validationReport(store, id string, valid bool, issues string) string {
	return fmt.Sprintf(`{"root":{"path":%q},"items":[{"id":%q,"type":"change","valid":%t,"issues":%s}]}`, store, id, valid, issues)
}

func writeValidationResult(t *testing.T, dir, report string, exitCode int) {
	t.Helper()
	writeFile(t, filepath.Join(dir, "test-report.json"), report)
	writeFile(t, filepath.Join(dir, "test-exit-code"), fmt.Sprint(exitCode))
}

func TestCheckValidatesEachSelectedChangeInItsStore(t *testing.T) {
	root := t.TempDir()
	store, calls := fakeOpenSpec(t, root)
	store, err := filepath.EvalSymlinks(store)
	if err != nil {
		t.Fatal(err)
	}
	fakeGhPR(t, map[string]string{prOne: "MERGED"})
	const activeID = "261209120000-active"
	const inactiveID = "261209120000-inactive"
	const change = "shared-change"
	active := directoryFixture(t, root, "openspec/changes/"+change, activeID)
	writeFile(t, active, readFile(t, active)+"\nCurrent PR: "+prOne+" is still open.\n")
	const warning = `[{"level":"WARNING","path":"group/read/spec.md","message":"Requirement exceeds 500 characters."}]`
	writeValidationResult(t, filepath.Dir(active), validationReport(store, change, true, warning), 0)
	otherStore := filepath.Join(filepath.Dir(store), "gadgets")
	other := filepath.Join(otherStore, "openspec/changes", change)
	inactive := strings.ReplaceAll(readFile(t, active), activeID, inactiveID)
	writeFile(t, filepath.Join(other, "plan.md"), strings.Replace(inactive, "NotImplemented", "Implemented", 1))
	writeFile(t, filepath.Join(other, "specs/group/read/spec.md"), "Delta")
	const invalid = `[{"level":"ERROR","path":"group/read/spec.md","message":"Missing scenario"}]`
	writeValidationResult(t, other, validationReport(otherStore, change, false, invalid), 1)
	directoryFixture(t, root, "openspec/changes/archive/2026-12-09-archived", "261209120000-archived")
	directoryFixture(t, root, "ordinary", "261209120000-ordinary")
	writeFile(t, filepath.Join(store, "openspec/changes/empty/plan.md"), strings.Replace(readFile(t, active), activeID, "261209120000-empty", 1))
	t.Chdir(t.TempDir())

	deps, output := testDependencies("", true, 0)
	if err := run(t, deps, "check", "--root", root); err != nil {
		t.Fatalf("unnamed check: %v\n%s", err, output.stdout)
	}
	const args = "validate\x00shared-change\x00--type\x00change\x00--json\x00--no-interactive\x00"
	if got := readFile(t, calls); got != args {
		t.Fatalf("unnamed check called OpenSpec with %q", got)
	}
	if got := output.stdout.String(); !strings.Contains(got, "advisory") || !strings.Contains(got, "group/read/spec.md: Requirement exceeds 500 characters.") {
		t.Fatalf("missing warning: %s", got)
	}
	deps, output = testDependencies("", true, 0)
	err = run(t, deps, "check", "--root", root, "--github", inactiveID, activeID, activeID, "archived", "ordinary", "empty")
	if err == nil {
		t.Fatal("invalid delta passed check")
	}
	for _, want := range []string{"group/read/spec.md: Missing scenario", "group/read/spec.md: Requirement exceeds 500 characters.", "stale-pr-body", "MERGED"} {
		if !strings.Contains(output.stdout.String(), want) {
			t.Errorf("missing %q: %s", want, output.stdout)
		}
	}
	if got := readFile(t, calls); got != strings.Repeat(args, 3) {
		t.Fatalf("expected two more validations, got calls %q", got)
	}
}

func TestCheckReportsUnusableOpenSpecValidation(t *testing.T) {
	root := t.TempDir()
	store, _ := fakeOpenSpec(t, root)
	store, err := filepath.EvalSymlinks(store)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(directoryFixture(t, root, "openspec/changes/client", "261209120000-client"))
	local := filepath.Join(dir, "plan.md")
	writeFile(t, local, strings.Replace(readFile(t, local), "Type: plan", "Type: plan\nExtra: value", 1))
	valid := validationReport(store, "client", true, "[]")
	for _, tc := range []struct {
		name, report, detail string
		exitCode             int
	}{
		{"bad JSON", "bad json", "read OpenSpec validation report", 0},
		{"wrong store", validationReport("/elsewhere", "client", true, "[]"), "expected", 0},
		{"wrong change", validationReport(store, "another", true, "[]"), "client", 0},
		{"missing issues", validationReport(store, "client", true, "null"), "missing valid or issues", 0},
		{"invalid without details", validationReport(store, "client", false, "[]"), "invalid without reporting an error", 1},
		{"failed process", valid, "exited unsuccessfully", 7},
		{"invalid config", `{"status":[{"severity":"error","message":"Invalid store configuration"}]}`, "Invalid store configuration", 1},
		{"missing executable", "", "openspec", 0},
		{"timeout", "", "context deadline exceeded", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeValidationResult(t, dir, tc.report, tc.exitCode)
			ctx := context.Background()
			switch tc.name {
			case "missing executable":
				t.Setenv("PATH", t.TempDir())
			case "timeout":
				t.Setenv("OPENSPEC_TEST_MODE", "wait")
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 100*time.Millisecond)
				defer cancel()
			}
			deps, output := testDependencies("", true, 0)
			cmd := newCommand(deps)
			cmd.SetArgs([]string{"check", "--root", root, "client"})
			if err := cmd.ExecuteContext(ctx); err == nil {
				t.Fatal("unusable validation passed check")
			}
			for _, want := range []string{"openspec-check-failed", "error", tc.detail, "unknown-key"} {
				if !strings.Contains(output.stdout.String(), want) {
					t.Errorf("missing %q: %s", want, output.stdout)
				}
			}
		})
	}
}
