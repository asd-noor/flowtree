package commands

import (
	"strings"
	"testing"

	"flowtree/internal/testutil"
)

// startedTask is a repo with task #1 started as regular/login: a branch without any worktree.
func startedTask(t *testing.T) (string, Deps, func() string) {
	t.Helper()
	repo := flowRepo(t)
	d, out, _ := testDeps(t, repo, nil)
	for _, args := range [][]string{{"task", "add", "Login"}, {"task", "start", "1", "login"}} {
		if err := run(t, d, args...); err != nil {
			t.Fatal(err)
		}
	}
	out.Reset()
	return repo, d, func() string { s := strings.TrimSpace(out.String()); out.Reset(); return s }
}

func startCopyOf(t *testing.T, d Deps, name string) {
	t.Helper()
	if err := run(t, d, "work", "start", "-P", "1", name); err != nil {
		t.Fatal(err)
	}
}

func TestTaskCheckoutNoCopy(t *testing.T) {
	repo, d, printed := startedTask(t)
	copyDir := wtPath(repo, "work/regular/login/api")

	err := run(t, d, "task", "checkout", "1")
	if err == nil || !strings.Contains(err.Error(), "work start -P 1") || !strings.Contains(err.Error(), "-W") {
		t.Errorf("no terminal: %v", err)
	}

	if err := run(t, tty(d, "api\n", &pickerFake{}), "task", "checkout", "1"); err != nil || printed() != copyDir {
		t.Errorf("terminal: asks for the name and creates the copy: %v", err)
	}
	if !strings.Contains(branchList(t, repo), "work/regular/login/api") {
		t.Error("copy not created")
	}

	startedOther := wtPath(repo, "work/regular/login/ui")
	if err := run(t, d, "task", "checkout", "-W", "ui", "1"); err != nil || printed() != startedOther {
		t.Errorf("-W creates: %v", err)
	}
	if err := run(t, d, "task", "checkout", "-W", "ui", "1"); err != nil || printed() != startedOther {
		t.Errorf("-W with an existing copy goes there: %v", err)
	}
}

func TestTaskCheckoutEmptyNameOnTerminal(t *testing.T) {
	_, d, _ := startedTask(t)
	if err := run(t, tty(d, "\n", &pickerFake{}), "task", "checkout", "1"); err == nil || !strings.Contains(err.Error(), "no work copy name") {
		t.Errorf("err = %v", err)
	}
}

func TestTaskCheckoutOnlyCopyNeedsNoTerminal(t *testing.T) {
	repo, d, printed := startedTask(t)
	startCopyOf(t, d, "api")
	printed()
	if err := run(t, d, "task", "checkout", "1"); err != nil || printed() != wtPath(repo, "work/regular/login/api") {
		t.Errorf("err = %v", err)
	}
}

func TestTaskCheckoutSeveralCopies(t *testing.T) {
	repo, d, printed := startedTask(t)
	startCopyOf(t, d, "api")
	startCopyOf(t, d, "ui")
	printed()

	err := run(t, d, "task", "checkout", "1")
	if err == nil || !strings.Contains(err.Error(), "work/regular/login/api") || !strings.Contains(err.Error(), "work/regular/login/ui") {
		t.Errorf("no terminal should list the copies: %v", err)
	}

	p := &pickerFake{answer: "work/regular/login/ui"}
	if err := run(t, tty(d, "", p), "task", "checkout", "1"); err != nil || printed() != wtPath(repo, "work/regular/login/ui") {
		t.Errorf("picked: %v", err)
	}
	if got := strings.Join(p.keys(), " "); got != "work/regular/login/api work/regular/login/ui" {
		t.Errorf("rows %q", got)
	}
}

func TestTaskCheckoutBranchWorktreeWinsOverCopies(t *testing.T) {
	repo, d, printed := startedTask(t)
	startCopyOf(t, d, "api")
	startCopyOf(t, d, "ui")
	addWorktree(t, repo, "regular/login")
	printed()
	p := &pickerFake{answer: "never"}
	if err := run(t, tty(d, "", p), "task", "checkout", "1"); err != nil || printed() != wtPath(repo, "regular/login") || p.calls != 0 {
		t.Errorf("err = %v, picker calls %d", err, p.calls)
	}
}

func TestTaskCheckoutRefusesSlashInCopyName(t *testing.T) {
	_, d, _ := startedTask(t)
	if err := run(t, d, "task", "checkout", "-W", "a/b", "1"); err == nil || !strings.Contains(err.Error(), "must not contain '/'") {
		t.Errorf("err = %v", err)
	}
}

func TestSwitchRowOfBranchWithoutTaskKeepsWorktreeHint(t *testing.T) {
	repo := flowRepo(t)
	testutil.Git(t, repo, "branch", "regular/raw", "develop")
	d, _, _ := testDeps(t, repo, nil)
	p := &pickerFake{answer: "regular/raw"}
	err := run(t, tty(d, "", p), "switch")
	if err == nil || !strings.Contains(err.Error(), "-w DIR") {
		t.Errorf("err = %v", err)
	}
	var label string
	for _, r := range p.rows {
		if r.Key == "regular/raw" {
			label = r.Label
		}
	}
	if !strings.Contains(label, "-w DIR") || strings.Contains(label, "work copy") {
		t.Errorf("label %q", label)
	}
}

func TestTaskCheckoutFlagsExclude(t *testing.T) {
	_, d, _ := startedTask(t)
	if err := run(t, d, "task", "checkout", "-w", "x", "-W", "y", "1"); err == nil {
		t.Error("-w and -W together must be refused")
	}
}

func TestSwitchToTaskGoesToItsCopy(t *testing.T) {
	repo, d, printed := startedTask(t)

	// no copy: refused without a terminal, a name is asked on one
	if err := run(t, d, "switch", "regular/login"); err == nil || !strings.Contains(err.Error(), "work start -P 1") {
		t.Errorf("no terminal: %v", err)
	}
	p := &pickerFake{}
	if err := run(t, tty(d, "api\n", p), "switch", "regular/login"); err != nil || printed() != wtPath(repo, "work/regular/login/api") {
		t.Fatalf("terminal: %v", err)
	}

	// the copy is listed, and the branch still has no worktree of its own
	p = &pickerFake{answer: "work/regular/login/api"}
	if err := run(t, tty(d, "", p), "switch"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(p.keys(), " "); !strings.Contains(got, "work/regular/login/api") || !strings.Contains(got, "regular/login") {
		t.Errorf("rows %q", got)
	}
	if strings.Contains(testutil.Git(t, repo, "worktree", "list"), "worktrees/regular/login ") {
		t.Error("switch made a worktree for the regular branch")
	}
}
