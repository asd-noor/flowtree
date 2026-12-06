package flow_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flowtree/internal/config"
	"flowtree/internal/flow"
	"flowtree/internal/gitx"
	"flowtree/internal/testutil"
)

// setup returns an Env on a fresh repo whose production branch is "main", plus its path.
func setup(t *testing.T) (*flow.Env, string) {
	t.Helper()
	repo := testutil.NewRepo(t)
	s := flow.DefaultSettings()
	s.Master = "main"
	cfg := config.Defaults()
	cfg.Flow = s.ToConfig()
	e := &flow.Env{Ctx: context.Background(), Run: gitx.Exec, S: s, Config: cfg, Main: repo, Cwd: repo, Out: io.Discard, Err: io.Discard}
	if err := flow.EnsureBranches(e); err != nil {
		t.Fatal(err)
	}
	return e, repo
}

func commit(t *testing.T, dir, file, content string) {
	t.Helper()
	testutil.WriteFile(t, filepath.Join(dir, file), content)
	testutil.Git(t, dir, "add", "-A")
	testutil.Git(t, dir, "commit", "-q", "-m", "change "+file)
}

func TestEnsureBranches(t *testing.T) {
	e, repo := setup(t)
	g := e.MainGit()
	if !gitx.BranchExists(g, "develop") {
		t.Fatal("develop not created")
	}
	if got := gitx.CurrentBranch(g); got != "develop" {
		t.Errorf("main worktree on %q, want develop", got)
	}
	if err := flow.EnsureBranches(e); err != nil { // idempotent
		t.Fatal(err)
	}
	_ = repo
}

func TestEnsureBranchesNeedsCommit(t *testing.T) {
	dir := t.TempDir()
	testutil.Git(t, dir, "init", "-q", "-b", "main")
	e := &flow.Env{Ctx: context.Background(), Run: gitx.Exec, S: flow.DefaultSettings(), Main: dir, Out: io.Discard, Err: io.Discard}
	if err := flow.EnsureBranches(e); err == nil || !strings.Contains(err.Error(), "no commits") {
		t.Fatalf("got %v", err)
	}
}

func TestMergeIntoModes(t *testing.T) {
	for _, tc := range []struct {
		mode    flow.MergeMode
		parents int
	}{{flow.FastForward, 1}, {flow.NoFF, 2}, {flow.Squash, 1}} {
		e, repo := setup(t)
		wt, err := flow.CreateWorktree(e, "regular/a", gitx.AddOpts{NewBranch: "regular/a", Commitish: "develop"})
		if err != nil {
			t.Fatal(err)
		}
		commit(t, wt, "a.txt", "a")
		commit(t, wt, "b.txt", "b")
		if err := flow.MergeInto(e, "develop", "regular/a", tc.mode, ""); err != nil {
			t.Fatalf("mode %d: %v", tc.mode, err)
		}
		// develop is checked out in the main worktree, so the merge ran there.
		if _, err := os.Stat(filepath.Join(repo, "b.txt")); err != nil {
			t.Errorf("mode %d: merge result missing in main worktree", tc.mode)
		}
		parents := strings.Fields(testutil.Git(t, repo, "rev-list", "--parents", "-n1", "develop"))
		if len(parents)-1 != tc.parents {
			t.Errorf("mode %d: head has %d parents, want %d", tc.mode, len(parents)-1, tc.parents)
		}
	}
}

func TestMergeIntoUsesThrowawayWorktree(t *testing.T) {
	e, repo := setup(t)
	testutil.Git(t, repo, "checkout", "-q", "main") // develop is now checked out nowhere
	wt, _ := flow.CreateWorktree(e, "regular/a", gitx.AddOpts{NewBranch: "regular/a", Commitish: "develop"})
	commit(t, wt, "a.txt", "a")
	if err := flow.MergeInto(e, "develop", "regular/a", flow.FastForward, ""); err != nil {
		t.Fatal(err)
	}
	if got := testutil.Git(t, repo, "rev-parse", "develop"); got != testutil.Git(t, repo, "rev-parse", "regular/a") {
		t.Error("develop was not fast-forwarded")
	}
	wts, _ := e.Worktrees()
	if len(wts) != 2 {
		t.Errorf("throwaway worktree left behind: %+v", wts)
	}
	if testutil.Git(t, repo, "status", "--porcelain") != "" {
		t.Error("main worktree touched")
	}
}

func TestMergeConflictChangesNothing(t *testing.T) {
	e, repo := setup(t)
	wt, _ := flow.CreateWorktree(e, "regular/a", gitx.AddOpts{NewBranch: "regular/a", Commitish: "develop"})
	commit(t, wt, "README.md", "from work\n")
	commit(t, repo, "README.md", "from develop\n") // main worktree is on develop
	before := testutil.Git(t, repo, "rev-parse", "develop")
	err := flow.MergeInto(e, "develop", "regular/a", flow.NoFF, "")
	if err == nil || !strings.Contains(err.Error(), "Nothing was changed") {
		t.Fatalf("got %v", err)
	}
	if testutil.Git(t, repo, "rev-parse", "develop") != before || testutil.Git(t, repo, "status", "--porcelain") != "" {
		t.Error("conflicting merge left state behind")
	}
}

func TestMergeRefusesDirtyTarget(t *testing.T) {
	e, repo := setup(t)
	wt, _ := flow.CreateWorktree(e, "regular/a", gitx.AddOpts{NewBranch: "regular/a", Commitish: "develop"})
	commit(t, wt, "a.txt", "a")
	testutil.WriteFile(t, filepath.Join(repo, "README.md"), "dirty\n")
	if err := flow.MergeInto(e, "develop", "regular/a", flow.FastForward, ""); err == nil {
		t.Fatal("expected refusal")
	}
}

func TestCheckSync(t *testing.T) {
	repo, _ := testutil.NewRepoWithRemote(t)
	s := flow.DefaultSettings()
	s.Master = "main"
	e := &flow.Env{Ctx: context.Background(), Run: gitx.Exec, S: s, Config: config.Defaults(), Main: repo, Cwd: repo, Out: io.Discard, Err: io.Discard}
	if err := flow.CheckSync(e, "main"); err != nil {
		t.Fatal(err)
	}
	commit(t, repo, "x", "x") // ahead of the remote: fine
	if err := flow.CheckSync(e, "main"); err != nil {
		t.Fatalf("ahead should pass: %v", err)
	}
	testutil.Git(t, repo, "push", "-q")
	testutil.Git(t, repo, "reset", "-q", "--hard", "HEAD~1") // now behind
	if err := flow.CheckSync(e, "main"); err == nil || !strings.Contains(err.Error(), "behind") {
		t.Fatalf("behind: %v", err)
	}
	commit(t, repo, "y", "y") // diverged
	if err := flow.CheckSync(e, "main"); err == nil || !strings.Contains(err.Error(), "diverged") {
		t.Fatalf("diverged: %v", err)
	}
}

func TestEnsureWorktreeEvacuatesWorkCopyFromMain(t *testing.T) {
	e, repo := setup(t)
	testutil.Git(t, repo, "checkout", "-q", "-b", "work/regular/p/x", "develop")
	dir, err := flow.EnsureWorktree(e, "work/regular/p/x")
	if err != nil {
		t.Fatal(err)
	}
	if dir == repo || !strings.HasSuffix(dir, "worktrees/work/regular/p/x") {
		t.Errorf("worktree at %s", dir)
	}
	if got := gitx.CurrentBranch(e.MainGit()); got != "develop" {
		t.Errorf("main on %q, want develop", got)
	}
}

func TestSecondaryBranchesGetAWorktreeOnlyAtADir(t *testing.T) {
	e, repo := setup(t)
	testutil.Git(t, repo, "branch", "regular/x", "develop")
	if _, err := flow.EnsureWorktree(e, "regular/x"); err == nil || !strings.Contains(err.Error(), "-w DIR") {
		t.Fatalf("no worktree must be made unasked: %v", err)
	}
	dir := filepath.Join(t.TempDir(), "x")
	got, err := flow.CheckoutAt(e, "regular/x", dir)
	if err != nil || got != dir {
		t.Fatalf("%s %v", got, err)
	}
	if again, err := flow.EnsureWorktree(e, "regular/x"); err != nil || again != dir {
		t.Errorf("an existing worktree is used wherever it is: %s %v", again, err)
	}
	if _, err := flow.CheckoutAt(e, "regular/x", filepath.Join(t.TempDir(), "y")); err == nil {
		t.Error("a second directory for the same branch must be refused")
	}
}

func TestStrayRegularInMainIsMovedOnlyForADir(t *testing.T) {
	e, repo := setup(t)
	testutil.Git(t, repo, "checkout", "-q", "-b", "regular/x", "develop")
	if _, err := flow.EnsureWorktree(e, "regular/x"); err == nil {
		t.Fatal("expected a hint")
	}
	if got := gitx.CurrentBranch(e.MainGit()); got != "regular/x" {
		t.Fatalf("a refused lookup must leave the main worktree on %q", got)
	}
	dir := filepath.Join(t.TempDir(), "x")
	if got, err := flow.CheckoutAt(e, "regular/x", dir); err != nil || got != dir {
		t.Fatalf("%s %v", got, err)
	}
	if got := gitx.CurrentBranch(e.MainGit()); got != "develop" {
		t.Errorf("main on %q, want develop", got)
	}
}

func TestOpenReleaseMayRestInMain(t *testing.T) {
	e, repo := setup(t)
	testutil.Git(t, repo, "checkout", "-q", "-b", "release/1.0", "develop")
	if dir, err := flow.EnsureWorktree(e, "release/1.0"); err != nil || dir != repo {
		t.Fatalf("%s %v", dir, err)
	}
	if got := gitx.CurrentBranch(e.MainGit()); got != "release/1.0" {
		t.Errorf("main moved to %q", got)
	}
}

func TestReleaseGetsAWorktreeOnlyAtADir(t *testing.T) {
	e, repo := setup(t)
	testutil.Git(t, repo, "branch", "release/1.0", "develop")
	if _, err := flow.EnsureWorktree(e, "release/1.0"); err == nil || !strings.Contains(err.Error(), "release checkout 1.0 -w DIR") {
		t.Fatalf("%v", err)
	}
	dir := filepath.Join(t.TempDir(), "r")
	if got, err := flow.CheckoutAt(e, "release/1.0", dir); err != nil || got != dir {
		t.Fatalf("%s %v", got, err)
	}
	if got := gitx.CurrentBranch(e.MainGit()); got != "develop" {
		t.Errorf("main on %q, want develop", got)
	}
}

func TestCreateWorktreePathIsRelativeToTheWorkingDirectory(t *testing.T) {
	e, repo := setup(t)
	testutil.Git(t, repo, "branch", "regular/x", "develop")
	e.Cwd = t.TempDir()
	dir, err := flow.CreateWorktree(e, "regular/x", gitx.AddOpts{Path: "sub/x", Commitish: "regular/x"})
	if want := filepath.Join(e.Cwd, "sub", "x"); err != nil || dir != want {
		t.Fatalf("%s %v, want %s", dir, err, want)
	}
}

func TestResolveTopic(t *testing.T) {
	e, repo := setup(t)
	for _, b := range []string{"regular/login", "regular/logout", "regular/signup", "hotfix/1.0.1"} {
		testutil.Git(t, repo, "branch", b, "develop")
	}
	for name, want := range map[string]string{"login": "regular/login", "regular/signup": "regular/signup", "sig": "regular/signup"} {
		if got, err := flow.ResolveTopic(e, flow.Regular, name); err != nil || got != want {
			t.Errorf("%q: %q %v", name, got, err)
		}
	}
	if _, err := flow.ResolveTopic(e, flow.Regular, "log"); err == nil || !strings.Contains(err.Error(), "multiple") {
		t.Errorf("ambiguous prefix: %v", err)
	}
	if _, err := flow.ResolveTopic(e, flow.Hotfix, "9"); err == nil {
		t.Error("hotfix has no prefix matching")
	}
	if got, err := flow.ResolveTopic(e, flow.Hotfix, "1.0.1"); err != nil || got != "hotfix/1.0.1" {
		t.Errorf("%q %v", got, err)
	}
	if _, err := flow.ResolveTopic(e, flow.Regular, ""); err == nil { // cwd is the main worktree on develop
		t.Error("no name outside a topic worktree should fail")
	}
	wt, _ := flow.CreateWorktree(e, "regular/login", gitx.AddOpts{Commitish: "regular/login"})
	e.Cwd = filepath.Join(wt, "sub")
	if got, err := flow.ResolveTopic(e, flow.Regular, ""); err != nil || got != "regular/login" {
		t.Errorf("inferred from cwd: %q %v", got, err)
	}
}

func TestSettings(t *testing.T) {
	s := flow.DefaultSettings()
	if got := s.Branch(flow.Release, "1.0"); got != "release/1.0" || s.Branch(flow.Release, "release/1.0") != got {
		t.Error(got)
	}
	if s.Base(flow.Hotfix) != "master" || s.Base(flow.Regular) != "develop" || s.Name(flow.Regular, "regular/x") != "x" {
		t.Error("base/name")
	}
	bad := s
	bad.Develop = bad.Master
	if bad.Validate() == nil {
		t.Error("master == develop must be rejected")
	}
	if _, err := flow.FromConfig(config.Defaults()); err == nil {
		t.Error("config without a flow section must be rejected")
	}
}

func TestPlanStartNeedsATaskForRegularAndHotfix(t *testing.T) {
	e, _ := setup(t)
	for _, k := range []flow.Kind{flow.Regular, flow.Hotfix} {
		_, err := flow.PlanStart(e, flow.StartOpts{Kind: k, Name: "x"})
		if err == nil || !strings.Contains(err.Error(), "task start") {
			t.Errorf("%s: err = %v", k, err)
		}
	}
}

func TestPullAndRebaseWithoutWorktreeFailAtPlanTime(t *testing.T) {
	e, repo := setup(t)
	testutil.Git(t, repo, "branch", "regular/x", "develop")
	if _, err := flow.PlanPull(e, "x"); err == nil || !strings.Contains(err.Error(), "-w DIR") {
		t.Errorf("pull: %v", err)
	}
	if _, err := flow.PlanRebase(e, flow.RebaseOpts{Name: "x"}); err == nil || !strings.Contains(err.Error(), "-w DIR") {
		t.Errorf("rebase: %v", err)
	}
}

func TestReleaseInMainRefusesASeparateDirWithAClearError(t *testing.T) {
	e, repo := setup(t)
	testutil.Git(t, repo, "checkout", "-q", "-b", "release/1.0", "develop")
	_, err := flow.CheckoutAt(e, "release/1.0", filepath.Join(t.TempDir(), "r"))
	if err == nil || !strings.Contains(err.Error(), "main checkout") {
		t.Fatalf("%v", err)
	}
}
