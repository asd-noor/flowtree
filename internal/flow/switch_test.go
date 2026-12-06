package flow_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flowtree/internal/flow"
	"flowtree/internal/gitx"
	"flowtree/internal/testutil"
)

func keys(ts []flow.SwitchTarget) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.Key
	}
	return out
}

func TestBuildSwitchTargets(t *testing.T) {
	s := flow.DefaultSettings()
	wts := []gitx.Worktree{
		{Path: "/r", Branch: "develop", Main: true},
		{Path: "/w/regular/a", Branch: "regular/a"},
		{Path: "/w/hotfix/1", Branch: "hotfix/1"},
	}
	branches := []string{"develop", "master", "release/1.0", "regular/a", "regular/b", "hotfix/1", "random"}
	ts := flow.BuildSwitchTargets(s, "/r", wts, branches)
	if got, want := strings.Join(keys(ts), " "), "@ regular/a hotfix/1 master release/1.0 regular/b"; got != want {
		t.Fatalf("keys = %q, want %q", got, want)
	}
	main := ts[0]
	if main.Alt != "develop" || main.Dir != "/r" || main.Action != flow.GoDir || !strings.Contains(main.Label, "[develop]") {
		t.Errorf("main row: %+v", main)
	}
	for _, c := range []struct {
		key    string
		action flow.SwitchAction
	}{{"regular/a", flow.GoDir}, {"master", flow.MoveMain}, {"release/1.0", flow.Ensure}, {"regular/b", flow.Ensure}} {
		for _, tg := range ts {
			if tg.Key == c.key && tg.Action != c.action {
				t.Errorf("%s: action %d, want %d", c.key, tg.Action, c.action)
			}
		}
	}
}

func TestBuildSwitchTargetsStrayTopicInMain(t *testing.T) {
	s := flow.DefaultSettings()
	wts := []gitx.Worktree{{Path: "/r", Branch: "work/regular/p/x", Main: true}}
	ts := flow.BuildSwitchTargets(s, "/r", wts, []string{"work/regular/p/x", "develop"})
	if got, want := strings.Join(keys(ts), " "), "@ work/regular/p/x develop"; got != want {
		t.Fatalf("keys = %q, want %q", got, want)
	}
	if ts[0].Alt != "" || ts[1].Action != flow.Ensure || !strings.Contains(ts[1].Label, "will be moved out") {
		t.Errorf("stray row not offered for repair: %+v", ts)
	}
}

func TestBuildSwitchTargetsDetachedMain(t *testing.T) {
	ts := flow.BuildSwitchTargets(flow.DefaultSettings(), "/r", []gitx.Worktree{{Path: "/r", Main: true}}, nil)
	if len(ts) != 1 || !strings.Contains(ts[0].Label, "detached") || ts[0].Alt != "" {
		t.Errorf("%+v", ts)
	}
}

func targetNamed(t *testing.T, e *flow.Env, key string) flow.SwitchTarget {
	t.Helper()
	ts, err := e.SwitchTargets()
	if err != nil {
		t.Fatal(err)
	}
	for _, tg := range ts {
		if tg.Key == key {
			return tg
		}
	}
	t.Fatalf("no target %q in %v", key, keys(ts))
	return flow.SwitchTarget{}
}

func recordCd(e *flow.Env) *string {
	var got string
	e.CdTo = func(p string) { got = p }
	return &got
}

func TestSwitchMovesMainOntoMaster(t *testing.T) {
	e, repo := setup(t) // main worktree on develop
	cd := recordCd(e)
	dir, err := flow.Switch(e, targetNamed(t, e, "main"))
	if err != nil || dir != repo || *cd != repo {
		t.Fatalf("%s %v (cd %q)", dir, err, *cd)
	}
	if got := gitx.CurrentBranch(e.MainGit()); got != "main" {
		t.Errorf("main worktree on %q", got)
	}
}

func TestSwitchMoveMainNeedsCleanTree(t *testing.T) {
	e, repo := setup(t)
	testutil.WriteFile(t, filepath.Join(repo, "README.md"), "dirty\n")
	if _, err := flow.Switch(e, targetNamed(t, e, "main")); err == nil {
		t.Fatal("expected refusal on a dirty main worktree")
	}
	if got := gitx.CurrentBranch(e.MainGit()); got != "develop" {
		t.Errorf("main worktree on %q", got)
	}
}

func TestSwitchCreatesMissingWorkCopyWorktree(t *testing.T) {
	e, repo := setup(t)
	testutil.Git(t, repo, "branch", "work/regular/p/x", "develop")
	cd := recordCd(e)
	dir, err := flow.Switch(e, targetNamed(t, e, "work/regular/p/x"))
	if err != nil || !strings.HasSuffix(dir, "worktrees/work/regular/p/x") || *cd != dir {
		t.Fatalf("%s %v (cd %q)", dir, err, *cd)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Error("worktree not created")
	}
	if again := targetNamed(t, e, "work/regular/p/x"); again.Action != flow.GoDir || again.Dir != dir {
		t.Errorf("an existing worktree should be a plain GoDir row: %+v", again)
	}
}

func TestSwitchMakesNoWorktreeForRegularOrRelease(t *testing.T) {
	e, repo := setup(t)
	for _, b := range []string{"regular/x", "release/1.0"} {
		testutil.Git(t, repo, "branch", b, "develop")
		if _, err := flow.Switch(e, targetNamed(t, e, b)); err == nil || !strings.Contains(err.Error(), "-w DIR") {
			t.Errorf("%s: %v", b, err)
		}
	}
	if wts, _ := e.Worktrees(); len(wts) != 1 {
		t.Errorf("worktrees: %+v", wts)
	}
}

func TestBuildSwitchTargetsOpenReleaseInMainIsNotStray(t *testing.T) {
	s := flow.DefaultSettings()
	wts := []gitx.Worktree{{Path: "/r", Branch: "release/1.0", Main: true}}
	ts := flow.BuildSwitchTargets(s, "/r", wts, []string{"release/1.0", "develop"})
	if got, want := strings.Join(keys(ts), " "), "@ develop"; got != want {
		t.Fatalf("keys = %q, want %q", got, want)
	}
	if ts[0].Alt != "release/1.0" {
		t.Errorf("switch release/1.0 should find the main worktree: %+v", ts[0])
	}
}

func TestSwitchRepairsStrayWorkCopyInMain(t *testing.T) {
	e, repo := setup(t)
	testutil.Git(t, repo, "checkout", "-q", "-b", "work/regular/p/x", "develop")
	dir, err := flow.Switch(e, targetNamed(t, e, "work/regular/p/x"))
	if err != nil || dir == repo {
		t.Fatalf("%s %v", dir, err)
	}
	if got := gitx.CurrentBranch(e.MainGit()); got != "develop" {
		t.Errorf("main worktree on %q, want develop", got)
	}
}

func TestSwitchGoDir(t *testing.T) {
	e, repo := setup(t)
	cd := recordCd(e)
	if dir, err := flow.Switch(e, targetNamed(t, e, "@")); err != nil || dir != repo || *cd != repo {
		t.Fatalf("%s %v", dir, err)
	}
}
