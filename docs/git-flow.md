# The branch model

flowtree implements git-flow (AVH edition semantics) with one change: branches carry history, and you edit in work
copies, separate git worktrees, so you `cd` between them instead of switching branches in one checkout.

## Branches

| Kind | Prefix | Starts from | `finish` merges into | Worktree |
|------|--------|-------------|----------------------|----------|
| production | `master` (or `main`) | | | the main checkout |
| integration | `develop` | | | the main checkout |
| `regular` | `regular/` | develop | develop | none; `-w DIR` for reading, building, running |
| `release` | `release/` | develop | master (tagged), then the tag into develop | the main checkout, or `-w DIR` |
| `hotfix` | `hotfix/` | master | master (tagged), then the tag into develop | none; `-w DIR` for reading, building, running |
| `work` | `work/<parent>/` | its parent (a regular or hotfix branch) | the parent: brought up to date, then fast-forwarded | its own, under `<baseDir>`; never pushed |

Names and prefixes are settings (`flowtree init --flow`, see [configuration.md](configuration.md)). `regular`
replaces git-flow's `feature`, `bugfix` and `support`; it carries any sprint work, bug fixes included.

Regular and hotfix branches are the branches of board tasks: a task has a type (`regular` or `hotfix`), and
`task start <n> <name|version>` starts the branch of its type. Releases have no task. The key of the prefix is
`flowtree.regularprefix`.

## Branches and copies

Branches carry history, copies are for editing.

- `task start` creates the branch and no worktree. `-w DIR` (on `start`, `track` and `checkout`) gives a regular or
  hotfix branch a worktree at DIR, where you can read, build and run it, and run `task pull` and `task rebase`.
- You edit and commit in a **work copy** (below). A `regular/*` or `hotfix/*` branch takes no direct commits, not even
  in its `-w` worktree: changes reach it only through `work finish`.
- `develop` and `release/*` take trivial commits only: a CHANGELOG entry, a version bump. They are made in the main
  checkout or in the release's `-w` worktree.

These are rules of the workflow. flowtree does not block a commit made another way.

## The main-checkout rule

The main checkout (the directory you cloned into) rests on `develop`. It only ever holds `master`, `develop` or the
open release: `release start` without `-w` switches it to the new release (it must be clean), and finishing or
deleting the release puts it back on `develop`. `release start -w DIR` leaves it alone and gives the release a
worktree at DIR. Only work copies get a worktree under `<baseDir>`, at `<baseDir>/<branch>`.

## Work copies

A regular or hotfix branch belongs to a task; a work copy (the `work` branch kind) is a subtask of one, so several
people or agents can work on a task in parallel. Its name carries its parent: `work/regular/login/api` belongs to
`regular/login`.

- `work start [-P <n>] <sub>`: the parent is the branch of task `-P` (`12` or `#12`), else the regular or hotfix
  branch whose worktree you are in (or the parent of the work branch you are in), else, on a terminal, a picker of
  tasks with an open branch. The parent must have a task (`flowtree task sync` adds one). The copy starts from the
  parent's tip, in a worktree at `<baseDir>/work/<parent>/<sub>`. Names must not contain `/`.
- `task checkout <n> -W <sub>` goes to that copy and creates it first when it does not exist (the same as
  `work start -P <n> <sub>`). Without `-W`, a task whose branch has no worktree goes to its only copy; with several
  it asks on a terminal, else lists them; with none it asks for a name on a terminal, else is an error. `switch` on
  such a branch does the same.
- `work list` shows each copy as `<n>/<sub>` with its directory (`-` when it has none); `-v` adds its branch.
- `work finish <n>/<sub>`: when the parent is already an ancestor of the copy (including after the copy merged
  develop) it only fast-forwards, keeping the history as is; otherwise it first brings the copy up to its parent
  inside its worktree: a copy that holds any merge commit not already in the parent gets the parent merged in
  (history kept, no duplicated commits), a linear copy is rebased onto it. A conflict aborts the merge or rebase and
  changes nothing. Both the copy and the parent's worktree (if it has one) must have no uncommitted changes. The
  parent is then fast-forwarded (in its worktree, or in a throwaway worktree), and the copy's worktree and branch are
  removed.
- Copies are local: there is no `work publish`, `track` or `pull`.
- `work finish`, `checkout` and `delete` take `<n>/<sub>`: task number and subtask name (`12/api`), resolved to
  `work/<task 12's branch>/api`.
- `task finish`, `task delete` and `task rebase` refuse while the branch has open copies: finish or delete them first.

**Conflicts with develop** (master for a hotfix) are resolved in a copy: run `git merge develop` (or `master`) inside
it, fix the conflicts, commit, then `work finish`. The copy then holds a merge commit, so `work finish` merges its
parent in (no rebase) and fast-forwards. The branch merges into develop cleanly when you `task finish`.

**A branch checked out by hand in the main checkout** does not count as its worktree. `task rebase` and `task pull`
refuse and name `-w DIR`. `task checkout -w DIR` moves the main checkout back (master for a hotfix, else develop; it
must be clean) and gives the branch a worktree at DIR, and says so on stderr. `task checkout` and `switch` without
`-w` go to a work copy, as above.

### Without a worktree

Some commands work on a regular branch that has no worktree: `task pull` fetches and fast-forwards the branch ref
(it says so when the branch is ahead, and refuses when it has diverged); `task publish` pushes it, and again later
as long as it is a fast-forward of the remote branch; `task diff`, `review` and `finish` need none. `task rebase` needs a
worktree (`-w DIR`) and refuses while copies are open.

## Lifecycle

```
flowtree init --flow                 # once per clone: settings, master + develop

flowtree task add "Login"            # task #1, type regular
flowtree task start 1 login          # regular/login from develop: the branch only
flowtree task checkout 1 -W api      # work copy work/regular/login/api, in <baseDir>/work/regular/login/api
# edit and commit in the copy
flowtree work finish 1/api           # copy brought up to the branch, branch fast-forwarded, copy removed
flowtree task finish 1               # merge commit into develop, delete the branch

flowtree release start 1.2.0         # release/1.2.0 from develop, checked out in the main checkout
# trivial commits (version bump, CHANGELOG) in the main checkout
flowtree release finish -m "1.2.0"   # merge to master, tag, merge the tag into develop, main checkout back on develop

flowtree task add --type hotfix "Crash"   # task #2
flowtree task start 2 1.2.1          # hotfix/1.2.1 from master: the branch only; edit in a work copy as above
flowtree task finish -p 2            # like release finish, then push develop, master and the tag
```

## `finish`

**Regular**

1. fetch, when the remote exists;
2. if develop or its remote copy already contains the branch (a pull request merged on the forge), skip the
   merge; otherwise refuse if develop is behind or has diverged from the remote, then merge into develop with
   `--no-ff` (always a merge commit; the branch is never rebased);
3. clean up (below);
4. optional `--push` of develop.

**Release and hotfix**

1. optional fetch; refuse if master or develop is behind or has diverged; refuse if the tag already exists;
2. merge into master with `--no-ff` (`--ff-master` for releases fast-forwards, `-S` squashes);
3. tag master: annotated, `-s`/`-u` sign it, `-m`/`-f` set the message, `-n` skips the tag, `-T` renames it.
   With no message and a terminal, git opens your editor; without a terminal a default message is used;
4. merge the **tag** into develop (`-b` skips this; with `-n` it merges master);
5. clean up; optional `-p` push of develop, master and the tag.

**Clean up** removes the worktree (if the branch has one), the local branch and the branch on the remote. `-k` keeps
both branches (a worktree is still removed; `checkout -w DIR` makes a new one); `--keeplocal` and `--keepremote`
keep one; `-D` removes a worktree that has untracked files. For a branch that rests in the main checkout (a release, or a
topic branch checked out by hand) the main checkout goes back to develop instead.

### Safety properties

- `finish` merges inside the worktree that already has the target branch checked out, or in a throwaway
  worktree that is always removed afterwards. That worktree is often the main checkout (it rests on develop): it
  must have no uncommitted changes to tracked files, and the merge does update its files. What `finish` does not
  do is switch the branch of the directory you ran it from: the exceptions are that finishing a topic branch
  that was checked out by hand in the main checkout returns the main checkout to develop, and that
  finishing from inside a worktree removes that worktree (your shell is sent to the main checkout).
- A conflicting merge is aborted and nothing changes, instead of being left half done. Resolve it in a work copy
  (`git merge develop`, then `work finish`) and run `finish` again.
- `finish` is **resumable**. If the back-merge into develop conflicts after master was merged and tagged, merge
  the tag into develop by hand, then run `finish` again: it sees that the branch is already merged and tagged
  (master is exactly the tagged commit), prints "Resuming...", skips the merge, the tag and an already-done
  back-merge, and finishes the cleanup.
- `start` refuses if a release or hotfix is already open (only one of the two at a time: a hotfix fixes a shipped
  release, so they never overlap), if the tag exists, if the branch exists locally, or if
  it exists on the remote (use `task track`).
- `start` of a release without `-w` needs a clean main checkout.
- Finishing and starting refuse when master or develop is behind or has diverged from the remote.

## Names

`task` commands take the task number (`12` or `#12`): `task start` also the branch name without its prefix, a
version for a hotfix. `review`, `diff`, `publish`, `rebase` and `pull` may omit the number inside the task's worktree
(or a work worktree of it); `checkout`, `finish` and `delete` always need it. `work` commands take `<n>/<sub>`.
`release` commands take the version without its prefix; with none they use the release of the worktree you are in,
and outside it, on a terminal, `finish` and `checkout` open a picker.

## Differences from git-flow

- `task start` and `task track` create only the branch; you edit in work copies, which are worktrees, so no checkout
  is ever switched. A release takes over the main checkout unless it is given `-w DIR`.
- `regular/*` and `hotfix/*` take no direct commits; `develop` and `release/*` only trivial ones.
- A release and a hotfix cannot be open at the same time.
- `bugfix` and `support` are folded into `regular`, so support-style branches start from develop, not master.
- A conflicting merge is aborted rather than left in progress.
- While a release is open, `task finish` of a regular task still merges into develop, through a throwaway
  worktree; a hotfix task's finish back-merges into develop only, as AVH does.
- Settings live in the `flowtree` section of git config (`flowtree config`), hooks in a file inside `.git/`.

## Known limits

- While a release rests in the main checkout, `develop` has no worktree: make develop commits (a CHANGELOG entry)
  before `release start`, or give the release `-w DIR`.
- The commit rules are conventions; flowtree does not enforce them.
- Signed tags (`-s`, `-u`) are untested.
- With no `-m` on a terminal, git opens your editor for the tag message; that path is untested.
- Only one remote is used (the `remote` setting, default `origin`).
