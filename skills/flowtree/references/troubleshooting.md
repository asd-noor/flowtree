# flowtree troubleshooting

Messages are printed as `Error: <message>` on stderr; the first letter is lowercase.

| Message | Meaning | Fix |
|---------|---------|-----|
| `flow is not set up in this repository; run 'flowtree init --flow'` | `flowtree.master` / `flowtree.develop` are not set in git config. | `flowtree init --flow -d` (confirm with the user if the repo already has branches). |
| `could not merge 'X' into 'Y': ...` followed by `Nothing was changed.` | The merge was aborted. Git's own message says why. | Conflicts: in a work copy (`task checkout <n> -W <sub>`) `git merge Y`, resolve, commit, `work finish <n>/<sub>`, re-run `task finish`. "untracked working tree files would be overwritten": move or delete those files in Y's worktree, re-run. |
| `working tree '<path>' contains unstaged or uncommitted changes. Aborting` | The work copy, the branch's worktree, or the worktree holding the target branch (`develop`/`master`, often the main checkout), has tracked changes. | Commit or stash there, re-run. Untracked files do not count. |
| `there is an existing release branch 'X'; finish that one first` (also hotfix, from `task start`) | Only one of each may be open. | Finish or `delete` the open one (ask the user which). |
| `tag 'X' already exists; pick another name` | Version already tagged. | Choose another version, or `-T <name>` on `release finish` (`--tagname` on `task finish`). |
| `branch 'X' is behind 'origin/X'` | A long-lived branch is behind the remote. | Update it first: `git -C <worktree-of-X> pull --ff-only` (or `git fetch origin X:X` if it is not checked out anywhere). |
| `branches 'X' and 'origin/X' have diverged` | Local and remote history differ. | Stop and ask the user; do not force anything. |
| `unknown setting 'flowtree.x' (known: ...)` | A `flowtree.*` key in some git config scope is misspelled or does not exist. | Remove it: `git config --unset flowtree.x` (add `--global` if it is in the global config). |
| `branch 'X' already exists; pick another name` / `... already exists on origin; use 'flowtree task track <n> <branch>'` | The name is taken locally or on the remote. | Pick another name, or `task track` / `release track` the remote one. |
| `Warning: could not remove worktree ... Branch 'X' kept` | The worktree has untracked/ignored files. | Inspect them; if disposable, re-run `finish -D`, or `git worktree remove --force <path>` then `git branch -D <branch>`. |
| `Warning: could not delete 'X' from origin` | The remote refused (protected branch, no permission). | Informational; the local finish succeeded. |
| `cannot remove 'X': you are inside it` | cwd is in the worktree to remove. | `cd` to the main worktree first. |
| `you are inside the worktree of 'X'` (relocate) | cwd is in a worktree that would move. | Run from the main checkout. |
| `branch 'X' has not been merged into 'develop'` (delete) | Unmerged work. | Confirm with the user, then `delete -f`. |
| `no terminal: pass a name` | The command wanted the picker. | Pass a name that matches exactly one row (or use `task checkout <n> -W <sub>`). |
| `'X' has no worktree; read, build or run it in a worktree you choose: ...` (also `'X' is checked out in the main checkout ...`) | A regular, hotfix or release branch has no worktree and the command needs one (`task rebase`, `release checkout`). | Give it one with the `-w DIR` command in the message. Edit in a work copy instead, never in that worktree. |
| `task #N has several work copies; pick one with -W <name>` / `task #N has no work copy; make one with -W <name> ...` | `task checkout` or `switch` needed a copy and there is no terminal to choose or ask. | `task checkout <n> -W <sub>` (creates the copy when missing). |
| `cannot rebase 'X' while work copies of it are open` / `'X' still has open work branches` | `task rebase`, `task finish` or `task delete` with copies open. | `work finish <n>/<sub>` or `work delete <n>/<sub>` each copy first (`work list`). |
| `could not rebase` / `could not merge '...' into 'work/...'` (from `work finish`) | The copy conflicts with its parent. The rebase or merge was aborted; nothing changed. | In the copy's directory: `git merge <parent>` (or `git rebase <parent>`), resolve, commit, re-run `work finish`. |
| `'X' and 'origin/X' have diverged; merge or rebase in a worktree` (`task pull`) | The branch has no worktree and its remote copy is not a fast-forward. | Ask the user; do not force anything. |

## Partial finish

If `release finish` / `task finish` of a hotfix reports a conflict while merging the **tag into develop**, `master` is
already merged and tagged. Merge the tag into `develop` by hand in a worktree that has `develop` checked out
(for example `git worktree add <tmp> develop && git -C <tmp> merge <tag>`), remove that temporary worktree, then
run the same `finish` command again: it prints "Resuming...", skips the merge and the tag, and cleans up.

## Checking state

```sh
flowtree config           # settings and where they come from
flowtree task list           # tasks with their branches; release list -v for releases
flowtree list             # worktrees
git worktree list         # ground truth for where worktrees are
git branch --list 'regular/*' 'release/*' 'hotfix/*'
```
flowtree always asks git where a worktree is, so worktrees outside the configured directory still work.
