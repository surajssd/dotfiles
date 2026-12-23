# Planner

[Back to the README](../../README.md#tools)

Manage Markdown plans by repository, track implementation status, and check metadata and links.

## Setup

Run `make install-planner` from the repository root. Rebuild after changing Go code.

Set the plan root in `~/.planner.yaml`:

```yaml
root: ~/plans
```

Use `--root <dir>` to override it.

## Plan format

Plans use `plan.md` inside a managed directory or a standalone file at `<root>/github.com/<org>/<repo>/<YYMMDDHHMMSS>-<name>.md`. Front matter keys are case-sensitive.

| Fields | Purpose |
| --- | --- |
| `Type`, `ImplementationStatus`, `StatusChecked`, `StatusNote` | Record the plan type, status, last check date, and summary. |
| `Parent`, `SupersededBy` | Link related plans using a wikilink, path, or URL. |
| `Issues`, `PullRequests` | Store lists of tracker and pull request URLs. |
| `StaleDocuments` | Records which documents need revision because of this plan. Each entry holds the affected `Plan` as a stable wikilink, a `Reason`, and a list of `Documents`. |

Use `Abandoned` for a plan that will not be implemented. `Implemented`, `Superseded`, and `Abandoned` are inactive statuses.

### Directory plans

A directory with a non-symlinked `plan.md` that declares `ID` is one plan. Planner excludes the directory's other files and descendants from discovery. A legacy `plan.md` without `ID` remains a single-file plan.

Use an ID of twelve digits, a hyphen, and a name without whitespace, path separators, `#`, `|`, brackets, or a trailing `.md`. For example, `ID: 261116150000-add-frame-tests`. The ID stays fixed when the directory moves. Planner reports invalid and duplicate IDs through `check`.

Directory plans accept ID, short name, wikilink, directory path, metadata path, and linked URL references. Parent and successor links use ID-based wikilinks. Metadata commands edit only `plan.md`. `open` opens the directory. JSON and YAML add `ID` and `directory`, while `basename` remains `plan` and `path` points to `plan.md`. `describe` also shows the ID and directory. The repository comes from `<root>/github.com/<org>/<repo>`.

### External OpenSpec stores

Keep the store at `<root>/github.com/<org>/<repo>`, with OpenSpec files in its `openspec/` subtree. Planner indexes `changes/<change>/plan.md` and `changes/archive/<archived-change>/plan.md` as plans. Tracking metadata with a missing or invalid ID remains visible to `check`.

OpenSpec owns its artifacts. Planner owns the tracking metadata and progress log in `plan.md`. Both active and archived changes belong to `<org>/<repo>`. Moving a change into the archive preserves ID-based references. The move does not change implementation status, and old filesystem paths do not redirect. The archive directory is one level deeper, so a relative link in a moved artifact, such as `../../specs/frames/spec.md`, stops resolving. Run `planner check <plan>` after the move to list each such link as a `dead-link` error.

Run `planner describe <plan>` to see which standard OpenSpec artifacts exist in an active or archived change. The `Artifacts` field lists local files named `proposal.md`, `design.md`, `tasks.md`, and `specs/<capability>/spec.md` by their paths relative to the change directory. Capability paths can be nested. A change containing only `plan.md` and `.openspec.yaml` shows `none`. Planner skips symbolic links. Pass a listed path to `planner get artifact <plan> <file>` to read its exact contents. For example, `planner get artifact read-frames specs/frames/spec.md` prints the frame requirements.

## Browse plans

When the repository is known, start with `planner get --repo <org>/<repo>`.

| Command | Result |
| --- | --- |
| `planner get [<plan>...]` | Lists active plans, or the named plans regardless of status. |
| `planner get <plan> --related` | Shows one plan, its parent, siblings, and direct children with their statuses and absolute Markdown paths. |
| `planner tree [<plan>...]` | Shows an effort tree, or a named plan's subtree. |
| `planner describe [--github] <plan>...` | Shows fields, children, notes, and findings. `--github` adds pull request states from `gh`. |
| `planner get repos` | Lists every repository with plans. |
| `planner get body <plan>` | Prints the exact editable Markdown, including its original line endings and any final newline. |
| `planner get artifact <plan> <file>` | Prints one listed OpenSpec artifact with its original line endings and final newline, if present. |

A plan reference can be a path, wikilink, basename, short name from the table, or listed URL. URLs select every matching plan. Unmatched references exit 1 after found results.

### Find related plans

Run `planner get my-plan --related` to see the `RELATION`, `IDENTITY`, `STATUS`, and `PATH` for each plan. The reference must identify exactly one plan. The selected plan appears first as `self`, followed by its parent, siblings, and direct children. Each group is sorted by identity, then by path. For a directory plan, the path points to `plan.md`.

The lookup includes inactive plans and plans in other repositories. Plans grouped under the same external parent in `planner tree` appear as siblings. Only tracked plans have rows. Use `--no-headers` to omit the table header. `--all` is redundant. Planner rejects `--repo`, `--status`, and `--pr` with `--related`.

Run `planner get my-plan --related -o json` or use `-o yaml` to read the same rows as an `items` list, including when only `self` is present. Each item has `relation`, `identity`, `ImplementationStatus`, and `path`. A missing status appears as `null` in structured output and `-` in the table.

### Open a plan in VS Code

Run `planner open <plan>` to open a plan file in VS Code. For example, `planner open improve-performance` opens the plan with that short name. Tab completion works for plan names.

The command accepts the same plan references as `get`, but the reference must match exactly one plan. Inactive plans and plans with missing or invalid front matter can be opened too. The command uses `code` on `PATH` and returns without waiting for the file to be closed. If `code` is missing, install the VS Code command-line launcher.

### Filters and output

| Option | Behavior |
| --- | --- |
| `--all` | Includes inactive plans and plans with missing or invalid front matter. |
| `--repo <text>` | Matches repository names by case-insensitive substring. `--repo '!=<text>'` excludes those repositories instead and keeps plans without a repository. Spaces after `!=` are ignored. |
| `--status <status>` | Matches any case, with or without hyphens. Includes matching inactive plans without `--all`. |
| `--pr <url>` | For `get`, selects plans whose `PullRequests` list contains the exact URL, including inactive plans without `--all`. Uses local metadata. |
| `-o wide` | Adds `TYPE`, `PATH`, and `NOTE` to `NAME REPO STATUS CHECKED TITLE`. Paths abbreviate home as `~`. |
| `-o json` / `-o yaml` | Prints all fields. One named plan is an object; other selections use an `items` list. |
| `-o name` | Prints effective identities: directory IDs or single-file basenames. |
| `--no-headers` | Omits table headers. |

For example, `planner get --repo '!=acme/widgets'` hides plans in `acme/widgets` and in any repository whose name contains that text, such as `acme/widgets-tools`. `planner tree` still shows an excluded parent when it is needed to place an included plan.

Run `planner get --pr https://github.com/acme/widgets/pull/1` to find every plan that lists that pull request. Add `--repo` or `--status` to narrow the results. Unlike a positional URL, `--pr` searches only `PullRequests`. It also filters named plans.

`tree` supports only `-o wide`. `CHECKED` shows days since the last check; `!` marks active plans older than a week. Invalid front matter shows `-` in status and checked columns.

## Create and update plans

| Command | Action |
| --- | --- |
| `planner create <name...>` | Creates an OpenSpec change for the current repository, adds `plan.md`, and prints its path. |
| `planner create --no-openspec <name...>` | Creates a standalone Markdown plan without OpenSpec. |
| `planner log <plan> <title...> < entry.md` | Appends a dated progress entry from a file. |
| `planner set status <plan> <status> --note "<text>"` | Updates status, checked date, and summary. |
| `planner set parent <plan> <ref>` | Sets the parent plan. |
| `planner set stale <source> <affected-plan> <file>... (--reason <text> \| --clear)` | Marks or clears documents that need revision. |
| `planner set pr <plan> <url>...` | Adds pull request URLs. |
| `planner set issue <plan> <url>...` | Adds tracker URLs. |
| `planner set body <plan> --body-file <path>` | Replaces the editable Markdown from a file. Use `--body-file -` to read stdin. |

- `create` accepts `--parent` and an initial `--status` with `--note`. Both `create` and `log` accept repeatable `--issue` and `--pr` flags; duplicate URLs are skipped.
- `log` updates `StatusChecked` to today. Use `--keep-checked` for administrative entries and `--note` to replace the summary in the same write.
- `set status` accepts `--note-file <path>` or `--note-file -` for stdin. Use `--superseded-by <ref>` when setting the status to `Superseded`.

To abandon a plan, run `planner set status <plan> Abandoned --note "Will not be implemented."`. The plan stays available by name, with `--all`, or with `--status Abandoned`.

### Read and replace a plan body

Run `planner get body my-plan > revised.md` to export the Markdown. Edit `revised.md`, then run `planner set body my-plan --body-file revised.md`. To retitle the plan, edit its first `#` heading. Its existing references still resolve.

The body starts after the YAML front matter and ends at the first `## Progress log` heading outside fenced code, or at the end of the file. Both commands accept one plan reference, including an inactive plan. Reading also works for legacy Markdown without front matter. A write requires decodable front matter and preserves the original metadata, permissions, and every byte from the log heading onward.

An identical body leaves the file untouched. An empty input can only replace an empty body. Planner rejects a real progress-log heading in the input or a fence that would hide the existing log. If the replacement needs a final newline before the preserved heading, Planner inserts the plan's line ending.

For a plan named `body`, use `planner get body body` to read its text. For a plan named `body` or `artifact`, use its full ID or file path with `planner get` to read its metadata.

### Track documents that need revision

When a child plan changes a contract, record the reason on the child. Give paths relative to the affected plan's directory. For a standalone plan, give its Markdown filename. Each file must exist inside the affected plan when you mark it.

```sh
planner set stale child parent proposal.md specs/client/spec.md --reason "The client contract changed"
planner set stale child sibling plan.md --reason "The sibling uses the old client contract"
planner describe parent
```

The parent's findings identify the child, the affected files, and the reason. `planner check parent` reports a `stale-document` advisory for each source, document, and reason. These advisories remain visible after a source is implemented or archived. Use `planner get -o json child` or `planner get -o yaml child` to read all records owned by the child.

After revising the proposal, run `planner set stale child parent proposal.md --clear`. This clears every reason the child recorded for that file. The spec and sibling still have their own advisories. Repeating a mark with a different reason keeps both reasons.

Clearing also works after a file is renamed or deleted. If the affected plan itself is missing or ambiguous, `planner check child` reports an error. Use the stored full identity or wikilink in place of `parent` to clear the record.

If two Planner edits overlap on the same file, retry the edit that reports a conflict. If a writer was interrupted and the staging file still exists, confirm that the writer has exited before removing the staging file named in the error.

### Create an OpenSpec change

`planner create add-frame-tests` invokes `openspec new change add-frame-tests --json` from `<root>/github.com/<org>/<repo>`, then writes `plan.md` in the new change directory. The OpenSpec CLI must be on `PATH`. Planner creates the external repository directory when needed and runs `openspec init --tools none --no-animation` if the OpenSpec tree is missing or incomplete. Initialization creates the external OpenSpec structure without agent integrations or store registration. Existing configuration is preserved. Planner verifies the root with `openspec list --json` before creating the change. Each CLI call times out after 30 seconds.

Names use lowercase letters, numbers, and single hyphens. Multiple name arguments are joined with hyphens. OpenSpec creates the change folder and `.openspec.yaml`; its workflow supplies proposal, design, specification, and task content later. Planner keeps piped Markdown in `plan.md`.

When OpenSpec fails or returns an unreadable result, Planner reports that the change may exist and does not retry or delete OpenSpec files. Inspect the reported directory before retrying. Existing change directories are refused. Use `--no-openspec` to create a standalone timestamped Markdown file, including when OpenSpec is unavailable.

From the code worktree, pipe a short tracking body into `planner create`.

```sh
planner create read-frames <<'PLAN'
# Read frames

Readers can open one recorded frame by number.

## Scope

Support saved recordings. Live capture is separate.
PLAN
```

As files appear in `planner describe read-frames`, add relative Markdown links such as `[Design](design.md)` and `[Frame requirements](specs/frames/spec.md)` to the body. Keep motivation in the proposal, implementation decisions in the design, requirements and acceptance scenarios in the delta specs, and the implementation checklist in `tasks.md`. Record status in front matter and dated updates with `planner log`.

## Validate plans

Run `planner check [<plan>...]` from the code worktree. It checks plan metadata and links, and runs `openspec validate` in the external store for each selected, unarchived OpenSpec change with artifacts. The default external scope is active plans. Naming a plan includes it regardless of status. Archived changes, tracking-only changes, and ordinary plans receive local checks.

A `dead-link` error names a link that points at nothing. In the plan body and `StatusNote`, a link to a plan-style file must match a plan under the root, and a relative path must name an existing file or directory. In each listed OpenSpec artifact, Planner checks relative paths only, and the finding starts with the artifact, for example `design.md: ../../specs/frames/spec.md`. Planner resolves a relative path from the directory of the file that holds the link. It does not check URLs, `#heading` links, absolute paths, paths that start with `~`, or links inside code.

An `open-tasks` advisory appears when `ImplementationStatus` is `Implemented` while `tasks.md` of the OpenSpec change has unchecked tasks, for example `tasks.md has 1 of 12 tasks unchecked`. The count follows `openspec list`: only `x` or `X` marks a task as done. Both checks are local, so they also cover archived changes, and `planner describe <plan>` shows them under `Findings`.

The `openspec-validation` findings show the issue path and message. Warnings are advisories. Validation errors, a missing executable, a 30-second timeout, or an unusable report produce an error. Planner prints findings for the other selected plans too. Advisories alone exit 0. Any error exits 1.

Before writing a PR state, verify it with `planner describe --github <plan>`. After editing the artifacts and recording progress with `planner log`, run `planner check --github <plan>` once to check metadata, OpenSpec validation, and PR references together. For edits without PR states, use `planner check <plan>`.

For example, if the body says “rebase onto the current PR 390 client” and links PR 390 elsewhere, a merge produces a `stale-pr-body` advisory with the URL, GitHub state, and first matching line. The check recognizes wording such as `open PR #390`, `#390 is still open`, and `[the client change](https://github.com/acme/widgets/pull/390) remains open`. A shorthand reference must match exactly one GitHub PR linked in the same plan's body or `PullRequests`. Historical citations can link a finished PR without producing an advisory.

Run `planner describe --github <plan>` to see states for all linked PRs. The `Body Pull Requests` section lists links found only in the editable body in first-appearance order. Both commands skip inline code, fenced code, and the progress log. They fetch each distinct PR once, including when multiple plans link it or a URL includes a trailing slash, query, or fragment.

Run `planner check --help` for schema keys, status values, and validation rules. Duplicate-title warnings exclude plans explicitly superseded by another plan with the same title in the same repository.

## Help and completion

Use `--help` on any command for all flags and output fields. The shell configs load `planner completion` when the binary is available; it completes commands, flags, plans, repositories, statuses, and formats.

## Development

`main.go` starts the command. The implementation uses these internal packages:

| Package | Responsibility |
| --- | --- |
| `internal/cli` | Cobra commands, configuration, completion, output, and coordination of plan and external operations. |
| `internal/plan` | Plan discovery, identity, references, local validation, content rendering, and file editing. |
| `internal/github` | GitHub repository resolution and pull request state queries through Git and `gh`. |
| `internal/openspec` | OpenSpec initialization, root verification, change creation, and validation. |

The plan, GitHub, and OpenSpec packages do not import the CLI or each other. Command integration tests and their fixtures are in `internal/cli`; parsing and editing tests are beside the plan implementation.

Run these checks from `tools/planner/`:

```sh
gofmt -w main.go internal/*/*.go
go vet ./...
golangci-lint run
go test ./...
go test -race ./...
```

After an intentional output change, update the golden files with `go test ./internal/cli -update`.
