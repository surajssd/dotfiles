package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kballard/go-shellquote"
	"gopkg.in/yaml.v3"
)

type agent []string

func (a agent) MarshalYAML() (any, error) { return shellquote.Join(a...), nil }

func (a *agent) UnmarshalYAML(node *yaml.Node) error {
	if node.ShortTag() != "!!str" {
		return fmt.Errorf("line %d: expected an agent command string", node.Line)
	}
	words, err := shellquote.Split(node.Value)
	if err != nil {
		return err
	}
	if len(words) == 0 || words[0] == "" {
		return errors.New("empty agent command")
	}
	*a = words
	return nil
}

type tab struct {
	Name           string   `yaml:"name"`
	TerminalTitles []string `yaml:"terminalTitles,omitempty"`
	Agents         []agent  `yaml:"agents"`
}

type worktree struct {
	Name   string  `yaml:"name"`
	Branch *string `yaml:"branch"`
	Path   string  `yaml:"path"`
	Tabs   []tab   `yaml:"tabs"`
}

type repository struct {
	Name      string     `yaml:"name"`
	Main      string     `yaml:"main"`
	WorkTrees []worktree `yaml:"workTrees"`
	Tabs      []tab      `yaml:"tabs,omitempty"`
}

type checkout struct {
	main, path, branch string
}

func directory(path string) (string, error) {
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, path[2:])
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("expected an absolute directory: %q", path)
	}
	return filepath.EvalSymlinks(path)
}

func locate(run runner, path string) (checkout, error) {
	if path == "" {
		return checkout{}, nil
	}
	path, err := directory(path)
	if err != nil {
		return checkout{}, err
	}
	data, err := run("git", "-C", path, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		if strings.Contains(err.Error(), "not a git repository") {
			return checkout{}, nil
		}
		return checkout{}, err
	}
	var result checkout
	for record := range strings.SplitSeq(strings.TrimRight(string(data), "\x00"), "\x00\x00") {
		header, fields, _ := strings.Cut(record, "\x00")
		root, ok := strings.CutPrefix(header, "worktree ")
		if !ok {
			return checkout{}, fmt.Errorf("invalid git worktree list in %s", path)
		}
		if result.main == "" {
			result.main = root
		}
		if (path == root || strings.HasPrefix(path, root+string(filepath.Separator))) && len(root) > len(result.path) {
			result.path, result.branch = root, ""
			for field := range strings.SplitSeq(fields, "\x00") {
				if branch, found := strings.CutPrefix(field, "branch refs/heads/"); found {
					result.branch = branch
				}
			}
		}
	}
	if result.path == "" {
		return checkout{}, fmt.Errorf("cannot locate checkout for %s", path)
	}
	return result, nil
}

func validate(run runner, repos []repository) ([]worktree, error) {
	var spaces []worktree
	seen := map[string]bool{}
	for _, repo := range repos {
		main, err := directory(repo.Main)
		if err != nil {
			return nil, err
		}
		if repo.WorkTrees == nil {
			return nil, fmt.Errorf("%s: expected a workTrees list", main)
		}
		entries := append([]worktree{{Name: repo.Name, Path: main, Tabs: repo.Tabs}}, repo.WorkTrees...)
		for index, space := range entries {
			path, err := directory(space.Path)
			if err != nil {
				return nil, err
			}
			tree, err := locate(run, path)
			if err != nil {
				return nil, err
			}
			if tree.main != main || tree.path != path || (index > 0 && path == main) {
				return nil, fmt.Errorf("%s is not the expected checkout of %s", path, main)
			}
			if index > 0 {
				if (space.Branch == nil && tree.branch != "") || (space.Branch != nil && *space.Branch != tree.branch) {
					return nil, fmt.Errorf("%s: current branch %q differs from the snapshot", path, tree.branch)
				}
				if space.Tabs == nil {
					return nil, fmt.Errorf("%s: expected a tabs list", path)
				}
			}
			if strings.TrimSpace(space.Name) == "" || seen[path] {
				return nil, fmt.Errorf("unnamed or duplicate checkout: %s", path)
			}
			for _, tab := range space.Tabs {
				if tab.Agents == nil {
					return nil, fmt.Errorf("%s: tab %q needs an agents list", path, tab.Name)
				}
			}
			space.Path = path
			seen[path] = true
			spaces = append(spaces, space)
		}
	}
	return spaces, nil
}
