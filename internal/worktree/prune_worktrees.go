package worktree

import (
	"context"
	"errors"
)

type PruneRepository interface {
	FetchGone(context.Context) (map[string]bool, error)
	CurrentCheckout(context.Context) (string, error)
	Remove(context.Context, Worktree) error
	DeleteBranches(context.Context, []string) error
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
	for start := 0; start < len(candidates); start += pruneBatchSize {
		end := min(start+pruneBatchSize, len(candidates))
		batch := candidates[start:end]
		branches, err := u.removeBatch(ctx, progress, batch, start, len(candidates))
		if len(branches) != len(batch) {
			failed = true
		}
		// Serialize branch updates after all removals in this batch have finished.
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if len(branches) > 0 {
			if deleteErr := u.repository.DeleteBranches(ctx, branches); deleteErr != nil {
				progress.Failed(deleteErr)
				failed = true
			}
		}
		if err != nil {
			return err
		}
	}
	if failed {
		return errors.New("worktree: some worktrees or branches could not be removed")
	}
	return nil
}

const (
	maxConcurrentRemovals = 4
	pruneBatchSize        = 16
)

type removalResult struct {
	tree Worktree
	err  error
}

// Only the coordinator writes progress. On output failure, drain in-flight
// removals so their branches can still be cleaned up before returning.
func (u PruneWorktrees) removeBatch(ctx context.Context, progress PruneProgress, batch []Worktree, offset, total int) ([]string, error) {
	results := make(chan removalResult)
	var branches []string
	var outputErr error
	next, active := 0, 0
	for {
		for next < len(batch) && active < maxConcurrentRemovals && outputErr == nil && ctx.Err() == nil {
			tree := batch[next]
			next++
			progress.Checking(tree, offset+next, total)
			active++
			go func() {
				results <- removalResult{tree, u.repository.Remove(ctx, tree)}
			}()
		}
		if active == 0 {
			return branches, outputErr
		}
		result := <-results
		active--
		if result.err != nil {
			progress.Failed(result.err)
			continue
		}
		branches = append(branches, result.tree.Branch())
		if outputErr == nil {
			outputErr = progress.Removed(result.tree)
		}
	}
}
