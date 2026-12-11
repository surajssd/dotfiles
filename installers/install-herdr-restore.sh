#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(realpath "${SCRIPT_DIR}/..")"
# shellcheck source=/dev/null
source "${SCRIPT_DIR}/lib.sh"

if ! command -v go >/dev/null 2>&1; then
    echo "ℹ️ Skipping herdr-restore install: go not found in PATH"
    exit 0
fi

echo "⏳ Installing herdr-restore Go command from ${REPO_DIR}/tools/herdr-restore ..."
go -C "${REPO_DIR}/tools/herdr-restore" install . || die "herdr-restore build failed"
echo "✅ herdr-restore installed"
