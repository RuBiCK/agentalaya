# agentalaya

[![CI](https://github.com/RuBiCK/agentalaya/actions/workflows/ci.yml/badge.svg)](https://github.com/RuBiCK/agentalaya/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**One screen for all your Claude Code sessions.** See what each one is doing,
which project and branch it belongs to, which one is waiting for you, and jump
straight to it.

*Atalaya* is Spanish for watchtower. If you like [k9s](https://k9scli.io) or
[sofka](https://github.com/nklmilojevic/sofka), this will feel familiar.

```text
agentalaya  4 sessions  ! 1 blocked  ● 1 busy  ○ 2 idle
  STATUS↓     PROJECT          BRANCH          TITLE                    LAST PROMPT       MODEL           OUT
> ! blocked   billing          feat/invoices   Export invoices to CSV   run the migrati…  opus-5-5      48.2k
  ● busy      webshop          fix/checkout    Checkout fails on Safa…  reproduce it wi…  sonnet-5-5    12.9k
  ○ idle      webshop          main            Upgrade dependencies     anything breaki…  sonnet-5-5     3.1k
  ○ idle      homelab          main            Grafana dashboard for …  add an alert at…  sonnet-5-5    22.7k

── Export invoices to CSV  ⎇ feat/invoices ~/code/billing ────────────────────────────────────────────────────
you
  run the migration on staging
agent
  The migration adds a column and backfills 40k rows.
  I need your approval to run it against the staging database.

enter go · / filter · n new · P projects · a history · c columns · ? help · q quit
```

## Why

You open a new terminal tab, start Claude Code, get interrupted, open another
one... An hour later you have eight tabs and no idea which is which. agentalaya
answers that without you re-reading any of them.

## Features

- **Every session in one table**: running in any tab, in the background, or finished.
- **Preview** of the latest messages under the list.
- **Press `enter` to go there**: switches to the session's iTerm2 tab, attaches to
  a background session, or resumes a finished one.
- **Git aware**: shows each session's branch and worktree, plus a projects view.
- **Start sessions**, with or without a new git worktree.
- **Configurable columns**: tokens in/out/cache, model, time open, and more.
- **Keyboard only**, with vim keys, all remappable.
- **Private and read-only**: reads local files, sends nothing anywhere, never
  modifies Claude's data.

## Requirements

- [Claude Code](https://code.claude.com) installed and used at least once.
- macOS or Linux.
- To jump between tabs and open new ones: **iTerm2** on macOS. Everything else
  works in any terminal.
- `git`, for branches and worktrees.

## Install

With Go 1.27 or newer:

```sh
go install github.com/RuBiCK/agentalaya/cmd/agentalaya@latest
```

That puts the binary in `$(go env GOPATH)/bin` (usually `~/go/bin`); make sure it
is in your `PATH`.

Or download a binary from the [releases page](https://github.com/RuBiCK/agentalaya/releases),
or build from source:

```sh
git clone https://github.com/RuBiCK/agentalaya.git
cd agentalaya
make install
```

## Use

```sh
agentalaya              # open the dashboard
agentalaya ls           # print running sessions and exit
agentalaya ls --all     # include past sessions (last 7 days)
agentalaya ls --json    # for scripts
agentalaya columns      # list every available column
agentalaya config init  # create a config file to customise
```

The first time you jump to a tab, macOS asks whether your terminal may control
iTerm2. Allow it (later: *System Settings › Privacy & Security › Automation*).

### What the status means

| | status | meaning |
|---|---|---|
| `!` | blocked | waiting for you |
| `●` | busy | working |
| `○` | idle | finished its turn |
| `✓` | done | background session that ended |
| `·` | inactive | past session, not running |

### What `enter` does

| session | `enter` | `o` |
|---|---|---|
| running in a tab | switches to that tab | switches to that tab |
| background | attaches right here; you return to agentalaya when you detach | attaches in a new tab |
| past (press `a` to list them) | resumes it in a new tab (or here, without iTerm2) | resumes in a new tab |

## Keys

Press `?` inside the app to see them.

| key | action | config name |
|---|---|---|
| `j` / `k`, arrows | move down / up | `down`, `up` |
| `g` / `G` | top / bottom | `top`, `bottom` |
| `ctrl+d` / `ctrl+u` | half page down / up | `half_down`, `half_up` |
| `enter`, `l` | go into the session | `enter` |
| `o` | open in a new tab | `open_tab` |
| `/` | filter | `filter` |
| `esc`, `h` | clear filter, go back | `back` |
| `n` | new session | `new` |
| `d` | hide a finished or past session from the list; `:unhide` brings them back (stored in `hidden.txt` next to the config; Claude's data is not touched) | `hide` |
| `x`, `ctrl+k` | stop a running session, background or interactive (asks first) | `stop` |
| `P` | projects view | `projects` |
| `a` | show past sessions | `history` |
| `s` / `S` | sort by next column / reverse | `sort`, `reverse` |
| `c` | choose columns | `columns` |
| `p` | show or hide the preview | `preview` |
| `K` / `J` | scroll the preview up / down | `preview_up`, `preview_down` |
| `y` | copy the session id | `yank` |
| `r` | refresh now | `refresh` |
| `:` | command: `:sessions` `:projects` `:sort <column>` `:cols` `:new` `:q` | `command` |
| `?` | help | `help` |
| `q` | quit (`ctrl+c` always works) | `quit` |

### Filtering

Press `/` and type. All words must match, across project, branch, title, last
prompt, directory, model and id. Narrow to one field with a prefix:

```text
p:webshop            project
b:fix                branch
s:blocked            status
p:webshop checkout   combine them
```

## Columns

Press `c`: `space` toggles a column, `J`/`K` reorder, `enter` applies, `w`
applies and saves. Columns that don't fit your terminal width are hidden.

| id | shows |
|---|---|
| `status` | blocked, busy, idle, done or inactive |
| `project` | git repository (or directory) name |
| `branch` | checked out git branch |
| `worktree` | linked git worktree, if any |
| `title` | what the session is about |
| `name` | session name |
| `last_prompt` | the last thing you asked |
| `model` | model of the latest reply |
| `tokens_in`, `tokens_out` | input and output tokens |
| `cache_read`, `cache_write` | cache tokens |
| `tokens_total` | all tokens |
| `messages` | prompts you have sent |
| `age` | time since the session started |
| `activity` | time since the last activity |
| `started` | start date and time |
| `cwd` | working directory |
| `id`, `pid`, `tty` | identifiers |
| `kind` | interactive, background or history |
| `version` | Claude Code version |
| `agent` | which coding agent |

## New sessions and worktrees

Press `n`. The form starts in the selected session's project and shows its branch.

- **Worktree**: `space` toggles between running in the current checkout and
  creating a new [git worktree](https://git-scm.com/docs/git-worktree)
  (`claude --worktree`), so two sessions don't step on each other's files.
- **Open in**: a new tab, this terminal, or the background (needs a first prompt).
- `ctrl+n` / `ctrl+p` cycle through your known projects.

Press `P` to see every project, the branch it is on, and its worktrees.

## Configuration

`~/.config/agentalaya/config.yaml` (or set `$AGENTALAYA_CONFIG`). Every setting
is optional; these are the defaults:

```yaml
refresh_interval: 2s
columns: [status, project, branch, title, last_prompt, model, tokens_out, activity]
sort:
  by: status          # any column id
  reverse: false
preview:
  enabled: true
  height_percent: 40
  messages: 8
history:              # what `a` and `ls --all` include
  days: 7
  limit: 200
enter:
  resume_in: auto     # past sessions: auto, tab or here
new_session:
  worktree: false     # pre-tick the worktree box
  where: auto         # auto, tab, here or background
claude:
  binary: ""          # path to claude, if it is not in PATH
terminal: auto        # auto, iterm or none
keys: {}              # e.g. {quit: [ctrl+q], down: [j, ctrl+n]}
```

A key override replaces all the keys of that action.

## How it works

| information | source |
|---|---|
| running and background sessions, status | `claude agents --json --all` |
| title, last prompt, model, tokens, preview | transcripts in `~/.claude/projects/` (only new lines are re-read) |
| branch and worktree | `git` |
| which tab | the process's TTY, matched against iTerm2 via AppleScript |

Token counts are summed from the transcript, so treat them as a good indication
rather than a bill. `$CLAUDE_CONFIG_DIR` is honoured.

These file formats are internal to Claude Code and may change between releases.
If something looks wrong after an update, please
[open an issue](https://github.com/RuBiCK/agentalaya/issues).

## Troubleshooting

| problem | fix |
|---|---|
| "jumping there needs iTerm2" | Set `terminal: iterm` in the config if you run iTerm2 and it isn't detected |
| `osascript` error | Allow automation in *System Settings › Privacy & Security › Automation* |
| "`claude agents` unavailable" | Update Claude Code, or set `claude.binary` |
| A session has no title or tokens | Its transcript was deleted by Claude Code's cleanup |

## Development

```sh
make run      # build and start
make test     # tests with the race detector
make check    # everything CI runs: lint, tests, guard, vulnerability scan
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the layout and how to release.

## Roadmap

- OpenCode and Codex support (the provider interface is ready for them)
- Notification when a session starts waiting for you
- Jump support for more terminals (Ghostty, WezTerm, kitty, tmux)

## License

[MIT](LICENSE)
