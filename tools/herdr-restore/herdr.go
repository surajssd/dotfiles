package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
)

type pane struct {
	Pane, Terminal string
	info           terminal
}
type liveTab struct {
	Name      string
	Terminals []pane
}
type space struct {
	ID, Name, Folder, Machine string
	Tabs                      []liveTab
	tree                      checkout
}

func listWindow(run runner) ([]space, error) {
	list, err := readJSON[struct{ Spaces []space }](run, "herdr-app", "ls")
	if err == nil && list.Spaces == nil {
		err = errors.New("missing spaces list in Herdr response")
	}
	return list.Spaces, err
}

func inspect(run runner, diagnostics io.Writer) ([]space, error) {
	spaces, err := listWindow(run)
	if err != nil {
		return nil, err
	}
	var result []space
	seen := map[string]bool{}
	for _, space := range spaces {
		if space.Machine != "" {
			_, _ = fmt.Fprintf(diagnostics, "Skipping remote space %s\n", space.Name)
			continue
		}
		var tabs []liveTab
		for index, tab := range space.Tabs {
			if len(tab.Terminals) == 0 {
				_, _ = fmt.Fprintf(diagnostics, "Skipping non-terminal tab %s in %s\n", tab.Name, space.Name)
				continue
			}
			if tab.Name == strconv.Itoa(index+1) {
				tab.Name = ""
			}
			for i := range tab.Terminals {
				p := &tab.Terminals[i]
				p.info, err = readJSON[terminal](run, "hc", "get", p.Terminal, "--json")
				if err != nil {
					return nil, fmt.Errorf("terminal %s: %w", p.Terminal, err)
				}
				path := p.info.Foreground.Cwd
				if path == "" {
					path = p.info.Cwd
				}
				tree, err := locate(run, path)
				if err != nil {
					return nil, err
				}
				if tree.path == "" {
					continue
				}
				if space.tree.path != "" && tree != space.tree {
					return nil, fmt.Errorf("%s has terminals in different checkouts", space.Name)
				}
				space.tree = tree
			}
			tabs = append(tabs, tab)
		}
		if len(tabs) == 0 {
			continue
		}
		if space.tree.path == "" {
			space.tree, err = locate(run, space.Folder)
			if err != nil {
				return nil, err
			}
		}
		if space.tree.path == "" {
			_, _ = fmt.Fprintf(diagnostics, "Skipping non-repository space %s\n", space.Name)
			continue
		}
		if seen[space.tree.path] {
			return nil, fmt.Errorf("multiple spaces for %s", space.tree.path)
		}
		seen[space.tree.path] = true
		space.Tabs = tabs
		result = append(result, space)
	}
	return result, nil
}

func capture(run runner, window []space) ([]repository, error) {
	repos := []repository{}
	indices := map[string]int{}
	for _, space := range window {
		tree := space.tree
		index, ok := indices[tree.main]
		if !ok {
			index = len(repos)
			indices[tree.main] = index
			repos = append(repos, repository{Name: filepath.Base(tree.main), Main: tree.main, WorkTrees: []worktree{}})
		}
		var tabs []tab
		for _, live := range space.Tabs {
			saved := tab{Name: live.Name, Agents: []agent{}}
			for _, p := range live.Terminals {
				cmd, err := p.info.resume(run)
				if err != nil {
					return nil, fmt.Errorf("%s, terminal %s: %w", space.Name, p.Terminal, err)
				}
				saved.TerminalTitles = append(saved.TerminalTitles, p.info.Title)
				if cmd != nil {
					saved.Agents = append(saved.Agents, cmd)
				}
			}
			tabs = append(tabs, saved)
		}
		repo := &repos[index]
		if tree.main == tree.path {
			repo.Name, repo.Tabs = space.Name, tabs
		} else {
			item := worktree{Name: space.Name, Path: tree.path, Tabs: tabs}
			if tree.branch != "" {
				item.Branch = &tree.branch
			}
			repo.WorkTrees = append(repo.WorkTrees, item)
		}
	}
	return repos, nil
}

type reply struct{ Space, Terminal, Pane string }

func action(run runner, command string, args map[string]any) (reply, error) {
	data, err := json.Marshal(args)
	if err != nil {
		return reply{}, err
	}
	return readJSON[reply](run, "herdr-app", "do", command, string(data))
}

func findPane(run runner, address string) (string, error) {
	spaces, err := listWindow(run)
	if err != nil {
		return "", err
	}
	for _, space := range spaces {
		for _, tab := range space.Tabs {
			for _, p := range tab.Terminals {
				if p.Terminal == address && p.Pane != "" {
					return p.Pane, nil
				}
			}
		}
	}
	return "", fmt.Errorf("cannot find pane for terminal %s", address)
}

func missingAgents(run runner, panes []pane, wanted []agent) ([]agent, error) {
	missing := slices.Clone(wanted)
	for _, p := range panes {
		if len(missing) == 0 {
			break
		}
		current, err := p.info.resume(run)
		if err != nil {
			return nil, err
		}
		index := slices.IndexFunc(missing, func(cmd agent) bool {
			if current != nil {
				return sameAgent(current, cmd)
			}
			launch := p.info.Argv
			return len(launch) >= len(cmd) && slices.Equal(launch[len(launch)-len(cmd):], []string(cmd))
		})
		if index >= 0 {
			missing = slices.Delete(missing, index, index+1)
		}
	}
	return missing, nil
}

func restoreSpace(run runner, saved worktree, open space) error {
	open.Tabs = slices.Clone(open.Tabs)
	tabs := saved.Tabs
	if len(tabs) == 0 {
		if open.ID != "" {
			return nil
		}
		tabs = []tab{{}}
	}
	for _, tab := range tabs {
		missing := tab.Agents
		var anchor string
		index := slices.IndexFunc(open.Tabs, func(t liveTab) bool { return t.Name == tab.Name })
		if index >= 0 {
			panes := open.Tabs[index].Terminals
			open.Tabs = slices.Delete(open.Tabs, index, index+1)
			var err error
			missing, err = missingAgents(run, panes, missing)
			if err != nil {
				return err
			}
			anchor = panes[len(panes)-1].Pane
		} else {
			args := map[string]any{"folder": saved.Path, "focus": false}
			if len(missing) > 0 {
				args["argv"], missing = missing[0], missing[1:]
			}
			command := "tab.new"
			if open.ID == "" {
				command = "space.new"
				args["name"], args["tab"] = saved.Name, tab.Name
			} else {
				args["space"], args["name"] = open.ID, tab.Name
			}
			created, err := action(run, command, args)
			if err != nil {
				return err
			}
			if created.Space == "" || created.Terminal == "" {
				return fmt.Errorf("incomplete reply to %s", command)
			}
			open.ID = created.Space
			if len(missing) > 0 {
				anchor, err = findPane(run, created.Terminal)
				if err != nil {
					return err
				}
			}
		}
		for _, cmd := range missing {
			if anchor == "" {
				return errors.New("missing target pane")
			}
			created, err := action(run, "pane.split", map[string]any{"pane": anchor, "direction": "right", "argv": cmd})
			if err != nil {
				return err
			}
			if created.Pane == "" {
				return errors.New("incomplete reply to pane.split")
			}
			anchor = created.Pane
		}
	}
	return nil
}

func restore(run runner, spaces []worktree, window []space, out io.Writer) error {
	opened := map[string]space{}
	for _, space := range window {
		opened[space.tree.path] = space
	}
	for _, saved := range spaces {
		if err := restoreSpace(run, saved, opened[saved.Path]); err != nil {
			return fmt.Errorf("%s (%s): %w", saved.Name, saved.Path, err)
		}
		if _, err := fmt.Fprintf(out, "Restored %s  %s\n", saved.Name, saved.Path); err != nil {
			return err
		}
	}
	return nil
}
