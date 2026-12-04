#!/usr/bin/env bash

set -euo pipefail

# shellcheck source=/dev/null
source "$(dirname "$(realpath "${BASH_SOURCE[0]}")")"/util.sh

usage() {
    cat <<'EOF'
Usage: code-changes.sh [--last | --commit <hash>]

Open each change as a side-by-side diff in a new VS Code worktree window.
Workspace Trust is disabled for the review window.

  code-changes.sh                   Review staged, unstaged and untracked files.
  code-changes.sh --last            Review the changes introduced by HEAD.
  code-changes.sh --commit abc1234  Review a commit by full or abbreviated hash.
  code-changes.sh --help            Show this help.

Merge commits are compared with their first parent.
EOF
}

revision=
case "$#:${1-}" in
0:) ;;
1:--last) revision=HEAD ;;
2:--commit)
    [[ $2 =~ ^[[:xdigit:]]{4,64}$ ]] || {
        err '❌ --commit requires a hexadecimal commit hash.'
        exit 1
    }
    revision=$2
    ;;
1:--help | 1:-h)
    usage
    exit 0
    ;;
*)
    usage >&2
    exit 1
    ;;
esac

if ! root=$(git rev-parse --show-toplevel && printf .); then
    err '❌ Run code-changes.sh inside a Git worktree.'
    exit 1
fi
root=${root%$'\n.'}
cd -- "$root"

if [[ -n $revision ]]; then
    if ! commit=$(git rev-parse --verify --quiet --end-of-options "$revision^{commit}"); then
        err "❌ Cannot resolve commit: $revision"
        exit 1
    fi
fi

scratch_parent=$(git rev-parse --absolute-git-dir)
if [[ ! -w $scratch_parent ]]; then
    scratch_parent=${TMPDIR:-/tmp}
fi
if [[ -x /opt/homebrew/opt/coreutils/libexec/gnubin/mktemp ]]; then
    scratch=$(/opt/homebrew/opt/coreutils/libexec/gnubin/mktemp -d --tmpdir="$scratch_parent" --suffix=.code-changes)
else
    scratch=$(mktemp -d "$scratch_parent/code-changes.XXXXXXXXXX")
fi
trap 'rm -rf -- "$scratch"' EXIT

workspace="$scratch/Changes.code-workspace"
left_files=()
right_files=()
count=0

prepare_side() {
    local label=$1 path=$2 mode=$3 object=$4 changes
    if [[ $label == Worktree && $mode == 100* && -f $path && ! -L $path ]]; then
        side="$root/$path"
        return
    fi
    side="$scratch/$count/$path/$label/${path##*/}"
    mkdir -p -- "${side%/*}"
    case "$mode" in
    000000) : >"$side" ;;
    160000)
        if [[ $label == Worktree ]]; then
            object=$(git -C "$path" rev-parse HEAD)
            changes=$(git -C "$path" status --porcelain)
            if [[ -n $changes ]]; then
                object+=-dirty
            fi
        fi
        printf 'Subproject commit %s\n' "$object" >"$side"
        ;;
    *)
        if [[ $label != Worktree ]]; then
            git cat-file blob "$object" >"$side"
        elif [[ $mode == 120000 && -L $path ]]; then
            readlink -n "./$path" >"$side"
        else
            err "❌ Working file changed or is unavailable: $path"
            return 1
        fi
        ;;
    esac
    chmod a-w "$side"
}

add_pair() {
    prepare_side "$1" "$2" "$3" "$4"
    left_files[count]=$side
    prepare_side "$5" "$6" "$7" "$8"
    right_files[count]=$side
    count=$((count + 1))
}

collect_diff() {
    local before=$1 after=$2 header old_path new_path old_mode new_mode old_id new_id status
    local conflict_path='' conflict_entry
    shift 2
    git diff --no-relative --raw --no-abbrev -z --find-renames --ignore-submodules=none "$@" -- >"$scratch/raw"
    while IFS= read -r -d '' header && IFS= read -r -d '' old_path; do
        read -r old_mode new_mode old_id new_id status <<<"${header#:}"
        new_path=$old_path
        if [[ $status == [RC]* ]]; then
            IFS= read -r -d '' new_path
        fi
        if [[ $status == U ]]; then
            [[ $after == Worktree ]] || continue
            conflict_path=$old_path
            git --literal-pathspecs ls-files --unmerged -z -- "$old_path" >"$scratch/stages"
            IFS= read -r -d '' conflict_entry <"$scratch/stages"
            read -r old_mode old_id _ <<<"${conflict_entry%%$'\t'*}"
            add_pair Conflict "$old_path" "$old_mode" "$old_id" "$after" "$new_path" "$new_mode" "$new_id"
        elif [[ $old_path != "$conflict_path" ]]; then
            add_pair "$before" "$old_path" "$old_mode" "$old_id" "$after" "$new_path" "$new_mode" "$new_id"
        fi
    done <"$scratch/raw"
}

if [[ -n $revision ]]; then
    if ! parent=$(git rev-parse --verify --quiet "$commit^1"); then
        parent=$(git hash-object -t tree /dev/null)
    fi
    collect_diff "Parent ${parent:0:8}" "Commit ${commit:0:8}" "$parent" "$commit"
else
    collect_diff HEAD Index --cached
    collect_diff Index Worktree
    git ls-files --others --exclude-standard -z >"$scratch/untracked"
    while IFS= read -r -d '' path; do
        if [[ -L $path ]]; then
            mode=120000
        elif [[ -f $path ]]; then
            mode=100644
        elif [[ -d $path && -e $path/.git ]]; then
            mode=160000
            path=${path%/}
        else
            err "❌ Cannot open untracked path: $path"
            exit 1
        fi
        add_pair Untracked "$path" 000000 '' Worktree "$path" "$mode" ''
    done <"$scratch/untracked"
fi

if ((count == 0)); then
    echo 'ℹ️ No changes to open.'
    exit 0
fi
if ! command -v code >/dev/null; then
    err '❌ VS Code requires the code command on PATH.'
    exit 1
fi

jq -n --arg root "$root" --arg snapshots "$scratch/**" '{
    folders: [{path: $root}],
    settings: {
        "workbench.secondarySideBar.defaultVisibility": "hidden",
        "workbench.editor.enablePreview": false,
        "workbench.editor.customLabels.enabled": true,
        "workbench.editor.customLabels.patterns": {($snapshots): "${dirname(1)} (${dirname})"},
        "files.readonlyInclude": {($snapshots): true}
    }
}' >"$workspace"

file_uri() {
    # A query keeps VS Code from treating a diff side ending in .code-workspace as another workspace.
    jq -nr --arg path "$1" '$path | split("/") | map(@uri) | join("/") | "file://" + . + "?diff"'
}

code --new-window --disable-workspace-trust "$workspace"
(
    trap '' HUP
    trap 'rm -rf -- "$scratch"' EXIT
    code --wait "$workspace"
) </dev/null >"$scratch/window.log" 2>&1 &
trap - EXIT
for ((i = 0; i < count; i++)); do
    left_uri=$(file_uri "${left_files[i]}")
    right_uri=$(file_uri "${right_files[i]}")
    code "$workspace" --diff --file-uri "$left_uri" --file-uri "$right_uri"
done
