# tt — terminal-driven macOS menu bar timers

## Intent

`tt` is a command-line tool that starts countdown timers which live in the macOS menu bar. You type `tt start 25m` and get your shell back immediately. The timer counts down in the top bar, and when it ends you hear a sound and see a notification. Several timers can run at once. Each one shows as a short name in its own color, in keeping with Apple's design language: clean, quiet and pleasant to look at.

The code should be clean, minimal and self-documenting (see Coding rules).

## Goals

- Start, list and stop timers from any terminal; `tt start` returns right away.
- Several concurrent timers, each its own menu bar item: a short colored name followed by its countdown.
- Saved duration aliases (`tt sets 25min poms`, then `tt start poms`).
- User settings in a commented, hand-editable config file.
- Crash logs that `tt doctor` turns into something readable.
- Low CPU and memory use: one background process in total, and exactly one goroutine per running timer.

## Non-goals (for now)

Pause/resume, timer history, Linux/Windows, `.app` bundle, code signing/notarization, Homebrew formula or curl installer, native `UNUserNotificationCenter` notifications, Dock icon.

## Anti-goals (failure even if it works)

- Goroutine or process leaks: a background process lingering after the last timer ends, or more goroutines than baseline + running timers.
- Countdown text that jitters in width or skips displayed seconds.
- Unreadable code: cryptic names, clever tricks.

## Commands

| Command | Behavior |
|---|---|
| `tt start <duration>` | Starts an unnamed timer, auto-named `t<id>`. |
| `tt start <alias>` | Starts a timer with the alias's duration, named after the alias. |
| `tt stop <id>` | Stops one timer. Error if the id isn't running. |
| `tt stop all` | Stops every timer by ending the background process. |
| `tt ls` | Lists running timers, or prints `No timers running`. |
| `tt sets <duration> <name>` | Creates or updates an alias. Prints `Alias poms saved (25m)` (or `updated`). |
| `tt config` | Opens `~/.tt/config` in `$EDITOR`, falling back to `nano`. Writes the commented template first if the file doesn't exist. |
| `tt doctor` | Prints the most recent crashes from `~/.tt/crash.log` in readable form. |

`tt start` output:

```
Timer started with id 2
Main pid is 48213
```

The second line shows the background process's pid. Every timer shares that pid, because they all run inside it.

`tt ls` output:

```
ID  NAME  LEFT   ENDS AT
1   poms  24:13  14:26
2   t2    04:10  14:06
```

LEFT is `MM:SS`, or `H:MM:SS` when an hour or more remains. ENDS AT is local wall-clock time.

### Duration syntax

The arguments are joined and parsed case-insensitively. All of these are accepted: `25` (a bare number means minutes), `25m`, `25 min`, `25 minutes`, `90s`, `90 sec`, `1h 30min`, `1h30m`, `2 hours`. Accepted unit words: h/hr/hrs/hour/hours, m/min/mins/minute/minutes, s/sec/secs/second/seconds. The total must be positive.

When `tt start` gets a single argument that doesn't parse as a duration, it's looked up as an alias. An unknown alias is an error that lists the saved aliases.

### Alias names

1–8 characters from `[a-z0-9_-]`. A name must not itself parse as a duration (rejects `25`, `5m`), so `tt start <x>` is never ambiguous.

### Timer ids

Small integers starting at 1 within one background process's lifetime, each incremented from the last. They reset when the process exits.

## Architecture

One binary, `package main`, with the files split by reason to change.

### Processes

- **CLI process**: the short-lived `tt <command>` you type.
- **Orchestrator process**: started by `tt start` when none is running, as `tt _orchestrator`, detached (`Setsid`), with stdout/stderr redirected to `~/.tt/crash.log`. `tt start` waits up to 2 s for the socket to accept connections, then sends its request.

### Talking to the orchestrator

- Unix socket at `~/.tt/tt.sock`. Each request uses one connection carrying one JSON request and one JSON response. Request kinds: `start {duration, name}`, `stop {id}`, `list`.
- If the socket can't be reached, there is no orchestrator: `ls` prints `No timers running`, and `stop <id>` reports that the id isn't running.
- `stop all` doesn't use the socket. It sends SIGTERM to the pid stored in the lock file and waits up to 2 s for the lock to be released. If the process is still running after that, it reports an error.

### Single-instance guarantee

`~/.tt/orchestrator.lock` is held with `flock` for the orchestrator's lifetime and contains its pid. The lock disappears when the process does, so a stale pid is never trusted. The orchestrator removes a stale socket file before listening, and removes its socket on clean exit.

### Inside the orchestrator

- **Main thread**: AppKit requires it. `runtime.LockOSThread` in `init`. In orchestrator mode the main goroutine runs the AppKit event loop (`[NSApp run]`, activation policy Accessory, so there's no Dock icon).
- **Orchestrator goroutine**: the only owner of `map[id]*runningTimer`. It receives commands on a channel (start, stop, timerFinished, list) and replies on per-request reply channels. No mutex. It re-reads the config on every start request, so edits apply without a restart. When the map becomes empty, the process exits.
- **One goroutine per timer**: created with `context.WithCancel`. It computes the time left from a wall-clock end time (`time.Now().Add(d).Round(0)`, so time asleep counts), updates its menu bar item on whole-second boundaries (no skipped or doubled seconds), and exits when its context is cancelled or the timer finishes. On finishing it plays the sound, posts the notification and sends `timerFinished` to the orchestrator. Each timer goroutine recovers its own panics, logs them with a stack trace and exits, so one bad timer doesn't kill the others.
- **Socket listener goroutine**: accepts connections and turns each request into an orchestrator command.
- **Signal goroutine**: on SIGTERM/SIGINT, cancels everything and exits cleanly.

### Menu bar

Hand-written Objective-C through cgo (`menu_bar_darwin.go` and `menu_bar_darwin.m`), with no third-party library.

- One `NSStatusItem` per timer. Its title is an `NSAttributedString`: the name in the timer's system color, a space, then the countdown in `monospacedDigitSystemFont` with `labelColor`. Both colors adapt to light and dark mode.
- Colors are taken in this order, using the first one no running timer has: systemOrange, systemBlue, systemGreen, systemPink, systemPurple, systemTeal, systemYellow, systemRed. Colors repeat after 8 timers.
- Each item has a menu with one entry, "Stop". Clicking it calls an exported Go function, which sends a stop command for that id.
- Every call from Go into AppKit hops to the main queue (`dispatch_async(dispatch_get_main_queue(), …)`).
- Go-facing API (names are the builder's choice): add item(id, name, color), update title(id, text), remove item(id), run event loop.
- The orchestrator depends on a small Go interface for the menu bar, so tests can swap in a fake that doesn't touch AppKit.

### Finish alert

- Sound: `afplay /System/Library/Sounds/<finish_sound>.aiff`, which plays at the user's current output volume. Skipped when `finish_sound = none`.
- Notification: `osascript -e 'display notification "<name> finished" with title "tt"'` (no sound, to avoid playing it twice). Skipped when `finish_notification = false`.

## Files on disk

```
~/.tt/
  config             commented key = value template
  aliases            name = duration, one per line, written only by `tt sets`
  orchestrator.lock  flock + pid
  tt.sock            orchestrator socket
  crash.log          orchestrator stderr + logged errors/panics
```

`~/.tt/` is created on first use with mode 0700. The binary is installed separately (`go install` for now) and never stores data next to itself, because install folders are read-only to the user and replaced on upgrade.

### Config template

```
# tt configuration. Uncomment a line to change it.

# How many timers can run at once.
# max_timers = 5

# Sound played when a timer finishes: any name from /System/Library/Sounds, or none.
# finish_sound = Glass

# Show a macOS notification when a timer finishes.
# finish_notification = true
```

Parsing: `#` starts a comment, blank lines are ignored, `key = value` with whitespace trimmed. An unknown key or bad value is an error naming the line number, shown by `tt start` (the CLI validates the config before contacting the orchestrator). Starting past `max_timers` fails with: `max_timers (5) reached — stop one with tt stop <id> or raise it with tt config`.

The `aliases` file uses the same parser, and its values are durations.

## tt doctor

- The orchestrator writes a header line `=== orchestrator <pid> started <RFC3339 time>` on startup. Logged errors use a `log.Logger` (safe for concurrent writes) with timestamps. Runtime crashes land in the same file through the redirected stderr.
- `tt doctor` splits the log into blocks at the header lines and shows the last 3 blocks that contain an error or panic. For each it shows: time, pid, the error or `panic:` message, and only the stack frames from `tt`'s own code (`file.go:line function`), dropping Go runtime frames. Filtering is done in Go, not by running `grep`.
- No log, or nothing to report: `No crashes recorded`.

## Testing

- Table tests: duration parsing (all accepted forms plus rejects), alias name validation, config/alias file parsing (comments, blanks, errors with line numbers), countdown formatting, color assignment.
- **Goroutine bound test (required)**: run the orchestrator with the fake menu bar. Record `runtime.NumGoroutine()` once it's running, start N timers, assert the count is baseline + N, stop them all, then assert it returns to baseline. Poll briefly to allow for exit timing.
- Orchestrator exits (its run function returns) when the last timer finishes.

## Coding rules

- Self-documenting names: functions describe behavior, variables describe intent, and long names are fine. Short Go idioms in small scopes (`ctx`, `err`, `mu`, `wg`, `d`, `id`). Comments only where the code can't explain why.
- Files are lowercase with underscores (`timer_orchestrator.go`, `timer_orchestrator_test.go`).
- Standard library only, apart from cgo/AppKit.

## Settled details (designer's calls after review)

- **Countdown display**: remaining time is rounded up to whole seconds, so a 25m timer first shows `25:00`. At zero the item is removed and never shows `00:00`. After the Mac sleeps, the display jumps to the current value and doesn't replay missed seconds.
- **Finish order**: the timer goroutine removes its menu bar item, then plays the sound and posts the notification synchronously (in the same goroutine), and only then sends `timerFinished`. That keeps the goroutine count at one per timer and stops the process from exiting before the sound plays.
- **Duplicate names** are allowed (two `poms` timers). Ids are the only handle `stop` accepts.
- **max_timers** has a built-in default of 5 when the key is commented out. If the orchestrator's re-read finds an invalid config, the start request fails and its error is returned to the CLI.
- **No orchestrator running**: `tt stop all` and `tt ls` print `No timers running` and exit 0. `tt stop <id>` prints `No timer with id <id>` and exits 1.
- **Errors** go to stderr, exit code 1. Normal output goes to stdout, exit code 0.
- **finish_sound** is checked at parse time: it must be `none` or match an existing `/System/Library/Sounds/<name>.aiff`. Names containing `/` are rejected.
- **Duration limits**: at most 99h. If `tt start` gets several arguments that together don't parse as a duration, that's an error. Alias lookup only happens for a single argument.
- **aliases file** is rewritten wholesale, sorted by name, by `tt sets`.
- **crash.log** has no rotation for now.
- **Verification**: the AppKit parts (colors in light/dark mode, steady width, the Stop menu) are checked by hand on a real desktop. Target macOS 13+, and the `go` directive is the installed Go version.

## Approaches considered

- **A. One background process per timer**, each with its own menu bar item via `fyne.io/systray`. Simple and isolated, but N processes, and `systray` can't color text.
- **B. One orchestrator process, one goroutine per timer (chosen by the user).** One process, cheap timers, state owned by one goroutine. Costs: a socket protocol between the CLI and the orchestrator, plus hand-written AppKit bindings.
- **C. One process, all timers in one menu bar item.** Fewer items, but a long, crowded title.

`systray` was dropped because it allows one item per process and has no colored text.

## Left to the builder

File split within `package main`, exact type and function names (following the coding rules), the JSON field names, Objective-C internals, and the module path in `go.mod` (the binary must be named `tt`).
