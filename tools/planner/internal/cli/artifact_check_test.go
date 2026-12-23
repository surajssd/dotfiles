package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckReportsRelativeLinksBrokenByArchive(t *testing.T) {
	root := t.TempDir()
	store := filepath.Join(root, "github.com/acme/widgets/openspec")
	const id = "261222120000-client"
	active := filepath.Join(store, "changes/client")
	writeFile(t, filepath.Join(store, "specs/client/spec.md"), "# Client\n")
	writeFile(t, filepath.Join(store, "changes/other/design.md"), "# Other\n")
	writeFile(t, filepath.Join(active, "plan.md"), strings.Replace(generatedHead, "Type: plan", "ID: "+id+"\nType: plan", 1)+"# Client\n\n[Proposal](proposal.md)\n")
	const proposal = "[spec](../../specs/client/spec.md) [other](../other/design.md#decisions) [tasks](tasks.md) [web](https://example.com/gone.md) `[code](gone.md)`\n"
	writeFile(t, filepath.Join(active, "proposal.md"), proposal)
	writeFile(t, filepath.Join(active, "tasks.md"), "- [ ] 1.1 Build\n")
	writeFile(t, filepath.Join(active, "specs/client/spec.md"), "[proposal](../../proposal.md)\n")

	deps, output := testDependencies("", true, 0)
	if err := run(t, deps, "describe", "--root", root, id); err != nil || strings.Contains(output.stdout.String(), "dead-link") {
		t.Fatalf("active change: %v\n%s", err, output.stdout)
	}

	archived := filepath.Join(store, "changes/archive/2026-12-22-client")
	if err := os.MkdirAll(filepath.Dir(archived), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(active, archived); err != nil {
		t.Fatal(err)
	}
	deps, output = testDependencies("", true, 0)
	if err := run(t, deps, "check", "--root", root, id); err == nil {
		t.Fatalf("archived change with broken links passed check:\n%s", output.stdout)
	}
	out := output.stdout.String()
	for _, want := range []string{"proposal.md: ../../specs/client/spec.md", "proposal.md: ../other/design.md#decisions"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	if got := strings.Count(out, "dead-link"); got != 2 {
		t.Errorf("want 2 dead links, got %d:\n%s", got, out)
	}

	repaired := strings.NewReplacer("../../specs/", "../../../specs/", "../other/", "../../other/").Replace(proposal)
	writeFile(t, filepath.Join(archived, "proposal.md"), repaired)
	deps, output = testDependencies("", true, 0)
	if err := run(t, deps, "check", "--root", root, id); err != nil || output.stderr.String() != "No findings.\n" {
		t.Fatalf("repaired change: %v\n%s", err, output.stdout)
	}
}

func TestCheckReportsDeadRelativeLinksInBodyAndNote(t *testing.T) {
	root := t.TempDir()
	const id = "261222120000-links"
	folder := filepath.Join(root, "github.com/acme/widgets")
	head := strings.Replace(generatedHead, `"Implementation has not started."`, `"See [notes](gone-note.md)."`, 1)
	writeFile(t, filepath.Join(folder, id+".md"), head+"# Links\n\n[design](design/overview.md) [kept](kept.txt) [site](https://example.com) [top](#top)\n")
	writeFile(t, filepath.Join(folder, "kept.txt"), "kept\n")

	deps, output := testDependencies("", true, 0)
	if err := run(t, deps, "check", "--root", root, id); err == nil {
		t.Fatalf("plan with dead links passed check:\n%s", output.stdout)
	}
	out := output.stdout.String()
	for _, want := range []string{"dead-link   design/overview.md", "dead-link   StatusNote: gone-note.md"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	if got := strings.Count(out, "dead-link"); got != 2 {
		t.Errorf("want 2 dead links, got %d:\n%s", got, out)
	}
}

func TestCheckReportsOpenTasksOfImplementedChange(t *testing.T) {
	for _, tc := range []struct {
		name, status, tasks, want string
	}{
		{"implemented with an open task", "Implemented", "- [x] 1.1 Build\n- [ ] 1.2 Pilot\n", "ImplementationStatus is Implemented but tasks.md has 1 of 2 tasks unchecked"},
		{"implemented and complete", "Implemented", "- [x] 1.1 Build\n", ""},
		{"in progress with an open task", "InProgress", "- [ ] 1.1 Build\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			const id = "261222120000-client"
			dir := filepath.Join(root, "github.com/acme/widgets/openspec/changes/archive/2026-12-22-client")
			head := strings.Replace(generatedHead, "Type: plan", "ID: "+id+"\nType: plan", 1)
			writeFile(t, filepath.Join(dir, "plan.md"), strings.Replace(head, "NotImplemented", tc.status, 1)+"# Client\n")
			writeFile(t, filepath.Join(dir, "tasks.md"), tc.tasks)

			deps, output := testDependencies("", true, 0)
			if err := run(t, deps, "check", "--root", root, id); err != nil {
				t.Fatalf("check: %v\n%s", err, output.stdout)
			}
			out := output.stdout.String()
			if tc.want == "" {
				if out != "" || output.stderr.String() != "No findings.\n" {
					t.Fatalf("unexpected findings:\n%s", out)
				}
				return
			}
			if !strings.Contains(out, "open-tasks") || !strings.Contains(out, tc.want) {
				t.Fatalf("missing %q:\n%s", tc.want, out)
			}
		})
	}
}

func TestCheckReportsUnreadableArtifactsOnce(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("the superuser can read a directory without permissions")
	}
	t.Setenv("PATH", t.TempDir())
	root := t.TempDir()
	const id = "261222120000-client"
	dir := filepath.Join(root, "github.com/acme/widgets/openspec/changes/client")
	writeFile(t, filepath.Join(dir, "plan.md"), strings.Replace(generatedHead, "Type: plan", "ID: "+id+"\nType: plan", 1)+"# Client\n")
	writeFile(t, filepath.Join(dir, "specs/client/spec.md"), "# Client\n")
	specs := filepath.Join(dir, "specs")
	if err := os.Chmod(specs, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(specs, 0o755); err != nil {
			t.Error(err)
		}
	})

	deps, output := testDependencies("", true, 0)
	if err := run(t, deps, "check", "--root", root, id); err == nil {
		t.Fatalf("unreadable artifacts passed check:\n%s", output.stdout)
	}
	if got := strings.Count(output.stdout.String(), "openspec-check-failed"); got != 1 {
		t.Fatalf("want 1 openspec-check-failed finding, got %d:\n%s", got, output.stdout)
	}
}
