# The branch model

flowtree implements git-flow (AVH edition semantics) with one change: topic branches live in their own git
worktrees, so you `cd` between them instead of switching branches in one checkout.

## Branches

| Kind | Prefix | Starts from | `finish` merges into | Lives in |
|------|--------|-------------|----------------------|----------|
| production | `master` (or `main`) | | | the main checkout |
| integration | `develop` | | | the main checkout |
| `regular` | `regular/` | develop | develop | its own worktree |
| `release` | `release/` | develop | master (tagged), then the tag into develop | its own worktree |
| `hotfix` | `hotfix/` | master | master (tagged), then the tag into develop | its own worktree |
| `work` | `work/<parent>/` | its parent (a regular or hotfix branch) | the parent: rebased, then fast-forwarded | its own worktree, never pushed |

Names and prefixes are settings (`flowtree init --flow`, see [configuration.md](configuration.md)). `regular`
replaces git-flow's `feature`, `bugfix` and `support`; it carries any sprint work, bug fixes included.

Regular and hotfix branches are the branches of board tasks: a task has a type (`regular` or `hotfix`), and
`task start <n> <name|version>` starts the branch of its type. Releases have no task. The key of the prefix is
`flowtree.regularprefix`.

## The main-checkout rule

The main checkout (the directory you cloned into) rests on `develop`. It only ever holds `master` or
`develop`. `regular/*`, `release/*`, `hotfix/*` and `work/*` branches each get a worktree at `<baseDir>/<branch>`.

## Work branches

A regular or hotfix branch belongs to a task; a work branch is a subtask of one, so several people or agents can work on a task
in parallel. Its name carries its parent: `work/regular/login/api` belongs to `regular/login`.

- `work start [-P <n>] <sub>`: the parent is the branch of task `-P` (`12` or `#12`), else the regular or hotfix
  branch whose worktree you are in (or the parent of the work branch you are in), else, on a terminal, a picker of
  tasks with an open branch. The parent must have a task (`flowtree task sync` adds one). The branch starts from the
  parent's tip. Names must not contain `/`.
- `work finish <n>/<sub>`: when the parent is already an ancestor of the work branch (including after the copy merged
  develop) it only fast-forwards, keeping the history as is; otherwise it first brings the work branch up to its parent
  inside its worktree: a copy that holds any merge commit not already in the parent gets the parent merged in
  (history kept, no duplicated commits), a linear copy is rebased onto it. A conflict aborts the merge or rebase and
  changes nothing. The parent is then fast-forwarded (in the parent's worktree, which must have no uncommitted changes, or in a
  throwaway worktree), and the work worktree and branch are removed.
- Work branches are local: there is no `work publish`, `track` or `pull`.
- `work finish`, `checkout` and `delete` take `<n>/<sub>`: task number and subtask name (`12/api`), resolved to
  `work/<task 12's branch>/api`.
- `task finish` and `task delete` refuse while the branch has open work branches.

If you check a topic branch out in the main checkout by hand, the commands that need its worktree
(`task checkout`, `switch`, `task rebase`, `task pull`) move the main checkout back (master for hotfix, else develop; it
must be clean), give the branch a worktree and say so on stderr.

## Lifecycle

```
flowtree init --flow                 # once per clone: settings, master + develop

flowtree task add "Login"            # task #1, type regular
flowtree task start 1 login          # regular/login from develop, in <baseDir>/regular/login
flowtree task finish 1               # merge commit into develop, remove worktree and branch

flowtree release start 1.2.0         # release/1.2.0 from develop, in its own worktree
flowtree release finish -m "1.2.0"   # merge to master, tag, merge the tag into develop

flowtree task add --type hotfix "Crash"   # task #2
flowtree task start 2 1.2.1          # hotfix/1.2.1 from master, in its own worktree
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

**Clean up** removes the worktree, the local branch and the branch on the remote. `-k` keeps both branches
(the worktree is still removed and `checkout` recreates it); `--keeplocal` and `--keepremote` keep one;
`-D` removes a worktree that has untracked files. A topic branch checked out by hand in the main checkout is not
removed: the main checkout goes back to develop.

### Safety properties

- `finish` merges inside the worktree that already has the target branch checked out, or in a throwaway
  worktree that is always removed afterwards. That worktree is often the main checkout (it rests on develop): it
  must have no uncommitted changes to tracked files, and the merge does update its files. What `finish` does not
  do is switch the branch of the directory you ran it from: the exceptions are that finishing a topic branch
  that was checked out by hand in the main checkout returns the main checkout to develop, and that
  finishing from inside a topic worktree removes that worktree (your shell is sent to the main checkout).
- A conflicting merge is aborted and nothing changes, instead of being left half done. Resolve it on the topic
  branch (`git merge develop`) and run `finish` again.
- `finish` is **resumable**. If the back-merge into develop conflicts after master was merged and tagged, merge
  the tag into develop by hand, then run `finish` again: it sees that the branch is already merged and tagged
  (master is exactly the tagged commit), prints "Resuming...", skips the merge, the tag and an already-done
  back-merge, and finishes the cleanup.
- `start` refuses if a release or hotfix is already open (only one of the two at a time: a hotfix fixes a shipped
  release, so they never overlap), if the tag exists, if the branch exists locally, or if
  it exists on the remote (use `task track`).
- Finishing and starting refuse when master or develop is behind or has diverged from the remote.

## Names

`task` commands take the task number (`12` or `#12`): `task start` also the branch name without its prefix, a
version for a hotfix. `review`, `diff`, `publish`, `rebase` and `pull` may omit the number inside the task's worktree
(or a work worktree of it); `checkout`, `finish` and `delete` always need it. `work` commands take `<n>/<sub>`.
`release` commands take the version without its prefix; with none they use the release of the worktree you are in,
and outside it, on a terminal, `finish` and `checkout` open a picker.

## Differences from git-flow

- `start`, `track` and `checkout` create a worktree instead of switching your checkout.
- A release and a hotfix cannot be open at the same time.
- `bugfix` and `support` are folded into `regular`, so support-style branches start from develop, not master.
- A conflicting merge is aborted rather than left in progress.
- While a release is open, `task finish` of a regular task still merges into develop, through a throwaway
  worktree; a hotfix task's finish back-merges into develop only, as AVH does.
- Settings live in the `flowtree` section of git config (`flowtree config`), hooks in a file inside `.git/`.

## Known limits

- Signed tags (`-s`, `-u`) are untested.
- With no `-m` on a terminal, git opens your editor for the tag message; that path is untested.
- Only one remote is used (the `remote` setting, default `origin`).
