package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"
)

const testSession = "01234567-89ab-4cde-8fab-0123456789ab"

func TestCaptureAndReadSnapshot(t *testing.T) {
	run := execute(t.Context())
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	main, linked := filepath.Join(root, "main"), filepath.Join(root, "work tree")
	for _, args := range [][]string{
		{"init", "-b", "main", main},
		{"-C", main, "-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "--allow-empty", "-m", "initial"},
		{"-C", main, "-c", "core.hooksPath=/dev/null", "worktree", "add", "-b", "test", linked},
	} {
		if _, err := run("git", args...); err != nil {
			t.Fatal(err)
		}
	}
	info := terminal{}
	info.Title = "Review: API | work tree"
	info.Foreground.Cwd = linked
	info.Foreground.Argv = []string{"codex", "--profile", "profile with spaces", "resume", testSession}
	fixture := func(name string, args ...string) ([]byte, error) {
		switch name {
		case "herdr-app":
			return []byte(`{"spaces":[{"id":"s","name":"476","tabs":[{"name":"1","terminals":[{"terminal":"shell"},{"terminal":"t","pane":"p"},{"terminal":"untitled"}]}]}]}`), nil
		case "hc":
			if args[1] == "shell" {
				return json.Marshal(terminal{Cwd: linked, Title: "Build logs"})
			}
			if args[1] == "untitled" {
				return json.Marshal(terminal{Cwd: linked})
			}
			return json.Marshal(info)
		default:
			return run(name, args...)
		}
	}
	window, err := inspect(fixture, t.Output())
	if err != nil {
		t.Fatal(err)
	}
	repos, err := capture(fixture, window)
	if err != nil {
		t.Fatal(err)
	}
	data, err := yaml.Marshal(repos)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "save.yaml")
	if err := writeSnapshot(path, data); err != nil {
		t.Fatal(err)
	}
	if err := writeSnapshot(path, nil); !os.IsExist(err) {
		t.Fatalf("second save: %v", err)
	}
	loaded, err := readSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := validate(run, loaded)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 2 {
		t.Fatalf("expected a main checkout and a worktree, got %v", plan)
	}
	saved := plan[1]
	if got := saved.Tabs[0].TerminalTitles; !slices.Equal(got, []string{"Build logs", info.Title, ""}) {
		t.Fatalf("saved terminal titles = %q", got)
	}
	if saved.Name != "476" || *saved.Branch != "test" || saved.Tabs[0].Name != "" || !slices.Equal(saved.Tabs[0].Agents[0], info.Foreground.Argv) {
		t.Fatalf("incorrect snapshot: %#v", loaded)
	}
	wrong := "different"
	loaded[0].WorkTrees[0].Branch = &wrong
	if _, err := validate(run, loaded); err == nil {
		t.Fatal("accepted a changed branch")
	}
}

func TestRestoreTargetsMissingTabsAndAgents(t *testing.T) {
	first := agent{"codex", "resume", testSession}
	second := agent{"claude", "--resume", testSession}
	saved := worktree{Name: "review", Path: "/project", Tabs: []tab{{Agents: []agent{first, second}}, {Name: "notes"}}}
	var calls []string
	run := func(name string, args ...string) ([]byte, error) {
		if name != "herdr-app" {
			t.Fatalf("unexpected command %s", name)
		}
		calls = append(calls, args[0])
		if args[0] == "ls" {
			return []byte(`{"spaces":[{"tabs":[{"terminals":[{"terminal":"t","pane":"p"}]}]}]}`), nil
		}
		calls[len(calls)-1] = args[1]
		var input struct {
			Argv                []string
			Pane, Space, Folder string
			Focus               bool
		}
		if err := json.Unmarshal([]byte(args[2]), &input); err != nil {
			t.Fatal(err)
		}
		switch args[1] {
		case "space.new":
			if !slices.Equal(input.Argv, first) || input.Folder != "/project" || input.Focus {
				t.Fatal(input)
			}
		case "pane.split":
			if input.Pane != "p" || !slices.Equal(input.Argv, second) {
				t.Fatal(input)
			}
		case "tab.new":
			if input.Space != "s" {
				t.Fatal(input)
			}
		default:
			t.Fatal(args)
		}
		return []byte(`{"space":"s","terminal":"t","pane":"p2"}`), nil
	}
	if err := restoreSpace(run, saved, space{}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(calls, []string{"space.new", "ls", "pane.split", "tab.new"}) {
		t.Fatal(calls)
	}
	existing := pane{Pane: "p"}
	existing.info.Foreground.Argv = first
	open := space{ID: "s", Tabs: []liveTab{{Terminals: []pane{existing}}}}
	calls = nil
	if err := restoreSpace(run, saved, open); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(calls, []string{"pane.split", "tab.new"}) {
		t.Fatal(calls)
	}
}
