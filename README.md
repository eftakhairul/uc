# uc

`uc` is a single command that dispatches to your personal collection of
scripts. Register a script once, then run it from anywhere:

```
uc <name> [args...]
```

No `$PATH` editing, no per-script wrapper, no remembering where you put
that thing you wrote six months ago.

## Install

### macOS / Linux via Homebrew

```sh
brew install eftakhairul/uc/uc
```

### Via Go

```sh
go install github.com/eftakhairul/uc/cmd/uc@latest
```

### Prebuilt binaries

Download the archive for your platform from the
[GitHub Releases](https://github.com/eftakhairul/uc/releases) page, extract it,
and place the `uc` binary on your `$PATH`.

On Windows, install [Git for Windows](https://gitforwindows.org/) so `bash`
is on `PATH` — scripts, aliases, and functions run through it. Windows has no
process replacement, so uc spawns the command and mirrors its exit code;
register scripts with an extension (`.sh`, `.py`, ...) since extensionless
shebang scripts aren't executable there.

### From source

```sh
make install
```

Builds a universal macOS binary (Intel + Apple Silicon, via `lipo`) and
copies it to `~/bin/uc`. Run `make build-mac` alone if you just want the
binary at `dist/uc` without installing it, or `make build` for a
single-arch build for your current platform.

Then add to your `~/.bashrc` or `~/.zshrc`:

```sh
export PATH="$HOME/bin:$PATH"
eval "$(uc completion bash)"   # or: uc completion zsh
```

For fish, add this to `~/.config/fish/config.fish`:

```fish
uc completion fish | source
```

This loads tab completion plus a small `uc` shell function, which lets `cd`
inside an alias or function change your shell's directory (see
[`cd` in aliases and functions](#cd-in-aliases-and-functions)). Fish users who
only want completion can instead install the script into the autoload
directory with `uc completion fish > ~/.config/fish/completions/uc.fish`.
Fish loads files from that directory only on the first `<TAB>`, so `cd`
support isn't available until then.

## Quick start

```sh
$ uc add ~/scripts/killport.sh killport
added /Users/you/scripts/killport.sh -> /Users/you/.uc/scripts/killport

$ uc list
killport  kills a process by port

$ uc killport 8080
would kill port 8080
```

Sharing a script? `uc add` also takes an `https://` URL — a raw file or a
gist — and downloads it into the registry (up to 1 MB, never run
automatically). Plain `http://` is refused unless you pass `--insecure`,
since anyone on the network path could change the script in transit:

```sh
$ uc add https://raw.githubusercontent.com/you/dotfiles/main/killport.sh
added https://raw.githubusercontent.com/you/dotfiles/main/killport.sh -> /Users/you/.uc/scripts/killport.sh
note: review it before first run — uc which killport

$ uc add https://gist.github.com/you/abc123 killport   # gist page -> /raw; name it yourself
```

Starting from scratch instead of an existing file? `uc new killport` opens a
pre-filled template in `$EDITOR` that's already inside the registry, so
saving it *is* registering it.

`uc` hands the script direct control of the terminal — same stdin/stdout,
same signal handling, same exit code, as if you'd run it yourself. It does
this via process replacement (`execve`), not by spawning a subprocess.

A name can resolve three ways, in this fixed order: a **script**, then an
**alias** (a name for arbitrary shell command text, the same idea as a bash
alias), then a **function** (an inline shell snippet). `uc which <name>`
always tells you which kind you got.

## Commands

`uc help` lists every command on one line each, git-style; `uc help
<command>` (or `uc <command> --help`) shows its full usage and details.
With nothing registered yet, bare `uc` prints the same overview; after
that it prints the same listing as `uc list`.

| Command | What it does |
|---|---|
| `uc <name> [args...]` | Run a registered script, alias, or function |
| `uc` *(no args)* | Same as `uc list`; prints the `uc help` overview while nothing is registered |
| `uc list` / `uc ls` | List scripts + aliases + functions, with kind and description |
| `uc add <path\|url> [name] [--force] [--insecure]` | Register a script (copies it in, makes it executable). An `https://` URL is downloaded instead (gist page URLs fetch via `/raw`); plain `http://` needs `--insecure`. Refuses to overwrite, shadow an alias/function, or create an ambiguous name unless `--force` |
| `uc new <name> [--lang sh\|py\|js\|rb\|pl]` | Scaffold a new script in `$EDITOR`, already registered (default lang: `sh`) |
| `uc remove <name>` / `uc rm` | Unregister a script, alias, or function |
| `uc which <name>` | Print what a name resolves to, and its kind |
| `uc edit <name>` | Scripts: open in `$EDITOR`. Aliases/functions: temp-file round-trip through `$EDITOR`. |
| `uc completion bash\|zsh\|fish` | Print the shell integration: tab completion plus a `uc` wrapper function that lets `cd` in aliases/functions change your shell's directory |
| `uc history [n]` | Show the last n invocations (default/max: `history_size`), with kind |
| `uc history run <n>` | Re-run the nth history entry |
| `uc history clear` | Delete the recorded history |
| `uc alias add <name> [--desc "..."] [--] <command...>` | Alias `<name>` to arbitrary shell command text (options go before the command) |
| `uc alias remove <name>` | Delete an alias |
| `uc alias list` | List aliases only |
| `uc alias edit <name>` | Edit an alias's command via a temp-file round-trip through `$EDITOR` |
| `uc function add <name> <body> [--desc "..."]` | Register an inline shell snippet |
| `uc function remove <name>` | Delete a function |
| `uc function list` | List functions only |
| `uc function edit <name>` | Edit a function's body in `$EDITOR` |
| `uc sync init <remote-url>` | Set up git-backed sync with a remote you own (adopts its state, or pushes yours if it's empty) |
| `uc sync push` | Publish this machine's scripts, aliases, and functions |
| `uc sync pull [--force]` | Adopt the remote's state; refuses while you have unpushed changes unless `--force` |
| `uc sync status` | Show the remote, unpushed local changes, and commits to push/pull |
| `uc export [file] [--force]` | Write scripts, aliases, and functions to a `.tar.gz` (`-` = stdout) |
| `uc import <file> [--force] [--dry-run]` | Merge an archive made by `uc export` (`-` = stdin) |
| `uc help` / `uc -h` / `uc --help` | Show the command overview |
| `uc help <command\|name>` | Help for a command, or a script/alias/function's `@desc`/`@usage`/`@example` |
| `uc <name> --help` / `uc <name> -h` | Shortcut for `uc help <name>`, only when it's the sole argument |
| `uc version` / `uc -v` / `uc --version` | Print version |

Mistakes in how a command is called — an unknown option, a missing or extra
argument, `uc history abc` — print what was wrong, the command's usage, and
`See 'uc help <command>'`, and exit with status 2. An unknown name exits
127 and suggests the closest registered names:

```sh
$ uc kilport
uc: 'kilport' is not a uc command or a registered name.

The most similar name is
	killport
```

Reserved subcommand names (including `alias`/`function` themselves) always
win over a script/alias/function of the same name, so `uc add`,
`uc alias add`, and `uc function add` all reject them up front.

Names use letters, digits, `.`, `_` and `-`, start with a letter, digit or
`_`, and are at most 64 characters. Aliases and functions share one
namespace: a name can't be both.

## Writing scripts

Any language works, as long as it's either executable with its own shebang
or has one of these extensions: `.sh`, `.py`, `.js`, `.rb`, `.pl`. `uc`
looks up the right interpreter on `$PATH` at runtime — for `.py` it tries
`python3` first, then `python`, so Windows and minimal images work too.

Add metadata tags that show up in `uc list` and `uc help
<name>`:

```sh
#!/bin/bash
# @desc: kills whatever is listening on a port
# @usage: killport <port>
# @example: killport 8080
# @example: killport 3000 --force
```

Each comment must start with `#` and appear in the first 25 lines.
`@desc`/`@usage` are one line each; `@example` is repeatable — add as many
as you want.

If two scripts share a bare name with different extensions (e.g.
`killport.sh` and `killport.py`), resolving that name is an error rather
than silently picking one — rename one of them.

## Aliases

An alias maps a name to arbitrary shell command text — the same idea as a
bash alias (`alias gs='git status'`), scoped to `uc`'s own registry. It
isn't required to be a registered script; anything runnable by `bash -c`
works:

```sh
$ uc alias add gs git status
added alias gs -> git status

$ uc gs -s
# runs: git status -s
# (your args are appended at the end, same as bash's own alias expansion)
```

Multiple words after `<name>` are joined with spaces, so quoting is only
needed for shell syntax you want preserved as one alias, e.g.
`uc alias add ll 'ls -la | less'`. To chain to another `uc` name, write `uc`
explicitly: `uc alias add dp uc deploy --env=production`.

`uc`'s own options go **before** the command; everything from the first
command word on belongs to the alias, flags included — the same rule as
`sudo` or `docker run`:

```sh
$ uc alias add gs --desc "short status" git status     # description: "short status"
$ uc alias add mk mytool create --desc "x" --verbose   # mytool's own --desc is kept
$ uc alias add x -- --weird-binary -v                  # -- before a command starting with '-'
```

`--desc "..."` sets the description shown in `uc list` and
`uc help <name>` — same role as a script's `@desc` tag. If `--desc` ends up
inside the command, `uc` prints a note showing where to move it.

`uc alias edit <name>` (or plain `uc edit <name>`) opens the command text
in `$EDITOR` via a temp-file round-trip, like `uc function edit` — a
non-zero editor exit aborts the save, and saving an empty file changes
nothing. An alias's command can't be empty. Aliases are stored in
`$XDG_CONFIG_HOME/uc/commands.json`.

### `cd` in aliases and functions

With the shell integration loaded (see [Install](#install)), an alias or
function that changes directory moves your shell too, the same way a real
shell alias or function would:

```sh
$ uc alias add codes "cd ~/codes/go/src/github.com"
$ uc codes
$ pwd
/Users/you/codes/go/src/github.com
```

The integration wraps `uc` in a small shell function. When an alias or
function finishes in a different directory, the wrapper runs `cd` in your
shell. The exit status is passed through unchanged, and `cd -` takes you
back.

- **Scripts never move your shell.** A script runs in its own process, the
  same as running it directly. This still holds when the script calls
  `uc <alias>` itself.
- **Without the integration**, for example when `uc` runs from cron, a
  Makefile, or a shell that didn't load it, aliases and functions run in a
  subshell, so their `cd` has no effect on the caller.
- **A `trap ... EXIT` of your own** inside an alias or function replaces the
  one `uc` uses to record the final directory, so that entry won't move your
  shell.

## Functions

A function is a named, inline shell snippet — the natural way to chain
`uc` commands together, since `uc` is already callable from within the
snippet's own body:

```sh
$ uc function add shiplt 'uc build && uc test && uc deploy --env=production'
added function shiplt

$ uc shiplt
# runs the chain via `bash -c`; $1/$2/$@ inside the body map to whatever
# args you pass to `uc shiplt`
```

`uc function edit <name>` opens the body in `$EDITOR` via a temp-file
round-trip (there's no file to open directly) — a non-zero editor exit
aborts the save. Functions always run via `bash -c`, regardless of your
`$EDITOR`/interpreter settings. The body is a single argument, so quote it.
They're stored alongside aliases in `$XDG_CONFIG_HOME/uc/commands.json`.

A `cd` in a function body moves your shell too, the same as for aliases (see
[`cd` in aliases and functions](#cd-in-aliases-and-functions)):
`uc function add proj 'cd ~/src/"$1" && git status'`.

## Bare `uc`

Running `uc` with no arguments prints the same listing as `uc list`: your
scripts, aliases, and functions together, each tagged with its kind and
description. With nothing registered yet, it prints the `uc help` overview
instead, so a fresh install points you at how to get started.

## Tab completion

`uc completion bash|zsh|fish` emits a thin shell function that calls back
into `command uc __complete <partial>` on every `<TAB>`, so completions are
ranked by frecency, not just alphabetical. The same output also defines the
`uc` wrapper function described in
[`cd` in aliases and functions](#cd-in-aliases-and-functions). Completion
calls the binary directly with `command uc`, so it doesn't go through the
wrapper.

Fish's completion pager also shows each candidate's description: a script's
`@desc` tag or an alias/function's `--desc`. Fish gets these by calling
`uc __complete --describe`, which emits `name<TAB>description` lines. Load it
with `uc completion fish | source` in `config.fish`. You can install it into
`~/.config/fish/completions/uc.fish` instead, but fish only loads that file on
the first `<TAB>`, so you get completion without `cd` support until then.

## History & frecency

Every run (script, alias, or function — not management commands) is
logged to `$UC_HOME/history.json` — name, args, timestamp, and kind —
capped at `history_size` entries (25 by default; up to 10000). Because `uc` replaces
its own process on exec, it can only record what it was about to run, not
the exit code or duration. `uc history run <n>` re-resolves the name fresh
at replay time, so an edited alias/function definition is picked up rather
than replaying a stale snapshot. A run that can't start (say, a missing
interpreter) isn't recorded.

History stores the **arguments** you pass, so a token given on the command
line (`uc deploy --token=...`) ends up in `history.json` (readable only by
you). `uc history clear` empties it, and `"history_size": 0` in
`settings.json` turns history off entirely.

Ranking (for tab completion) combines frequency and recency
within that history window, uniformly across all three kinds — frecency
is computed on `name` alone, regardless of what it resolves to:

| Last used | Weight |
|---|---|
| < 1 hour ago | 4× |
| < 1 day ago | 3× |
| < 1 week ago | 2× |
| older / not in the window | 1× |

## Sync across machines

`uc sync` keeps scripts, aliases, and functions in step across machines
through a git remote **you** own — there's no hosted backend, just `git` on
`PATH`. Use a **private** repo: scripts can contain secrets.

```sh
# machine A (has your scripts)
$ uc sync init git@github.com:you/uc-sync.git
+ scripts/killport
+ commands.json
pushed initial state to git@github.com:you/uc-sync.git

# machine B (fresh)
$ uc sync init git@github.com:you/uc-sync.git
pulled existing state from git@github.com:you/uc-sync.git

# later: change things on A, then
$ uc sync push        # on A
$ uc sync pull        # on B
```

Push makes the remote match this machine and pull makes this machine match
the remote — additions, edits, and deletions all propagate. `history.json`
and `settings.json` are per-machine and never synced. If another machine
pushed first, `uc sync push` tells you to pull first; pull then replays your
commit on top, keeping edits to different files from both machines. If both
edited the same file, pull stops and asks you to resolve it with git in
`$UC_HOME/sync`. A plain `uc sync pull` refuses to discard changes you
haven't pushed; `--force` does so deliberately.

Sync commits work even on a machine with no git identity configured (uc
falls back to `uc <uc@hostname>`), and commit signing is skipped for them.
A sync repo created by an older `uc` (with `aliases.json` and
`functions.json`) is converted to `commands.json` the first time it's used;
upgrade `uc` on every machine before syncing again.

## Moving to another machine

For a one-off move, a backup, or sharing a set of scripts, use
`uc export` and `uc import` — no remote needed:

```sh
$ uc export                         # ./uc-export-<host>-<date>.tar.gz
exported 12 scripts, 5 aliases, 2 functions to uc-export-laptop-20261116.tar.gz
uc: note: the archive may contain secrets — treat it like a private key

$ uc import uc-export-laptop-20261116.tar.gz --dry-run   # on the other machine
$ uc import uc-export-laptop-20261116.tar.gz

$ uc export - | ssh other-machine 'uc import -'          # or straight over ssh
```

The archive holds `scripts/` and `commands.json` — never `settings.json` or
`history.json` — and is created readable only by you. Import merges:
nothing on the receiving machine is deleted, identical entries are skipped,
and if anything exists there with different content nothing is imported
unless you pass `--force`. Because an archive may come from someone else,
it's fully checked before anything is written: only regular files under
`scripts/` plus `commands.json`, valid names only, and size limits (1 MB per
file, 1000 entries, 50 MB total).

## File layout

```
$XDG_CONFIG_HOME/uc/
├── settings.json                   # optional, user-authored config (per machine)
└── commands.json                   # your aliases and functions (portable, synced)

~/.uc/                              # $UC_HOME, overridable via env var
├── scripts/                        # every registered script, flat (portable, synced)
├── history.json                    # last history_size invocations (per machine)
└── sync/                           # `uc sync` staging clone of your remote (once set up)
```

Upgrading from a version that kept `aliases.json` and `functions.json`?
They're still read as-is, and the first change you make merges them into
`commands.json` (the old files are kept as `*.migrated`). New directories
and scripts are created readable only by you (`700`); to tighten an
existing install, run `chmod 700 ~/.uc ~/.uc/scripts ~/.config/uc`.

`$UC_HOME` defaults to `~/.uc`. `settings.json` is never created
automatically — it's only read if you put one there yourself:

```json
{
  "editor": null,
  "history_size": 25,
  "completion": { "enabled": true },
  "frecency": {
    "recency_weights": { "hour": 4, "day": 3, "week": 2, "older": 1 }
  }
}
```

Unknown keys are ignored, so old config files keep working across
upgrades. Unset keys fall back to the defaults above. A broken file — bad
JSON, a wrong type, an out-of-range value — is reported as a warning and
the defaults are used, so it can never lock you out of `uc`.

`editor` is split like a shell command line, so a path with spaces can be
quoted: `"editor": "\"/Applications/My Editor\" --wait"`.

## Releasing

1. Make sure `CHANGELOG.md` is up to date.
2. Create and push a tag:
   ```sh
   git tag v0.1.0
   git push origin v0.1.0
   ```
3. Go to **Actions → release → Run workflow**, enter the tag, and dispatch it.
   GoReleaser will build cross-platform binaries, create a GitHub Release, and
   update the Homebrew tap at `github.com/eftakhairul/homebrew-uc`.

## Development

```sh
make build     # single-arch build for your current platform -> dist/uc
make build-mac # universal macOS binary -> dist/uc
make test
make vet
make fmt
make clean
```

`uc version` reports `git describe --tags` (e.g. `v0.2.0` or
`v0.2.0-3-gabc1234-dirty`), baked in at build time via `-ldflags`. Without
tags it falls back to the commit hash, and to `dev` when built outside a
git repo. Tag a release with `git tag v0.1.0` before building to get a real
version string.

Module boundaries mirror the architecture doc (`uc-ARCHITECTURE.md`):
`registry` (three-tier name resolution + metadata tags), `aliases` +
`functions` (their respective JSON stores), `executor` (process
replacement, including `bash -c` for functions), `history` + `ranker`
(frecency, uniform across all three kinds), `completion` (shell tab
completion), `help` (static + metadata-driven help
rendering), and `commands` (thin CLI handlers), all wired together by
`cmd/uc`.
