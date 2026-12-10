package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/surajssd/dotfiles/tools/planner/internal/plan"
	"gopkg.in/yaml.v3"
)

func runStaleTestCommand(t *testing.T, root string, args ...string) string {
	t.Helper()
	deps, output := testDependencies("", true, 0)
	if err := run(t, deps, append([]string{"--root", root}, args...)...); err != nil {
		t.Fatalf("%v: %v\n%s", args, err, output.stdout)
	}
	return output.stdout.String()
}

func TestStaleDocuments(t *testing.T) {
	root := t.TempDir()
	const childID = "261201000000-child"
	const parentID = "261201000001-parent"
	const spec = "specs/nested/spec.md"
	const reason = "The client contract changed."
	child := directoryFixture(t, root, "openspec/changes/child", childID)
	parent := directoryFixture(t, root, "openspec/changes/parent", parentID)
	fakeOpenSpec(t, root)
	store := filepath.Join(filepath.Dir(parent), "../../..")
	writeValidationResult(t, filepath.Dir(parent), validationReport(store, "parent", true, "[]"), 0)
	sibling := filepath.Join(root, "261201000002-sibling.md")
	writeFile(t, sibling, generatedHead+"# Sibling\n")
	content := strings.Replace(readFile(t, child), "Type: plan", "# comment\nType: plan\nOwner: 'team'", 1)
	content = strings.Replace(content, "NotImplemented", "Implemented", 1)
	original := strings.ReplaceAll(content+"\n## Progress log\n\nEarlier decision.", "\n", "\r\n")
	writeFile(t, child, original)
	parentBefore, siblingBefore := readFile(t, parent), readFile(t, sibling)

	runStaleTestCommand(t, root, "set", "stale", "child", "parent", "proposal.md", spec, "--reason", reason)
	before, err := os.Stat(child)
	if err != nil {
		t.Fatal(err)
	}
	runStaleTestCommand(t, root, "set", "stale", child, parent, spec, "proposal.md", "--reason", reason)
	after, err := os.Stat(child)
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("duplicate mark replaced the source: %v", err)
	}
	runStaleTestCommand(t, root, "set", "stale", "child", "sibling", filepath.Base(sibling), "--reason", reason)
	runStaleTestCommand(t, root, "set", "stale", "child", "parent", "proposal.md", "--reason", "Correct the retry policy.")
	if readFile(t, parent) != parentBefore || readFile(t, sibling) != siblingBefore {
		t.Fatal("marking changed an affected plan")
	}
	if out := runStaleTestCommand(t, root, "describe", "child"); !strings.Contains(out, "Stale Documents:") || !strings.Contains(out, "[["+parentID+"]]") || !strings.Contains(out, spec) || !strings.Contains(out, reason) {
		t.Fatalf("outgoing records missing from describe: %s", out)
	}
	for _, format := range []string{"json", "yaml"} {
		output := runStaleTestCommand(t, root, "get", "-o", format, "child")
		type entry struct {
			Plan      string   `yaml:"Plan"`
			Reason    string   `yaml:"Reason"`
			Documents []string `yaml:"Documents"`
		}
		var record struct {
			StaleDocuments []entry `yaml:"StaleDocuments"`
		}
		decode := yaml.Unmarshal
		if format == "json" {
			decode = json.Unmarshal
		}
		if err := decode([]byte(output), &record); err != nil {
			t.Fatal(err)
		}
		want := []entry{
			{"[[" + parentID + "]]", reason, []string{"proposal.md", spec}},
			{"[[261201000002-sibling]]", reason, []string{filepath.Base(sibling)}},
			{"[[" + parentID + "]]", "Correct the retry policy.", []string{"proposal.md"}},
		}
		if !reflect.DeepEqual(record.StaleDocuments, want) {
			t.Errorf("%s records = %+v, want %+v", format, record.StaleDocuments, want)
		}
	}
	runStaleTestCommand(t, root, "set", "stale", "sibling", "parent", "proposal.md", "--reason", "Update the example.")
	for _, command := range []string{"check", "describe"} {
		out := runStaleTestCommand(t, root, command, "parent")
		if strings.Count(out, "stale-document") != 4 || !strings.Contains(out, childID) || !strings.Contains(out, reason) || !strings.Contains(out, "advisory") {
			t.Fatalf("%s parent: %s", command, out)
		}
	}

	changes := filepath.Dir(filepath.Dir(child))
	archive := filepath.Join(changes, "archive")
	if err := os.Mkdir(archive, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{child, parent} {
		dir := filepath.Dir(path)
		if err := os.Rename(dir, filepath.Join(archive, "archived-"+filepath.Base(dir))); err != nil {
			t.Fatal(err)
		}
	}
	child = filepath.Join(archive, "archived-child", "plan.md")
	if err := os.Remove(filepath.Join(archive, "archived-parent", "proposal.md")); err != nil {
		t.Fatal(err)
	}
	if out := runStaleTestCommand(t, root, "check", "parent"); strings.Count(out, "stale-document") != 4 {
		t.Fatalf("archive move or removed document hid a marker: %s", out)
	}
	runStaleTestCommand(t, root, "set", "stale", childID, parentID, "proposal.md", "--clear")
	if out := runStaleTestCommand(t, root, "check", "parent"); strings.Count(out, "stale-document") != 2 || !strings.Contains(out, spec) || !strings.Contains(out, "Update the example.") {
		t.Fatalf("partial clear: %s", out)
	}
	runStaleTestCommand(t, root, "set", "stale", "child", "sibling", filepath.Base(sibling), "--clear")
	runStaleTestCommand(t, root, "set", "stale", "child", "parent", spec, "--clear")
	if got := readFile(t, child); got != original {
		t.Fatalf("mark and clear changed unrelated bytes:\n%s", got)
	}
}

func TestStaleRejectsInvalidInputsBeforeWriting(t *testing.T) {
	root, child := logRoot(t, "# Source\n")
	parent := directoryFixture(t, root, "parent", "261201000001-parent")
	if err := os.Symlink(filepath.Dir(child), filepath.Join(filepath.Dir(parent), "external")); err != nil {
		t.Fatal(err)
	}
	original := readFile(t, child)
	for _, args := range [][]string{
		{"parent", "proposal.md"},
		{"parent", "proposal.md", "--reason", "   "},
		{"parent", "proposal.md", "--reason", "stale", "--clear"},
		{"parent", "proposal.md", "missing.md", "--reason", "missing"},
		{"parent", "proposal.md", "specs", "--reason", "directory"},
		{"parent", "proposal.md", "../outside.md", "--reason", "outside"},
		{"parent", "proposal.md", child, "--reason", "absolute"},
		{"parent", "proposal.md", "external/" + filepath.Base(child), "--reason", "symlink escape"},
		{child, "proposal.md", "--reason", "standalone"},
		{"unknown", "proposal.md", "--reason", "missing plan"},
	} {
		deps, streams := testDependencies("", true, 0)
		err := run(t, deps, append([]string{"--root", root, "set", "stale", child}, args...)...)
		if err == nil || streams.stdout.Len() != 0 || readFile(t, child) != original {
			t.Errorf("accepted %v or changed the source: %v, %q", args, err, streams.stdout)
		}
	}
}

func TestStaleClearByStoredIdentity(t *testing.T) {
	for _, problem := range []string{"missing", "ambiguous"} {
		t.Run(problem, func(t *testing.T) {
			root, child := logRoot(t, "# Source\n")
			const id = "261201000001-parent"
			parent := directoryFixture(t, root, "parent", id)
			original := readFile(t, child)
			runStaleTestCommand(t, root, "set", "stale", child, parent, "proposal.md", "plan.md", "--reason", "Revise both.")
			if problem == "ambiguous" {
				directoryFixture(t, root, "duplicate", id)
			} else if err := os.RemoveAll(filepath.Dir(parent)); err != nil {
				t.Fatal(err)
			}
			deps, streams := testDependencies("", true, 0)
			err := run(t, deps, "--root", root, "check", child)
			if err == nil || !strings.Contains(streams.stdout.String(), "invalid-stale-document") || !strings.Contains(streams.stdout.String(), id) {
				t.Fatalf("broken target check: %v, %s", err, streams.stdout)
			}
			runStaleTestCommand(t, root, "set", "stale", child, id, "proposal.md", "--clear")
			runStaleTestCommand(t, root, "set", "stale", child, "[["+id+"]]", "plan.md", "--clear")
			if got := readFile(t, child); got != original {
				t.Fatalf("record not fully cleared: %s", got)
			}
		})
	}
}

func TestConcurrentStaleMarks(t *testing.T) {
	root, sourcePath := logRoot(t, "# Source\n")
	parent := parentFixture(t, root)
	c, err := plan.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	source, err := plan.Find(c, sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	const count = 12
	type result struct {
		reason string
		err    error
	}
	start := make(chan struct{})
	results := make(chan result, count)
	document := filepath.Base(parent)
	for i := range count {
		go func() {
			<-start
			reason := fmt.Sprintf("Change %02d.", i)
			err := plan.SetStaleDocuments(c, source, parent, []string{document}, reason, false)
			results <- result{reason, err}
		}()
	}
	close(start)
	var successes, conflicts []string
	for range count {
		r := <-results
		switch {
		case r.err == nil:
			successes = append(successes, r.reason)
		case strings.Contains(r.err.Error(), "retry"):
			conflicts = append(conflicts, r.reason)
		default:
			t.Errorf("unexpected mark error: %v", r.err)
		}
	}
	out := runStaleTestCommand(t, root, "check", parent)
	for _, reason := range successes {
		if !strings.Contains(out, reason) {
			t.Errorf("lost successful mark %q: %s", reason, out)
		}
	}
	for _, reason := range conflicts {
		runStaleTestCommand(t, root, "set", "stale", sourcePath, parent, document, "--reason", reason)
	}
	if out := runStaleTestCommand(t, root, "check", parent); strings.Count(out, "stale-document") != count {
		t.Errorf("retried marks: %s", out)
	}
}
