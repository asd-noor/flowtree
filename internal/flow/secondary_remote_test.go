package flow_test

import (
	"strings"
	"testing"

	"flowtree/internal/flow"
	"flowtree/internal/testutil"
)

// remoteSetup is setup plus a bare origin holding develop and regular/x; regular/x has no worktree.
func remoteSetup(t *testing.T) (*flow.Env, string) {
	t.Helper()
	e, repo := setup(t)
	remote := t.TempDir()
	testutil.Git(t, remote, "init", "-q", "--bare")
	testutil.Git(t, repo, "remote", "add", "origin", remote)
	testutil.Git(t, repo, "branch", "regular/x", "develop")
	testutil.Git(t, repo, "push", "-q", "origin", "develop", "regular/x")
	return e, repo
}

func rev(t *testing.T, repo, ref string) string {
	t.Helper()
	return strings.TrimSpace(testutil.Git(t, repo, "rev-parse", ref))
}

// addCommit puts an empty-change commit on top of ref in repo and returns it, without touching any checkout.
func addCommit(t *testing.T, repo, ref, msg string) string {
	t.Helper()
	return strings.TrimSpace(testutil.Git(t, repo, "commit-tree", "-p", ref, "-m", msg, ref+"^{tree}"))
}

func runPlan(t *testing.T, e *flow.Env, steps []flow.Step, err error) error {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return flow.Run(e, steps)
}

func TestPullFastForwardsARefWithoutWorktree(t *testing.T) {
	e, repo := remoteSetup(t)
	want := addCommit(t, repo, "regular/x", "ahead")
	testutil.Git(t, repo, "push", "-q", "origin", want+":refs/heads/regular/x")

	steps, err := flow.PlanPull(e, "x")
	if err := runPlan(t, e, steps, err); err != nil {
		t.Fatal(err)
	}
	if got := rev(t, repo, "regular/x"); got != want {
		t.Errorf("regular/x = %s, want %s", got, want)
	}
}

func TestPullDivergedWithoutWorktreeAsksForOne(t *testing.T) {
	e, repo := remoteSetup(t)
	testutil.Git(t, repo, "push", "-q", "origin", addCommit(t, repo, "regular/x", "remote")+":refs/heads/regular/x")
	testutil.Git(t, repo, "update-ref", "refs/heads/regular/x", addCommit(t, repo, "develop", "local"))

	steps, err := flow.PlanPull(e, "x")
	if err := runPlan(t, e, steps, err); err == nil || !strings.Contains(err.Error(), "diverged") || !strings.Contains(err.Error(), "-w DIR") {
		t.Fatalf("got %v", err)
	}
}

func TestPullWhenLocalIsAheadChangesNothing(t *testing.T) {
	e, repo := remoteSetup(t)
	want := addCommit(t, repo, "regular/x", "local")
	testutil.Git(t, repo, "update-ref", "refs/heads/regular/x", want)

	steps, err := flow.PlanPull(e, "x")
	if err := runPlan(t, e, steps, err); err != nil {
		t.Fatal(err)
	}
	if got := rev(t, repo, "regular/x"); got != want {
		t.Errorf("regular/x moved to %s", got)
	}
}

func TestRebaseRefusesWhileWorkCopiesAreOpen(t *testing.T) {
	e, repo := setup(t)
	testutil.Git(t, repo, "worktree", "add", "-q", "-b", "regular/x", t.TempDir()+"/wt", "develop")
	testutil.Git(t, repo, "branch", "work/regular/x/fix", "regular/x")
	_, err := flow.PlanRebase(e, flow.RebaseOpts{Name: "x"})
	if err == nil || !strings.Contains(err.Error(), "work copies") || !strings.Contains(err.Error(), "work/regular/x/fix") {
		t.Fatalf("got %v", err)
	}
}

func TestPublishPushesAgainFastForwardOnly(t *testing.T) {
	e, repo := remoteSetup(t)
	want := addCommit(t, repo, "regular/x", "more")
	testutil.Git(t, repo, "update-ref", "refs/heads/regular/x", want)
	if err := flow.Publish(e, flow.Regular, "x"); err != nil {
		t.Fatal(err)
	}
	if got := rev(t, repo, "origin/regular/x"); got != want {
		t.Errorf("origin/regular/x = %s, want %s", got, want)
	}

	testutil.Git(t, repo, "update-ref", "refs/heads/regular/x", addCommit(t, repo, "develop", "rewritten"))
	if err := flow.Publish(e, flow.Regular, "x"); err == nil || !strings.Contains(err.Error(), "not a fast-forward") {
		t.Fatalf("got %v", err)
	}
}
