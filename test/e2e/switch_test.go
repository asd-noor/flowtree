package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flowtree/internal/testutil"
)

func TestSwitchByShortNameAndBranch(t *testing.T) {
	repo := flowRepo(t)
	startRegular(t, repo, "login")
	wt := worktreeDir(repo, "regular/login")
	for _, q := range []string{"login", "regular/login"} {
		cdfile := filepath.Join(t.TempDir(), "cd")
		res := RunEnv(t, repo, []string{"FLOWTREE_CDFILE=" + cdfile}, "switch", q).MustSucceed(t)
		if strings.TrimSpace(res.Stdout) != wt {
			t.Errorf("switch %s printed %q, want %s", q, res.Stdout, wt)
		}
		if cd, _ := os.ReadFile(cdfile); string(cd) != wt {
			t.Errorf("switch %s cd-file = %q", q, cd)
		}
	}
}

func TestSwitchMovesMainAndNeverMakesTopicWorktrees(t *testing.T) {
	repo := flowRepo(t)
	testutil.Git(t, repo, "branch", "regular/later", "develop")
	testutil.Git(t, repo, "branch", "release/9.9", "develop")
	commitFile(t, repo, "on-develop") // so develop and master differ

	for _, q := range []string{"later", "release/9.9"} {
		res := Run(t, repo, "switch", q).MustFail(t)
		if !strings.Contains(res.Stderr, "-w DIR") || exists(worktreeDir(repo, "regular/later")) || exists(worktreeDir(repo, "release/9.9")) {
			t.Errorf("switch %s must not create a worktree for a regular or release branch; stderr = %q", q, res.Stderr)
		}
	}
	res := Run(t, repo, "switch", "main").MustSucceed(t)
	if strings.TrimSpace(res.Stdout) != repo || current(t, repo) != "main" {
		t.Errorf("main should move onto master; out=%q on %q", res.Stdout, current(t, repo))
	}
}

func TestSwitchRefusesDirtyMain(t *testing.T) {
	repo := flowRepo(t)
	testutil.WriteFile(t, filepath.Join(repo, "README.md"), "dirty\n")
	res := Run(t, repo, "switch", "main").MustFail(t)
	if !strings.Contains(res.Stderr, "uncommitted") || current(t, repo) != "develop" {
		t.Errorf("stderr=%q on %q", res.Stderr, current(t, repo))
	}
}

func TestSwitchNeedsATerminalWhenAmbiguous(t *testing.T) {
	repo := flowRepo(t)
	startRegular(t, repo, "login")
	startRegular(t, repo, "logout")
	res := Run(t, repo, "switch", "log").MustFail(t)
	if !strings.Contains(res.Stderr, "no terminal") {
		t.Errorf("stderr = %q", res.Stderr)
	}
}
