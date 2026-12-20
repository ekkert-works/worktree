package worktree

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

type pruneFixture struct {
	trees     []Worktree
	active    atomic.Int32
	peak      atomic.Int32
	ready     chan struct{}
	batches   [][]string
	removed   []string
	failures  []error
	outputErr error
}

func (f *pruneFixture) List(context.Context) ([]Worktree, error)         { return f.trees, nil }
func (f *pruneFixture) CurrentCheckout(context.Context) (string, error)  { return "/current", nil }
func (f *pruneFixture) ReadMainCheckout(context.Context) (string, error) { return "/main", nil }
func (f *pruneFixture) FetchGone(context.Context) (map[string]bool, error) {
	gone := map[string]bool{}
	for _, tree := range f.trees {
		gone[tree.Branch()] = true
	}
	return gone, nil
}

func (f *pruneFixture) Remove(ctx context.Context, tree Worktree) error {
	active := f.active.Add(1)
	defer f.active.Add(-1)
	for peak := f.peak.Load(); active > peak; peak = f.peak.Load() {
		if f.peak.CompareAndSwap(peak, active) {
			if active == maxConcurrentRemovals {
				close(f.ready)
			}
			break
		}
	}
	// The first wave cannot finish until all workers are running.
	select {
	case <-f.ready:
	case <-ctx.Done():
		return ctx.Err()
	}
	if tree.Branch() == "branch-6" {
		return errors.New("dirty")
	}
	return nil
}

func (f *pruneFixture) DeleteBranches(_ context.Context, branches []string) error {
	if f.active.Load() != 0 {
		panic("branch deletion overlapped removal")
	}
	f.batches = append(f.batches, branches)
	if len(f.batches) == 1 {
		return errors.New("branch deletion refused")
	}
	return nil
}
func (f *pruneFixture) Checking(Worktree, int, int) {}
func (f *pruneFixture) Failed(err error)            { f.failures = append(f.failures, err) }
func (f *pruneFixture) Removed(tree Worktree) error {
	f.removed = append(f.removed, tree.Branch())
	return f.outputErr
}

func newPruneFixture() *pruneFixture {
	f := &pruneFixture{ready: make(chan struct{})}
	for i := range 2*pruneBatchSize + 1 {
		name := fmt.Sprintf("branch-%d", i)
		f.trees = append(f.trees, NewWorktree("/"+name, name))
	}
	return f
}

func TestPruneBoundsConcurrencyAndBatchesSuccessfulRemovals(t *testing.T) {
	f := newPruneFixture()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err := NewPruneWorktrees(f, f, f).Prune(ctx, f)
	if err == nil || len(f.failures) != 2 || f.peak.Load() != maxConcurrentRemovals {
		t.Fatalf("err %v failures %v peak %d", err, f.failures, f.peak.Load())
	}
	if len(f.batches) != 3 || len(f.batches[0]) != pruneBatchSize-1 || len(f.batches[1]) != pruneBatchSize || len(f.batches[2]) != 1 {
		t.Fatalf("unexpected batches %v", f.batches)
	}
	deleted := slices.Concat(f.batches...)
	if !slices.Equal(deleted, f.removed) {
		t.Fatalf("deleted %v, removed %v", deleted, f.removed)
	}
	for _, tree := range f.trees {
		if slices.Contains(deleted, tree.Branch()) != (tree.Branch() != "branch-6") {
			t.Errorf("unexpected deletion set %v for %s", deleted, tree.Branch())
		}
	}
}

func TestPruneDrainsStartedRemovalsOnOutputFailure(t *testing.T) {
	f := newPruneFixture()
	f.outputErr = errors.New("output closed")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err := NewPruneWorktrees(f, f, f).Prune(ctx, f)
	if !errors.Is(err, f.outputErr) || len(f.batches) != 1 || len(f.batches[0]) != maxConcurrentRemovals || f.active.Load() != 0 {
		t.Fatalf("err %v, batches %v, active %d", err, f.batches, f.active.Load())
	}
}
