package flow

import (
	"fmt"
	"strings"

	"flowtree/internal/board"
	"flowtree/internal/gitx"
)

// Attached runs git in dir with the user's terminal attached; interactive rebases need it.
type Attached func(dir string, args ...string) error

// RebaseOpts describe `work rebase`.
type RebaseOpts struct {
	Name        string
	Interactive bool
	Preserve    bool
	Attach      Attached // required when Interactive
}

func (o RebaseOpts) args(onto string) []string {
	args := []string{"rebase"}
	if o.Interactive {
		args = append(args, "-i")
	}
	if o.Preserve {
		args = append(args, "--rebase-merges")
	}
	return append(args, onto)
}

// PlanRebase returns the steps that rebase a regular branch onto develop inside its worktree.
func PlanRebase(e *Env, o RebaseOpts) ([]Step, error) {
	if o.Interactive && o.Attach == nil {
		return nil, fmt.Errorf("an interactive rebase needs a terminal")
	}
	branch, err := ResolveTopic(e, Regular, o.Name)
	if err != nil {
		return nil, err
	}
	dir, err := requireWorktree(e, branch)
	if err != nil {
		return nil, err
	}
	if err := checkNoCopies(e, branch, "rebase"); err != nil {
		return nil, err
	}
	var before string
	return Plan(
		One(fmt.Sprintf("rebase %s onto %s", branch, e.S.Develop), func(e *Env) error {
			e.Say("Will try to rebase '%s'...", e.S.Name(Regular, branch))
			before = tipOf(e, branch)
			return runRebase(e, o, dir)
		}),
		boardStep("keep the review mark of "+branch+" across the rebase", func(e *Env, b board.Board) (board.Board, error) {
			return carriedReview(b, branch, before, tipOf(e, branch)), nil
		}),
	), nil
}

func runRebase(e *Env, o RebaseOpts, dir string) error {
	args := o.args(e.S.Develop)
	if o.Interactive {
		return o.Attach(dir, args...)
	}
	out, err := e.Git(dir)(args...)
	if out != "" {
		e.Say("%s", out)
	}
	return err
}

// checkNoCopies refuses to rewrite a branch (verb) while work copies of it are open.
func checkNoCopies(e *Env, branch, verb string) error {
	kids, err := Children(e, branch)
	if err != nil || len(kids) == 0 {
		return err
	}
	return fmt.Errorf("cannot %s '%s' while work copies of it are open; finish or delete them first:\n  %s",
		verb, branch, strings.Join(kids, "\n  "))
}

// PlanPull returns the steps that fast-forward a regular branch from the remote: in its worktree
// when it has one, else by moving the branch ref.
func PlanPull(e *Env, name string) ([]Step, error) {
	branch, err := ResolveTopic(e, Regular, name)
	if err != nil {
		return nil, err
	}
	dir, err := pullDir(e, branch)
	if err != nil {
		return nil, err
	}
	remote := e.S.Remote
	return Plan(
		One("fetch "+remote, func(e *Env) error {
			_, err := e.MainGit()("fetch", "-q", remote)
			return err
		}),
		One(fmt.Sprintf("update %s from %s", branch, remote), func(e *Env) error {
			if dir == "" {
				return fastForwardRef(e, remote, branch)
			}
			return fastForward(e, remote, branch, dir)
		}),
	), nil
}

// pullDir is the worktree a pull runs in, or "" when the branch has none and its ref is moved instead.
func pullDir(e *Env, branch string) (string, error) {
	w, ok, err := e.WorktreeOf(branch)
	if err != nil || !ok {
		return "", err
	}
	if !w.Main || e.S.MainMayHold(branch) {
		return w.Path, nil
	}
	return requireWorktree(e, branch) // checked out in the main checkout: its error says what to do
}

// fastForwardRef moves branch to its remote copy with no worktree; git refuses anything but a fast-forward.
func fastForwardRef(e *Env, remote, branch string) error {
	g := e.MainGit()
	if !gitx.RemoteBranchExists(g, remote, branch) {
		return fmt.Errorf("'%s' does not exist on %s; publish it first", branch, remote)
	}
	if !g.Ok("merge-base", "--is-ancestor", branch, remote+"/"+branch) {
		if g.Ok("merge-base", "--is-ancestor", remote+"/"+branch, branch) {
			e.Say("'%s' is ahead of %s/%s; nothing to pull", branch, remote, branch)
			return nil
		}
		return fmt.Errorf("'%s' and '%s/%s' have diverged; merge or rebase in a worktree: %s", branch, remote, branch, checkoutHint(e, branch, 0))
	}
	_, err := g("fetch", "-q", remote, branch+":"+branch)
	return err
}

func fastForward(e *Env, remote, branch, dir string) error {
	out, err := e.Git(dir)("pull", "--ff-only", remote, branch)
	if out != "" {
		e.Say("%s", out)
	}
	return err
}
