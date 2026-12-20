package gitcli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ekkert-works/worktree/internal/worktree"
)

type Pruner struct{ directory string }

func NewPruner(directory string) *Pruner {
	return &Pruner{directory: directory}
}

// FetchGone compares configured upstreams with remote-tracking refs after
// fetching. Local upstreams and branches without tracking are left alone.
func (p *Pruner) FetchGone(ctx context.Context) (map[string]bool, error) {
	_, err := runGit(ctx, p.directory, errors.New("worktree: cannot fetch"), "fetch", "--prune")
	if err != nil {
		return nil, err
	}
	output, err := runGit(ctx, p.directory, worktree.ErrReadFailure, "for-each-ref", "--format=%(refname)%09%(upstream)", "refs/heads/", "refs/remotes/")
	if err != nil {
		return nil, err
	}
	remotes := make(map[string]bool)
	upstreams := make(map[string]string)
	for _, line := range strings.Split(output, "\n") {
		ref, upstream, _ := strings.Cut(line, "\t")
		if branch, local := strings.CutPrefix(ref, "refs/heads/"); local {
			if strings.HasPrefix(upstream, "refs/remotes/") {
				upstreams[branch] = upstream
			}
		} else {
			remotes[ref] = true
		}
	}
	gone := make(map[string]bool)
	for branch, upstream := range upstreams {
		if !remotes[upstream] {
			gone[branch] = true
		}
	}
	return gone, nil
}

func (p *Pruner) CurrentCheckout(ctx context.Context) (string, error) {
	path, err := runGit(ctx, p.directory, worktree.ErrReadFailure, "rev-parse", "--show-toplevel")
	return strings.TrimSuffix(path, "\n"), err
}

func (p *Pruner) Remove(ctx context.Context, tree worktree.Worktree) error {
	// Let Git refuse dirty or locked worktrees. Never force removal.
	_, err := runGit(ctx, p.directory, fmt.Errorf("worktree: cannot remove %s", tree.Branch()), "worktree", "remove", "--", tree.Path())
	return err
}

func (p *Pruner) DeleteBranches(ctx context.Context, branches []string) error {
	args := append([]string{"branch", "-D", "--"}, branches...)
	_, err := runGit(ctx, p.directory, errors.New("worktree: could not delete all branches for removed checkouts"), args...)
	return err
}
