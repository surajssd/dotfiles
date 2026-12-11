.DEFAULT_GOAL := help

# Symlink installers (delegate to scripts)
.PHONY: install-configs install-local-bin install-skills install-planner install-asana install-yt-playlist-creator install-diceware install-herdr-restore install-private fetch-external-skills fetch-private
# Orchestration / maintenance
.PHONY: install install-all update pull-master clone-private help

help: ## Show this help
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "} {printf "  \033[36m%-32s\033[0m %s\n", $$1, $$2}'

install-configs: ## Install config files (shell, git, gpg, tmux, starship, k9s)
	./installers/install-configs.sh

install-local-bin: ## Install scripts to ~/.local/bin
	./installers/install-local-bin.sh

install-skills: ## Install public and private agent skills to ~/.claude/skills and ~/.agents/skills
	./installers/install-skills.sh

install-planner: ## Build and install the planner Go command (skipped when go is absent)
	./installers/install-planner.sh

install-asana: ## Build and install the asana Go command (skipped when go is absent)
	./installers/install-asana.sh

install-yt-playlist-creator: ## Build and install the playlist Go command (skipped when go is absent)
	./installers/install-yt-playlist-creator.sh

install-diceware: ## Build and install the diceware Go command (skipped when go is absent)
	./installers/install-diceware.sh

install-herdr-restore: ## Build and install the Herdr workspace command (skipped when go is absent)
	./installers/install-herdr-restore.sh

install-private: ## Install the optional private dotfiles
	@if [ -x dotfilesprivate/install.sh ]; then ./dotfilesprivate/install.sh; fi

fetch-external-skills: ## Download external skills (mattpocock, bastos, blader, Fission-AI) into skills/, also run by 'make update'
	./installers/fetch-external-skills.sh

fetch-private: ## Refresh externally sourced files in the optional private dotfiles, also run by 'make update'
	@if [ -x dotfilesprivate/fetch.sh ]; then ./dotfilesprivate/fetch.sh; fi

install: install-all ## Alias for install-all

install-all: install-configs install-local-bin install-skills install-planner install-asana install-yt-playlist-creator install-diceware install-herdr-restore ## Install everything
	$(MAKE) install-private

update: pull-master fetch-external-skills fetch-private install-all ## Pull latest, refresh external skills and private files, then reinstall

pull-master: ## Pull latest from public + private
	git pull --ff origin master
	if [ -d dotfilesprivate ]; then cd dotfilesprivate && git pull --ff origin master; fi

clone-private: ## Clone the private dotfiles repo
	git clone https://github.com/surajssd/dotfilesprivate.git
