# dotfiles

Personal shell configurations, utility scripts, and installation automation for macOS and Linux. Configs and scripts are symlinked, so edits take effect without reinstalling.

[Setup](#quick-setup) · [Installation](#installation) · [Updates](#updates) · [Tools](#tools) · [Codespaces](#github-codespaces)

## Quick Setup

1. On a new Mac, run `xcode-select --install` to install the Xcode Command Line Tools for Git and Make. If you want the laptop packages, install Homebrew and follow its shell setup instructions until `brew --version` works. On Linux, start with Git and Make installed. [Homebrew installation guide](https://docs.brew.sh/Installation)

2. Create the checkout directory and clone the repository.

   ```bash
   mkdir -p ~/code
   cd ~/code
   git clone https://github.com/surajssd/dotfiles
   cd dotfiles
   ```

3. For the macOS laptop packages, run the package script from the checkout. It installs Go before the dotfiles installer builds the Go commands.

   ```bash
   ./local-bin/essential-brew-overrides.sh
   ```

4. If you use private dotfiles, sign in to GitHub with `gh`, which the package script installs. Choose HTTPS as the Git protocol. When `gh` asks whether to authenticate Git with your GitHub credentials, answer yes.

   ```bash
   gh auth login
   ```

   Then clone the private repository.

   ```bash
   make clone-private
   ```

5. Install the dotfiles. When Go is available, this step also builds `planner`, `asana`, `yt-playlist-creator`, `diceware`, and `herdr-restore`.

   ```bash
   make install-all
   ```

## Installation

Use individual targets to install only what you need. Run `make help` for all targets.

| Command | Installs |
| --- | --- |
| `make install-configs` | [Shell and tool configs](configs/) into the home directory; zsh on macOS, bash on Linux. |
| `make install-local-bin` | [Utility scripts](local-bin/) into `~/.local/bin/`. |
| `make install-skills` | [Agent skills](skills/) into `~/.claude/skills/` and `~/.agents/skills/`. |
| `make install-planner` | The [Planner command](tools/planner/) into `$(go env GOPATH)/bin`. |
| `make install-asana` | The [Asana command](tools/asana/) into `$(go env GOPATH)/bin`. |
| `make install-yt-playlist-creator` | The [playlist command](tools/yt-playlist-creator/) into `$(go env GOPATH)/bin`. |
| `make install-herdr-restore` | The [Herdr workspace command](configs/herdr/README.md#save-and-restore-a-herdr-window) into the Go binary directory. |
| `make install-diceware` | The [Diceware command](tools/diceware/) into `$(go env GOPATH)/bin`. |

Skills come from `skills/`, `tools/yt-playlist-creator/skill/`, and, when present, `dotfilesprivate/skills/`. Private skills take precedence when names match. The `~/.agents/skills/` path is shared by Codex, Gemini, opencode, and Copilot CLI.

Planner, Asana, yt-playlist-creator, Diceware, and herdr-restore are compiled Go commands. Their installers skip the build when Go is absent. Builds may download Go modules or a toolchain; a build failure stops `make install-all`. Rebuild them with their install targets after changing Go code.

Installation scripts live in [installers/](installers/).

## Updates

```bash
make update
```

This pulls the public repository and the private clone when present, refreshes vendored skills and the private clone's externally sourced files, then reinstalls everything. Use `make pull-master` to pull without reinstalling.

## Tools

- [Planner](tools/planner/) manages Markdown plans and implementation status.
- [Asana](tools/asana/) manages tasks and private project aliases from the terminal.
- [YouTube playlist creator](tools/yt-playlist-creator/) creates private playlists from ordered video references or song queries.
- [Diceware](tools/diceware/) provides a public Go library and command for passwords from EFF words.

### Claude Code with LiteLLM

Run GitHub Copilot and W&B Inference through a local Anthropic-compatible gateway.

[LiteLLM setup and usage](docs/litellm.md)

## GitHub Codespaces

Enable automatic dotfiles installation in your GitHub Codespaces settings and select `surajssd/dotfiles`. The root `install.sh` runs `make install-all`. The development container must provide `make`; Go commands are built only when Go is available.

To rerun setup in an existing codespace:

```bash
/workspaces/.codespaces/.persistedshare/dotfiles/install.sh
```

The installer uses private configs and scripts only when their optional repositories are already present. It does not clone private repositories automatically.

## License

[MIT](LICENSE).
