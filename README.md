# Worktree

`worktree` lets you jump between Git branches by name while keeping each branch
in its own directory. If you pause a feature to fix a bug, your unfinished
edits stay in the feature directory. You can come back to them without stashing
your changes or remembering where you put the checkout.

Git calls these separate checkouts *worktrees*. Give `worktree` a branch name and
it finds the branch's directory or creates one with `git worktree add`. The
Bash or Zsh integration takes you there.

## Example

After setting up the shell integration, start in the main checkout on `main`.

```sh
worktree s feature/my-change  # Open the feature worktree and start editing.
worktree s main               # Leave your edits in the feature worktree.
worktree s fix/login          # Start the fix in a separate directory.
worktree s feature/my-change  # Pick up where you left off.
```

## Installation

Requires Go 1.26 and Git on `PATH`. From this repository, run the following to
install `worktree`. Run it again after updating.

```sh
go install ./cmd/worktree
```

### Zsh

Add this block to `~/.zshrc`. Go must already be on `PATH`.

```zsh
export PATH="${GOBIN:-$(go env GOPATH)/bin}:$PATH"

autoload -Uz compinit
compinit

eval "$(worktree init zsh)"
```

If your Zsh framework already runs `compinit`, omit those two lines and put
the `eval` line after the framework setup. Open a new shell to load the config.

### Bash

Add this block to `~/.bashrc`, then open a new shell. Go must already be on
`PATH`.

```bash
export PATH="${GOBIN:-$(go env GOPATH)/bin}:$PATH"
eval "$(worktree init bash)"
```

## Switch by branch name

Run `worktree switch <branch>` or `worktree s <branch>` from the main checkout
or a linked worktree. `worktree s main` and `worktree s master` take you to the
main checkout and leave its current branch as-is.

For other branches, enter the exact name. If the branch already has a worktree,
the command takes you there. Otherwise it creates a worktree and checks out the
branch there.

- An existing local branch is checked out in the new directory.
- If Git resolves the name to a remote-tracking branch, it creates a local
  branch that tracks it.
- A new branch starts from the commit checked out in the directory where you
  run the command.

New worktrees go under `<main-checkout>.worktrees/<branch>/<repository>`. For
example, if the main checkout is `/dev/worktree`, the worktree for
`feature/my-change` goes in `/dev/worktree.worktrees/feature/my-change/worktree`.
The path keeps the slashes in the branch name and ends with the repository
name, so prompts that show the current directory name still identify the
repository.

Without the shell integration, `worktree switch` can still create a worktree.
It prints the destination path for you to `cd` to. With the integration,
your shell changes directories for you. If the switch fails, you stay in your
current directory.

`switch` supports standard repositories and paths with spaces. It cannot select
a detached worktree by branch name.
Exit codes are `0` for success, `1` for an operation failure, and `2` for
invalid usage.

## List worktrees

`worktree list` shows the repository's worktrees in a `BRANCH` and `PATH` table.
It labels detached worktrees `(detached)` and skips the bare repository itself.
Listing leaves your current directory unchanged.

## Prune worktrees

Run `worktree prune` after remote branches have been deleted. It runs
`git fetch --prune`, then removes clean linked worktrees whose remote-tracking
upstream is gone. It removes up to four checkouts in parallel. After each
group of up to 16 candidates, it runs `git branch -D` only for branches whose
checkouts were successfully removed. **This deletes even branches with
unmerged commits.** Git can also remove ignored files inside a clean worktree.

Progress goes to stderr before the fetch and before each candidate, for example
`[3/42] Checking feature/search`. Each removed checkout appears on stdout
in completion order, before branch deletion. Interrupting a batch can leave
local branches behind for checkouts that have already been removed.

The main checkout, current worktree, detached worktrees, branches without
a remote upstream and branches without a checkout are left alone. A failed
fetch stops cleanup. If Git refuses a removal (for example, a dirty or locked
worktree), the command keeps that branch, reports the error, continues with
other worktrees and exits with status 1.

## Complete branch names

Type `worktree s ` and press Tab to see branch names, including ones that
have no worktree yet. Type part of a name to narrow the list. For example,
`worktree s feat<Tab>` can suggest `feature/my-change`.

Completion removes duplicates and ranks the closest matches first. It uses
local branches and remote-tracking branches, with and without the remote
prefix. It skips symbolic refs like `origin/HEAD` and runs without fetching.
With no text, the list is alphabetical. Outside a repository, it offers no
suggestions.

## Structure

```text
cmd/worktree/main.go                    wires the command together
internal/worktree/worktree.go           worktree type and domain errors
internal/worktree/switch_worktree.go    finds an existing worktree or asks to create one
internal/worktree/create_worktree.go    chooses the path for a new worktree
internal/worktree/prune_worktrees.go    removes linked checkouts with gone upstreams
internal/worktree/complete_branches.go  finds and ranks matching branches
internal/worktree/cliin/                parses commands and provides shell integration
internal/worktree/gitcli/               runs Git and translates errors
```

The core owns the switch-or-create rule and uses plain Go types. Only `main`
connects it to the CLI and Git adapters. Shell completion uses the private
`worktree __complete switch <prefix>` command, which prints one branch per line
and suppresses failure diagnostics.

## Checks

```sh
go test ./...
go vet ./...
```
