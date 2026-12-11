package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

type runner func(string, ...string) ([]byte, error)

func execute(ctx context.Context) runner {
	return func(name string, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Env = append(os.Environ(), "LC_ALL=C")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		data, err := cmd.Output()
		if err != nil {
			message := strings.TrimSpace(stderr.String())
			if message == "" {
				message = strings.TrimSpace(string(data))
			}
			return nil, fmt.Errorf("%s: %w: %s", name, err, message)
		}
		return data, nil
	}
}

func readJSON[T any](run runner, name string, args ...string) (T, error) {
	var value T
	data, err := run(name, args...)
	if err == nil {
		err = json.Unmarshal(data, &value)
	}
	return value, err
}

func writeSnapshot(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".herdr-restore-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Link(file.Name(), path)
}

func readSnapshot(path string) ([]repository, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var repos []repository
	if err := decoder.Decode(&repos); err != nil {
		return nil, err
	}
	if repos == nil {
		return nil, errors.New("expected a list of repositories")
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, errors.New("expected one YAML document")
	}
	return repos, nil
}

func command() *cobra.Command {
	root := &cobra.Command{Use: "herdr-restore", Short: "Save and restore Herdr desktop workspaces as YAML", SilenceUsage: true, SilenceErrors: true}
	root.CompletionOptions.DisableDefaultCmd = true
	save := &cobra.Command{Use: "save [file.yaml]", Short: "Capture live local Git spaces to a new file or stdout", Args: cobra.MaximumNArgs(1)}
	save.RunE = func(cmd *cobra.Command, args []string) error {
		run := execute(cmd.Context())
		window, err := inspect(run, cmd.ErrOrStderr())
		if err != nil {
			return err
		}
		repos, err := capture(run, window)
		if err != nil {
			return err
		}
		data, err := yaml.Marshal(repos)
		if err != nil {
			return err
		}
		if len(args) > 0 {
			return writeSnapshot(args[0], data)
		}
		_, err = cmd.OutOrStdout().Write(data)
		return err
	}
	load := &cobra.Command{Use: "restore file.yaml", Short: "Open saved spaces, tabs and agent sessions", Args: cobra.ExactArgs(1)}
	dryRun := load.Flags().Bool("dry-run", false, "Validate the snapshot without contacting Herdr")
	load.RunE = func(cmd *cobra.Command, args []string) error {
		repos, err := readSnapshot(args[0])
		if err != nil {
			return err
		}
		run := execute(cmd.Context())
		spaces, err := validate(run, repos)
		if err != nil {
			return err
		}
		if *dryRun {
			for _, space := range spaces {
				count := 0
				for _, tab := range space.Tabs {
					count += len(tab.Agents)
				}
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s  %s  (tabs: %d, agents: %d)\n", space.Name, space.Path, max(1, len(space.Tabs)), count); err != nil {
					return err
				}
			}
			return nil
		}
		path, err := os.Executable()
		if err != nil {
			return err
		}
		lock, err := os.Open(path)
		if err != nil {
			return err
		}
		defer func() { _ = lock.Close() }()
		if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
			return err
		}
		window, err := inspect(run, cmd.ErrOrStderr())
		if err != nil {
			return err
		}
		return restore(run, spaces, window, cmd.OutOrStdout())
	}
	root.AddCommand(save, load)
	return root
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := command().ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "herdr-restore:", err)
		os.Exit(1)
	}
}
