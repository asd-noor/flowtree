package flow

import (
	"errors"
	"fmt"
	"strings"

	"flowtree/internal/gitx"
)

// StartOpts describe `task start` (regular, hotfix), `release start` and `work start`.
type StartOpts struct {
	Kind   Kind
	Name   string
	Base   string // defaults to the kind's base branch
	Parent int    // work only: the task whose branch the subtask belongs to (0: from the working directory)
	Task   int    // regular and hotfix only: the board task the branch is for
	Desc   string // work only: the subtask's description on the board
	Fetch  bool
	Dir    string // regular, hotfix, release: a worktree for the branch at this path (relative to the working directory); empty: none
}

// ErrNoParent is returned by ResolveParent when no parent was given and none follows from the working
// directory; a caller on a terminal may then offer a choice.
var ErrNoParent = errors.New("no parent given (-P <task number>) and the working directory is not in a regular or hotfix worktree")

// ResolveParent is the parent a new work branch belongs to: the branch of task id, else the regular or
// hotfix the working directory belongs to, which must have a task.
func ResolveParent(e *Env, task int) (string, error) {
	if task > 0 {
		return TaskBranch(e, task)
	}
	p, ok := CurrentParent(e)
	if !ok {
		return "", ErrNoParent
	}
	return p, checkParentHasTask(e, p)
}

func missingName(k Kind) error {
	if k == Regular || k == Work {
		return fmt.Errorf("missing argument <name>")
	}
	return fmt.Errorf("missing argument <version>")
}

// PlanStart checks what can be checked now and returns the steps that create the branch.
func PlanStart(e *Env, o StartOpts) ([]Step, error) {
	if o.Name == "" {
		return nil, missingName(o.Kind)
	}
	if o.Kind == Work {
		return planStartWork(e, o)
	}
	branch := e.S.Branch(o.Kind, o.Name)
	name := e.S.Name(o.Kind, branch)
	base := firstNonEmpty(o.Base, e.S.Base(o.Kind))
	if err := checkStartable(e, o.Kind, name, branch, base); err != nil {
		return nil, err
	}
	if err := checkStartTask(e, o); err != nil {
		return nil, err
	}
	if err := checkStartPlace(e, o); err != nil {
		return nil, err
	}
	return Plan(
		If(o.Fetch, One("fetch "+e.S.Remote, Fetch)),
		One("check "+e.S.Remote+" state", func(e *Env) error { return checkStartRemote(e, o, branch, base) }),
		createSteps(o.Kind, o.Task, name, branch, base, o.Dir),
		If(o.Kind != Release, linkStep(o.Task, branch)),
	), nil
}

// checkStartTask refuses a regular or hotfix start without a task; releases have none.
func checkStartTask(e *Env, o StartOpts) error {
	switch {
	case o.Kind == Release:
		return nil
	case o.Task <= 0:
		return fmt.Errorf("a %s branch is started from a task: flowtree task start <n> <name>", o.Kind)
	}
	return checkTask(e, o.Task, o.Kind)
}

// checkStartPlace: a release without -w takes over the main checkout, which must be clean.
func checkStartPlace(e *Env, o StartOpts) error {
	if o.Kind != Release || o.Dir != "" {
		return nil
	}
	return RequireClean(e, e.Main)
}

// planStartWork starts a local subtask off the tip of its parent; it never touches the remote.
func planStartWork(e *Env, o StartOpts) ([]Step, error) {
	if strings.Contains(o.Name, "/") {
		return nil, fmt.Errorf("a work name must not contain '/' (got '%s'); the task goes in -P", o.Name)
	}
	parent, err := ResolveParent(e, o.Parent)
	if err != nil {
		return nil, err
	}
	branch := e.S.WorkBranch(parent, o.Name)
	if err := checkStartable(e, Work, o.Name, branch, parent); err != nil {
		return nil, err
	}
	return Plan(createSteps(Work, 0, o.Name, branch, parent, ""), subtaskStep(o.Name, branch, parent, o.Desc)), nil
}

// createSteps create the branch, and the worktree it asks for (see createTopic), then print a summary.
func createSteps(k Kind, task int, name, branch, base, dir string) []Step {
	var path string
	return Plan(
		One(createDesc(k, branch, base, dir), func(e *Env) (err error) {
			path, err = createTopic(e, k, branch, base, dir)
			return err
		}),
		One("print summary", func(e *Env) error { printStartSummary(e, k, task, name, branch, base, path); return nil }),
	)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func checkStartable(e *Env, k Kind, name, branch, base string) error {
	g := e.MainGit()
	if k == Release || k == Hotfix {
		if err := checkNoneOpen(e); err != nil {
			return err
		}
		if gitx.TagExists(g, name) {
			return fmt.Errorf("tag '%s' already exists; pick another name", name)
		}
	}
	if _, ok := Rev(g, base); !ok {
		return fmt.Errorf("base '%s' does not exist", base)
	}
	if gitx.BranchExists(g, branch) {
		return fmt.Errorf("branch '%s' already exists; pick another name", branch)
	}
	return nil
}

// checkNoneOpen enforces one open release or hotfix at a time: a hotfix fixes a shipped release,
// so the two never overlap.
func checkNoneOpen(e *Env) error {
	for _, k := range []Kind{Release, Hotfix} {
		open, err := Open(e, k)
		if err != nil {
			return err
		}
		if len(open) > 0 {
			return fmt.Errorf("there is an existing %s branch '%s'; finish that one first", k, open[0])
		}
	}
	return nil
}

func checkStartRemote(e *Env, o StartOpts, branch, base string) error {
	if e.HasRemote() && gitx.RemoteBranchExists(e.MainGit(), e.S.Remote, branch) {
		return fmt.Errorf("branch '%s' already exists on %s; %s", branch, e.S.Remote, trackHint(e, o, branch))
	}
	if o.Base == "" {
		return CheckSync(e, base)
	}
	return nil
}

func createDesc(k Kind, branch, base, dir string) string {
	switch {
	case k == Work:
		return fmt.Sprintf("create a work copy of %s in a new worktree", base)
	case dir != "":
		return fmt.Sprintf("create branch %s from %s in a new worktree at %s", branch, base, dir)
	case k == Release:
		return fmt.Sprintf("create branch %s from %s and check it out in the main worktree", branch, base)
	}
	return fmt.Sprintf("create branch %s from %s (no worktree)", branch, base)
}

// createTopic creates the branch and returns where it can be worked in: a work copy always gets a
// worktree under the base directory; any other branch only one at dir, else a release takes over the
// main checkout and the rest get none (the path is then empty).
func createTopic(e *Env, k Kind, branch, base, dir string) (string, error) {
	switch {
	case k == Work || dir != "":
		path, err := CreateWorktree(e, branch, gitx.AddOpts{Path: dir, NewBranch: branch, Commitish: base})
		if err == nil {
			e.cd(path)
		}
		return path, err
	case k == Release:
		if err := SwitchMain(e, "-b", branch, base); err != nil {
			return "", err
		}
		e.cd(e.Main)
		return e.Main, nil
	}
	return "", gitx.CreateBranch(e.MainGit(), branch, base, false)
}

func trackHint(e *Env, o StartOpts, branch string) string {
	if o.Kind == Release {
		return "use 'flowtree release track " + e.S.Name(Release, branch) + "'"
	}
	return fmt.Sprintf("use 'flowtree task track %d %s'", o.Task, branch)
}

func finishCmd(e *Env, k Kind, task int, name, branch string) string {
	if k == Regular || k == Hotfix {
		return fmt.Sprintf("flowtree task finish %d", task)
	}
	return fmt.Sprintf("flowtree %s finish %s", k, finishArg(e, k, name, branch))
}

func printStartSummary(e *Env, k Kind, task int, name, branch, base, path string) {
	if k == Work {
		e.Say("\nSummary of actions:\n- A new work copy of '%s' was created at '%s'", base, path)
		e.Say("Now, edit and commit there. When done, use:\n\n     %s\n", finishCmd(e, k, task, name, branch))
		return
	}
	e.Say("\nSummary of actions:\n- A new branch '%s' was created, based on '%s'\n%s", branch, base, placement(e, k, task, branch, path))
	e.Say("%s", nextStep(e, k, task, name, branch))
}

// nextStep says what to do after a start: edit in a work copy, or commit on the work branch or release.
func nextStep(e *Env, k Kind, task int, name, branch string) string {
	finish := fmt.Sprintf("When done, use:\n\n     %s\n", finishCmd(e, k, task, name, branch))
	if k == Regular || k == Hotfix {
		return finish
	}
	return "Now, start committing on your " + k.String() + " branch. " + finish
}

// placement describes where a new or tracked branch can be worked in; path is empty when it has no worktree.
func placement(e *Env, k Kind, task int, branch, path string) string {
	switch {
	case k == Release && path == e.Main:
		return fmt.Sprintf("- The main worktree '%s' is now on it", path)
	case path == "" && k == Release:
		return fmt.Sprintf("- No worktree was created; give it one with 'flowtree release checkout %s -w DIR'", e.S.Name(k, branch))
	case path == "":
		return fmt.Sprintf("- No worktree was created; edit in a work copy: %s\n  (to read, build or run it: %s)", editHint(task), checkoutHint(e, branch, task))
	case k == Regular || k == Hotfix:
		return fmt.Sprintf("- %s\n  It is for reading, building, running, 'task pull' and 'task rebase', not for commits; edit in a work copy: %s",
			whereIs(path), editHint(task))
	}
	return "- " + whereIs(path)
}

// taskRef is the task number, or a placeholder when the branch is not linked to a task (track).
func taskRef(task int) string {
	if task == 0 {
		return "<n>"
	}
	return fmt.Sprint(task)
}

func editHint(task int) string {
	return fmt.Sprintf("flowtree task checkout %s -W <name>", taskRef(task))
}

// TrackOpts describe `task track` and `release track`.
type TrackOpts struct {
	Kind Kind
	Name string
	Task int    // regular and hotfix only: the task the branch is linked to
	Dir  string // a worktree at this path (relative to the working directory); empty: none
}

// PlanTrack returns the steps that create a local branch tracking one that exists on the remote.
func PlanTrack(e *Env, o TrackOpts) ([]Step, error) {
	if o.Name == "" {
		return nil, fmt.Errorf("missing argument <name>")
	}
	branch := e.S.Branch(o.Kind, o.Name)
	if gitx.BranchExists(e.MainGit(), branch) {
		return nil, fmt.Errorf("local branch '%s' already exists", branch)
	}
	var path string
	return Plan(
		One("fetch "+e.S.Remote, Fetch),
		One("check that "+branch+" exists on "+e.S.Remote, func(e *Env) error {
			if !gitx.RemoteBranchExists(e.MainGit(), e.S.Remote, branch) {
				return fmt.Errorf("could not fetch branch '%s' from remote '%s'", branch, e.S.Remote)
			}
			return nil
		}),
		One("check out "+branch, func(e *Env) (err error) {
			path, err = trackBranch(e, branch, o.Dir)
			return err
		}),
		One("print summary", func(e *Env) error {
			e.Say("\nSummary of actions:\n- A new remote tracking branch '%s' was created\n%s", branch, placement(e, o.Kind, o.Task, branch, path))
			return nil
		}),
	), nil
}

// trackBranch creates the local branch for a remote one; with dir it also gets a worktree there.
func trackBranch(e *Env, branch, dir string) (string, error) {
	if dir == "" {
		return "", trackOnly(e, branch)
	}
	path, err := worktreeForExisting(e, branch, dir)
	if err == nil {
		e.cd(path)
	}
	return path, err
}

func trackOnly(e *Env, branch string) error {
	ref, err := gitx.ResolveBranch(e.MainGit(), branch)
	if err != nil {
		return err
	}
	return gitx.CreateBranch(e.MainGit(), branch, ref.Name, ref.Remote)
}

func finishArg(e *Env, k Kind, name, branch string) string {
	if k == Work {
		return WorkArg(e, branch)
	}
	return name
}

func whereIs(path string) string {
	return fmt.Sprintf("A worktree for it was created at '%s'", path)
}
