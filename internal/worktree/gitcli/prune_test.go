package gitcli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ekkert-works/worktree/internal/worktree"
)

func TestPruneGoneWorktrees(t *testing.T) {
	remote := newRepository(t)
	gitOutput(t, remote, "branch", "obsolete")
	root := newRepository(t)
	gitOutput(t, root, "remote", "add", "origin", remote)
	gitOutput(t, root, "fetch", "origin")
	gitOutput(t, root, "branch", "--set-upstream-to=origin/obsolete", "main")
	gitOutput(t, root, "branch", "--track", "unused", "origin/obsolete")
	paths := map[string]string{}
	for _, branch := range []string{"current", "dirty", "locked", "clean", "second", "live", "local"} {
		path := filepath.Join(t.TempDir(), branch+" tree")
		paths[branch] = path
		gitOutput(t, root, "worktree", "add", "-b", branch, path)
		upstream := "origin/obsolete"
		if branch == "live" {
			upstream = "origin/main"
		}
		if branch != "local" {
			gitOutput(t, root, "branch", "--set-upstream-to="+upstream, branch)
		}
	}
	gitOutput(t, root, "worktree", "lock", paths["locked"])
	if err := os.WriteFile(filepath.Join(paths["dirty"], "untracked"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	gitOutput(t, paths["clean"], "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "unmerged")
	gitOutput(t, remote, "branch", "-D", "obsolete")
	dir := filepath.Join(paths["current"], "nested")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	prune := worktree.NewPruneWorktrees(NewLister(dir), NewAdd(dir), NewPruner(dir))
	progress := &pruneLog{}
	err := prune.Prune(t.Context(), progress)
	removed := progress.removed
	if err == nil || !strings.Contains(progress.failures, "dirty") || !strings.Contains(progress.failures, "locked") {
		t.Fatalf("expected both refusals, got %v", progress.failures)
	}
	var removedNames []string
	for _, tree := range removed {
		removedNames = append(removedNames, tree.Branch())
		if _, err := os.Stat(tree.Path()); !os.IsNotExist(err) {
			t.Fatalf("checkout %s remains: %v", tree.Branch(), err)
		}
	}
	slices.Sort(removedNames)
	if !slices.Equal(removedNames, []string{"clean", "second"}) {
		t.Fatalf("removed %v", removedNames)
	}
	if branches := gitOutput(t, root, "branch", "--list", "--format=%(refname:short)", "--sort=refname"); branches != "current\ndirty\nlive\nlocal\nlocked\nmain\nunused" {
		t.Fatalf("remaining branches: %s", branches)
	}
	for branch, path := range paths {
		if !slices.Contains(removedNames, branch) && gitOutput(t, path, "branch", "--show-current") != branch {
			t.Errorf("lost %s", branch)
		}
	}
	// A failed fetch must prevent removal even with a known missing upstream.
	gitOutput(t, root, "worktree", "unlock", paths["locked"])
	gitOutput(t, root, "remote", "set-url", "origin", filepath.Join(remote, "missing"))
	progress = &pruneLog{}
	if err := prune.Prune(t.Context(), progress); err == nil || !strings.Contains(err.Error(), "cannot fetch") || len(progress.removed) != 0 {
		t.Fatalf("failed fetch removed %v, error %v", progress.removed, err)
	}
	gitOutput(t, paths["locked"], "status", "--short")
}

type pruneLog struct {
	removed  []worktree.Worktree
	failures string
}

func (l *pruneLog) Checking(worktree.Worktree, int, int) {}
func (l *pruneLog) Failed(err error)                     { l.failures += err.Error() }
func (l *pruneLog) Removed(tree worktree.Worktree) error {
	l.removed = append(l.removed, tree)
	return nil
}
