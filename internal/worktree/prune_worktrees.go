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

func (u PruneWorktrees) Prune(ctx context.Context) ([]Worktree, error) {
	current, err := u.repository.CurrentCheckout(ctx)
	if err != nil {
		return nil, err
	}
	main, err := u.main.ReadMainCheckout(ctx)
	if err != nil {
		return nil, err
	}
	gone, err := u.repository.FetchGone(ctx)
	if err != nil || len(gone) == 0 {
		return nil, err
	}
	trees, err := u.lister.List(ctx)
	if err != nil {
		return nil, err
	}
	var removed []Worktree
	var failures []error
	for _, tree := range trees {
		if tree.Path() == main || tree.Path() == current || !gone[tree.Branch()] {
			continue
		}
		if err := u.repository.Remove(ctx, tree); err != nil {
			failures = append(failures, err)
			continue
		}
		removed = append(removed, tree)
		if err := u.repository.DeleteBranch(ctx, tree.Branch()); err != nil {
			failures = append(failures, err)
		}
	}
	return removed, errors.Join(failures...)
}
