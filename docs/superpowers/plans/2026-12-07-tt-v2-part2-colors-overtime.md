# tt v2 Part 2: Colors, Overtime, ENDS AT Weekday — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:**
- Timer colors can be listed (`tt colors`), chosen (`--color=teal`), seen in `tt ls`, and changed from the menu bar.
- A finished timer counts up in red with a repeating sound and an OK dialog until dismissed.
- `tt ls` shows a weekday for end times more than 24h away.

**Architecture:**
- Tasks 1–3 change only Go code and test it against `fakeMenuBar`. While they run, `appKitMenuBar` gets temporary no-op methods for each new `menuBar` call.
- Task 4 implements those calls in Objective-C (submenu, red overtime text, floating dialog panel, `NSSound`) and removes the stubs.
- Overtime runs in each timer's existing goroutine, so the count stays at one goroutine per timer.

**Tech Stack:** Go 1.27 (standard library), cgo + Objective-C with ARC (AppKit), macOS 13+.

**Spec:** `docs/superpowers/specs/2026-12-07-tt-v2-design.md`: "Part 2", "Settled details", and the ENDS AT weekday addition below. It builds on `docs/superpowers/specs/2026-12-07-tt-menu-bar-timer-design.md`.

**ENDS AT weekday (added by the user after Part 1):** when a timer ends more than 24h from now, `tt ls` shows ENDS AT as `Mon 15:04` (Go layout `"Mon 15:04"`). Otherwise it stays `15:04`.

## Global Constraints

- Everything stays in `package main` at the repo root. Standard library plus cgo/AppKit only.
- Names: functions describe behavior, variables describe intent, and long names are fine. Short idioms (`ctx`, `err`, `d`, `id`) only in small scopes. Comments only for a *why*.
- Errors go to stderr as `tt: <message>` with exit code 1. Normal output goes to stdout with exit code 0.
- Colors, in this order (it matches `menuBarColor`): orange, blue, green, pink, purple, teal, yellow, red.
- The orchestrator holds baseline goroutines plus exactly one per timer, overtime included. Nothing on the AppKit main thread may block, and every Go→AppKit call uses `dispatch_async`.
- Overtime text is `−MM:SS` / `−H:MM:SS`, with U+2212 MINUS SIGN. The elapsed time rounds up.
- With stdout not a terminal or `NO_COLOR` set, output has no ANSI codes and is byte-identical to the uncolored format.

## Review Focus

1. **An overtime timer must not lock up the process.** `tt stop <id>`, `tt stop all`, Dismiss and OK must each end it. When it's the last timer, the orchestrator still exits. Test in Task 3.
2. **Repeating sounds after the Mac sleeps** must not burst-play all the missed repeats. Schedule the next one from the current elapsed time. Test in Task 3.
3. **`tt ls` with colored names must keep its columns aligned**, and must produce exactly the old text when color is off. Test in Task 2.
4. **`--color` in odd places**: before the duration (`tt start --color=red 25m`), after an alias, repeated, empty, unknown, or with no duration. Test in Task 2.
5. **A timer stopped while its dialog is open or its sound is playing**: the dialog closes and the sound stops, because `removeTimerItem` does both. A stale dialog's OK click for an id that's already gone does nothing. Checked in Task 4 and in the manual check.

---

### Task 1: Overtime formatting, ENDS AT weekday, overtime_sound_interval setting

**Files:**
- Modify: `duration_text.go`, `duration_text_test.go`, `cli_commands.go`, `cli_commands_test.go`, `user_settings.go`, `user_settings_test.go`

**Interfaces:**
- Produces:
  - `func formatRemainingTime(remaining time.Duration) string` (same signature). A negative value gives `"−" + ` the formatted magnitude rounded up. This replaces the clamp to zero. Zero stays `"00:00"`.
  - `func formatEndsAt(endsAt, now time.Time) string` returns `endsAt.Local().Format("Mon 15:04")` when `endsAt.Sub(now) > 24*time.Hour`, otherwise `Format("15:04")`. `formatTimerTable` uses it.
  - `userSettings` gains `overtimeSoundInterval time.Duration`. The default is `30 * time.Second`, so `defaultUserSettings()` changes; update every positional struct literal (and any test that builds one).
  - Config key `overtime_sound_interval`: a whole number of seconds from 0 to 3600. Anything else is an error naming the line, like the other keys.
  - Append these lines to `userSettingsTemplate`, exactly as below, after the `finish_notification` block and one blank line before them:
    ```
    # Seconds between repeats of the finish sound while a timer is in overtime (0 = play once).
    # overtime_sound_interval = 30
    ```

- [ ] **Step 1: Write the failing tests**
  - In `TestFormatRemainingTime`, replace the `-2s → "00:00"` row with `-2*time.Second: "−00:02"`, and add `-200*time.Millisecond: "−00:01"`, `-(time.Hour): "−1:00:00"`, `0: "00:00"`.
  - `TestFormatEndsAt`, with a fixed `now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local)` (a Monday):
    - `now+2h` → `"12:00"`
    - `now+24h` → `"10:00"`
    - `now+24h+1m` → `"Tue 10:01"`
    - `now+120h` → `"Sat 10:00"`
  - `TestParseUserSettingsOverrides` adds `overtime_sound_interval = 0` → `0`. `TestParseUserSettingsRejects` adds `overtime_sound_interval = -1`, `= 3601`, `= x`, each erroring with its line number. `TestParseUserSettingsTemplateGivesDefaults` keeps passing with the new default.
- [ ] **Step 2: Run, verify FAIL** — `go test -run 'FormatRemainingTime|FormatEndsAt|ParseUserSettings' .`
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run, verify PASS** — `go test -race ./... && go vet ./...`
- [ ] **Step 5: Commit** — `git commit -m "feat: overtime formatting, ENDS AT weekday, overtime_sound_interval"`

---

### Task 2: Colors on the Go side (names, --color, tt colors, colored ls, set color)

**Files:**
- Create: `terminal_colors.go`, `terminal_colors_test.go`
- Modify: `menu_bar.go`, `menu_bar_darwin.go` (temporary stub only), `fake_menu_bar_test.go`, `timer_orchestrator.go`, `timer_orchestrator_test.go`, `orchestrator_socket.go`, `orchestrator_socket_test.go`, `orchestrator_process.go`, `cli_commands.go`, `cli_commands_test.go`

**Interfaces:**
- Consumes: `formatEndsAt` (Task 1).
- Produces, in `menu_bar.go`:
  - `const automaticMenuBarColor menuBarColor = -1`
  - `var menuBarColorNames = [menuBarColorCount]string{"orange", "blue", "green", "pink", "purple", "teal", "yellow", "red"}`
  - `func (color menuBarColor) String() string` returns its name.
  - `func parseMenuBarColorName(name string) (menuBarColor, error)` — unknown or empty name gives `unknown color "<name>" (colors: orange, blue, green, pink, purple, teal, yellow, red)`.
  - `menuBar` interface gains `setTimerColor(id int, color menuBarColor)`.
  - `var changeTimerColorFromMenuBar func(id int, color menuBarColor)`, a hook set by the orchestrator process. Its comment says the AppKit Color submenu calls it.
- Produces, in `terminal_colors.go`:
  - `func colorizeForTerminal(text string, color menuBarColor) string` wraps the text in `\x1b[38;2;R;G;Bm…\x1b[0m`. RGB values, in order: orange 255,149,0; blue 0,122,255; green 52,199,89; pink 255,45,85; purple 175,82,222; teal 48,176,199; yellow 255,204,0; red 255,59,48.
  - `func writerSupportsColor(w io.Writer) bool` is true only when `w` is an `*os.File` that is a character device and `os.Getenv("NO_COLOR") == ""`.
  - `func formatColorList(useColor bool) string` gives the 8 names, one per line, each colorized when `useColor` is set.
- Produces, in the orchestrator:
  - `func (o *timerOrchestrator) startTimer(name string, d time.Duration, color menuBarColor) (timerSnapshot, error)`. With `automaticMenuBarColor` it picks the first unused color, as today. Any other value is used as given, even if another timer has it.
  - `func (o *timerOrchestrator) setTimerColor(id int, color menuBarColor) error`, handled through a new request channel inside `run`. It updates the snapshot, then calls `bar.setTimerColor`. Unknown id gives `No timer with id <id>`.
- Produces, in the socket: `orchestratorRequest` gains `Color string \`json:"color,omitempty"\``. Empty means `automaticMenuBarColor`. Otherwise the server calls `parseMenuBarColorName` and returns its error as the response `Error`.
- Produces, in the CLI:
  - `func splitColorFlag(words []string) (remainingWords []string, color menuBarColor, err error)` pulls out a `--color=<value>` word from anywhere in the list and validates the value with `parseMenuBarColorName`, so an empty or unknown value is an error. Given twice, it errors with `--color given more than once`. With no flag, the color is `automaticMenuBarColor`.
  - `runStart` calls `splitColorFlag` **before** contacting the orchestrator. If no words remain after the flag, it's a usage error. The request's `Color` is `color.String()`, or empty for `automaticMenuBarColor`.
  - `func formatTimerTable(timers []timerSnapshot, now time.Time, useColor bool) string`. NAME is colorized when `useColor` is set. Columns are padded by visible width, two spaces apart, matching today's layout. With `useColor=false` the output must equal today's output byte for byte.
  - `tt colors` (no arguments) prints `formatColorList(writerSupportsColor(stdout))`. `tt ls` passes `writerSupportsColor(stdout)`.
  - `usageText`: change the alias line to `tt start <alias>` and add the lines `  tt start ... --color=<name>  pick a timer color (see tt colors)` and `  tt colors                  list timer colors`. Keep descriptions aligned.
- In `orchestrator_process.go`: set `changeTimerColorFromMenuBar = func(id int, color menuBarColor) { go orchestrator.setTimerColor(id, color) }`.
- In `menu_bar_darwin.go`: add a temporary no-op `func (appKitMenuBar) setTimerColor(id int, color menuBarColor) {}`, so the build passes until Task 4 replaces it.
- `fakeMenuBar` records `setTimerColor` as `"color <id> <colorIndex>"`.

- [ ] **Step 1: Write the failing tests**
  - `TestParseMenuBarColorName`: `"teal"` → `tealMenuBarColor`. `"TEAL"` and `""` both error, and the error text equals the copy above for `"TEAL"`. `tealMenuBarColor.String() == "teal"`.
  - `TestFormatColorList`: `useColor=false` → `"orange\nblue\ngreen\npink\npurple\nteal\nyellow\nred\n"`. With `true`, the first line is `"\x1b[38;2;255;149;0morange\x1b[0m"`.
  - `TestFormatTimerTableColored`: with `useColor=false`, the existing `TestFormatTimerTable` expected text is unchanged (update that test's call to pass `false`). With `useColor=true`, stripping the ANSI codes from the output gives exactly the uncolored text.
  - `TestSplitColorFlag`:
    - `["25m","--color=teal"]` → `(["25m"], tealMenuBarColor, nil)`
    - `["--color=red","1","30"]` → `(["1","30"], redMenuBarColor, nil)`
    - `["25m"]` → `(["25m"], automaticMenuBarColor, nil)`
    - `["--color=red","--color=blue","5m"]` → error `--color given more than once`
    - `["--color=","5m"]` → error `unknown color "" (colors: …)`
    - `["--color=nope","5m"]` → error `unknown color "nope" (colors: …)`
    - Also: `runCommandLine(["start","--color=nope","5m"])` with `t.Setenv("HOME", t.TempDir())` exits 1 with the unknown-color text. It returns before any orchestrator contact, because the color is validated first.
  - `TestRunCommandLineStartColorWithoutDuration`: `["start","--color=red"]` → exit 1, and stderr contains `usage:`.
  - Orchestrator tests:
    - `TestStartTimerUsesRequestedColor`: start with `redMenuBarColor`, then automatic → colors red, orange.
    - `TestSetTimerColorUpdatesSnapshotAndMenuBar`: `setTimerColor(1, tealMenuBarColor)` → `listTimers()[0].Color == teal`, and the fake recorded `"color 1 5"`. `setTimerColor(9, …)` → `No timer with id 9`.
    - Update existing calls to `startTimer(name, d, automaticMenuBarColor)`.
  - Socket test: `start {color: "blue"}` → `Timer.Color == blueMenuBarColor`. `start {color: "nope"}` → the error contains `unknown color "nope"`.
- [ ] **Step 2: Run, verify FAIL** — `go test -race ./...`
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run, verify PASS** — `go test -race ./... && go vet ./... && go build -o /tmp/tt-part2-check .`
- [ ] **Step 5: Commit** — `git commit -m "feat: timer colors (--color, tt colors, colored ls, set color)"`

---

### Task 3: Overtime on the Go side

**Files:**
- Modify: `menu_bar.go`, `menu_bar_darwin.go` (temporary stubs only), `fake_menu_bar_test.go`, `countdown_timer.go`, `countdown_timer_test.go`, `timer_orchestrator.go`, `timer_orchestrator_test.go`, `finish_alert.go`, `orchestrator_process.go`

**Interfaces:**
- Consumes: `formatRemainingTime` with negative values, and `userSettings.overtimeSoundInterval` (Task 1).
- Produces:
  - The `menuBar` interface gains:
    ```go
    showOvertime(id int, overtimeText string)   // red overtime text; the item's Stop entry reads "Dismiss"
    showFinishedDialog(id int, name string)
    playFinishSound(id int, soundName string)
    ```
    Change `removeTimerItem`'s doc comment to: "also stops the timer's sound and closes its dialog". There is no separate close call.
  - `stopTimerFromMenuBar`'s doc comment: called for Stop, Dismiss and the dialog's OK.
  - `func runCountdownTimer(ctx context.Context, timer timerSnapshot, settings userSettings, bar menuBar, postFinishNotification func(timerName string), reportFinished func(id int))` replaces the `finishAlertFunc` parameter. `finishAlertFunc` is deleted.
  - `func newTimerOrchestrator(bar menuBar, loadSettings func() (userSettings, error), postFinishNotification func(timerName string), startupGracePeriod time.Duration) *timerOrchestrator`. It passes each timer the settings loaded when that timer started.
  - `finish_alert.go`: `func postFinishNotification(timerName string)` runs only the `osascript` notification, synchronously, with errors logged. `playFinishAlert` and `afplay` are deleted. `orchestrator_process.go` passes `postFinishNotification`.
  - In `menu_bar_darwin.go`: temporary no-op methods for the three new calls, until Task 4.
  - `fakeMenuBar` records `"overtime <id> <text>"`, `"dialog <id> <name>"`, and `"sound <id> <soundName>"`.

The countdown phase is unchanged. When the time left reaches zero, these steps run in the same goroutine (the order is fixed by the spec):

```
bar.showFinishedDialog(id, name)
if settings.finishSound != "none" { bar.playFinishSound(id, settings.finishSound) }
if settings.finishNotificationEnabled { postFinishNotification(name) }
nextSoundAt := settings.overtimeSoundInterval        // 0 means never repeat
loop:
    elapsed := time.Since(timer.EndsAt)
    if nextSoundAt > 0 && elapsed >= nextSoundAt && sound != "none" {
        bar.playFinishSound(id, sound)
        nextSoundAt = (elapsed/interval + 1) * interval   // skip repeats missed while asleep
    }
    bar.showOvertime(id, formatRemainingTime(-elapsed))
    wait until the next whole second of elapsed, or ctx.Done → bar.removeTimerItem(id); return
```

An overtime timer only ends through its context, when the orchestrator removes it. It never calls `reportFinished`; only the panic path still does. The panic recovery is unchanged.

- [ ] **Step 1: Write and update the failing tests** (all with `fakeMenuBar`)
  - Replace `TestCountdownTimerFinishesInOrder` with `TestCountdownTimerEntersOvertime`.
    - Setup: timer ends in 1.2s, settings `{finishSound: "Glass", finishNotificationEnabled: true, overtimeSoundInterval: time.Second}`. Cancel the context after the fake has recorded `"overtime <id> −00:02"`.
    - The recorded calls in order:
      1. `show 00:02`
      2. `show 00:01`
      3. `dialog <id> poms`
      4. `sound <id> Glass`
      5. `overtime <id> −00:01`
      6. `sound <id> Glass` (the repeat at 1s)
      7. `overtime <id> −00:02`
      8. exactly one `remove <id>`
    - The notification func was called once with `"poms"`. `reportFinished` was never called.
  - `TestCountdownTimerSilentOvertime`: `finishSound: "none"`, `finishNotificationEnabled: false`, interval 1s. The calls contain a `dialog` and `overtime` entries, no `sound`, and the notification is never called.
  - `TestCountdownTimerSkipsMissedRepeatsAfterSleep`: `EndsAt = time.Now().Add(-10*time.Second)` (as if the Mac slept through the end), interval 3s. Cancel after the first `overtime` call. Exactly 2 `sound` calls are recorded: the one at zero, and one for the 9s repeat, not 3.
  - `TestCountdownTimerCancelledRemovesItemWithoutAlert` and the panic test keep passing with the new signature. The panic test now panics inside `postFinishNotification`.
  - Orchestrator:
    - Replace `TestRunExitsWhenLastTimerFinishes` with `TestOvertimeTimerStaysUntilStopped`. Start a 50ms timer and wait until the fake records an `overtime` call. Then `run` has **not** returned and `listTimers()` still has the timer. After `stopTimer(1)`, `run` returns.
    - `TestOvertimeKeepsOneGoroutinePerTimer`: take the settled baseline after `run` starts, start one 20ms timer, wait for `overtime`, assert the count is `baseline+1`, stop it, wait for return.
    - Update `noAlert`, `startOrchestrator` and the callers to the new signatures.
- [ ] **Step 2: Run, verify FAIL** — `go test -race ./...`
- [ ] **Step 3: Implement**
- [ ] **Step 4: Run, verify PASS** — `go test -race ./... && go vet ./... && go test -count=20 -cpu=1,2,8 -run 'Goroutine|Overtime|StopRacing' . && go build -o /tmp/tt-part2-check .`
- [ ] **Step 5: Commit** — `git commit -m "feat: overtime counting, repeating sound and dialog request"`

---

### Task 4: AppKit for colors and overtime

**Files:**
- Modify: `menu_bar_darwin.go`, `menu_bar_darwin.m`

**Interfaces:**
- Consumes: `menuBar` (with all calls from Tasks 2–3), `stopTimerFromMenuBar`, `changeTimerColorFromMenuBar`, `menuBarColorNames`.
- Produces: real implementations replacing the four no-op stubs. Each Go method frees its C strings after the C call returns. The new C API:
  ```c
  void ttShowOvertime(int timerID, const char *overtimeText);
  void ttSetTimerColor(int timerID, int colorIndex);
  void ttShowFinishedDialog(int timerID, const char *name);
  void ttPlayFinishSound(int timerID, const char *soundName);
  ```
  plus a new export, `//export ttMenuBarColorPicked(timerID C.int, colorIndex C.int)`, which calls `changeTimerColorFromMenuBar` if it's non-nil.

Required behavior (fixed by the spec):
- **Menu per item**, top to bottom:
  - A "Color" item with a submenu of 8 entries in `menuBarColor` order. Each entry's title is a colored `●` followed by the capitalized name (`● Orange`). The timer's current color has `NSControlStateValueOn`. Choosing an entry calls `ttMenuBarColorPicked(id, index)`.
  - A separator.
  - "Stop".
- **`ttSetTimerColor`** updates the stored color, redraws the title using the last remaining or overtime text (store it), and moves the checkmark.
- **`ttShowOvertime`** draws the title as the name in its color plus the overtime text in `systemRedColor`, and retitles the Stop entry to "Dismiss" (same action).
- **`ttShowFinishedDialog`** shows one `NSPanel` per timer:
  - style: titled + `NSWindowStyleMaskNonactivatingPanel`, title "tt"
  - `level = NSFloatingWindowLevel`
  - `collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorFullScreenAuxiliary`
  - `hidesOnDeactivate = NO`, `becomesKeyOnlyIfNeeded = YES`
  - content: a label `"<name> finished"` and an "OK" button
  - placement: near the top right of the main screen, each open panel offset 24pt down and left from the previous one
  - shown with `orderFrontRegardless`, never `makeKeyAndOrderFront` (it must not take focus)
  - OK calls `ttMenuBarStopClicked(id)`
  - a second call for an id that already has a panel does nothing
- **`ttPlayFinishSound`** does `[[NSSound soundNamed:name] copy]`, stores it per timer (replacing and stopping any previous one), then plays it. An unknown name does nothing.
- **`ttRemoveTimerItem`** additionally stops and drops the timer's sound, and closes and drops its panel.
- Every C function called from Go wraps its body (both before and inside the `dispatch_async` block) in `@autoreleasepool { }`. Every state change happens on the main queue. Unknown ids do nothing.

- [ ] **Step 1: Implement**
- [ ] **Step 2: Verify the build** — `go vet ./... && go test -race ./... && go build -o /tmp/tt-part2-check .`. Expected: clean. The `#error "ARC required"` guard still compiles.
- [ ] **Step 3: Commit** — `git commit -m "feat: AppKit color submenu, overtime display, finish dialog and sound"`

---

### Task 5: Manual check on the real desktop (controller + user)

- [ ] Controller, with a temporary HOME: `tt colors` (to a terminal and piped), `tt start 25m --color=teal`, `tt start 2 0 0`, `tt ls` (colored names, and a weekday for a `30h` timer), `tt start --color=nope 5m`, `tt stop all`.
- [ ] User, on screen:
  - The Color submenu changes the item's color, and the checkmark moves.
  - `tt start 5s`:
    - At zero: the dialog appears without stealing focus, the sound plays, the notification appears, and the item counts `−00:01, −00:02…` in red with Dismiss in its menu.
    - The sound repeats at 30s.
  - Each of OK, Dismiss and `tt stop <id>` removes the item, closes the dialog and stops the sound.
