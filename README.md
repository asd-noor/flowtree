# flowtree

Git worktrees plus an opinionated git-flow. One binary:

- **A worktree manager** in the spirit of [wtp](https://github.com/satococoa/wtp): `add`, `list`, `remove`,
  `print-dir`, `exec`, post-create hooks, shell integration.
- **git-flow where branches carry history and work copies are for editing**: `flowtree task|release|work …`.
  Branching and merge behaviour follow `git flow` (AVH edition); the difference is that you edit in separate
  worktrees (work copies) instead of switching branches.

| flowtree | git-flow | branches from | merges into | you work in |
|----------|----------|---------------|-------------|-------------|
| `regular` | feature/bugfix/support | develop | develop (merge commit) | a work copy |
| `release` | release | develop | master (tagged), the tag back into develop | the main checkout, or a `-w DIR` worktree |
| `hotfix`  | hotfix  | master  | master (tagged), the tag back into develop | a work copy |
| `work`    | (none) | its parent regular or hotfix | the parent (rebased or merged, fast-forward) | its own worktree, local only |

Regular and hotfix branches belong to board tasks (a task has a type, regular or hotfix, and `task start` starts the
branch of its type); `release` branches have no task.

**Branches carry history, copies are for editing.**

- `task start` makes the branch and nothing else: no worktree. `-w DIR` gives it one, for reading, building and
  running. `task checkout <n> -w DIR` does the same later.
- You edit in a **work copy**: `task checkout 12 -W api` (or `work start -P 12 api`) makes the branch
  `work/<parent>/<name>` (`work/regular/login/api`) from the task's tip, in its own worktree at
  `<baseDir>/work/regular/login/api`. Work commands name a copy as `<n>/<sub>` (`work finish 12/api`). Several
  copies of one task can be open at once; they are local and never pushed. A task cannot finish while copies are open.
- `work finish` brings the copy up to its branch (a rebase, or a merge when the copy holds merge commits),
  fast-forwards the branch to it and removes the copy.
- A `regular/*` or `hotfix/*` branch takes no direct commits, not even in a `-w` worktree: changes reach it only
  through `work finish`.
- `develop` and `release/*` take trivial commits only (a CHANGELOG entry, a version bump), in the main checkout or
  in the release's `-w` worktree.
- A conflict with develop (master for a hotfix): run `git merge develop` (or `master`) inside a copy, then
  `work finish`.

The main checkout rests on `develop` and only ever holds `master`, `develop` or the open release. A release started
without `-w` takes the main checkout over (it must be clean) until it finishes, which puts it back on `develop`.

Documentation in [docs/](docs/): the [branch model](docs/git-flow.md), the
[command reference](docs/commands.md), [configuration](docs/configuration.md),
[shell integration](docs/shell-integration.md), [architecture](docs/architecture.md) and
[development](docs/development.md).

## Install

Clone the repository and install from it:

```sh
git clone <this repository> && cd flowtree
mise run install               # builds bin/flowtree (version from git describe), installs it to ~/.local/bin
# or, without mise:
go install ./cmd/flowtree      # installs into $GOBIN (or $GOPATH/bin); --version then reports "dev"
```

Then, in your shell rc:

```sh
eval "$(flowtree shell-init)"  # cd-ing commands + completion (bash, zsh, fish)
                               # completion only: flowtree completion <shell>, see docs/shell-integration.md
```

(The module is named plain `flowtree`, so `go install ...@latest` from a remote does not work.)

Requires `git` 2.17 or newer (see [Requirements](#requirements)). The shell function makes `start`, `checkout`, `switch` and `add` take you to the directory they name, and moves you
out of a worktree that `finish` or `remove` deleted.

## Requirements

`git` 2.17 or newer. Most of it works on any git that has worktrees; these are the features that set the floor:

| git | Needed for |
|-----|------------|
| 2.17 | `git worktree remove` and `move` (`remove`, `relocate`, every `finish`/`delete` cleanup) |
| 2.18 | `rebase --rebase-merges`, only for `task rebase -p` |
| 2.31 | `relocate` skips locked worktrees; on older git it stops with git's own error at the first locked one |

Settings are read without `git config --show-scope` (2.26), so they work on the same git versions.

## Quick start

```sh
flowtree init --flow               # store settings in git config, create master + develop; prompts (-d for defaults)

flowtree task add "Login"          # -> #1 (a hotfix task: `task add --type hotfix "Crash"`)
flowtree task start 1 login        # regular/login off develop: the branch only, no worktree
flowtree task checkout 1 -W api    # a work copy: work/regular/login/api in ../worktrees/work/regular/login/api
# ...commit in the copy...
flowtree work finish 1/api         # bring the copy up to the branch, fast-forward it, remove the copy
flowtree task finish 1             # merge commit into develop, delete the branch

flowtree release start 1.2.0       # release/1.2.0 off develop, checked out in the main checkout
# ...version bump, CHANGELOG: trivial commits there...
flowtree release finish -m "1.2.0" # merge to master, tag, merge the tag into develop, main checkout back on develop

flowtree task start 2 1.2.1        # hotfix task #2: hotfix/1.2.1 off master (edit in a work copy, as above)
flowtree task finish -p 2          # as release finish, then push develop, master and the tag

flowtree switch                    # pick where to go (built-in picker); `flowtree switch login` goes straight there
```

`--dry-run` on `start`, `finish` and `delete` prints the steps without running them.

## Commands

```
flowtree init [--flow] [-w DIR] [-f] [-d]
              [--master B] [--develop B] [-p regular/] [-r release/] [-x hotfix/] [--remote R]
flowtree add [-b NEW] [--exec CMD] [-q] <branch> [<commitish>]
flowtree config [<key> [<value>]] [--global] [--unset] | config hooks
flowtree list | remove [-f] [--with-branch] [--force-branch] <worktree>... | exec <worktree> -- CMD...
flowtree print-dir [<worktree>]    # prints a worktree's path; read-only (`@` = main)
flowtree switch [QUERY]            # changes your worktree; may move the main checkout or create a worktree
flowtree relocate [-n]
flowtree board                     # terminal kanban for people (needs a terminal)
flowtree shell-init [bash|zsh|fish] | completion <shell>
flowtree install-skill <dir>       # install the embedded agent skill into a skills directory

flowtree task    start [-F] [-w DIR] <n> <name|version> [<base>]
                 review [--undo] | diff | publish | rebase [-i] [-p] | pull   # [<n>]: default is the task of the worktree you are in
                 checkout [-w DIR | -W <sub>] <n> | finish [flags] <n> | delete [-f] [-r] <n> | track [-w DIR] <n> <remote branch>
flowtree work    list [-v] | start [-P <n>] <sub> | finish [flags] <n>/<sub> | checkout <n>/<sub> | delete [-f] <n>/<sub>
flowtree release list [-v] | start [-F] [-w DIR] <version> [<base>] | finish [flags] [<version>]
                 checkout [-w DIR] | track [-w DIR] | publish | delete
```

Run `flowtree <command> --help` for every flag. `release finish` with no version uses the release of the worktree you are in
(or, on a terminal, offers a picker); `task` commands take the task number, `work` commands `<n>/<sub>`.

- `task finish` of a regular task merges `--no-ff` into develop and never rebases; if a pull request already merged the branch,
  it only cleans up.
- `release finish` and `task finish` of a hotfix task merge `--no-ff` into master, creates an annotated tag (`-s`/`-u` sign it, `-m`/`-f`
  set the message, `-n` skips it, `-T` renames it), merges the **tag** into develop (`-b` skips that), and with
  `-p` pushes develop, master and the tag.
- `finish` merges inside the worktree that already has the target branch checked out (usually the main
  checkout, on develop; it must have no uncommitted changes), or in a throwaway worktree. That worktree's files
  do change, but the directory you run it from is never switched to another branch. A conflicting merge is
  aborted and nothing changes.
- `finish` is resumable: if the back-merge into develop conflicts after master was merged and tagged, resolve it
  by hand and run `finish` again; it continues from there.
- Finishing deletes the local branch, its worktree (if it has one) and the remote branch; `-k` keeps the branches
  (a worktree is still removed), `-D` removes a worktree with untracked files.
- `release start` and `task start` of a hotfix task refuse if a release or hotfix is already open (only one of them
  at a time), or the tag exists.

## Board

Each repository has a kanban of its own, stored in the git directory (shared by all worktrees, never pushed):

```sh
flowtree task add "Login page"         # -> #1, in todo
flowtree task list                     # #1    todo      Login page  [regular]
flowtree task show 1 | edit 1 | comment 1 "..." | backlog 1 | human 1
flowtree task sync                     # after branches were made or renamed with plain git
```

Columns follow git rather than manual moves: a task without a branch is in todo (or the backlog), with a branch it
is doing, and once its branch is merged into its target and deleted (`task finish` does both) it is done. `task start 1 login` starts the branch of task #1 and links it
(starting, reviewing and working never create tasks; `task sync` adds them for branches made with plain git),
`work start` adds subtasks, and `task review` moves the task to
review until the next commit. `flowtree board` shows the columns side by side in the terminal (enter for details,
`e` to edit, `c` to comment, live reload). See [docs/commands.md](docs/commands.md#board).

## Configuration

Settings live in **git config**, section `flowtree`: per repository (`.git/config`, never committed, so worktree
directories can differ between developers) or for every repository (`--global`). Nothing is added to the working
tree. Each clone runs `flowtree init` once.

```sh
flowtree config                          # every setting, with where its value comes from
flowtree config baseDir ~/worktrees/api  # or: git config flowtree.baseDir ~/worktrees/api
flowtree config --global remote upstream
```

Keys: `baseDir`, `remote`, `master`, `develop`, `regularPrefix`, `releasePrefix`, `hotfixPrefix`, `workPrefix`.
An unknown `flowtree.*` key is an error, so typos do not go unnoticed.

- `baseDir`: where worktrees go, `<baseDir>/<branch>`; relative to the main worktree, `~` is expanded. When it is
  not set, the default is `$FLOWTREE_WORKDIR/<repo name>` if `FLOWTREE_WORKDIR` is defined, else `../worktrees`.
  `flowtree relocate` moves existing worktrees after a change.
- Hooks (copy a `.env`, symlink a cache, run a setup command) run after every new worktree. They live in
  `.git/flowtree-hooks.json` (inside the git directory, so a clone cannot inject code); `flowtree config hooks`
  shows the path and an example:
  ```json
  { "post_create": [
    { "type": "copy", "from": ".env" },
    { "type": "symlink", "from": ".cache", "to": ".cache" },
    { "type": "command", "command": "npm ci" }
  ] }
  ```
  `copy` and `symlink` read from the main worktree; `command` runs in the new worktree with
  `FLOWTREE_WORKTREE_PATH` and `FLOWTREE_REPO_ROOT` set.

## Scripting and agents

`flowtree install-skill ~/.claude/skills` installs an [Agent Skill](https://agentskills.io) (embedded in the
binary) that teaches an agent the branch model and these rules.

Everything but the picker is non-interactive: `init -d`, a name on every command, `--quiet` on `add`.
`switch`, `print-dir` and `remove` without a name need a terminal. `FLOWTREE_CDFILE` is the file the shell
function reads to learn where to `cd`.

## License

GPL-3.0-or-later; see [LICENSE](LICENSE). Parts are ported from [wtp](https://github.com/satococoa/wtp) (MIT);
see [THIRD_PARTY.md](THIRD_PARTY.md).
