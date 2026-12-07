# Command reference

`flowtree <command> --help` is authoritative for flags; this page explains what the commands do. Names given
to commands that take a worktree can be `@` (the main worktree), a branch, a directory name, the display name
shown by `list`, or an absolute path.

## Setup

### `init`

```
flowtree init [--flow] [-w DIR] [-f] [-d]
              [--master B] [--develop B] [-p regular/] [-r release/] [-x hotfix/] [--remote R]
```

Stores flowtree's settings in the repository's git config (`.git/config`, section `flowtree`; see
[configuration.md](configuration.md)). Nothing is written to the working tree. It works from a linked worktree too.

- Plain `init` only sets the base directory: `-w`, or the answer to the prompt on a terminal. It is stored only
  when it differs from the default (`$FLOWTREE_WORKDIR/<repo name>` when that variable is defined, else
  `../worktrees`), so an unset base directory keeps following the environment. With nothing to store it says so.
  A leading `~` or `$HOME` is expanded before storing.
- If the repository already has local flowtree settings, `init` prints a note and changes nothing (exit 0).
  `-f` removes the repository's `flowtree` section first, then stores the new settings (it also repairs a broken
  configuration). `--flow` on a repository configured without flow adds the flow settings and keeps the rest.
- `--flow` also sets up git-flow: it asks for (or takes flags for) the branch names, prefixes and
  remote, stores `master`, `develop` and the branch prefixes (and `remote` when it is
  not `origin`), creates `master` and `develop` if missing (the production branch defaults to an existing
  `master` or `main`), and puts the main worktree on develop when it was on master and is clean. It needs at
  least one commit and fails before storing anything if the settings are invalid.
- `-d` uses defaults without prompting.

### `config`

```
flowtree config                          # list every setting with its origin
flowtree config <key>                    # print the effective value
flowtree config <key> <value> [--global] # set it (this repository, or every repository)
flowtree config --unset <key> [--global]
flowtree config hooks                    # path and contents of the post-create hooks file
```

Keys: `baseDir`, `remote`, `master`, `develop`, `regularPrefix`, `releasePrefix`, `hotfixPrefix`,
`workPrefix` (any case, optional `flowtree.` prefix). The listing marks each value `(local)`, `(global)`,
`(system)` or `(default)`. Values are validated before they are written and unknown keys are rejected. Keys
complete with Tab. `config hooks` prints where `flowtree-hooks.json` lives, and an example when the file does not
exist yet.

### `shell-init [bash|zsh|fish]`, `completion <shell>`

`shell-init` prints the `cd`-following wrapper plus the completions for one shell (`eval "$(flowtree shell-init)"`);
`completion bash|zsh|fish|powershell` prints only the completion script, to install from a file. Both are described,
with setup steps and troubleshooting, in [shell-integration.md](shell-integration.md).

### `install-skill <dir>`

```
flowtree install-skill <dir> [-n] [-f] [--uninstall]
```

Installs the agent skill that is embedded in the binary (`skills/flowtree`: `SKILL.md` plus `references/`) as
`<dir>/flowtree`, for example `~/.claude/skills` or `~/.pi/agent/skills`. The skill teaches an agent the
branch model, to edit in work copies, to stay non-interactive (no picker, `-m` on release and hotfix
finish) and to leave pushing to you. It works for any agent that reads [Agent Skills](https://agentskills.io).

An existing `<dir>/flowtree` that is a flowtree skill is replaced (stale files are removed); any other
directory there is left alone with an error unless `-f` is given. `-n` shows what would be written, and
`--uninstall` removes it again. A leading `~` is expanded.

## Worktrees

### `add`

```
flowtree add <branch> [-q] [--exec CMD]
flowtree add -b <new-branch> [<commitish>] [-q] [--exec CMD]
```

Creates a worktree at `<baseDir>/<branch>`. An existing local branch is checked out; a branch that exists on
exactly one remote is tracked (several remotes: it asks you to create the local branch first). With `-b` a new
branch is created from the commitish (default HEAD). Post-create hooks run (a failing hook is a warning), then
`--exec` runs in the new worktree. `-q` prints only the absolute path on stdout. It checks the common failures
first (branch exists, branch already checked out elsewhere, path exists) and gives hints.

### `list` (alias `ls`), `-q`

Shows PATH, BRANCH and HEAD for every worktree; `@ (main worktree)` is the main one and `*` marks the one you
are in. `-q` prints only the worktree names, one per line.

### `remove` (alias `rm`)

```
flowtree remove [-f] [--with-branch [--force-branch]] <worktree>...
```

Removes worktrees; each name is handled independently and failures are reported together. The main worktree is
never removed. Standing inside the target is refused, unless shell integration is active, in which case you are
moved to the main worktree. `--with-branch` also deletes the branch if it is merged; `--force-branch` deletes it
regardless. On a terminal with no name, a picker offers the removable worktrees and asks for confirmation.

### `print-dir [<worktree>]`

Prints the absolute path of an existing worktree. It is read-only and never changes anything. With no name or
`@` it prints the main worktree; on a terminal with no name it opens a picker over the existing worktrees.
`cd "$(flowtree print-dir regular/auth)"` works without shell integration.

### `exec <worktree> -- <command> [args...]`

Runs a command in the worktree with your terminal attached and exits with the command's exit code.

### `switch [QUERY]`

Takes you where a branch lives; with shell integration your shell `cd`s there. Rows:

- `@`: the main worktree (also matched by the branch it is on, so `switch develop` finds it while it is on develop);
- every other worktree (work copies, and any `-w` worktrees of regular, hotfix and release branches);
- `master` and `develop` when the main worktree is not on them: selecting one **moves the main
  worktree onto it** (it must be clean);
- the open release, in the main checkout or its worktree;
- `work/*` copies without a worktree: selecting one creates it;
- `regular/*` and `hotfix/*` branches with no worktree: selecting one goes to their work copy, as
  `task checkout` does (the only copy, a choice among several, or on a terminal a new one whose name is asked);
- `release/*` branches with no worktree: selecting one is an error that names `release checkout -w DIR`.

A query is case-insensitive and tiered: exact, then substring, then fuzzy (letters in order). Topic branches
also match without their prefix (`login` for `regular/login`). If exactly one row matches it is used at once;
otherwise the picker opens with the query prefilled. Without a terminal an ambiguous query is an error.
Unlike `print-dir`, `switch` can change state, and says so on stderr when it does.

### `relocate [-n]`

Moves work copies to `<baseDir>/<branch>` after `baseDir` changed (`-n` shows the plan). Worktrees made with `-w DIR`
and the main checkout are never moved. Locked worktrees, missing directories and occupied targets are skipped with a reason; it refuses to run while you are
inside a worktree it would move; the main worktree is never moved.

## Flow commands

Regular and hotfix branches are driven through their board task: `task start`, `finish`, … (see [Board](#board)).
`release` and `work` have a command group each: `<kind>` is `release` or `work`. `<name>` is the version of a
release; `work` has no `publish` or `track` and is addressed as `<n>/<sub>` (task number and subtask), see below.

Branches carry history, copies are for editing. `task start` makes a regular or hotfix branch without a worktree (`-w
DIR` adds one, for reading, building and running); you edit and commit in a work copy (`work` branch), and `work
finish` brings the commits into the branch. A `regular/*` or `hotfix/*` branch takes no direct commits, not even in a
`-w` worktree. `develop` and `release/*` take trivial commits only (a CHANGELOG entry, a version bump). A
conflict with develop (master for a hotfix) is resolved with `git merge develop` inside a copy, then `work finish`.
The behaviour behind these is described in [git-flow.md](git-flow.md).

| Command | Effect |
|---------|--------|
| `<kind> list [-v]` (`ls`) | List branches of the kind; `*` marks the current one. `-v` adds the state: no commits yet, based on latest, may be rebased, merged (can be deleted). `work list` differs, see below. |
| `release start [-F] [-w DIR] [--dry-run] <version> [<base>]` | Create the branch from `<base>` (default develop). Without `-w` the main checkout switches to it (it must be clean) and the shell goes there; with `-w DIR` the release gets a worktree at DIR instead (hooks run). Prints a summary. `work start`: see below. |
| `<kind> finish [flags] [<version>]` | Merge and clean up. Flags below. |
| `release checkout [-w DIR] [<version>]` | Print the release's directory: the main checkout or its worktree. A release with neither gets a worktree at DIR; without `-w` that is an error. |
| `work checkout <n>/<sub>` | Print the copy's directory, creating its worktree if needed. |
| `release publish [<version>]` | Push to the remote and set the upstream; refuses if the branch is already there. |
| `release track [-w DIR] <version>` | Create the local branch for one that exists on the remote; with `-w`, also a worktree at DIR. |
| `<kind> delete [-f] [-r] [--dry-run] <version>` | Remove the worktree (if any) and the local branch without merging; a release in the main checkout sends it back to develop. Refuses an unmerged branch unless `-f`; `-r` also deletes the remote branch. |

`--dry-run` (on `start`, `finish`, `delete`) prints the planned steps and changes nothing.

### `release finish`

```
flowtree release finish [-F] [-s] [-u KEY] [-m MSG | -f FILE] [-p] [-k] [--keeplocal] [--keepremote]
                        [-D] [-n] [-b] [-S] [-T TAG] [--ff-master] [--dry-run] [<version>]
```

Merges into master with `--no-ff`, tags it, merges the tag into develop and cleans up. `-m`/`-f` tag message (not
both); `-s`/`-u` sign; `-n` no tag; `-b` no back-merge into develop; `-T` custom tag name; `-S` squash into master;
`--ff-master` fast-forward master; `-p` push develop, master and the tag; `-k` keep local and remote branch;
`--keeplocal`/`--keepremote` keep one; `-D` remove the worktree even with untracked files. The tag name is the
version exactly as given to `start` (`release start v1.2.0` tags `v1.2.0`) unless `-T` is given. `task finish`
takes the same flags for a hotfix task (`--tagname` for `-T`).

### `work`: work copies

```
flowtree work list [-v]
flowtree work start [-P <n>] [-d <brief>] [--dry-run] <sub>
flowtree work finish [-k] [--keeplocal] [-D] [--dry-run] <n>/<sub>
flowtree work checkout <n>/<sub>
flowtree work delete [-f] [--dry-run] <n>/<sub>
```

A work copy is a `work/<parent>/<sub>` branch with its own worktree: the place to edit and commit on a task (see the
rule above). `list` shows each copy as `<n>/<sub>`, its directory (`-` when it has none) and, with `-v`, its branch.
`start` creates the copy from the parent's tip, in a worktree at `<baseDir>/work/<parent>/<sub>`. `-P` is the number of the task
(`12` or `#12`) whose regular or hotfix branch is the parent; the task must exist and its branch be open. Without it the
parent is the regular or hotfix branch whose worktree you are in, else a picker of tasks with an open branch on a
terminal, else an error. The parent needs a task: a branch made with plain git is refused until `flowtree task sync`
adds one, and nothing is created. `-d` sets the subtask's description on the board: its brief.

`finish`, `checkout` and `delete` take `<n>/<sub>`, the task number and the subtask name (`12/api`); the work branch is
the one under task #12's branch. The argument is required. `finish` first brings the copy up to its parent inside its
worktree, unless the parent is already an ancestor: a linear copy is rebased, a copy that holds merge commits (for
example after `git merge develop`) gets the parent merged in. A conflict aborts and changes nothing. Then it
fast-forwards the parent and removes the copy's worktree and branch. The copy's and the parent's worktree (if it has
one) must be clean.

## Board

The repository's kanban lives in `<git-common-dir>/flowtree-board.json`: one file for every worktree of the clone,
never committed or pushed. Writes take a lock and replace the file atomically, so parallel commands in different
worktrees are safe. A task is a regular or hotfix task (before or after it has a branch); its subtasks are the work
branches of that branch.

A task's column is never set by hand; it follows from git:

| Column | When |
|--------|------|
| backlog | no branch yet, parked (`task backlog`) |
| todo | no branch yet |
| doing | the branch exists |
| review | review was asked for at the branch's current tip |
| done | the branch is deleted and its last known tip has commits of its own and is merged into its target: develop for a regular branch, master for a hotfix, the parent for a subtask |
| abandoned | the branch is gone and was not merged |

The flow commands keep the board up to date (a board failure only prints a warning; git is never rolled back):

| Command | Board |
|---------|-------|
| `task start <n> <name\|version> [<base>]` | links task #n to the new branch (it must exist and have no branch) |
| `work start` | adds a subtask to the parent's task (the parent must have one) |
| `task review [--undo] [<n>]` | marks the task ready for review at the current tip; a new commit moves it back to doing; `--undo` clears it. The branch must have a task (`task sync` adds one); review never creates one |
| `task rebase` | moves a review mark that was at the old tip to the new one |
| `task finish`, `task delete` | record the branch's last tip, so the task reads as done (merged) or abandoned (not) once the branch is gone |

Releases have no task. A task is regular or hotfix and its type decides the branch `task start` makes; tasks
from before types read their type from the branch prefix. Starting, reviewing and working never create a task: only
`task add` and `task sync` do. `--dry-run` shows the board steps as `board: ...`.

| Command | Effect |
|---------|--------|
| `task add [-d <text>] [--type regular|hotfix] [--needs <ids>] [--backlog] [--human] <title>...` | New task in todo (or the backlog); prints `#<n>`. `--type` defaults to regular. `--needs 5,6` (or `#5,#6`) lists the tasks that should be done first; see [Dependencies](#dependencies). |
| `task list [-s <status>] [--ready] [--json]` | Tasks with their columns: backlog, todo, doing, review, done, abandoned, and their type (`[regular]`, `[hotfix]`), and `[blocked]` when a needed task is not done. `--ready` keeps the todo tasks whose needs are all done. `--json` always has `"type"` and `"blocked"`, plus `"needs"` and `"needed_by"` when there are any. |
| `task show [--json] <n>` | Type, description, needs and needed by (id, status, branch), subtasks and comments of a task. |
| `task edit [--title <t>] [-d <text>] [--type regular|hotfix] [--needs <ids>] <n>[/<sub>]` | Change fields (`--type` only while the task has no branch; after that it follows the branch; `--needs` replaces the list, `--needs ""` clears it); with no flags it opens `$EDITOR` (title line, blank line, description). `<n>/<sub>` edits a subtask's description. |
| `task prompt <n>[/<sub>]` | Print the task (or subtask) as a Markdown brief: descriptions, branch, absolute worktree path, how it is finished, and the tasks it needs (with a `git merge <branch>` hint for one not done yet). Hand it to whoever works on it. |
| `task comment [--author <name>] <n> <text>...` | Add a comment (author defaults to git `user.name`). |
| `task todo <n>`, `task backlog <n>` | Move a task that has no branch between todo and the backlog. |
| `task human [--off] <n>` | Mark a task as one for a person; `--off` clears it. |
| `task start [-F] [-w DIR] [--dry-run] <n> <name\|version> [<base>]` | Start the branch of an existing task by its type: `regular/<name>` from develop, or `hotfix/<version>` from master (version required); `<base>` overrides. Creates only the branch and links the task (leaves the backlog); the summary points to `task checkout <n> -W <name>` for editing. `-w DIR` also gives the branch a worktree at DIR (hooks run, the shell wrapper cds there), for reading, building and running. Refused when the task has a branch, or the branch or tag exists locally or on the remote (then `task track <n> <branch>`). Never creates a task. |
| `task sync [-n]` | Catch up with plain git: add tasks (typed by the branch prefix) for regular/hotfix branches without one and subtasks for unknown work branches, relink a task whose branch was renamed (same tip), record every tip. `-n` only prints the changes. |
| `task review\|diff\|publish\|rebase\|pull [<n>]` | The branch lifecycle of task `<n>`. Without `<n>` it is the task of the regular or hotfix worktree you are in, or the parent of a work worktree; elsewhere it is an error. `review` takes `--undo`; `diff` compares with develop (regular) or master (hotfix). `review`, `diff` and `publish` need no worktree. `publish` pushes and sets the upstream; run again later it pushes only a fast-forward of the remote branch, else it tells you to `task pull`. `pull` (regular tasks) fetches and fast-forwards the branch from the configured remote: in its worktree, or, without one, by moving the branch itself (it says so when the branch is ahead, and refuses when it has diverged). `rebase [-i] [-p]` (regular tasks; `-i` needs a terminal) needs a worktree (`-w DIR`) and refuses while work copies of the branch are open. |
| `task checkout [-w DIR \| -W <sub>] <n>` | Print where to work on the task, and have the shell wrapper cd there: the branch's worktree if it has one, else its work copy: the only one, one picked from several on a terminal, or, with none, on a terminal a new one whose name is asked; off a terminal several or none is an error. `-W <sub>` goes to copy `<sub>`, creating it when it does not exist. `-w DIR` gives the branch a worktree at DIR (for reading, building and running; not for commits) and fails when it has one elsewhere. `-w` and `-W` exclude each other. |
| `task finish [flags] <n>` | Merge the task's branch: regular into develop; hotfix into master, tagged, and back into develop. Regular tasks take `--push`, `--keep`, `--keeplocal`, `--keepremote`, `-D/--force-delete`, `--dry-run`; hotfix tasks also `--fetch`, `--squash`, `--sign`, `--signingkey`, `--message`, `--messagefile`, `--notag`, `--nobackmerge`, `--tagname`. A flag the type does not take is an error before anything changes. Refused while work branches are open. |
| `task delete [-f] [-r] [--dry-run] <n>` | Delete the task's branch and its worktree (if any) without merging. Refused while work copies are open. |
| `task track [-w DIR] <n> <remote branch>` | Create a local branch for an existing remote `regular/...` or `hotfix/...` branch and link it to task `<n>`, which must exist, have no branch and be of that type. `-w DIR` also gives it a worktree. Creates no task. |
| `board` | Terminal kanban for people (cards show a `regular`/`hotfix` badge and `blocked`; the detail pane lists needs and needed by); needs a terminal (without one, use `task list`). |

### Dependencies

A task can need other tasks (`task add --needs`, `task edit --needs`). The list is stored on the task; "needed by"
is derived. A task is blocked while any task it needs is not done (an abandoned one still blocks; the listing shows
its status; a task that is itself done or abandoned is never blocked; a needed task missing from a hand-edited board
shows as `missing` and does not block). `--needs` is refused for an unknown task, the task itself, or a cycle (`#5 -> #6 -> #5`). Nothing is
gated: `task start` and `task finish` only warn on stderr and go ahead, and nothing merges for you. `task prompt` tells
the worker to merge the branch of a needed task that is not done yet, and not to wait for an abandoned one. Old free-text "Needs #n" lines are not read.

`board` shows the six columns side by side (`#id title`, `[h]` marks human tasks). `h j k l` or the arrow keys move,
`enter`/`tab` toggles the detail pane (branch, description, subtasks, comments; long lines wrap), `J`/`K`
scroll it a line and `ctrl+d`/`ctrl+u` or `pgdn`/`pgup` half a pane, with a `lines a-b/n` counter in the help bar
when the card doesn't fit; selecting another card starts again from its top. `e` edits the card in your
git editor (title line, blank line, description), `c` writes a new comment in it (empty adds nothing), `q`/`esc`/`ctrl+c` quit. The board is reloaded every second, statuses
included, so changes from other commands and plain git commits show up, with the selection kept on the same card.
