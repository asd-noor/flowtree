package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"flowtree/internal/testutil"
)

func TestWorkSubtaskLifecycle(t *testing.T) {
	repo := flowRepo(t)
	startRegular(t, repo, "login")
	fwt := worktreeDir(repo, "regular/login")
	commitFile(t, fwt, "base.txt")

	Run(t, repo, "work", "start", "-P", "1", "api").MustSucceed(t)
	Run(t, fwt, "work", "start", "ui").MustSucceed(t) // parent inferred from the task worktree
	api, ui := worktreeDir(repo, "work/regular/login/api"), worktreeDir(repo, "work/regular/login/ui")
	if !exists(api) || !exists(ui) {
		t.Fatalf("work worktrees missing:\n%s", branches(t, repo))
	}
	commitFile(t, api, "api.txt")
	commitFile(t, fwt, "on-feature.txt") // the parent moves on: finish must rebase

	if res := Run(t, repo, "task", "finish", "1").MustFail(t); !strings.Contains(res.Stderr, "open work branches") {
		t.Errorf("task finish with open subtasks: stderr = %q", res.Stderr)
	}

	Run(t, api, "work", "finish", "#1/api").MustSucceed(t)
	if out := testutil.Git(t, repo, "log", "--merges", "--oneline", "regular/login"); out != "" {
		t.Errorf("work finish must rebase and fast-forward the parent, found merges:\n%s", out)
	}
	if !exists(fwt+"/api.txt") || exists(api) || strings.Contains(branches(t, repo), "work/regular/login/api") {
		t.Error("the parent worktree should have the subtask's commit; the subtask should be gone")
	}

	Run(t, repo, "work", "delete", "-f", "1/ui").MustSucceed(t)
	Run(t, repo, "task", "finish", "1").MustSucceed(t)
	if !exists(repo + "/api.txt") {
		t.Error("the task, with its subtask, should be on develop")
	}
}

func TestWorkFinishKeepsMergeOfDevelop(t *testing.T) {
	repo := flowRepo(t)
	startRegular(t, repo, "login")
	Run(t, repo, "work", "start", "-P", "1", "api").MustSucceed(t)
	api := worktreeDir(repo, "work/regular/login/api")
	commitFile(t, api, "api.txt")
	commitFile(t, repo, "dev.txt")
	testutil.Git(t, api, "merge", "--no-ff", "-m", "merge develop", "develop")
	before := testutil.Git(t, repo, "rev-list", "--count", "work/regular/login/api")

	Run(t, api, "work", "finish", "1/api").MustSucceed(t)
	if out := testutil.Git(t, repo, "log", "--merges", "--oneline", "regular/login"); !strings.Contains(out, "merge develop") {
		t.Errorf("the merge commit must survive work finish, merges:\n%s", out)
	}
	if after := testutil.Git(t, repo, "rev-list", "--count", "regular/login"); after != before {
		t.Errorf("commit count %s, want %s (no duplicates)", after, before)
	}
}

func TestWorkFinishMergesParentIntoCopyWithMerges(t *testing.T) {
	repo := flowRepo(t)
	startRegular(t, repo, "login")
	fwt := worktreeDir(repo, "regular/login")
	Run(t, repo, "work", "start", "-P", "1", "api").MustSucceed(t)
	api := worktreeDir(repo, "work/regular/login/api")
	commitFile(t, api, "api.txt")
	commitFile(t, repo, "dev.txt")
	testutil.Git(t, api, "merge", "--no-ff", "-m", "merge develop", "develop")
	commitFile(t, fwt, "on-feature.txt")
	want := testutil.Git(t, repo, "rev-list", "--count", "--no-merges", "work/regular/login/api", "regular/login")

	res := Run(t, api, "work", "finish", "1/api").MustSucceed(t)
	if !strings.Contains(res.Stdout+res.Stderr, "merged in, then was fast-forwarded") {
		t.Errorf("summary should say merged:\n%s%s", res.Stdout, res.Stderr)
	}
	if out := testutil.Git(t, repo, "log", "--merges", "--oneline", "regular/login"); !strings.Contains(out, "merge develop") {
		t.Errorf("the copy's merge commit must survive, merges:\n%s", out)
	}
	if got := testutil.Git(t, repo, "rev-list", "--count", "--no-merges", "regular/login"); got != want {
		t.Errorf("non-merge commits %s, want %s (no duplicates)", got, want)
	}
	if !exists(fwt+"/api.txt") || !exists(fwt+"/on-feature.txt") {
		t.Error("parent should have both commits")
	}
}

func TestWorkFinishConflictingMergeChangesNothing(t *testing.T) {
	repo := flowRepo(t)
	startRegular(t, repo, "login")
	fwt := worktreeDir(repo, "regular/login")
	Run(t, repo, "work", "start", "-P", "1", "api").MustSucceed(t)
	api := worktreeDir(repo, "work/regular/login/api")
	commitFile(t, api, "x.txt")
	commitFile(t, repo, "dev.txt")
	testutil.Git(t, api, "merge", "--no-ff", "-m", "merge develop", "develop")
	testutil.WriteFile(t, api+"/same.txt", "api")
	testutil.Git(t, api, "add", "same.txt")
	testutil.Git(t, api, "commit", "-m", "api same")
	testutil.WriteFile(t, fwt+"/same.txt", "parent")
	testutil.Git(t, fwt, "add", "same.txt")
	testutil.Git(t, fwt, "commit", "-m", "parent same")
	tip := testutil.Git(t, repo, "rev-parse", "work/regular/login/api")

	Run(t, api, "work", "finish", "1/api").MustFail(t)
	if got := testutil.Git(t, repo, "rev-parse", "work/regular/login/api"); got != tip {
		t.Error("the copy must be unchanged after a conflict")
	}
	if out := testutil.Git(t, api, "status", "--porcelain"); out != "" {
		t.Errorf("merge must be aborted, status:\n%s", out)
	}
}

func TestWorkFinishRebasesDivergedCopy(t *testing.T) {
	repo := flowRepo(t)
	startRegular(t, repo, "login")
	fwt := worktreeDir(repo, "regular/login")
	Run(t, repo, "work", "start", "-P", "1", "api").MustSucceed(t)
	api := worktreeDir(repo, "work/regular/login/api")
	commitFile(t, api, "api.txt")
	commitFile(t, fwt, "on-feature.txt")

	res := Run(t, api, "work", "finish", "1/api").MustSucceed(t)
	if !strings.Contains(res.Stdout+res.Stderr, "was rebased onto") {
		t.Errorf("summary should say rebased:\n%s%s", res.Stdout, res.Stderr)
	}
	if out := testutil.Git(t, repo, "log", "--merges", "--oneline", "regular/login"); out != "" {
		t.Errorf("diverged copy must be rebased, found merges:\n%s", out)
	}
	if !exists(fwt+"/api.txt") || !exists(fwt+"/on-feature.txt") {
		t.Error("parent should have both commits")
	}
}

func TestWorkFinishRefusesDirtyCopyBeforeMerging(t *testing.T) {
	repo := flowRepo(t)
	startRegular(t, repo, "login")
	fwt := worktreeDir(repo, "regular/login")
	Run(t, repo, "work", "start", "-P", "1", "api").MustSucceed(t)
	api := worktreeDir(repo, "work/regular/login/api")
	commitFile(t, api, "api.txt")
	testutil.WriteFile(t, api+"/api.txt", "dirty")

	Run(t, api, "work", "finish", "1/api").MustFail(t)
	if exists(fwt + "/api.txt") {
		t.Error("the parent must not be touched when the copy is dirty")
	}
	if !strings.Contains(branches(t, repo), "work/regular/login/api") {
		t.Error("the copy must survive a refused finish")
	}
}

func TestWorkStartNeedsAParent(t *testing.T) {
	repo := flowRepo(t)
	if res := Run(t, repo, "work", "start", "x").MustFail(t); !strings.Contains(res.Stderr, "no parent given") {
		t.Errorf("stderr = %q", res.Stderr)
	}
	startRegular(t, repo, "a")
	Run(t, repo, "task", "add", "Later").MustSucceed(t) // task 2, no branch
	for arg, want := range map[string]string{
		"regular/a": "not a task number",
		"9":         "no task #9",
		"2":         "task #2 has no branch yet; start it first",
	} {
		if res := Run(t, repo, "work", "start", "-P", arg, "x").MustFail(t); !strings.Contains(res.Stderr, want) {
			t.Errorf("-P %s: stderr = %q, want %q", arg, res.Stderr, want)
		}
	}
	if res := Run(t, repo, "work", "start", "-P", "1", "x/y").MustFail(t); !strings.Contains(res.Stderr, "must not contain '/'") {
		t.Errorf("stderr = %q", res.Stderr)
	}
}

func TestWorkStartRefusesParentWithoutTask(t *testing.T) {
	repo := flowRepo(t)
	testutil.Git(t, repo, "branch", "regular/raw", "develop") // plain git: no card
	wt := filepath.Join(t.TempDir(), "raw")
	testutil.Git(t, repo, "worktree", "add", wt, "regular/raw")
	res := Run(t, wt, "work", "start", "x").MustFail(t)
	if !strings.Contains(res.Stderr, "'regular/raw' has no task; run `flowtree task sync` first") {
		t.Errorf("stderr = %q", res.Stderr)
	}
	if strings.Contains(branches(t, repo), "work/") {
		t.Errorf("nothing should have been created:\n%s", branches(t, repo))
	}
}

func TestWorkByTaskAndSubtask(t *testing.T) {
	repo := flowRepo(t)
	startTask(t, repo, "hotfix", "1.0.1") // task 1
	startRegular(t, repo, "a")            // task 2
	Run(t, repo, "work", "start", "-P", "#1", "fix").MustSucceed(t)
	Run(t, repo, "work", "start", "-P", "2", "fix").MustSucceed(t)
	hwt := worktreeDir(repo, "hotfix/1.0.1")
	commitFile(t, worktreeDir(repo, "work/hotfix/1.0.1/fix"), "fix.txt")

	for _, arg := range []string{"fix", "1", "9/fix", "1/nope"} {
		if res := Run(t, repo, "work", "finish", arg).MustFail(t); res.Stderr == "" {
			t.Errorf("finish %s should be refused", arg)
		}
	}
	if res := Run(t, repo, "work", "finish").MustFail(t); !strings.Contains(res.Stderr, "accepts 1 arg") {
		t.Errorf("the argument is required; stderr = %q", res.Stderr)
	}
	if out := Run(t, repo, "work", "checkout", "2/fix").MustSucceed(t).Stdout; !strings.Contains(out, "work/regular/a/fix") {
		t.Errorf("checkout printed %q", out)
	}
	Run(t, hwt, "work", "finish", "1/fix").MustSucceed(t)
	if !exists(hwt + "/fix.txt") {
		t.Error("the hotfix should have the subtask's commit")
	}
	Run(t, repo, "work", "delete", "-f", "2/fix").MustSucceed(t)
	if strings.Contains(branches(t, repo), "work/") {
		t.Errorf("work branches should be gone:\n%s", branches(t, repo))
	}
	if res := Run(t, repo, "work", "publish", "1/fix").MustFail(t); !strings.Contains(res.Stderr, "unknown command") {
		t.Errorf("work branches are local only; stderr = %q", res.Stderr)
	}
}
