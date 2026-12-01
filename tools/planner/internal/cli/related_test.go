package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestGetRelated(t *testing.T) {
	root := filepath.Join(fixtureHome(t), "plans with spaces")
	const focus = "261201120000-focus"
	const parent = "261201120000-parent"
	const sibling = "261201120000-sibling"
	const child = "261201120000-child"
	files := []struct {
		repo, file, id, status, parent, relation string
	}{
		{"widgets", "openspec/changes/focus/plan.md", focus, "InProgress", parent, "self"},
		{"widgets", parent + ".md", parent, "", "", "parent"},
		{"gadgets", sibling + ".md", sibling, "Implemented", parent, "sibling"},
		{"widgets", sibling + ".md", sibling, "Abandoned", parent, "sibling"},
		{"widgets", child + ".md", child, "NotImplemented", focus, "child"},
		{"widgets", "261201120000-grandchild.md", "261201120000-grandchild", "InProgress", child, ""},
	}
	var want []map[string]any
	var rows [][]string
	for _, f := range files {
		path := filepath.Join(root, "github.com/acme", f.repo, f.file)
		body := "# " + f.id + "\n"
		var status any
		if f.status != "" {
			front := "ImplementationStatus: " + f.status + "\n"
			if filepath.Base(path) == "plan.md" {
				front += "ID: " + f.id + "\n"
			}
			if f.parent != "" {
				front += fmt.Sprintf("Parent: \"[[%s]]\"\n", f.parent)
			}
			body = "---\n" + front + "---\n" + body
			status = f.status
		}
		writeFile(t, path, body)
		if f.relation != "" {
			want = append(want, map[string]any{"relation": f.relation, "identity": f.id, "ImplementationStatus": status, "path": path})
			displayStatus := f.status
			if displayStatus == "" {
				displayStatus = "-"
			}
			rows = append(rows, []string{f.relation, f.id, displayStatus, path})
		}
	}
	for _, format := range []string{"json", "yaml"} {
		t.Run(format, func(t *testing.T) {
			deps, output := testDependencies("", true, 40)
			if err := run(t, deps, "get", "focus", "--related", "--root", root, "-o", format); err != nil {
				t.Fatal(err)
			}
			decode := json.Unmarshal
			if format == "yaml" {
				decode = yaml.Unmarshal
			}
			var got map[string][]map[string]any
			if err := decode(output.stdout.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, map[string][]map[string]any{"items": want}) {
				t.Fatalf("unexpected %s records:\n%s", format, output.stdout)
			}
			for _, row := range got["items"] {
				path := row["path"].(string)
				if !filepath.IsAbs(path) || !strings.HasSuffix(readFile(t, path), "# "+row["identity"].(string)+"\n") {
					t.Errorf("wrong Markdown file for %s: %s", row["identity"], path)
				}
			}
		})
	}
	for _, noHeaders := range []bool{false, true} {
		deps, output := testDependencies("", true, 40)
		args := []string{"get", focus, "--related", "--root", root}
		wantRows := rows
		if noHeaders {
			args = append(args, "--no-headers", "--all")
		} else {
			wantRows = append([][]string{{"RELATION", "IDENTITY", "STATUS", "PATH"}}, rows...)
		}
		if err := run(t, deps, args...); err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSuffix(output.stdout.String(), "\n"), "\n")
		if len(lines) != len(wantRows) {
			t.Fatalf("unexpected table:\n%s", output.stdout)
		}
		for i, line := range lines {
			fields, hasPath := strings.CutSuffix(line, wantRows[i][3])
			if !hasPath || !reflect.DeepEqual(strings.Fields(fields), wantRows[i][:3]) {
				t.Errorf("row %d = %q, want %q", i, line, wantRows[i])
			}
		}
	}
}

func TestGetRelatedParentResolution(t *testing.T) {
	root := filepath.Join(fixtureHome(t), "plans")
	if err := os.CopyFS(root, os.DirFS(fixtureRoot(t))); err != nil {
		t.Fatal(err)
	}
	for name, parent := range map[string]string{
		"url-sibling":  "https://github.com/acme/widgets/issues/7",
		"path-sibling": "../../../../external/umbrella-notes.md",
	} {
		writeFile(t, filepath.Join(root, "github.com/acme/widgets", name+".md"), fmt.Sprintf("---\nParent: %q\n---\n", parent))
	}
	for _, tc := range []struct {
		self, sibling string
	}{
		{"260927120000-widgets-url-parent", "url-sibling"},
		{"260930120000-widgets-relative-parent", "path-sibling"},
		{"260923120000-widgets-cycle-a", ""},
		{"260924120000-widgets-cycle-b", ""},
		{"260925120000-widgets-parent-missing", ""},
		{"260907120000-gadgets-ambiguous-parent", ""},
		{"260913120000-widgets-crlf", ""},
	} {
		t.Run(tc.self, func(t *testing.T) {
			deps, output := testDependencies("", true, 0)
			if err := run(t, deps, "get", "--root", root, "--related", tc.self, "-o", "json"); err != nil {
				t.Fatal(err)
			}
			type entry struct{ Relation, Identity string }
			var got struct{ Items []entry }
			if err := json.Unmarshal(output.stdout.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			want := []entry{{"self", tc.self}}
			if tc.sibling != "" {
				want = append(want, entry{"sibling", tc.sibling})
			}
			if !reflect.DeepEqual(got.Items, want) {
				t.Errorf("items = %v, want %v", got.Items, want)
			}
		})
	}
}

func TestGetRelatedErrors(t *testing.T) {
	root := fixtureRoot(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "exactly one"},
		{[]string{"widgets-crlf", "widgets-cycle-a"}, "exactly one"},
		{[]string{"unknown-plan"}, "plan not found"},
		{[]string{"shared-name"}, "ambiguous"},
		{[]string{"https://acme.atlassian.net/browse/WID-1"}, "ambiguous"},
		{[]string{"widgets-crlf", "--pr="}, "--pr"},
		{[]string{"widgets-crlf", "--repo", "acme"}, "--repo"},
		{[]string{"widgets-crlf", "--status", "Implemented"}, "--status"},
		{[]string{"widgets-crlf", "-o", "wide"}, "json, yaml"},
		{[]string{"widgets-crlf", "-o", "name"}, "json, yaml"},
	} {
		deps, output := testDependencies("", true, 0)
		args := append([]string{"get", "--root", root, "--related"}, tc.args...)
		err := run(t, deps, args...)
		if err == nil || !strings.Contains(err.Error(), tc.want) || output.stdout.Len() != 0 {
			t.Errorf("%v: error = %v, stdout = %q, want %q and empty stdout", tc.args, err, output.stdout, tc.want)
		}
	}
}
