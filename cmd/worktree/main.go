package main

import (
	"context"
	"os"

	"github.com/ekkert-works/worktree/internal/worktree"
	"github.com/ekkert-works/worktree/internal/worktree/cliin"
	"github.com/ekkert-works/worktree/internal/worktree/gitcli"
)

func main() {
	lister := gitcli.NewLister(".")
	adder := gitcli.NewAdd(".")
	createUseCase := worktree.NewCreateWorktree(adder, adder)
	switchUseCase := worktree.NewSwitchWorktree(lister, createUseCase, adder)
	completion := worktree.NewCompleteBranches(lister)
	pruner := worktree.NewPruneWorktrees(lister, adder, gitcli.NewPruner("."))
	os.Exit(cliin.Run(context.Background(), os.Args[1:], switchUseCase, completion, lister, pruner, os.Stdout, os.Stderr))
}
