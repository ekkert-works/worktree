package worktree

import (
	"context"
	"errors"
)

type PruneRepository interface {
	FetchGone(context.Context) (map[string]bool, error)
	CurrentCheckout(context.Context) (string, error)
	Remove(context.Context, Worktree) error
	DeleteBranch(context.Context, string) error
}

type PruneWorktrees struct {
	lister     WorktreeLister
	main       MainCheckoutReader
	repository PruneRepository
}

func NewPruneWorktrees(lister WorktreeLister, main MainCheckoutReader, repository PruneRepository) PruneWorktrees {
	return PruneWorktrees{lister: lister, main: main, repository: repository}
}

type PruneProgress interface {
	Checking(tree Worktree, index, total int)
	Removed(tree Worktree) error
	Failed(err error)
}

func (u PruneWorktrees) Prune(ctx context.Context, progress PruneProgress) error {
	current, err := u.repository.CurrentCheckout(ctx)
	if err != nil {
		return err
	}
	main, err := u.main.ReadMainCheckout(ctx)
	if err != nil {
		return err
	}
	gone, err := u.repository.FetchGone(ctx)
	if err != nil || len(gone) == 0 {
		return err
	}
	trees, err := u.lister.List(ctx)
	if err != nil {
		return err
	}
	var candidates []Worktree
	for _, tree := range trees {
		if tree.Path() != main && tree.Path() != current && gone[tree.Branch()] {
			candidates = append(candidates, tree)
		}
	}
	var failed bool
	for i, tree := range candidates {
		if err := ctx.Err(); err != nil {
			return err
		}
		progress.Checking(tree, i+1, len(candidates))
		if err := u.repository.Remove(ctx, tree); err != nil {
			progress.Failed(err)
			failed = true
			continue
		}
		if err := u.repository.DeleteBranch(ctx, tree.Branch()); err != nil {
			progress.Failed(err)
			failed = true
		}
		if err := progress.Removed(tree); err != nil {
			return err
		}
	}
	if failed {
		return errors.New("worktree: some worktrees or branches could not be removed")
	}
	return nil
}
