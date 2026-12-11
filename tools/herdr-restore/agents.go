package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const uuid = "[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}"

var sessionID = regexp.MustCompile("^" + uuid + "$")
var threadLock = regexp.MustCompile(`/thread-writer-locks/(` + uuid + `)\.lock$`)
var rollout = regexp.MustCompile(`/sessions/.+/rollout-[^/]+-(` + uuid + `)\.jsonl$`)

type terminal struct {
	Argv       []string
	Cwd, Title string
	Status     struct{ App string }
	Foreground struct {
		Argv []string
		Cwd  string
		PID  int
	}
}

func sessionIndex(words agent) int {
	for i := 1; i < len(words); i++ {
		switch words[i-1] {
		case "resume", "--resume", "-r", "--session-id":
			if sessionID.MatchString(words[i]) {
				return i
			}
		}
	}
	return -1
}

func claudeSession(pid int) (string, error) {
	root := os.Getenv("CLAUDE_CONFIG_DIR")
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		root = filepath.Join(home, ".claude")
	}
	data, err := os.ReadFile(filepath.Join(root, "sessions", strconv.Itoa(pid)+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var record struct{ SessionID string }
	err = json.Unmarshal(data, &record)
	return record.SessionID, err
}

func rolloutDirectory(path, id string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	var record struct {
		Type    string
		Payload struct{ ID, Cwd string }
	}
	if err := json.NewDecoder(file).Decode(&record); err != nil {
		return "", fmt.Errorf("read session metadata in %s: %w", path, err)
	}
	if record.Type != "session_meta" || record.Payload.ID != id || record.Payload.Cwd == "" {
		return "", fmt.Errorf("invalid session metadata in %s", path)
	}
	return record.Payload.Cwd, nil
}

func uniqueSessionByTitle(ids []string, title string) (string, error) {
	title = strings.TrimSpace(strings.TrimLeftFunc(title, func(r rune) bool { return r >= '\u2800' && r <= '\u28ff' }))
	if title == "" {
		return "", nil
	}
	root := os.Getenv("CODEX_HOME")
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		root = filepath.Join(home, ".codex")
	}
	file, err := os.Open(filepath.Join(root, "session_index.jsonl"))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	names := map[string]string{}
	decoder := json.NewDecoder(file)
	for {
		var entry struct {
			ID   string
			Name string `json:"thread_name"`
		}
		err := decoder.Decode(&entry)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("read %s: %w", file.Name(), err)
		}
		if slices.Contains(ids, entry.ID) {
			names[entry.ID] = entry.Name
		}
	}
	threadName := title
	if suffix := strings.LastIndex(title, " | "); suffix >= 0 {
		threadName = title[:suffix]
	}
	var match string
	for id, name := range names {
		if name != "" && (name == threadName || name == title) {
			if match != "" {
				return "", nil
			}
			match = id
		}
	}
	return match, nil
}

func openCodexSessions(files []byte, pid string) (map[string]bool, map[string]string) {
	direct := map[string]bool{}
	paths := map[string]string{}
	var foreground, writable bool
	for line := range strings.SplitSeq(string(files), "\n") {
		if len(line) < 2 {
			continue
		}
		value := line[1:]
		switch line[0] {
		case 'p':
			foreground = value == pid
		case 'f':
			writable = false
		case 'a':
			writable = value == "w" || value == "u"
		case 'n':
			if !writable {
				continue
			}
			match := rollout.FindStringSubmatch(value)
			if match != nil {
				paths[match[1]] = value
			} else if foreground {
				match = threadLock.FindStringSubmatch(value)
			}
			if foreground && match != nil {
				direct[match[1]] = true
			}
		}
	}
	return direct, paths
}

func (t terminal) codexSession(run runner, launchID string) (string, error) {
	files, err := run("lsof", "-nP", "-a", "-u", strconv.Itoa(os.Getuid()), "-c", "codex", "-Fpafn")
	if err != nil {
		return "", err
	}
	pid := strconv.Itoa(t.Foreground.PID)
	direct, paths := openCodexSessions(files, pid)
	if len(direct) == 1 {
		for id := range direct {
			return id, nil
		}
	}
	cwd := t.Foreground.Cwd
	if cwd == "" {
		cwd = t.Cwd
	}
	var candidates []string
	for id, path := range paths {
		if len(direct) > 0 && !direct[id] {
			continue
		}
		dir, err := rolloutDirectory(path, id)
		if err != nil {
			return "", err
		}
		if dir == cwd || id == launchID {
			candidates = append(candidates, id)
		}
	}
	if direct[launchID] && !slices.Contains(candidates, launchID) {
		candidates = append(candidates, launchID)
	}
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	if len(candidates) > 1 {
		id, err := uniqueSessionByTitle(candidates, t.Title)
		if id != "" || err != nil {
			return id, err
		}
		if slices.Contains(candidates, launchID) {
			return launchID, nil
		}
		return "", fmt.Errorf("multiple active Codex sessions match PID %s in %s (terminal title %q)", pid, cwd, t.Title)
	}
	if len(direct) > 0 {
		return "", fmt.Errorf("cannot identify the foreground Codex session for PID %s", pid)
	}
	return launchID, nil
}

func (t terminal) resume(run runner) (agent, error) {
	words := t.Foreground.Argv
	app := t.Status.App
	if app == "claude-code" {
		app = "claude"
	}
	if app == "" {
		if len(words) == 0 {
			return nil, nil
		}
		app = filepath.Base(words[0])
		if app != "codex" && app != "claude" {
			return nil, nil
		}
	}
	if app != "codex" && app != "claude" {
		return nil, fmt.Errorf("unsupported active agent %q", app)
	}
	if len(words) == 0 || filepath.Base(words[0]) != app {
		index := slices.IndexFunc(t.Argv, func(word string) bool { return filepath.Base(word) == app })
		if index < 0 {
			return nil, fmt.Errorf("cannot identify launch arguments for %s", app)
		}
		words = t.Argv[index:]
	}
	words = slices.Clone(words)
	words[0] = app
	index := sessionIndex(words)
	var launchID, id string
	if index > 0 {
		launchID = words[index]
	}
	if pid := t.Foreground.PID; pid > 0 {
		var err error
		if app == "claude" {
			id, err = claudeSession(pid)
		} else {
			id, err = t.codexSession(run, launchID)
		}
		if err != nil {
			return nil, err
		}
	}
	if id == "" {
		id = launchID
	}
	if !sessionID.MatchString(id) {
		return nil, fmt.Errorf("cannot identify %s session for PID %d", app, t.Foreground.PID)
	}
	selector := "resume"
	selectors := []string{"resume", "--last", "--all"}
	valued := strings.Fields("--model -m --add-dir --profile -p --sandbox -s --ask-for-approval -a --config -c --enable --disable")
	if app == "claude" {
		selector = "--resume"
		selectors = []string{"--resume", "-r", "--continue", "-c"}
		valued = strings.Fields("--model --add-dir --agent --permission-mode --settings")
	}
	if index > 0 {
		words[index-1], words[index] = selector, id
		return words, nil
	}
	options := agent{app}
	for i := 1; i < len(words); i++ {
		word := words[i]
		if slices.Contains(selectors, word) {
			continue
		}
		if !strings.HasPrefix(word, "-") {
			return nil, fmt.Errorf("cannot reconstruct %s launch arguments for PID %d", app, t.Foreground.PID)
		}
		options = append(options, word)
		if slices.Contains(valued, word) {
			i++
			if i == len(words) {
				return nil, fmt.Errorf("missing value for %s", word)
			}
			options = append(options, words[i])
		}
	}
	return append(options, selector, id), nil
}

func sameAgent(a, b agent) bool {
	i, j := sessionIndex(a), sessionIndex(b)
	if i > 0 && j > 0 {
		return filepath.Base(a[0]) == filepath.Base(b[0]) && a[i] == b[j]
	}
	return slices.Equal(a, b)
}
