# Herdr

`config.toml` configures Herdr TUI in Ghostty. `app/` configures the Herdr desktop app.

## Save and restore a Herdr window

Install the Go command with `make install-herdr-restore`. With Herdr desktop open, save its local Git workspaces to a new YAML file before restarting:

```sh
herdr-restore save workspace.yaml
```

Open Herdr desktop after restarting. Preview the snapshot, then restore it:

```sh
herdr-restore restore --dry-run workspace.yaml
herdr-restore restore workspace.yaml
```

The preview works offline. Restore checks all repository paths and worktree branches first. Each checkout gets a space, each tab keeps its name, and each agent gets its own terminal pane. Matching tabs and agent sessions in open spaces are reused. A restore that stops partway can be run again.

```yaml
- name: example
  main: /path/to/example
  workTrees:
    - name: Review login fix
      branch: fix/login
      path: /path/to/example-fix-login
      tabs:
        - name: ""
          terminalTitles:
            - Review login fix | example-fix-login
          agents:
            - codex resume 01234567-89ab-4cde-8fab-0123456789ab
```

A repository can also have `tabs` directly under its entry when work is open in the main checkout. An empty tab name uses Herdr's automatic number. An empty `agents` list opens a shell. A detached worktree has `branch: null`. Restore recreates agent panes in order and skips additional shell panes, pane sizes and split directions.

Each tab's optional `terminalTitles` list records the title Herdr reported for every terminal pane at capture time, including shells, in pane order. An empty string marks a pane with no title. The saved titles are for reference. On restore, each running program controls its own terminal title. Earlier snapshots without this field still restore.

Save reads the window with `herdr-app ls` and the live terminals with `hc get`. For Codex, it uses `lsof` to identify the session files held open for writing. When several terminals share a Codex server, save matches active sessions by working directory and uses the pane title or an explicit resume ID to distinguish candidates. For Claude Code, save reads the foreground process's session record or uses its explicit resume ID. If the session is still ambiguous, save reports the terminal and stops before writing YAML.

The command requires Git. Remote spaces, non-Git spaces and tabs without terminals are skipped with a message. Each local space must correspond to one checkout.

Run `herdr-restore save` without a filename to write YAML to standard output, for example for a timestamped archive with `ssd dump -f yaml herdr-live`.

## Desktop shortcuts

| Shortcut | Action |
| --- | --- |
| Cmd+R | Rename the active space. |
| Cmd+Shift+N | Create a worktree from the current repository. |
| Cmd+O | Open an existing worktree of the current repository. |
| Cmd+W | Do nothing. |

Open a repository in a Herdr space before using either worktree shortcut. Each helper opens Herdr's built-in worktree dialog for the focused terminal's folder, including spaces on remote machines.

Run the config installer on macOS:

```sh
make install-configs
```

To install only the desktop configuration, run:

```sh
./installers/install-herdr-app.sh
```

The installer symlinks `app/keys.json` and the two helper mods into `~/.config/herdr-app`. Set `HERDR_APP_HOME` to install into a different Herdr app directory. Herdr loads changes while it runs. Run the installer again after adding files or moving the repository.

Before replacing a regular `keys.json`, the installer saves it as `keys.json.before-dotfiles-<timestamp>` in the same directory. Settings and bundled layouts stay under Herdr's control.

`app/keys.json` contains the macOS defaults from Herdr 0.1.16 plus the space rename and worktree shortcuts, with Cmd+W unbound. Herdr treats this file as a complete keymap. After an app upgrade, add any desired new default shortcuts to this file.

## Desktop Spaces sidebar

Renamed spaces show only their custom name in the sidebar. Unnamed spaces keep their Git details. The bottom status bar keeps its branch name.

In the expanded sidebar, click the chevron at the right of a repository space to hide or show its worktree spaces. Navigating to the repository or one of its worktrees expands the group. You can collapse the group again while a worktree is active. Its terminal stays visible and the repository row is highlighted. Herdr remembers each group's setting across restarts. The compact sidebar shows every worktree.

With Herdr running, the installer clones the bundled `sheet-side` mod as `dotfiles-sheet-side`, uses it for the sidebar's Spaces list, and the `main` layout as `dotfiles-main`, preserving the layout sizes and other layout adjustments. It applies the sidebar changes, checks the mod, and selects the custom layout. If Herdr is closed, open it and rerun `./installers/install-herdr-app.sh` to complete the sidebar setup.

The clones stay in `~/.config/herdr-app` and survive restarts. Repeated installation preserves the clones and reapplies the sidebar changes. Herdr does not update clones after an app upgrade. Switch back to `main` through the layout picker to restore the bundled sidebar.

## macOS agent notifications

The `dotfiles-main` layout sends a macOS notification when Herdr shows an alert for an agent that finishes or needs input. Clicking the banner or its entry in Notification Center brings Herdr forward and selects that agent. The in-app alert also opens the agent.

Install `terminal-notifier` with `brew install terminal-notifier`. With Herdr open, run `./installers/install-herdr-app.sh`. Rerun the installer after a Herdr update to refresh the bundled toast used by the custom mod.

To test, start an agent task and switch to another app before it finishes. Allow notifications from **terminal-notifier** when macOS asks. Click the new **Herdr** banner to return to the agent. To change banner settings, open **System Settings > Notifications > terminal-notifier**.
