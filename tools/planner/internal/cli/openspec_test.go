package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenSpecDiscoveryAndArchive(t *testing.T) {
	root := t.TempDir()
	id := "260929120000-change"
	metadata := directoryFixture(t, root, "openspec/changes/change", id)
	store := filepath.Dir(filepath.Dir(filepath.Dir(metadata)))
	for _, artifact := range []string{"plan.md", "specs/capability/spec.md", "schemas/template.md", "changes/unregistered/proposal.md", "changes/unregistered/planless/tasks.md", "changes/archive/plan.md"} {
		writeFile(t, filepath.Join(store, artifact), "---\nID: 260929120000-ignored\n---\n# Ignored\n[[260101000000-missing]]\n")
	}
	parent := parentFixture(t, root)
	deps, _ := testDependencies("", true, 0)
	if err := run(t, deps, "set", "parent", "--root", root, parent, id); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(store, "changes/archive/2026-09-29-change")
	if err := os.MkdirAll(filepath.Dir(archive), 0o755); err != nil {
		t.Fatal(err)
	}
	before := readFile(t, metadata)
	if err := os.Rename(filepath.Dir(metadata), archive); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"get", "--all", "-o", "name"}, {"check"}, {"tree"}, {"get", id, "-o", "wide"}} {
		deps, output := testDependencies("", true, 0)
		if err := run(t, deps, append(args, "--root", root)...); err != nil {
			t.Fatalf("%v: %v, %s", args, err, output.stdout)
		}
		if strings.Contains(output.stdout.String(), "Ignored") || strings.Contains(output.stdout.String(), "openspec/") && args[len(args)-1] != "wide" {
			t.Fatalf("artifacts discovered: %s", output.stdout)
		}
		if args[0] == "get" && !strings.Contains(output.stdout.String(), id) && !strings.Contains(output.stdout.String(), "acme/widgets") {
			t.Errorf("missing plan: %s", output.stdout)
		}
	}
	if readFile(t, filepath.Join(archive, "plan.md")) != before {
		t.Error("archive changed metadata")
	}
	deps, output := testDependencies("", true, 0)
	if err := run(t, deps, "get", "--root", root, "--repo", "acme/widgets", "--status", "NotImplemented", "-o", "name"); err != nil || output.stdout.String() != id+"\n" {
		t.Fatalf("status after archive: %v, %s", err, output.stdout)
	}
	deps, _ = testDependencies("", true, 0)
	if err := run(t, deps, "open", "--root", root, metadata); err == nil {
		t.Error("old path still resolved")
	}
}

func TestOpenSpecMalformedTracking(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, content := range []string{"# Missing metadata\n", generatedHead, "---\nID: [broken\n---\n", "---\nID: invalid\n---\n"} {
		t.Run(content, func(t *testing.T) {
			root := t.TempDir()
			metadata := filepath.Join(root, "github.com/acme/widgets/openspec/changes/change/plan.md")
			writeFile(t, metadata, content)
			writeFile(t, filepath.Join(filepath.Dir(metadata), "tasks.md"), "# Ignored\n")
			deps, output := testDependencies("", true, 0)
			if err := run(t, deps, "check", "--root", root); err == nil || !strings.Contains(output.stdout.String(), "invalid-id") {
				t.Fatalf("check: %v, %s", err, output.stdout)
			}
			if strings.Contains(output.stdout.String(), "tasks.md") {
				t.Fatal("task artifact discovered")
			}
		})
	}
}

func TestDescribeOpenSpecArtifacts(t *testing.T) {
	for _, tc := range []struct {
		name, folder string
		files        []string
		want         string
	}{
		{"tracking only", "openspec/changes/new", []string{".openspec.yaml", "notes.md"}, "Artifacts:      none\n"},
		{
			"active", "openspec/changes/client",
			[]string{"tasks.md", "proposal.md", "specs/write/spec.md", "design.md", "specs/read/spec.md", "specs/read/notes.md", "specs/spec.md", "drafts/design.md"},
			"Artifacts:\n  design.md\n  proposal.md\n  specs/read/spec.md\n  specs/write/spec.md\n  tasks.md\n",
		},
		{"archived", "openspec/changes/archive/2026-12-01-client", []string{"specs/read/spec.md"}, "Artifacts:\n  specs/read/spec.md\n"},
		{"ordinary directory", "client", []string{"proposal.md"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "github.com/acme/widgets", tc.folder)
			const id = "261201120000-client"
			writeFile(t, filepath.Join(dir, "plan.md"), strings.Replace(generatedHead, "Type: plan", "ID: "+id+"\nType: plan", 1)+"# Client\n")
			for _, file := range tc.files {
				writeFile(t, filepath.Join(dir, file), "")
			}
			deps, output := testDependencies("", true, 0)
			if err := run(t, deps, "describe", "--root", root, id); err != nil {
				t.Fatal(err)
			}
			out := output.stdout.String()
			start := strings.Index(out, "Artifacts:")
			if tc.want == "" {
				if start >= 0 {
					t.Fatalf("unexpected artifacts in describe:\n%s", out)
				}
			} else if start < 0 || !strings.HasPrefix(out[start:], tc.want+"Repo:") {
				t.Fatalf("want artifact section %q in describe:\n%s", tc.want, out)
			}
		})
	}
}

func TestDescribeSkipsLinkedOpenSpecArtifacts(t *testing.T) {
	root := t.TempDir()
	const id = "261201120000-linked"
	dir := filepath.Join(root, "github.com/acme/widgets/openspec/changes/linked")
	writeFile(t, filepath.Join(dir, "plan.md"), "---\nID: "+id+"\n---\n# Linked\n")
	external := t.TempDir()
	writeFile(t, filepath.Join(external, "other/spec.md"), "# External\n")
	if err := os.Symlink(external, filepath.Join(dir, "specs")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(external, "other/spec.md"), filepath.Join(dir, "proposal.md")); err != nil {
		t.Fatal(err)
	}
	deps, output := testDependencies("", true, 0)
	if err := run(t, deps, "describe", "--root", root, id); err != nil || !strings.Contains(output.stdout.String(), "Artifacts:      none\n") {
		t.Fatalf("describe: %v\n%s", err, output.stdout)
	}
}

func TestGetOpenSpecArtifact(t *testing.T) {
	root := t.TempDir()
	const id = "261209120000-read-artifacts"
	dir := filepath.Dir(directoryFixture(t, root, "openspec/changes/read", id))
	specs := map[string]string{
		"specs/nested/spec.md":     "# First\r\n",
		"specs/group/read/spec.md": "# Second\r\n\r\nNo final newline",
	}
	for name, content := range specs {
		writeFile(t, filepath.Join(dir, name), content)
	}
	archive := filepath.Join(filepath.Dir(dir), "archive/2026-12-09-read")
	for _, location := range []string{dir, archive} {
		if location == archive {
			if err := os.MkdirAll(filepath.Dir(archive), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(dir, archive); err != nil {
				t.Fatal(err)
			}
		}
		deps, description := testDependencies("", true, 0)
		if err := run(t, deps, "describe", "--root", root, id); err != nil {
			t.Fatal(err)
		}
		for name, content := range specs {
			if !strings.Contains(description.stdout.String(), "  "+name+"\n") {
				t.Fatalf("missing %s in describe: %s", name, description.stdout)
			}
			deps, output := testDependencies("", true, 0)
			if err := run(t, deps, "get", "artifact", "--root", root, id, name); err != nil || output.stdout.String() != content {
				t.Fatalf("get %s from %s: %v, %q", name, location, err, output.stdout)
			}
		}
	}
}

func TestGetArtifactRejectsUnlistedFilesAndInvalidPlans(t *testing.T) {
	root := t.TempDir()
	const id = "261209120000-read"
	metadata := directoryFixture(t, root, "openspec/changes/client", id)
	dir := filepath.Dir(metadata)
	ordinary := directoryFixture(t, root, "read", "261209130000-read")
	for name, target := range map[string]string{"design.md": metadata, "specs/linked": filepath.Join(dir, "specs/nested")} {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(dir, "notes.md"), "local notes")
	for _, args := range [][]string{
		{id, "design.md"}, {id, "specs/linked/spec.md"}, {id, "tasks.md"}, {id, "notes.md"}, {id, "plan.md"},
		{id, "specs/../proposal.md"}, {id, filepath.Join(dir, "proposal.md")},
		{"absent", "proposal.md"}, {"read", "proposal.md"}, {ordinary, "proposal.md"},
	} {
		deps, output := testDependencies("", true, 0)
		if err := run(t, deps, append([]string{"get", "artifact", "--root", root}, args...)...); err == nil || output.stdout.Len() != 0 {
			t.Errorf("%v: %v, %q", args, err, output.stdout)
		}
	}
}
