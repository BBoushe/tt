<p align="center">
  <img src="assets/logo.svg" width="128" alt="tt logo: a white tt inside an orange progress ring">
</p>

<h1 align="center">tt</h1>

<p align="center">
  <b>Terminal timers that live in your Mac's menu bar.</b><br>
  Start a timer from the shell, watch it count down at the top of your screen, and hear it when it's done.
</p>

<p align="center">
  <a href="https://github.com/BBoushe/tt/actions/workflows/ci.yml"><img src="https://github.com/BBoushe/tt/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <img src="https://img.shields.io/badge/macOS-13%2B-000000?logo=apple&logoColor=white" alt="macOS 13+">
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white" alt="Go 1.27">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT license"></a>
</p>

<p align="center">
  <img src="assets/menubar.gif" width="420" alt="Four tt timers in the macOS menu bar, each a colored name and a countdown; break runs out and turns red, counting up">
</p>

<p align="center">
  <img src="assets/demo.gif" width="800" alt="Starting, listing and stopping timers in the terminal">
</p>

## Why tt

- **One command, no app to open.** `tt start 25` and you're counting down.
- **Lives in the menu bar.** Every timer gets its own item: a short colored name and the time left.
- **Several at once.** Tea, a deploy and a focus block can all run side by side.
- **Hard to miss.** When a timer ends it stays in the menu bar counting up in red, plays a sound every 30 seconds and shows a small dialog until you dismiss it.
- **Remembers your favorites.** Save `poms` as 25 minutes once, then `tt start poms` forever.
- **Tiny and native.** Pure Go plus a little AppKit. No Electron, no dependencies, no account.

## Install

```sh
brew install BBoushe/tap/tt
```

That's it: `tt` is on your `PATH`, and `brew upgrade` keeps it current. Requires macOS 13 or later.

<details>
<summary>With Go instead</summary>

You need [Go 1.27+](https://go.dev/dl/) and the Xcode Command Line Tools (`xcode-select --install`), because the menu bar part is compiled with cgo.

```sh
go install github.com/BBoushe/tt@latest
```

This puts `tt` in `~/go/bin`. If your shell says `command not found: tt`, add that folder to your `PATH`:

```sh
echo 'export PATH="$HOME/go/bin:$PATH"' >> ~/.zshrc && source ~/.zshrc
```

To build from a clone instead: `git clone https://github.com/BBoushe/tt.git && cd tt && go build -o /usr/local/bin/tt .`
</details>

## Quick start

```sh
tt start 25                  # a 25 minute timer
tt start 1 30 deploy         # 1h30m, named "deploy"
tt start 10m tea --color=green
tt ls                        # what's running
tt stop 2                    # stop one
tt stop all                  # stop everything
```

## Commands

| Command | What it does |
| --- | --- |
| `tt start <duration> [name]` | Start a timer, optionally with a one-off name (1–8 characters) |
| `tt start <alias> [name]` | Start a timer from a saved alias |
| `tt start ... --color=<name>` | Pick the timer's color instead of the next free one |
| `tt stop <id>` / `tt stop all` | Stop one timer, or all of them |
| `tt ls` | List running timers with time left and when they end |
| `tt sets <duration> <name>` | Save a duration as an alias |
| `tt la` | List saved aliases |
| `tt rm <alias>` / `tt rm all` | Remove one saved alias, or all of them |
| `tt colors` | Show the available colors |
| `tt config` | Open `~/.tt/config` in `$EDITOR` (nano by default) |
| `tt doctor` | Show readable crash reports, if there ever were any |

### Durations

A bare number means **minutes**. Up to 999 hours.

| You type | You get |
| --- | --- |
| `tt start 25` | 25 minutes |
| `tt start 1 30` | 1 hour 30 minutes (hours minutes) |
| `tt start 1 30 15` | 1h 30m 15s (hours minutes seconds) |
| `tt start 25m`, `1h30m`, `90s` | Go-style durations |
| `tt start 25 min`, `2 hours` | Words work too |

Anything after the duration that isn't part of it becomes the timer's name, so `tt start 25 focus` shows **focus** in the menu bar instead of **t1**.

### Aliases

<img src="assets/aliases.gif" width="800" alt="Saving the aliases poms and break, starting timers from them, then removing break with tt rm and the rest with tt rm all">

Aliases are checked before durations, so you can name one `15min` if you like. Names are 1–8 characters of `a-z`, `0-9`, `_` or `-`, can't be only digits, and can't be `all`. Remove one with `tt rm poms`, or every alias with `tt rm all`.

### Colors

<img align="right" src="assets/color-menu.png" width="290" alt="A timer's menu open in the menu bar, with the Color submenu listing all eight colors and Green checked">

Each new timer takes the first color no other timer is using, in this order: orange, blue, green, pink, purple, teal, yellow, red. These are Apple's system colors, so they adapt to light and dark mode.

Choose one with `--color=<name>` (`tt colors` lists them), or change it later from the timer's menu: click the timer in the menu bar, then **Color ▸**.

`tt ls` colors the names to match when it prints to a terminal. Set `NO_COLOR` to turn that off.

<br clear="right">

### When a timer finishes

<img align="right" src="assets/finished-dialog.png" width="326" alt="A small dark dialog titled tt saying break finished, with an OK button">

A finished timer doesn't just disappear:

1. A small **"&lt;name&gt; finished"** dialog appears in the top-right corner. It floats over every Space and full-screen app, and never takes keyboard focus.
2. The finish sound plays, and a notification is posted.
3. The menu bar item turns **red and counts up** (`−00:42`), and its menu's **Stop** becomes **Dismiss**.
4. The sound repeats every 30 seconds until you click **OK**, **Dismiss**, or run `tt stop <id>`.

<br clear="right">

<p align="center"><img src="assets/overtime-menubar.png" width="385" alt="The finished break timer shown in red as −00:34 next to timers still counting down"></p>

## Configuration

`tt config` opens `~/.tt/config`. Every line starts commented out; uncomment one to change it.

```ini
# How many timers can run at once.
# max_timers = 5

# Sound played when a timer finishes: any name from /System/Library/Sounds, or none.
# finish_sound = Glass

# Show a macOS notification when a timer finishes.
# finish_notification = true

# Seconds between repeats of the finish sound while a timer is in overtime (0 = play once).
# overtime_sound_interval = 30
```

Changes apply to timers started after you save.

Everything tt keeps is in `~/.tt/`:

| File | Contents |
| --- | --- |
| `config` | Your settings |
| `aliases` | Saved aliases, one `name = duration` per line |
| `crash.log` | Output from the background process, read by `tt doctor` |
| `orchestrator.lock`, `tt.sock` | Make sure only one background process runs, and let `tt` talk to it |

## How it works

```mermaid
flowchart LR
    cli["tt start / stop / ls"] -- "one JSON request<br>over ~/.tt/tt.sock" --> orchestrator
    subgraph orchestrator["background process"]
        direction TB
        owner["orchestrator goroutine<br>owns all timer state"]
        owner --> timer1["timer goroutine"]
        owner --> timer2["timer goroutine"]
    end
    timer1 & timer2 --> menubar["menu bar items<br>(AppKit, main thread)"]
```

- The first `tt start` launches one background process. Every later command talks to it over a Unix socket.
- Inside it, a single goroutine owns every timer, and each timer runs in exactly one goroutine of its own. A test checks that the number of goroutines is always the baseline plus one per timer.
- Timers count from wall-clock end times, so time spent asleep still counts.
- When the last timer is stopped, the process exits. Nothing keeps running in the background.

## Troubleshooting

- **A timer won't go away:** `tt stop all` stops the background process and every timer.
- **Something crashed:** `tt doctor` turns `~/.tt/crash.log` into short, readable reports.
- **No sound:** check `finish_sound` in `tt config`. It must match a file in `/System/Library/Sounds`, like `Glass`, `Ping` or `Hero`.

## Development

```sh
go vet ./...
go test -race ./...
```

The terminal GIFs are recorded with [VHS](https://github.com/charmbracelet/vhs). The tapes run in a throwaway `HOME`, so they never touch your own `~/.tt`:

```sh
cd assets/tapes && vhs demo.tape && vhs aliases.tape
```

Design notes from the build are in [`docs/design`](docs/design).

## License

[MIT](LICENSE)
