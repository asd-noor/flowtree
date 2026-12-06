package commands

import (
	"strings"
	"testing"
)

func TestWorkCopyWording(t *testing.T) {
	repo := flowRepo(t)
	d, out, _ := testDeps(t, repo, nil)
	must := func(args ...string) string {
		t.Helper()
		out.Reset()
		if err := run(t, d, args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return out.String()
	}
	must("task", "add", "Login")
	must("task", "start", "1", "login")

	start := must("work", "start", "-P", "1", "api")
	if !strings.Contains(start, "A new work copy of 'regular/login' was created at '") || !strings.Contains(start, "flowtree work finish 1/api") {
		t.Errorf("start summary: %q", start)
	}
	if strings.Contains(start, "'work/") {
		t.Errorf("start summary names the work branch: %q", start)
	}

	copyDir := wtPath(repo, "work/regular/login/api")
	list := must("work", "list")
	if !strings.Contains(list, "1/api") || !strings.Contains(list, copyDir) || strings.Contains(list, "'work/") {
		t.Errorf("list = %q", list)
	}
	if verbose := must("work", "list", "-v"); !strings.Contains(verbose, "work/regular/login/api") || !strings.Contains(verbose, copyDir) {
		t.Errorf("list -v = %q", verbose)
	}

	finish := must("work", "finish", "1/api")
	if !strings.Contains(finish, "The work copy '1/api' was rebased onto 'regular/login'") || strings.Contains(finish, "'work/") {
		t.Errorf("finish summary: %q", finish)
	}
	if empty := must("work", "list"); !strings.Contains(empty, "No work copies exist.") {
		t.Errorf("empty list = %q", empty)
	}
}
