# tt Menu Bar Timer Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build `tt`, a CLI that runs several colored countdown timers in the macOS menu bar from one background orchestrator process.

**Architecture:** One `package main` binary. `tt start` launches `tt _orchestrator` (detached) if none is running and talks to it over a Unix socket. Inside the orchestrator, one goroutine owns all timer state and is driven by channels, each timer is one goroutine with a cancellable context, and AppKit runs on the locked main thread through hand-written cgo/Objective-C.

**Tech Stack:** Go 1.27 (standard library only), cgo + Objective-C (AppKit), macOS 13+.

**Spec:** `docs/superpowers/specs/2026-12-07-tt-menu-bar-timer-design.md` — read it before any task.

## Global Constraints

- Module path `tt`; binary name `tt`; everything in `package main` at the repo root.
- Standard library only, apart from cgo/AppKit. No third-party modules.
- Names: functions describe behavior, variables describe intent, and long names are fine. Short idioms (`ctx`, `err`, `mu`, `wg`, `d`, `id`) only in small scopes. Comments only for a *why* the code can't show.
- File names are lowercase with underscores (`timer_orchestrator.go`).
- Errors go to stderr with exit code 1; normal output goes to stdout with exit code 0.
- User data lives in `~/.tt/` (mode 0700), never next to the binary.
- Goroutines inside the orchestrator: baseline + exactly one per running timer.
- Countdown rounds up to whole seconds; `MM:SS`, or `H:MM:SS` when ≥ 1h; never shows `00:00`.
- Duration limit: positive and ≤ 99h.
- Alias names: 1–8 chars of `[a-z0-9_-]`, and the name must not parse as a duration.

## Review Focus

1. **Socket path length**: macOS caps Unix socket paths at 104 bytes, and `t.TempDir()` paths on macOS often exceed that. Tests must make socket dirs with `os.MkdirTemp("/tmp", "tt")`. Owned by Task 5.
2. **Two `tt start` at once with no orchestrator running**: only one orchestrator may survive, and the losing one must not delete the winner's socket. Take the lock *before* removing a stale socket. Test in Task 6.
3. **Orchestrator spawned but its first start request never arrives** (for example the CLI was killed): the orchestrator must exit after a startup grace period instead of lingering. Test in Task 4.
4. **Stop racing a natural finish** (a menu click or `tt stop` at the same moment the timer ends): no panic, no blocked goroutine, and the goroutine count returns to baseline. Test in Task 4.
5. **`$EDITOR` with arguments** (`code --wait`): split it into a program and its arguments, and fall back to `nano` when it's empty. Test in Task 8.

---

### Task 1: Project scaffold and duration text

**Files:**
- Create: `go.mod`, `.gitignore` (contains `/tt`), `duration_text.go`
- Test: `duration_text_test.go`

**Interfaces:**
- Produces:
  - `const maximumTimerDuration = 99 * time.Hour`
  - `func parseTimerDuration(words []string) (time.Duration, error)`
  - `func formatRemainingTime(remaining time.Duration) string` — rounds up; `"25:00"`, `"1:00:00"`
  - `func formatDurationShort(d time.Duration) string` — `"25m"`, `"1h30m"`, `"1m30s"`, `"2h"`

- [ ] **Step 1: Init the module and repo**

Run: `go mod init tt`

- [ ] **Step 2: Write the failing table tests**

`TestParseTimerDurationAcceptsAllForms` — each input is split with `strings.Fields`:
`"25"→25m, "25m"→25m, "25 min"→25m, "25 minutes"→25m, "90s"→90s, "90 sec"→90s, "1h 30min"→90m, "1h30m"→90m, "2 hours"→2h, "1 HR 5 Secs"→1h0m5s`.

`TestParseTimerDurationRejects` — expects an error for: `""`, `"0"`, `"-5m"`, `"poms"`, `"100h"`, `"5 bananas"`.

`TestFormatRemainingTime` — `25m→"25:00"`, `24m59.001s→"25:00"`, `999ms→"00:01"`, `59m59.5s→"1:00:00"`, `1h2m3s→"1:02:03"`, `10h→"10:00:00"`.

`TestFormatDurationShort` — `25m→"25m"`, `90m→"1h30m"`, `90s→"1m30s"`, `2h→"2h"`, `1h0m5s→"1h0m5s"`.

- [ ] **Step 3: Run tests, verify they fail**

Run: `go test ./...` — Expected: FAIL (undefined functions).

- [ ] **Step 4: Implement the three functions in `duration_text.go`**

Parsing: lowercase, join with no spaces, replace unit words with `h`/`m`/`s` (replace longest words first so `minutes` isn't half-replaced by `min`), append `m` if the result is all digits, then use `time.ParseDuration`. Reject values ≤ 0 or > `maximumTimerDuration`. `formatDurationShort`: `d.String()` with a trailing `0s` removed, then a trailing `0m` removed when it follows `h`.

- [ ] **Step 5: Run tests, verify they pass**

Run: `go test ./...` — Expected: PASS.

- [ ] **Step 6: Commit** — `git add -A && git commit -m "feat: duration parsing and formatting"`

---

### Task 2: User directory, settings file, aliases file

**Files:**
- Create: `user_directory.go`, `user_settings.go`, `timer_aliases.go`
- Test: `user_settings_test.go`, `timer_aliases_test.go`

**Interfaces:**
- Consumes: `parseTimerDuration`, `formatDurationShort` (Task 1)
- Produces:
  - `type userDirectory struct{ rootPath string }` with methods `configPath()`, `aliasesPath()`, `lockPath()` (`orchestrator.lock`), `socketPath()` (`tt.sock`), `crashLogPath()` (`crash.log`), all returning `string`
  - `func openUserDirectory() (userDirectory, error)` — `~/.tt`, created with `os.MkdirAll(…, 0o700)`
  - `type keyValueLine struct{ lineNumber int; key, value string }`
  - `func parseKeyValueLines(text string) ([]keyValueLine, error)` — the error names the line: `line 4: expected key = value`
  - `type userSettings struct{ maxTimers int; finishSound string; finishNotificationEnabled bool }`
  - `func defaultUserSettings() userSettings` — `{5, "Glass", true}`
  - `func parseUserSettings(text string, systemSoundExists func(name string) bool) (userSettings, error)`
  - `func loadUserSettings(path string) (userSettings, error)` — a missing file gives the defaults; uses the real `/System/Library/Sounds/<name>.aiff` check
  - `const userSettingsTemplate` — exact text from the spec's "Config template" section
  - `func writeSettingsTemplateIfMissing(path string) error`
  - `func validateAliasName(name string) error`
  - `func loadTimerAliases(path string) (map[string]time.Duration, error)` — missing file gives an empty map
  - `func saveTimerAlias(path, name string, d time.Duration) (replacedExisting bool, err error)` — rewrites the whole file, sorted by name, as `name = formatDurationShort(d)`

- [ ] **Step 1: Write the failing tests**

`TestParseKeyValueLinesSkipsCommentsAndBlanks` — input `"# c\n\n max_timers = 3 \n"` gives one line `{3, "max_timers", "3"}`.
`TestParseKeyValueLinesReportsLineNumber` — `"a = 1\nbroken\n"`: the error contains `"line 2"`.
`TestParseUserSettingsTemplateGivesDefaults` — `parseUserSettings(userSettingsTemplate, alwaysTrue) == defaultUserSettings()`.
`TestParseUserSettingsOverrides` — `"max_timers = 2\nfinish_sound = none\nfinish_notification = false"` gives `{2, "none", false}`.
`TestParseUserSettingsRejects` — each gives an error containing its line number: an unknown key, `max_timers = 0`, `max_timers = x`, `finish_notification = maybe`, `finish_sound = ../evil`, and `finish_sound = Nope` (where the sound-exists func returns false).
`TestValidateAliasName` — accepts `poms`, `deep_wrk`, `a-1`; rejects `""`, `toolongname`, `Poms`, `25`, `5m`, `po ms`.
`TestSaveTimerAliasRoundTripsSorted` (in `t.TempDir()`) — save `zz=5m`, then `poms=25m` → file text is `"poms = 25m\nzz = 5m\n"`. A second save of `poms` returns `replacedExisting == true`. `loadTimerAliases` returns both values.
`TestLoadTimerAliasesBadValueNamesLine` — the file `"poms = soon\n"` gives an error containing `"line 1"`.

- [ ] **Step 2: Run, verify FAIL** — `go test ./...`

- [ ] **Step 3: Implement the files listed above**

- [ ] **Step 4: Run, verify PASS** — `go test ./...`

- [ ] **Step 5: Commit** — `git commit -am "feat: ~/.tt settings and aliases files"` (add new files first)

---

### Task 3: Menu bar contract, color palette, countdown timer goroutine

**Files:**
- Create: `menu_bar.go`, `countdown_timer.go`
- Test: `countdown_timer_test.go`, `fake_menu_bar_test.go`

**Interfaces:**
- Consumes: `formatRemainingTime` (Task 1), `userSettings` (Task 2)
- Produces:
  - `type menuBarColor int` with constants in this order: `orangeMenuBarColor, blueMenuBarColor, greenMenuBarColor, pinkMenuBarColor, purpleMenuBarColor, tealMenuBarColor, yellowMenuBarColor, redMenuBarColor`, plus `const menuBarColorCount = 8`
  - `func pickFirstUnusedColor(colorsInUse []menuBarColor) menuBarColor` — when all 8 are in use, returns `menuBarColor(len(colorsInUse) % menuBarColorCount)`
  - `type menuBar interface { addTimerItem(id int, name string, color menuBarColor); showRemainingTime(id int, remainingText string); removeTimerItem(id int) }`
  - `type timerSnapshot struct { ID int \`json:"id"\`; Name string \`json:"name"\`; Color menuBarColor \`json:"color"\`; EndsAt time.Time \`json:"ends_at"\` }`
  - `type finishAlertFunc func(timerName string)`
  - `func runCountdownTimer(ctx context.Context, timer timerSnapshot, bar menuBar, alertTimerFinished finishAlertFunc, reportFinished func(id int))`
  - Test helper `fakeMenuBar` (mutex-guarded record of add/show/remove calls) in `fake_menu_bar_test.go`, reused by Tasks 4–5.

- [ ] **Step 1: Write the failing tests**

`TestPickFirstUnusedColor` — `nil→orange`, `[orange]→blue`, `[orange, green]→blue`, all 8 in use → `orange` (8 % 8).
`TestCountdownTimerFinishesInOrder` — a timer ending in 1.2s: the fake records `add` before the call, then shows `"00:02"` and `"00:01"`, never `"00:00"`, then exactly one `remove`. After `remove`, `alertTimerFinished("poms")` is called, then `reportFinished(id)`. The function returns.
`TestCountdownTimerCancelledRemovesItemWithoutAlert` — cancel the ctx after 50ms: one `remove`, no alert, no `reportFinished`, and the function returns.

- [ ] **Step 2: Run, verify FAIL** — `go test ./...`

- [ ] **Step 3: Implement**

`runCountdownTimer` does *not* call `addTimerItem` (the orchestrator does that synchronously so `ls` is consistent). It catches its own panics with `defer`/`recover`, logs `timer <id> panic: <v>` with `debug.Stack()` via `log.Printf`, and removes the item. The tick loop (this algorithm is fixed by the spec):

```go
for {
    remaining := time.Until(timer.EndsAt)
    if remaining <= 0 { break }
    bar.showRemainingTime(timer.ID, formatRemainingTime(remaining))
    untilNextWholeSecond := remaining % time.Second
    if untilNextWholeSecond == 0 { untilNextWholeSecond = time.Second }
    wait.Reset(untilNextWholeSecond)
    select {
    case <-ctx.Done(): bar.removeTimerItem(timer.ID); return
    case <-wait.C:
    }
}
bar.removeTimerItem(timer.ID)
alertTimerFinished(timer.Name)
reportFinished(timer.ID)
```

- [ ] **Step 4: Run, verify PASS** — `go test -race ./...`

- [ ] **Step 5: Commit** — `git commit -m "feat: countdown timer goroutine and color palette"`

---

### Task 4: Timer orchestrator (one goroutine owns all state)

**Files:**
- Create: `timer_orchestrator.go`
- Test: `timer_orchestrator_test.go`

**Interfaces:**
- Consumes: Task 3 everything; `userSettings` (Task 2)
- Produces:
  - `type timerOrchestrator struct` (unexported fields: request channels, `done chan struct{}`, dependencies)
  - `func newTimerOrchestrator(bar menuBar, loadSettings func() (userSettings, error), alertTimerFinished func(timerName string, settings userSettings), startupGracePeriod time.Duration) *timerOrchestrator`
  - `func (o *timerOrchestrator) run(ctx context.Context)` — returns when ctx is cancelled, when the last timer is removed, or when no timer has started within `startupGracePeriod`. Cancels all timer contexts and closes `done` on return.
  - `func (o *timerOrchestrator) startTimer(name string, d time.Duration) (timerSnapshot, error)` — empty name → `t<id>`
  - `func (o *timerOrchestrator) stopTimer(id int) error` — unknown id → `No timer with id <id>`
  - `func (o *timerOrchestrator) listTimers() []timerSnapshot` — sorted by ID
  - `var errOrchestratorStopped = errors.New("timer orchestrator has stopped")` — returned by the three methods once `done` is closed
  - `const defaultStartupGracePeriod = 5 * time.Second`

- [ ] **Step 1: Write the failing tests** (all use `fakeMenuBar`, defaults settings, no-op alert)

`TestStartTimerAssignsIncrementingIDsNamesAndColors` — three starts: IDs `1,2,3`; names `t1`, then `poms` (passed in), then `t3`; colors orange, blue, green; `addTimerItem` recorded for each.
`TestStartTimerRefusesPastMaxTimers` — settings `maxTimers: 2`: the third start's error text is exactly `max_timers (2) reached — stop one with tt stop <id> or raise it with tt config`.
`TestStartTimerReturnsSettingsError` — `loadSettings` returns an error: `startTimer` returns it.
`TestGoroutineCountIsBaselinePlusRunningTimers` — **required by the spec.** Start `run` in a goroutine, record `baseline := runtime.NumGoroutine()`, start 3 one-hour timers → count `== baseline+3` (poll ≤ 1s). Stop 2 → `baseline+1`. Stop the last → `run` returns, and the count `== baseline-1` (the `run` goroutine is gone too).
`TestRunExitsWhenLastTimerFinishes` — one 50ms timer: `run` returns within 1s, and the alert was called with `("t1", settings)`.
`TestRunExitsAfterStartupGraceWithoutTimers` — grace 50ms, no starts: `run` returns within 1s *(Review Focus 3)*.
`TestStopRacingFinishLeavesNoGoroutines` — repeat 20×: start a 5ms timer with a second long timer to keep `run` alive, call `stopTimer(id)` in a goroutine at about the finish moment. No panic, and the count returns to `baseline+1` *(Review Focus 4)*.
`TestMethodsReturnErrOrchestratorStoppedAfterRun` — after `run` returns, `startTimer` returns `errOrchestratorStopped` without blocking.

- [ ] **Step 2: Run, verify FAIL** — `go test -race ./...`

- [ ] **Step 3: Implement `timer_orchestrator.go`**

There are typed request channels: `startRequests`, `stopRequests` and `listRequests`, each carrying its own reply channel, plus `finishedTimerIDs chan int`. `run` is one `select` loop over those channels, `ctx.Done()` and the grace timer. Each running timer is stored as `map[int]runningTimer{snapshot, cancel}`. Every caller-facing method `select`s on `<-o.done` so it never blocks after `run` exits. The `reportFinished` passed to `runCountdownTimer` also `select`s on `done`. A finished or stopped id that's no longer in the map is ignored. `alertTimerFinished` is wrapped so it receives the settings loaded when that timer started.

- [ ] **Step 4: Run, verify PASS** — `go test -race ./...`

- [ ] **Step 5: Commit** — `git commit -m "feat: channel-driven timer orchestrator"`

---

### Task 5: Socket protocol between the CLI and the orchestrator

**Files:**
- Create: `orchestrator_socket.go`
- Test: `orchestrator_socket_test.go`

**Interfaces:**
- Consumes: `timerOrchestrator` methods (Task 4), `timerSnapshot`
- Produces:
  - `type orchestratorRequest struct { Kind string \`json:"kind"\`; Name string \`json:"name,omitempty"\`; Duration time.Duration \`json:"duration,omitempty"\`; ID int \`json:"id,omitempty"\` }` — Kind is `"start"`, `"stop"` or `"list"`
  - `type orchestratorResponse struct { Error string \`json:"error,omitempty"\`; Timer *timerSnapshot \`json:"timer,omitempty"\`; Timers []timerSnapshot \`json:"timers,omitempty"\`; OrchestratorPID int \`json:"orchestrator_pid"\` }`
  - `func serveOrchestratorRequests(listener net.Listener, orchestrator *timerOrchestrator)` — accepts until the listener closes; one goroutine per connection, which exits after replying
  - `func sendOrchestratorRequest(socketPath string, request orchestratorRequest) (orchestratorResponse, error)` — a non-empty `Error` in the response becomes a returned error
  - `var errNoOrchestratorRunning = errors.New("no orchestrator running")` — returned when the dial fails with `ENOENT`/`ECONNREFUSED`

- [ ] **Step 1: Write the failing tests** — socket dir from `os.MkdirTemp("/tmp", "tt")` *(Review Focus 1)*

`TestSocketStartListStop` — a real orchestrator with `fakeMenuBar` behind a listener. `start {name: "poms", duration: 1h}` → `Timer.ID == 1`, `OrchestratorPID == os.Getpid()`. `list` → one timer named `poms`. `stop {id: 1}` → no error. A second `stop {id: 1}` → the error text is `No timer with id 1`.
`TestSendOrchestratorRequestWithoutServer` — a path with no socket → `errors.Is(err, errNoOrchestratorRunning)`.

- [ ] **Step 2: Run, verify FAIL** — `go test -race ./...`

- [ ] **Step 3: Implement** — one JSON request and one JSON response per connection, using `json.NewEncoder`/`NewDecoder`, with a 5s deadline per connection.

- [ ] **Step 4: Run, verify PASS** — `go test -race ./...`

- [ ] **Step 5: Commit** — `git commit -m "feat: unix socket protocol for orchestrator"`

---

### Task 6: Orchestrator process lifecycle and finish alert

**Files:**
- Create: `orchestrator_process.go`, `finish_alert.go`
- Test: `orchestrator_process_test.go`

**Interfaces:**
- Consumes: `userDirectory`, `loadUserSettings` (Task 2); Tasks 4–5
- Produces:
  - `var errOrchestratorAlreadyRunning = errors.New("orchestrator already running")`
  - `func acquireOrchestratorLock(lockPath string) (*os.File, error)` — `flock(LOCK_EX|LOCK_NB)`, truncates the file, writes the pid
  - `func readRunningOrchestratorPID(lockPath string) (pid int, running bool)` — `running` is true only if the lock is currently held
  - `func ensureOrchestratorRunning(dir userDirectory) error` — if the socket answers, return. Otherwise spawn `os.Executable() _orchestrator` with `Setsid`, stdout/stderr appended to `crash.log`, then `Release`. Poll `list` every 20ms for up to 2s.
  - `func stopOrchestrator(dir userDirectory) (wasRunning bool, err error)` — SIGTERM, poll the lock for up to 2s, then error `orchestrator <pid> did not stop`
  - `func runOrchestratorProcess(dir userDirectory, bar menuBar, runMenuBarEventLoop func())` — the full startup sequence below
  - `func playFinishAlert(timerName string, settings userSettings)` — runs `afplay /System/Library/Sounds/<sound>.aiff` (skipped if `none`), then `osascript -e 'display notification "<name> finished" with title "tt"'` (skipped if disabled). Both run synchronously, and errors are logged.

- [ ] **Step 1: Write the failing tests** (dirs from `os.MkdirTemp("/tmp", "tt")`)

`TestSecondLockAcquireFails` — the first `acquireOrchestratorLock` succeeds. A second one on the same path returns `errOrchestratorAlreadyRunning` *(Review Focus 2)*. After `Close()` on the first, `readRunningOrchestratorPID` returns `running == false`.
`TestReadRunningOrchestratorPIDWhileHeld` — while held: `(os.Getpid(), true)`.
`TestStopOrchestratorWhenNoneRunning` — returns `(false, nil)`.

- [ ] **Step 2: Run, verify FAIL** — `go test -race ./...`

- [ ] **Step 3: Implement**

`runOrchestratorProcess`, in this order:
1. Point the `log` output at the crash log with `log.LstdFlags` and prefix `ERROR ` using `log.Lmsgprefix`. Write the header `=== orchestrator <pid> started <time.RFC3339>`.
2. `acquireOrchestratorLock`. On failure, exit 0 quietly (another orchestrator won the race).
3. Only now `os.Remove` the stale socket, then `net.Listen("unix", …)`.
4. `signal.NotifyContext(SIGTERM, SIGINT)`. Build the orchestrator with `defaultStartupGracePeriod`, set the package-level `stopTimerFromMenuBar` hook (Task 7) to call `go orchestrator.stopTimer(id)`, then `go serveOrchestratorRequests`, then `go func(){ orchestrator.run(ctx); os.Remove(socket); os.Exit(0) }()`.
5. Call `runMenuBarEventLoop()` on the main goroutine (it blocks).

- [ ] **Step 4: Run, verify PASS** — `go test -race ./...`

- [ ] **Step 5: Commit** — `git commit -m "feat: orchestrator process lifecycle and finish alert"`

---

### Task 7: AppKit menu bar (cgo)

**Files:**
- Create: `menu_bar_darwin.go`, `menu_bar_darwin.m`

**Interfaces:**
- Consumes: `menuBar`, `menuBarColor` (Task 3)
- Produces:
  - `type appKitMenuBar struct{}`, which implements `menuBar`
  - `func runAppKitEventLoop()` — sets activation policy Accessory and calls `[NSApp run]`; must be called on the main goroutine
  - `var stopTimerFromMenuBar func(id int)` — set by Task 6, called from the exported `//export ttMenuBarStopClicked(timerID C.int)`
  - C API in the `.m` file: `void ttRunEventLoop(void); void ttAddTimerItem(int timerID, const char *name, int colorIndex); void ttShowRemainingTime(int timerID, const char *remainingText); void ttRemoveTimerItem(int timerID);`

- [ ] **Step 1: Implement**

- `#cgo CFLAGS: -x objective-c -mmacosx-version-min=13.0` and `#cgo LDFLAGS: -framework AppKit`.
- `func init() { runtime.LockOSThread() }` goes in `menu_bar_darwin.go`.
- In C, convert `const char *` to `NSString` **before** `dispatch_async` to the main queue, because Go frees the C string right after the call returns.
- Keep an `NSMutableDictionary<NSNumber*, NSStatusItem*>` plus the name for each item.
- Title = `NSAttributedString`: the name in the system color for `colorIndex` (same order as `menuBarColor`), a space, then the remaining text in `[NSFont monospacedDigitSystemFontOfSize:0 weight:NSFontWeightRegular]` with `labelColor`.
- Each item's menu has one "Stop" item, whose target/action calls `ttMenuBarStopClicked`.

- [ ] **Step 2: Verify it builds** — `go build -o tt . && go vet ./...` — Expected: no errors.

- [ ] **Step 3: Commit** — `git commit -m "feat: AppKit menu bar items via cgo"`

(Visual checks happen in Task 10.)

---

### Task 8: CLI commands and main dispatch

**Files:**
- Create: `main.go`, `cli_commands.go`
- Test: `cli_commands_test.go`

**Interfaces:**
- Consumes: everything above; `summarizeCrashLog`/`formatCrashReports` come from Task 9 — so Task 8 ships `doctor` as a stub that prints `No crashes recorded`, and Task 9 replaces it
- Produces:
  - `func runCommandLine(arguments []string, stdout, stderr io.Writer) (exitCode int)`
  - `func resolveStartArguments(words []string, aliases map[string]time.Duration) (name string, d time.Duration, err error)` — a single non-duration word is an alias lookup. An unknown alias gives `unknown alias "x" (saved: poms, zz)`, or `(saved: none)`.
  - `func formatTimerTable(timers []timerSnapshot, now time.Time) string` — `text/tabwriter` with padding 2; ENDS AT uses layout `15:04`, local time
  - `func editorCommandLine(editorEnvironmentValue string) []string`
  - `const usageText` — lists the 8 commands from the spec's table

`main()`: if `os.Args[1] == "_orchestrator"`, call `runOrchestratorProcess(dir, appKitMenuBar{}, runAppKitEventLoop)`. Otherwise call `os.Exit(runCommandLine(os.Args[1:], os.Stdout, os.Stderr))`.

Command behavior (the exact copy comes from the spec):
- `start`: `loadUserSettings` first (an invalid config is an error) → `resolveStartArguments` → `ensureOrchestratorRunning` → send `start` → print `Timer started with id <id>\nMain pid is <pid>\n`.
- `stop all`: `stopOrchestrator`. If `wasRunning` is false, print `No timers running`.
- `stop <id>`: send `stop`. `errNoOrchestratorRunning` becomes `No timer with id <id>` with exit code 1.
- `ls`: send `list`. With no orchestrator or no timers, print `No timers running`.
- `sets <duration…> <name>`: `validateAliasName` → `parseTimerDuration` → `saveTimerAlias` → `Alias poms saved (25m)` or `Alias poms updated (25m)`.
- `config`: `writeSettingsTemplateIfMissing`, then run `editorCommandLine(os.Getenv("EDITOR"))` plus the path, with stdio attached.
- Anything else: print the usage to stderr and exit 1.

- [ ] **Step 1: Write the failing tests**

`TestResolveStartArguments` — `["25","min"]→("",25m)`; `["poms"]`→`("poms",25m)` with aliases `{poms:25m}`; `["nope"]`→an error containing `unknown alias "nope" (saved: poms)`; `["poms","5"]`→an error.
`TestFormatTimerTable` — fixed `now`, two timers (`poms` ending `now+24m13s`, `t2` ending `now+4m10s`). Expected text: header `ID  NAME  LEFT   ENDS AT`, then rows with `24:13` and `04:10`, with exact spacing as tabwriter produces it.
`TestEditorCommandLine` *(Review Focus 5)* — `""→["nano"]`, `"vim"→["vim"]`, `"code --wait"→["code","--wait"]`.
`TestRunCommandLineUnknownCommand` — `["bogus"]` returns exit code 1, and stderr contains `usage:`.
`TestRunCommandLineSetsRejectsBadName` — `HOME` set to a temp dir via `t.Setenv`: `["sets","25m","Toolong123"]` returns exit code 1, and stdout is empty.

- [ ] **Step 2: Run, verify FAIL** — `go test -race ./...`

- [ ] **Step 3: Implement**

- [ ] **Step 4: Run, verify PASS** — `go test -race ./... && go build -o tt .`

- [ ] **Step 5: Commit** — `git commit -m "feat: tt CLI commands"`

---

### Task 9: tt doctor

**Files:**
- Create: `crash_doctor.go`
- Modify: `cli_commands.go` (replace the doctor stub)
- Test: `crash_doctor_test.go`

**Interfaces:**
- Produces:
  - `type crashReport struct { startedAt string; orchestratorPID int; message string; ownFrames []string }`
  - `func summarizeCrashLog(logText string, maximumReports int) []crashReport` — returns the most recent reports last
  - `func formatCrashReports(reports []crashReport) string` — `No crashes recorded` when empty

The parsing rules are fixed by the spec:
- Blocks start at lines beginning `=== orchestrator `; parse the pid and the time from the header.
- A block is reported if it contains a line with ` ERROR ` (from `log`) or a line starting `panic:` or `fatal error:`.
- `message` = the first such line, with the timestamp and `ERROR ` removed.
- `ownFrames`: a function line starting `main.` followed by a tab-indented `/path/file.go:123 +0x…` line becomes `file.go:123 main.funcName`. Every other frame is dropped.

- [ ] **Step 1: Write the failing test**

`TestSummarizeCrashLog` — a fixture string with 5 blocks: clean, a runtime panic (a `panic: boom` line, a `goroutine 7 [running]:` line, a `runtime.gopanic` frame, then a `main.runCountdownTimer` frame at `/x/countdown_timer.go:41 +0x1c`), clean, an `ERROR timer 2 panic: nil map` block, and an `ERROR listen unix: address in use` block. With `maximumReports` 3, the result is the last 3 reportable blocks in order. The panic report has `message == "panic: boom"` and `ownFrames == ["countdown_timer.go:41 main.runCountdownTimer"]`.
`TestFormatCrashReportsEmpty` → `"No crashes recorded\n"`.

- [ ] **Step 2: Run, verify FAIL** — `go test ./...`

- [ ] **Step 3: Implement, and wire `doctor` to read `crash.log`** (a missing file means `No crashes recorded`)

- [ ] **Step 4: Run, verify PASS** — `go test -race ./...`

- [ ] **Step 5: Commit** — `git commit -m "feat: tt doctor crash summaries"`

---

### Task 10: End-to-end verification on the real desktop

**Files:** none (unless the checks find bugs)

- [ ] **Step 1: Install** — `go install` then `which tt` → it should print `$(go env GOPATH)/bin/tt`.
- [ ] **Step 2: Start and list** — `tt sets 25min poms`, then `tt start poms`, then `tt start 1m`. Expected: `Timer started with id 1` / `id 2`, the same `Main pid`, and `tt ls` shows both rows.
- [ ] **Step 3: Visual check** — two menu bar items: `poms` in orange, `t2` in blue. The countdown width doesn't jitter. Toggle light/dark mode in System Settings, and both colors should adapt.
- [ ] **Step 4: Finish** — wait for `t2` to finish: the item disappears, the Glass sound plays at the current volume, and a notification says `t2 finished`.
- [ ] **Step 5: Stop paths** — click poms → Stop: the item disappears. Then `tt ls` prints `No timers running`, and `pgrep -f "tt _orchestrator"` prints nothing.
- [ ] **Step 6: Stop all and max** — set `max_timers = 2` through `tt config`. Start 3 timers: the third shows the max_timers error. `tt stop all` → no orchestrator process left.
- [ ] **Step 7: Doctor** — `tt doctor` prints `No crashes recorded` (or a readable report).
- [ ] **Step 8: Commit any fixes** — `git commit -am "fix: issues found in end-to-end check"`
