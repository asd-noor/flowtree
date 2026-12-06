package flow

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"flowtree/internal/config"
	"flowtree/internal/gitx"
)

// Rev resolves ref to a commit id.
func Rev(g gitx.Git, ref string) (string, bool) {
	out, err := g("rev-parse", "--verify", "-q", ref+"^{commit}")
	return out, err == nil && out != ""
}

// HasRemote reports whether the configured remote exists.
func (e *Env) HasRemote() bool { return e.MainGit().Ok("remote", "get-url", e.S.Remote) }

// RequireClean fails when dir has uncommitted changes to tracked files.
func RequireClean(e *Env, dir string) error {
	out, err := e.Git(dir)("status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return err
	}
	if out != "" {
		return fmt.Errorf("working tree '%s' contains unstaged or uncommitted changes. Aborting", dir)
	}
	return nil
}

// Fetch updates the remote-tracking branches.
func Fetch(e *Env) error {
	if !e.HasRemote() {
		return fmt.Errorf("could not fetch: no remote named '%s'", e.S.Remote)
	}
	if _, err := e.MainGit()("fetch", "-q", e.S.Remote); err != nil {
		return fmt.Errorf("could not fetch from %s: %w", e.S.Remote, err)
	}
	return nil
}

// CheckSync refuses to go on when a long-lived branch is behind or has diverged from its remote.
func CheckSync(e *Env, branch string) error {
	g := e.MainGit()
	if !e.HasRemote() || !gitx.RemoteBranchExists(g, e.S.Remote, branch) {
		return nil
	}
	remote := e.S.Remote + "/" + branch
	l, _ := Rev(g, branch)
	r, _ := Rev(g, remote)
	switch {
	case l == r, g.Ok("merge-base", "--is-ancestor", r, l):
		return nil
	case g.Ok("merge-base", "--is-ancestor", l, r):
		return fmt.Errorf("branch '%s' is behind '%s'; update it first (e.g. 'git pull' in its worktree)", branch, remote)
	}
	return fmt.Errorf("branches '%s' and '%s' have diverged", branch, remote)
}

// SwitchMain runs `git checkout args...` in the main worktree, which must be clean.
func SwitchMain(e *Env, args ...string) error {
	if err := RequireClean(e, e.Main); err != nil {
		return err
	}
	if _, err := e.MainGit()(append([]string{"checkout", "-q"}, args...)...); err != nil {
		return fmt.Errorf("could not switch the main worktree (git checkout %s): %w", strings.Join(args, " "), err)
	}
	return nil
}

// resolveDir makes a user-given directory absolute: ~ is expanded, a relative path is taken from
// the directory the command runs in.
func resolveDir(e *Env, dir string) string {
	dir = config.ExpandHome(dir)
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(e.Cwd, dir)
	}
	return filepath.Clean(dir)
}

// CreateWorktree adds a worktree for branch and runs the post-create hooks. It goes to o.Path (relative
// to the working directory) when set, else under the base directory.
func CreateWorktree(e *Env, branch string, o gitx.AddOpts) (string, error) {
	if o.Path == "" {
		o.Path = e.Config.WorktreePath(e.Main, branch)
	} else {
		o.Path = resolveDir(e, o.Path)
	}
	if _, err := os.Stat(o.Path); err == nil {
		return "", fmt.Errorf("cannot create a worktree for '%s': '%s' already exists", branch, o.Path)
	}
	if err := gitx.AddWorktree(e.MainGit(), o); err != nil {
		return "", err
	}
	e.runHooks(o.Path)
	return o.Path, nil
}

// worktreeForExisting adds a worktree at dir ("": under the base directory) for an existing local
// or remote-only branch.
func worktreeForExisting(e *Env, branch, dir string) (string, error) {
	ref, err := gitx.ResolveBranch(e.MainGit(), branch)
	if err != nil {
		return "", err
	}
	if !ref.Remote {
		return CreateWorktree(e, branch, gitx.AddOpts{Path: dir, Commitish: branch})
	}
	return CreateWorktree(e, branch, gitx.AddOpts{Path: dir, NewBranch: branch, Track: true, Commitish: ref.Name})
}

// MainMayHold reports whether the main checkout may rest on branch: master, develop or the open release.
func (s Settings) MainMayHold(branch string) bool {
	k, ok := s.KindOf(branch)
	return s.longLived(branch) || (ok && k == Release)
}

// EvacuateMain moves the main worktree off a branch it must not rest on (see MainMayHold).
func EvacuateMain(e *Env, branch string) error {
	to := e.S.Develop
	if k, ok := e.S.KindOf(branch); ok {
		to = e.S.EvacuateTarget(k)
	}
	if err := SwitchMain(e, to); err != nil {
		return err
	}
	e.Note("Note: '%s' was checked out in the main worktree; it is back on '%s'.", branch, to)
	return nil
}

// EnsureWorktree returns the directory of a topic branch. Work copies get a worktree under the base
// directory when they have none; regular, hotfix and release branches only ever use one that exists.
func EnsureWorktree(e *Env, branch string) (string, error) {
	if k, ok := e.S.KindOf(branch); ok && k == Work {
		return ensureCopy(e, branch)
	}
	return CheckoutAt(e, branch, "")
}

func ensureCopy(e *Env, branch string) (string, error) {
	w, ok, err := e.WorktreeOf(branch)
	if err != nil {
		return "", err
	}
	if ok && !w.Main {
		return w.Path, nil
	}
	if ok {
		if err := EvacuateMain(e, branch); err != nil {
			return "", err
		}
	}
	return worktreeForExisting(e, branch, "")
}

// CheckoutAt returns the directory of a regular, hotfix or release branch: its worktree (the main
// checkout for the open release). Without one, dir ("" for none) is where a worktree is created;
// without dir that is an error naming -w.
func CheckoutAt(e *Env, branch, dir string) (string, error) {
	w, ok, err := e.WorktreeOf(branch)
	switch {
	case err != nil:
		return "", err
	case ok && (!w.Main || e.S.MainMayHold(branch)):
		return sameWorktree(w.Path, dir, e, branch)
	case dir == "":
		return "", noWorktreeError(e, branch, ok)
	case ok:
		if err := EvacuateMain(e, branch); err != nil {
			return "", err
		}
	}
	return worktreeForExisting(e, branch, dir)
}

// sameWorktree is the existing worktree path, unless the user asked for a different directory.
func sameWorktree(path, dir string, e *Env, branch string) (string, error) {
	if dir == "" || realPath(resolveDir(e, dir)) == realPath(path) {
		return path, nil
	}
	if realPath(path) == realPath(e.Main) {
		return "", fmt.Errorf("'%s' is checked out in the main checkout '%s'; finish it or switch the main checkout first to get a separate worktree", branch, path)
	}
	return "", fmt.Errorf("'%s' already has a worktree at '%s'", branch, path)
}

// realPath resolves symlinks in the longest existing prefix of p, so a not yet created path still compares.
func realPath(p string) string {
	p = filepath.Clean(p)
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	parent := filepath.Dir(p)
	if parent == p {
		return p
	}
	return filepath.Join(realPath(parent), filepath.Base(p))
}

// requireWorktree returns the worktree directory of a regular, hotfix or release branch (no other
// kinds), or an error when it has none. It creates nothing, so plans call it before any step runs.
func requireWorktree(e *Env, branch string) (string, error) {
	return CheckoutAt(e, branch, "")
}

func noWorktreeError(e *Env, branch string, inMain bool) error {
	why := "has no worktree"
	if inMain {
		why = "is checked out in the main checkout, which is for " + e.S.Master + ", " + e.S.Develop + " or the open release"
	}
	return fmt.Errorf("'%s' %s; read, build or run it in a worktree you choose: %s", branch, why, checkoutHint(e, branch, 0))
}

// checkoutHint is the command that makes a worktree for a regular, hotfix or release branch at DIR.
// task is its task number when the caller knows it, else 0 (looked up on the board).
func checkoutHint(e *Env, branch string, task int) string {
	if k, _ := e.S.KindOf(branch); k == Release {
		return "flowtree release checkout " + e.S.Name(k, branch) + " -w DIR"
	}
	if task != 0 {
		return fmt.Sprintf("flowtree task checkout %d -w DIR", task)
	}
	if b, err := loadBoard(e); err == nil {
		if c, ok := b.ByBranch(branch); ok {
			return fmt.Sprintf("flowtree task checkout %d -w DIR", c.ID)
		}
	}
	return "flowtree task checkout <n> -w DIR"
}
