# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Repository Overview

This is a dotfiles repository containing personal shell configurations, custom utility scripts, and installation automation. The repository manages both public and private dotfiles through a dual-repository structure.

## Repository Structure

The repository follows a two-tier architecture:

- **Public repository** (`./`): Contains shareable configurations and scripts
- **Private repository** (`./dotfilesprivate/`): Separate git clone (not a submodule) containing private/sensitive scripts and configs. It is `.gitignore`'d and cloned via `make clone-private`

Both repositories mirror the same structure:

- `configs/` - Shell configurations, git configs, and tool settings
- `local-bin/` - Custom utility scripts
- `skills/` - Agent skills in `SKILL.md` format (symlinked to `~/.claude/skills/` and `~/.agents/skills/`)
- `rules/` - Agent rule `.md` files (symlinked to `~/.claude/rules/`)
- `tools/planner/` - Go module for the `planner` command (public repo only, installed with `go install`)
- `tools/asana/` - Go module for the `asana` task-creation command (public repo only, installed with `go install`)
- `tools/yt-playlist-creator/` - Go module for private YouTube playlists, with its agent skill in `skill/` (public repo only, installed with `go install`)
- `tools/diceware/` - Public Go Diceware library and standalone command with an embedded EFF word list
- `installers/` - Installation automation scripts (public repo only)

## Common Commands

### Installation

```bash
# Install all configs, scripts, skills, rules, and Go commands
make install-all

# Install only scripts to ~/.local/bin
make install-local-bin

# Install only config files
make install-configs

# Install only agent skills to ~/.claude/skills and ~/.agents/skills
make install-skills

# Install only agent rules to ~/.claude/rules
make install-rules

# Build and install the planner Go command (skipped when go is absent)
make install-planner

# Build and install the asana Go command (skipped when go is absent)
make install-asana

# Build and install the playlist Go command (skipped when go is absent)
make install-yt-playlist-creator

# Build and install the Diceware Go command (skipped when go is absent)
make install-diceware

# Download external skills (mattpocock, bastos, blader, Fission-AI) into skills/, also run by 'make update'
make fetch-external-skills

# Verify vendored rules in rules/ (fetches any fetch-mode entries) — also run by 'make update'
make fetch-external-rules

# Pull latest from both public and private repos
make pull-master

# Update from upstream and reinstall (pull-master + fetch-external-skills + fetch-external-rules + install-all)
make update

# Clone the private dotfiles repository
make clone-private
```

### How Installation Works

- **Scripts**: Symlinked from `local-bin/` to `~/.local/bin/`
- **Configs**: Symlinked from `configs/` to home directory with OS-specific handling:
  - macOS: Uses `zshrc`, `gpg-agent-mac.conf`, `gpg.conf`, ghostty config to `~/Library/Application Support/com.mitchellh.ghostty/`, k9s skin to `~/Library/Application Support/k9s/skins/`
  - Linux: Uses `bashrc`, `gpg-agent-linux.conf`, k9s skin to `~/.config/k9s/skins/`
  - Both: `gitignore`, `terraformrc`, `tmux.conf`, `starship.toml`, herdr config to `~/.config/herdr/config.toml`
- **Skills**: `make install-skills` symlinks skills from `skills/`, `tools/yt-playlist-creator/skill/`, and, when present, `dotfilesprivate/skills/` to `~/.claude/skills/` (Claude Code) and `~/.agents/skills/` (vendor-neutral path read by Codex, Gemini, opencode, and Copilot CLI). Private skills take precedence when names match.
- **Rules**: Symlinked from `rules/` to `~/.claude/rules/` (Claude Code's global rules path)
- **Planner**: Built from `tools/planner/` by `installers/install-planner.sh` with `go -C tools/planner install .` into `$(go env GOPATH)/bin`. When `go` is absent the installer prints an `ℹ️` line and skips; when present, the build may download Go modules or a toolchain and a build failure fails `make install-all`
- **Asana**: Built from `tools/asana/` by `installers/install-asana.sh` with `go -C tools/asana install .`, under the same conditions as Planner
- **Private files**: Installed by the private repository's own entry point when the optional clone exists

## Shell Script Conventions

All shell scripts must follow these standards:

- **Shebang**: `#!/usr/bin/env bash`
- **Error handling**: `set -euo pipefail`
- **Formatting**: 4-space indentation via `shfmt -i 4`
- **Linting**: Must pass `shellcheck`
- **Shared utilities**: Source `util.sh` via `source "$(dirname "${BASH_SOURCE[0]}")"/util.sh` (provides `err()` for stderr output)
- **Output prefixes**: Use emoji for status messages: `❌` errors, `✅` success, `⏳` in-progress, `ℹ️` info
- **Validation**: After writing or modifying any script, always run `shellfmt.sh <script-path>` which runs both `shellcheck` and `shfmt`

## Key Architecture Patterns

### Symlink-Based Installation

Installers normally create symlinks so that `git pull` immediately updates active configs and scripts; `planner`, `asana`, `yt-playlist-creator`, and `diceware` are compiled Go commands that need their `make install-<command>` target after a pull. Public installers use absolute paths via `realpath` or `pwd`. The `install-all` target invokes the optional private installer once. The skills installer also links the optional private skills directly, so `make install-skills` installs both sets without running unrelated private installation steps. The shared symlink-loop logic (`link_tree`, `prune_dead_symlinks`) and the vendoring helpers (`die`, clone cache, `inject_attribution`) live in `installers/lib.sh`, sourced by `install-local-bin.sh`, `install-skills.sh`, `install-rules.sh`, and the `fetch-external-*.sh` scripts.

### OS-Specific Config Handling

`installers/install-configs.sh` detects the OS and symlinks the appropriate files:

- macOS (Darwin): `zshrc` → `~/.zshrc`, `gpg-agent-mac.conf` → `~/.gnupg/gpg-agent.conf`, `gpg.conf` → `~/.gnupg/gpg.conf`, `ghostty/config.ghostty` → `~/Library/Application Support/com.mitchellh.ghostty/config.ghostty`
- Linux: `bashrc` → `~/.bashrc`, `gpg-agent-linux.conf` → `~/.gnupg/gpg-agent.conf`
- Both: `gitignore`, `terraformrc`, `tmux.conf`, `starship.toml`, `herdr/config.toml` → `~/.config/herdr/config.toml`

The shell configs share alias files from `configs/aliases/`: `zshrc` sources every file in the directory, while `bashrc` sources only the portable ones (`aliases/k8s` uses zsh-only completion constructs).

### PATH Configuration

Shell configs (zshrc/bashrc) add these to PATH:

- `~/.local/bin` - Custom scripts from this repo
- `~/go/bin` - Go binaries
- `/opt/homebrew/bin` and `/opt/homebrew/sbin` - Homebrew on macOS

## Working with This Repository

### Adding New Scripts

1. Add an executable script to `local-bin/`
2. Ensure it follows the shell script conventions above (shebang, `set -euo pipefail`, etc.)
3. Run `shellfmt.sh <script-path>` to lint and format
4. Run `make install-local-bin` to symlink to `~/.local/bin`

### Modifying Existing Scripts

1. Edit the script in-place (symlinks mean changes are live immediately)
2. Run `shellfmt.sh <script-path>` to lint and format; fix any issues it reports

### Adding New Configs

1. Add config file to `configs/`
2. Add the symlink command to `installers/install-configs.sh` (follow existing patterns for OS-specific handling)
3. Run `make install-configs` to apply

### Modifying Existing Configs

Since configs are symlinked, editing the file in the repo immediately affects the active config. No reinstall needed unless adding new files.

## Commit Convention

This repository uses [Conventional Commits](https://www.conventionalcommits.org/) format. Scope should reflect the component being changed (e.g., `feat(litellm-proxy):`, `fix(shell):`, `docs(conventional-commits):`).

## Adding Agent Skills

Each skill is a subdirectory under `skills/` containing a `SKILL.md` file that defines the skill's behavior, triggers, and allowed tools. After adding or modifying skills, run `make install-skills` to symlink them to `~/.claude/skills/` (Claude Code) and `~/.agents/skills/` (the shared path read by Codex, Gemini, opencode, and Copilot CLI).

### Vendored external skills

Some skills are vendored (copied) from upstream repos rather than authored here. `installers/fetch-external-skills.sh` drives this via a pipe-delimited registry with two modes:

- **`fetch`**: clone the upstream repo, copy the skill directory flat into `skills/<name>/` (dropping any category nesting, excluding repo infrastructure like `.git`/`.github`/`.claude-plugin`), and merge `license: MIT` + `metadata.author` into its `SKILL.md` (idempotent and merge-aware — safe for upstreams that already carry some of these keys). The `grilling`, `domain-modeling`, `grill-with-docs`, `codebase-design`, and `improve-codebase-architecture` skills are vendored this way from [`mattpocock/skills`](https://github.com/mattpocock/skills). The `improve-codebase-architecture` skill uses `codebase-design` for its shared architecture vocabulary. The `humanizer` skill is vendored from [`blader/humanizer`](https://github.com/blader/humanizer) (its `SKILL.md` lives at the repo root, so `subpath` is `.`).
- **`preserve`**: the skill is already vendored and locally customised, so the script verifies it exists and reports its source but never overwrites it. `conventional-commits` (from [`bastos/skills`](https://github.com/bastos/skills)) uses this mode — it carries local edits (a macOS clipboard section and a `README.md`) that must not be clobbered.

Fetched skills are committed to the repo. Run `make fetch-external-skills` to refresh them; the script prints the upstream commit SHA(s), which should be recorded in the commit message. This script is intentionally NOT part of `install-all` (so plain installs never fetch skills; public installers use the network only for Go module or toolchain downloads for `planner`, `asana`, `yt-playlist-creator`, and `diceware`, and only when Go is present), but `make update` runs it after `pull-master` and before `install-all`, so a full update also refreshes the vendored skills. `install-skills.sh` then symlinks the vendored directories like any other local skill.

The `openspec-explore`, `openspec-propose`, `openspec-apply-change`, `openspec-verify-change`, `openspec-sync-specs`, and `openspec-archive-change` skills use `fetch` mode from [`Fission-AI/OpenSpec`](https://github.com/Fission-AI/OpenSpec). Preserve these generated upstream files. They require the `openspec` CLI. `openspec-sync-specs` supports specification updates during archiving. Invoke skills as `/openspec-propose` in Claude Code or `$openspec-propose` in Codex.

## Adding Agent Rules

Each rule is a standalone `.md` file under `rules/` containing plain-markdown instructions read by Claude Code as global guidance. After adding or modifying rules, run `make install-rules` to symlink them to `~/.claude/rules/`.

### Vendored external rules

Some rules are vendored (copied) from upstream repos. `installers/fetch-external-rules.sh` drives this via the same pipe-delimited registry / two-mode (`fetch`/`preserve`) pattern as `fetch-external-skills.sh`, but operates per-file on `.md` rules:

- **`fetch`**: clone the upstream repo, copy the rule `.md` into `rules/<name>` verbatim (no frontmatter or attribution is injected — rules are plain markdown). No rule currently uses this mode.
- **`preserve`**: the rule is already vendored and either locally customised or no longer available upstream; the script verifies it exists and reports its source but never overwrites it. The `simple`, `comments`, `commit-notes`, `simplified-technical-english`, and `subtractive-engineering` rules use this mode. They were vendored from [`abatilo/vimrc`](https://github.com/abatilo/vimrc) at `d4e1614`, and upstream later deleted its `rules/` directory in favour of a single `AGENTS.md`, so the files are frozen at that version.

Fetched rules are committed to the repo. Run `make fetch-external-rules` to refresh them; the script prints the upstream commit SHA, which should be recorded in the commit message. This script is intentionally NOT part of `install-all` (same offline reasoning as the skills fetch), but `make update` does run it — after `fetch-external-skills` and before `install-all` — so a full update also refreshes the vendored rules. `install-rules.sh` then symlinks the vendored files like any other local rule.

Attribution for vendored rules is recorded in a hand-maintained `rules/README.md` (not generated by the fetch script). When the registry changes, update that README alongside the fetch. `install-rules.sh` skips `README.md` (listed in its `RULES_SKIP` array) so it is never symlinked into `~/.claude/rules/`.

## Planner

`tools/planner/` has a `package main` entry point and four internal packages: `cli` for commands and output, `plan` for discovery, validation, and editing, `github` for repository and pull request queries, and `openspec` for external change creation. It is a Go module (`github.com/surajssd/dotfiles/tools/planner`, `go 1.25`) built on `cobra`, `yaml.v3`, and `x/term`. It manages a folder of Markdown plans with YAML front matter (`Type`, `ImplementationStatus`, `StatusChecked`, `StatusNote`, optional `Parent` and `SupersededBy` references, optional `Issues` and `PullRequests` URL lists), filed as `<root>/github.com/<org>/<repo>/<YYMMDDHHMMSS>-<name>.md`:

`Abandoned` means a plan will not be implemented. Like `Implemented` and `Superseded`, it is inactive and hidden from the default lists; select it by name, with `--all`, or with `--status Abandoned`.

- `planner get [--all] [-o wide|json|yaml|name] [--no-headers] [--repo <text>] [--status <status>] [--pr <url>] [<plan>...]` prints active plans as a `kubectl`-style table (`NAME`, `REPO`, `STATUS`, `CHECKED`, `TITLE`), or every plan with `--all`, including plans without valid front matter (shown with `-` for STATUS and CHECKED); `planner tree` prints the same plans as an effort tree and supports only `-o wide`. Named plans are always shown, a name that matches nothing is reported after the found rows with exit status 1, and `tree <plan>` prints that plan's subtree. `planner describe [--github] <plan>...` prints one block per plan with its fields, children, full note, and check findings; `--github` runs `gh pr view` for each listed or body-linked pull request and prints its state (OPEN, CLOSED, MERGED, or the reason gh gave none) after the URL. The Body Pull Requests section lists additional URLs from the editable body. Plan names are a path, a wikilink, a basename, the short `NAME` from the table, or a URL, which selects every plan listing it. `-o wide` adds `TYPE`, `PATH` (home shown as `~`), and `NOTE`; `-o json` and `-o yaml` print every field including the path (one named plan is a single object, otherwise a list under `items`); `--repo` is a case-insensitive substring match on `<org>/<repo>`, and `--repo '!=<text>'` excludes the matching repositories instead (plans without a repository stay, and `tree` still shows an excluded ancestor of an included plan); `planner get --pr <url>` selects plans whose `PullRequests` list contains the exact URL, including inactive plans without `--all`, and searches only local metadata; `--repo` and `--status` can narrow the results, and `--pr` also filters named plans; `planner get repos` prints every `<org>/<repo>` that has plans, one per line, whatever their status; `--status` keeps plans with that `ImplementationStatus` (any case, hyphens optional) and shows `Implemented`, `Superseded`, and `Abandoned` plans without `--all`. A bare `planner` prints help; `planner version` prints build information; `planner completion <shell>` prints a completion script that `zshrc` and `bashrc` source, with completion of plan names, repositories, statuses, and formats.
- `planner check [<plan>...]` prints a table of findings (`FILE`, `REPO`, `SEVERITY`, `RULE`, `DETAIL`) and exits 1 when an error-severity rule fires; with plan names only their findings are shown, and a name that matches nothing is reported with exit status 1. `--github` fetches each distinct pull request linked in the front matter or editable body of the plans in scope (active plans, or the named ones) through `gh pr view`, four at a time. The advisory rules are `stale-pr-note` when a sentence of `StatusNote` calls a listed pull request open (by URL or `#<n>`) while GitHub says CLOSED or MERGED, `stale-pr-body` when the editable body treats a closed or merged PR as current or open, and `pr-state-unknown` when gh could not answer. In the body, “current PR 390” or “#390 is still open” needs an unambiguous PR URL in the same plan's body or PullRequests. Code examples and the progress log are excluded from the body check. `planner check --help` lists the front matter keys, the status values, and the validation rules, which cover link URLs, unknown keys, successors of `Superseded` plans, and links in `StatusNote` as well as in the body. The `duplicate-title` rule omits plans explicitly replaced through `SupersededBy` by another plan with the same title in the same repository folder.
- `planner get <plan> --related` shows the selected plan, its parent, siblings, and direct children across repositories and statuses. Use `-o json` or `-o yaml` to read an `items` list with each plan's relationship, identity, implementation status, and absolute Markdown file path.
- `planner get body <plan>` prints the Markdown after front matter and before the first progress-log heading outside fenced code, or to EOF. Use `planner set body <plan> --body-file <path>` to replace it, or `--body-file -` for stdin. The write preserves metadata and the full log suffix. Edit the first `#` heading to retitle a plan while preserving its identity.
- When a source plan changes another plan's documents, run `planner set stale <source> <affected-plan> <file>... --reason "<reason>"`. Use paths relative to the affected plan directory or the standalone plan's filename. Run `planner describe <affected-plan>` or `planner check <affected-plan>` to see the advisories, or `planner get -o json <source>` to read its `StaleDocuments` records. After revising a document, run `planner set stale <source> <affected-plan> <file> --clear`.
- `planner open <plan>` opens exactly one plan file in VS Code using `code` on `PATH`, without waiting for the file to be closed. It accepts the same references as `planner set status`, supports plan-name completion, and includes inactive plans and plans with missing or invalid front matter. Missing or ambiguous references and editor launch failures return an error.
- `planner create [--parent <ref>] [--status <status> --note <text>] [--issue <url>]... [--pr <url>]... <name...>` creates an OpenSpec change by default for the current Git checkout and prints its `plan.md` path. It invokes `openspec list --json` to verify the external root, then `openspec new change <name> --json` from `<root>/github.com/<org>/<repo>`, with 30-second timeouts. The CLI must be on `PATH`. When the external tree is missing or incomplete, Planner creates the repository directory under the plan root and invokes `openspec init --tools none --no-animation` before verification and creation. Existing configuration is preserved; no agent integrations or store registrations are added. Names use lowercase letters, numbers, and single hyphens. `--no-openspec` retains standalone timestamped Markdown creation and does not need OpenSpec. Creation does not retry CLI mutations or delete OpenSpec artifacts after a failure; inspect the reported change directory before retrying. Existing change directories are refused. `--status` needs `--note`; with piped front matter the flags rewrite those lines and merge the URLs into the lists it already has.
- `planner log <plan> <title...> [--note <text>] [--keep-checked] [--issue <url>]... [--pr <url>]...` appends `### <today>: <title>` and the text piped on stdin to the end of the plan's `## Progress log` section (before the next level one or two heading, ignoring headings in fenced code), adds the section at the end of the file when it is missing, sets `StatusChecked` to today, and with `--note` replaces `StatusNote` in the same write. Use `--keep-checked` for administrative entries that do not verify implementation status. The repeatable `--issue` and `--pr` flags add links in the same write and skip duplicates. Read the entry from a file with `< entry.md`. Everything else in the file is left byte for byte, with the file's own line endings.
- `planner set status <plan> [<ImplementationStatus>] [--note <text> | --note-file <path>] [--superseded-by <ref>]` rewrites only the status lines of a plan's front matter, sets `StatusChecked` to today, and adds a block to a plan that has none when both a status and a note are given. `--note-file` reads the note from a file, or from stdin with `-`, and drops blank lines at either end. `--superseded-by` needs the status to be `Superseded`. `<plan>` is a path, a wikilink, a basename, the short name from the tree, or a URL the plan lists.
- `planner set parent <plan> <ref>` replaces `Parent` with a dumped plan (stored as a wikilink), a file path, or a URL, refuses a self reference or a cycle, and leaves `StatusChecked` alone. Clearing a parent is a hand edit.
- `planner set pr <plan> <url>...` and `planner set issue <plan> <url>...` append URLs to `PullRequests` and `Issues`, skip duplicates, leave `StatusChecked` alone, and print the resulting list. Removing a URL is a hand edit.

The canonical OpenSpec subtree exposes only `openspec/changes/<change>/plan.md` and `openspec/changes/archive/<archived-change>/plan.md` as plans. For either location, `planner describe <plan>` lists existing `proposal.md`, `design.md`, `tasks.md`, and `specs/<capability>/spec.md` under `Artifacts`, or shows `none`. Archive moves preserve ID references and do not change implementation status.

Directory plans use a non-symlinked `plan.md` with a required stable `ID` (`YYMMDDHHMMSS-name`). Planner treats the directory as one plan, excludes its artifacts, and uses the ID for references and `-o name`. JSON and YAML keep the physical `basename` and metadata `path` and add `ID` and `directory`. Metadata commands edit only `plan.md`; `open` opens the directory. Legacy single-file plans retain their existing behavior.

The plan root comes from `~/.planner.yaml` (`root: ~/plans`); `--root <dir>` overrides it. The repository does not ship that file.

Go conventions: run `gofmt`, `go vet ./...`, `golangci-lint run`, and `go test ./...` from `tools/planner/`. Tests compare against golden files under `tools/planner/internal/cli/testdata/`; regenerate them with `go test ./internal/cli -update` after an intentional output change. Renovate's existing `gomod` rule covers `tools/planner/go.mod`.

## Asana

`tools/asana/` is a Go module (`github.com/surajssd/dotfiles/tools/asana`, `go 1.25`) built on Cobra and `yaml.v3`. The root `main.go` handles process signals and runs the command. `internal/cli` owns commands and output, `internal/asana` owns the HTTP client and project URL parsing, and `internal/config` owns configuration files, alias resolution, and token lookup. Install it with `make install-asana`; `make install-all` also builds it when Go is available. The binary goes into `$(go env GOPATH)/bin` and must be rebuilt after code changes.

`asana add task <title>` creates one task in one project, assigns it to `me`, and prints the permalink URL. The title must be exactly one nonblank argument. `--project/-p` resolves a configured alias first, then a project URL. `--description/-d` supplies plain-text notes, with `-` reading stdin. `--due` accepts `YYYY-MM-DD`, `today`, or `tomorrow` and defaults to `today` in local time. No task editing, arbitrary assignees, OAuth, caching, version command, or completion is provided.

`asana get task` accepts no positional arguments and lists incomplete tasks assigned to `me` across all accessible workspaces. `--due` defaults to `today`; `YYYY-MM-DD`, `yesterday`, `today`, and `tomorrow` include tasks due on or before that local calendar date and exclude undated tasks. `any` includes undated tasks and removes the date filter; `none` selects only undated tasks. Repeatable `--project/-p` resolves aliases or project URLs and matches membership in any selected project. Omitted means all projects; `default_project` does not apply. `--output/-o` accepts `table` (default), `wide`, or `json`; `--no-headers` omits table headers and is ignored for JSON. Table columns are `GID PROJECT DUE NAME`, with `URL` appended in wide output. Project names are comma-joined; missing projects and due dates show `-`; table cells stay on one line. Sort by effective due date, undated last, then name and GID. Use the local calendar date of `due_at` when present, otherwise `due_on`. Empty tables print `No tasks found.` to stderr and nothing to stdout, exiting 0. JSON always has an `items` array, with `gid`, `name`, `due_on`, `due_at`, `permalink_url`, and `projects` (each containing `gid` and `name`); preserve original text and date fields. No completed-task listing or `--all` flag is provided.

Configuration comes from `~/.asana.yaml`, overridden by global `--config`. The only keys are `token_command` (an optional argument list), `default_project` (an optional alias), and `projects` (an optional alias-to-URL map that may be empty). Copy project URLs from the browser address bar while viewing a project. Accept `https://app.asana.com/1/<workspace>/project/<gid>`, optionally ending in `/list` or `/board`, and the older `https://app.asana.com/0/<gid>/...`, including query strings. Reject bare GIDs, unknown keys, invalid URLs, and defaults that are not aliases. Public configuration examples use fictitious project IDs; user configuration belongs outside the public repository.

Create a personal access token using [Asana's token setup guide](https://developers.asana.com/docs/personal-access-token). On macOS, store it once with `security add-generic-password -a "$USER" -s ASANA_ACCESS_TOKEN -w`, which prompts for the token, and configure `token_command: [security, find-generic-password, -s, ASANA_ACCESS_TOKEN, -w]`. A nonempty `ASANA_ACCESS_TOKEN` takes precedence. Otherwise, execute `token_command` without a shell, trim trailing whitespace from stdout, and fail on a nonzero exit or empty token, including stderr. The command has a 30-second timeout. Never store tokens in YAML or logs. See [tools/asana/README.md](tools/asana/README.md) for the full configuration example and usage.

For `add task`, validate title, configuration, project, due date, and description before credential lookup. Send one `POST /tasks?opt_fields=permalink_url` with `name`, one project GID, `assignee: "me"`, optional `notes`, and `due_on`. Transport errors and unreadable success responses from task creation must say that the task may exist and should be checked before retrying. Success exits 0 and prints only the permalink.

For `get task`, validate flags, configuration, due date, and every project before credential lookup. Fetch workspace GIDs with `GET /users/me?opt_fields=workspaces`. For each workspace, sequentially fetch `GET /tasks?assignee=me&workspace=<gid>&completed_since=now&limit=100&opt_fields=name,due_on,due_at,permalink_url,projects.name`, following `next_page.offset` until `next_page` is null. Reject missing or repeated offsets. Collect, filter, and sort before rendering, so any request failure leaves stdout empty. Listing errors must not use the task-creation warning. Keep `parseDue` in `due.go` unchanged; `get task` parses its own due keywords.

Inject the HTTP client, API base URL, clock, and standard streams through `dependencies`. HTTP requests time out after 30 seconds. SIGINT and SIGTERM cancel the command context. Do not retry or follow redirects. The commands share HTTP status messages, with caller-specific 403 and 404 text; 429 includes `Retry-After` when present. Errors exit 1 and print an `error:` message to stderr. Help needs no configuration or credentials.

`asana add` and `asana get` are parent commands that show help without configuration or credentials. Their task subcommands preserve the task behavior above. Old task shortcuts are rejected.

`asana add project <name> --alias <alias>` creates a private project and saves its URL under the required alias in the selected configuration. Require exactly one nonblank name and a nonblank, unused alias before credential lookup. Do not normalize names or aliases. There is no project description flag. Discover workspaces through `/users/me`; use the only workspace automatically, or require a numeric `--workspace <gid>` when several exist and list the available GIDs in the error. There is no `default_workspace` key. Send one `POST /projects?opt_fields=permalink_url,privacy_setting` with `name`, `workspace`, and `privacy_setting: "private"`, without a team or membership changes. Require confirmed private visibility and a URL accepted by `asana.ParseProjectURL`. Never retry with broader visibility. Transport errors and unreadable success responses must say the project may exist. Print only the URL after creation and alias saving both succeed. On a save failure, report the created URL and unsaved alias and instruct manual registration instead of repeated creation.

`asana get project` lists configured aliases without credentials or network access. `--refresh` prepares a configuration write, discovers the user GID and workspaces with `/users/me?opt_fields=workspaces`, selects one workspace as for creation, and fetches `GET /projects?workspace=<gid>&archived=false&limit=100&opt_fields=name,permalink_url,members.gid`. Follow offsets sequentially and reject missing or repeated offsets. `--workspace` requires `--refresh`. Keep only projects with the user GID in `members`. Add missing projects with their names verbatim as aliases. Identify existing entries by project GID so existing aliases and URL forms stay unchanged. Never rename or remove existing entries. Reject alias collisions before any write or output, including collisions between incoming projects. Complete all requests and validation before saving and rendering.

Project listing sorts by alias and has identical output with and without refresh. Table columns are `ALIAS GID`; `--output/-o wide` adds `URL`; `json` prints an `items` array of `alias`, `gid`, and `url`. `--no-headers` omits table headers and is ignored for JSON. Keep table cells on one line and preserve original text in JSON. Empty tables print `No projects configured.` to stderr; empty JSON prints `{"items":[]}`. Both exit 0. Successful nonempty output has no stderr messages.

The shared configuration writer uses yaml.v3 nodes to preserve comments, key order, and unrelated values. Follow symlinks and replace the target, preserving its permissions. Before credential lookup or API calls, create a temporary file beside the target to probe writability. Write, sync, close, then rename atomically. Do not compare the target with the original contents before replacement; concurrent edits can be overwritten. Clean up temporary files on failure. Leave `default_project` unchanged, even for the first project, and avoid rewriting the file when refresh adds nothing. Public-project creation, team sharing, project editing or deletion, and archived-project discovery are outside these commands.

Run `go fmt ./...`, `go vet ./...`, `golangci-lint run`, `go test ./...`, and `go test -race ./...` from `tools/asana/`. Use `GOTOOLCHAIN=go1.26.6` with the installed linter if its Go version differs from the active toolchain. Integration tests run Cobra in process with `httptest.Server`, a temporary `HOME`, and a stub token command. They must not use real credentials or create real Asana resources. Run `shellfmt.sh` on changed shell scripts.

## YouTube playlist creator

`tools/yt-playlist-creator/` is a standalone, flat `package main` module using Go 1.26, Cobra, and `golang.org/x/oauth2`. Run `make install-yt-playlist-creator` after code changes; `make install-all` includes its installer and skips the build only when Go is absent. See [tools/yt-playlist-creator/README.md](tools/yt-playlist-creator/README.md) for setup and the complete input and output contract.

`create` accepts an ordered list through title/description/repeatable track flags or strict JSON from `--file` (`-` for stdin). The CLI never fetches source pages. Exact video references and anonymous `yt-dlp` Songs queries share one preflight and creation sequence. Resolve every query before loading credentials, reject all invalid or duplicate tracks, fetch metadata in batches of 50, and create private playlists only. `--dry-run` does no writes. JSON output is exactly one `created`, `validated`, `rejected`, `error`, `partial`, or `unknown` object after flag parsing. Do not retry mutations, delete partial playlists, broaden visibility, or treat API success as proof of YouTube Music playback.

`auth login --client-secrets <path>` uses loopback OAuth with PKCE and fixed Google endpoints. A nonempty `YT_PLAYLIST_CREATOR_OAUTH` JSON bundle takes precedence over macOS Keychain. Keychain operations call `security` directly, never `apikey.sh`. Writes use one bounded `security -i` command with hex data on stdin and verified readback, not a password in process arguments. Tests use local HTTP servers and fake `security`/`yt-dlp` executables; never use real credentials or create live playlists without separate authorization.

The agent skill lives at `tools/yt-playlist-creator/skill/SKILL.md`. `installers/install-skills.sh` links that directory after public skills and before private skills in each destination, preserving private precedence. The Go installer builds only the binary. `local-bin/essential-brew-overrides.sh` includes `yt-dlp`, which is required only for queries.

Run `gofmt -w *.go`, `go vet ./...`, `golangci-lint run`, `go test ./...`, and `go test -race ./...` from the module. Use `GOTOOLCHAIN=go1.26.6` with the installed linter when its build version differs from the active toolchain. Run `shellfmt.sh` on changed shell scripts, including test fixtures.

## Diceware

`tools/diceware/` is a Go 1.25 module (`github.com/surajssd/dotfiles/tools/diceware`) with a root library and a Cobra command at `cmd/diceware`. `Generate(ctx, Options)` uses cryptographic randomness and has no command or clipboard side effects. `Options` contains WordCount, Length, Digits, and Symbols. Require exactly one positive WordCount or Length and nonnegative suffix counts. Commands default to six words and one appended digit and symbol, rejecting suffix counts below one.

`-l/--length` selects an exact total character length, including the suffix. Reserve suffix space, select words uniformly from entries that fit the remaining space, and fill the remainder with random letters and digits only when no word fits. The standalone `-n/--num` and private positional word count remain available when no length is given; reject mixing explicit word-count and length controls. `-d/--digits` and `-s/--symbols` select suffix counts. Symbols use only `!@#$%&*_-`. There is no replacement feature or separate maximum-length flag. SIGINT and SIGTERM cancel generation cooperatively. Print only the password and one newline on success and diagnostics on stderr on failure.

The 7,776-row EFF asset is embedded unchanged. Preserve its checksum and attribution in `NOTICE.md`; the data uses CC BY 4.0 while the Go code uses MIT. Do not introduce Python or another generator subprocess.

Run `gofmt -w *.go cmd/diceware/*.go`, `go vet ./...`, `golangci-lint run`, `go test ./...`, and `go test -race ./...` from the module. Use `GOTOOLCHAIN=go1.26.6` with the installed linter when its build version differs from the active toolchain. Run `shellfmt.sh` on the installer. `make install-diceware` builds `./cmd/diceware` into `$(go env GOPATH)/bin`; `make install-all` includes it and skips only when Go is absent. The module must build independently of the optional private checkout.

## Important Notes

- The private repository (`dotfilesprivate/`) is a separate standalone git clone, not a submodule
- Installation scripts assume both repos are present and will attempt to process both
- Symlinks mean changes in this repo are immediately reflected in home directory
- The `make update` command pulls latest from both repositories, refreshes the vendored external skills and rules, and reinstalls
- The `install-local-bin.sh` installer skips files listed in its `LOCAL_BIN_SKIP` array (e.g. `util.sh`, a shared library, and `git-autopush-post-commit`, a git hook script — neither belongs in PATH). If you add another library or hook file to `local-bin/`, add its basename to `LOCAL_BIN_SKIP`
- The `install-rules.sh` installer skips files listed in its `RULES_SKIP` array (e.g. `README.md`, the hand-maintained attribution file — not a rule). If you add another non-rule file to `rules/`, add its basename to `RULES_SKIP`
