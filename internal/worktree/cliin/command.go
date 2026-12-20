package cliin

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/ekkert-works/worktree/internal/worktree"
)

type Switcher interface {
	Switch(ctx context.Context, command worktree.SwitchCommand) (worktree.SwitchResult, error)
}

type Completer interface {
	Complete(ctx context.Context, command worktree.CompleteCommand) (worktree.CompleteResult, error)
}

type Lister interface {
	List(ctx context.Context) ([]worktree.Worktree, error)
}

type Pruner interface {
	Prune(ctx context.Context, progress worktree.PruneProgress) error
}

func Run(ctx context.Context, arguments []string, useCase Switcher, completion Completer, lister Lister, pruner Pruner, stdout, stderr io.Writer) int {
	if len(arguments) > 0 && arguments[0] == "__complete" {
		return complete(ctx, arguments[1:], completion, stdout)
	}
	if len(arguments) > 0 && arguments[0] == "init" {
		return initShell(arguments[1:], stdout, stderr)
	}
	if len(arguments) == 1 && arguments[0] == "list" {
		return listWorktrees(ctx, lister, stdout, stderr)
	}
	if len(arguments) == 1 && arguments[0] == "prune" {
		fmt.Fprintln(stderr, "Fetching and pruning remote-tracking branches...")
		err := pruner.Prune(ctx, pruneOutput{stdout, stderr})
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	if len(arguments) != 2 || !isSwitch(arguments[0]) {
		fmt.Fprintln(stderr, "usage: worktree switch <branch> | list | prune")
		return 2
	}
	return switchBranch(ctx, arguments[1], useCase, stdout, stderr)
}

// detachedLabel stands in for the branch of a detached worktree, which has none.
const detachedLabel = "(detached)"

func listWorktrees(ctx context.Context, useCase Lister, stdout, stderr io.Writer) int {
	worktrees, err := useCase.List(ctx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if len(worktrees) == 0 {
		return 0
	}
	branchWidth := len("BRANCH")
	for _, tree := range worktrees {
		if width := len(branchLabel(tree)); width > branchWidth {
			branchWidth = width
		}
	}
	rows := make([]string, 0, len(worktrees)+1)
	rows = append(rows, fmt.Sprintf("%-*s  %s", branchWidth, "BRANCH", "PATH"))
	for _, tree := range worktrees {
		rows = append(rows, fmt.Sprintf("%-*s  %s", branchWidth, branchLabel(tree), tree.Path()))
	}
	for _, row := range rows {
		if _, err := fmt.Fprintln(stdout, row); err != nil {
			fmt.Fprintln(stderr, "worktree: cannot write worktree list")
			return 1
		}
	}
	return 0
}

func branchLabel(tree worktree.Worktree) string {
	if tree.Branch() == "" {
		return detachedLabel
	}
	return tree.Branch()
}

func isSwitch(command string) bool {
	return command == "switch" || command == "s"
}

func switchBranch(ctx context.Context, branch string, useCase Switcher, stdout, stderr io.Writer) int {
	result, err := useCase.Switch(ctx, worktree.SwitchCommand{Branch: branch})
	switch {
	case errors.Is(err, worktree.ErrInvalidBranch):
		fmt.Fprintln(stderr, err)
		return 2
	case err != nil:
		fmt.Fprintln(stderr, err)
		return 1
	}
	if _, err := fmt.Fprintln(stdout, result.Path); err != nil {
		fmt.Fprintln(stderr, "worktree: cannot write destination")
		return 1
	}
	return 0
}

// Completion is a private shell protocol: one branch per line, no diagnostics.
func complete(ctx context.Context, arguments []string, useCase Completer, stdout io.Writer) int {
	if len(arguments) != 2 || !isSwitch(arguments[0]) {
		return 2
	}
	result, err := useCase.Complete(ctx, worktree.CompleteCommand{Prefix: arguments[1]})
	if err != nil {
		return 1
	}
	for _, branch := range result.Branches {
		if _, err := fmt.Fprintln(stdout, branch); err != nil {
			return 1
		}
	}
	return 0
}

type pruneOutput struct {
	stdout, stderr io.Writer
}

func (out pruneOutput) Checking(tree worktree.Worktree, index, total int) {
	fmt.Fprintf(out.stderr, "[%d/%d] Checking %s\n", index, total, tree.Branch())
}

func (out pruneOutput) Failed(err error) {
	fmt.Fprintln(out.stderr, err)
}

func (out pruneOutput) Removed(tree worktree.Worktree) error {
	if _, err := fmt.Fprintf(out.stdout, "Removed %s  %s\n", tree.Branch(), tree.Path()); err != nil {
		return errors.New("worktree: cannot write prune results")
	}
	return nil
}
