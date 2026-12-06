package flow

import (
	"fmt"
	"strings"

	"flowtree/internal/gitx"
)

// Choice is what a terminal can answer for `task checkout` and `switch`; a nil field means there is no
// terminal, and the operation then fails with a hint instead.
type Choice struct {
	PickCopy func(copies []string) (string, error) // one of the work branches
	AskName  func() (string, error)                // the name of a new work copy
}

// CheckoutOpts describe `task checkout`.
type CheckoutOpts struct {
	Dir  string // -w: a worktree for the task's branch at this path, when it has none
	Copy string // -W: the work copy to go to, created when it does not exist
	Choice
}

// taskOfBranchDir is taskDir for the branch a switch row stands for; a branch without a task has no
// work copies to go to, so it only reports where its worktree would be.
func taskOfBranchDir(e *Env, branch string, c Choice) (string, error) {
	b, err := loadBoard(e)
	card, ok := b.ByBranch(branch)
	if err != nil || !ok {
		return CheckoutAt(e, branch, "") // no task, or no readable board: no copies to go to
	}
	return taskDir(e, Task{Card: card, Branch: branch, Kind: KindOfCard(e.S, card)}, CheckoutOpts{Choice: c})
}

// CheckoutTask returns the directory to work on a task and asks the shell to cd there: the branch's
// worktree (or one made at o.Dir), else a work copy; see copyOf. Nothing is created unasked.
func CheckoutTask(e *Env, t Task, o CheckoutOpts) (string, error) {
	dir, err := taskDir(e, t, o)
	if err == nil {
		e.cd(dir)
	}
	return dir, err
}

func taskDir(e *Env, t Task, o CheckoutOpts) (string, error) {
	switch {
	case o.Copy != "":
		return namedCopy(e, t, o.Copy)
	case o.Dir != "":
		return CheckoutAt(e, t.Branch, o.Dir)
	}
	w, ok, err := e.WorktreeOf(t.Branch)
	if err != nil || (ok && (!w.Main || e.S.MainMayHold(t.Branch))) {
		return w.Path, err
	}
	return copyOf(e, t, o.Choice)
}

// copyOf is the work copy of a task without a worktree: its only copy; with several, the one chosen;
// with none, a new one the user names.
func copyOf(e *Env, t Task, c Choice) (string, error) {
	copies, err := Children(e, t.Branch)
	switch {
	case err != nil:
		return "", err
	case len(copies) == 0:
		return newCopy(e, t, c)
	case len(copies) == 1:
		return ensureCopy(e, copies[0])
	case c.PickCopy == nil:
		return "", fmt.Errorf("task #%d has several work copies; pick one with -W <name>:\n  %s", t.Card.ID, strings.Join(copies, "\n  "))
	}
	branch, err := c.PickCopy(copies)
	if err != nil {
		return "", err
	}
	return ensureCopy(e, branch)
}

func newCopy(e *Env, t Task, c Choice) (string, error) {
	if c.AskName == nil {
		return "", fmt.Errorf("task #%d has no work copy; make one with -W <name> or 'flowtree work start -P %d <name>'; "+
			"to read, build or run its branch use: %s", t.Card.ID, t.Card.ID, checkoutHint(e, t.Branch, t.Card.ID))
	}
	name, err := c.AskName()
	if err != nil {
		return "", err
	}
	if name == "" {
		return "", fmt.Errorf("no work copy name given")
	}
	return namedCopy(e, t, name)
}

// namedCopy is the directory of work copy sub of t, which is created first when it does not exist.
func namedCopy(e *Env, t Task, sub string) (string, error) {
	branch := e.S.WorkBranch(t.Branch, sub)
	if !gitx.BranchExists(e.MainGit(), branch) {
		if err := startCopy(e, t, sub); err != nil {
			return "", err
		}
	}
	return ensureCopy(e, branch)
}

// startCopy runs `work start` for t. Its summary goes to stderr: stdout carries only the directory.
func startCopy(e *Env, t Task, sub string) error {
	steps, err := planStartWork(e, StartOpts{Kind: Work, Name: sub, Parent: t.Card.ID})
	if err != nil {
		return err
	}
	quiet := *e
	quiet.Out = e.Err
	return Run(&quiet, steps)
}
