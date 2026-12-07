# tt v2 Part 1: Durations, Messages, Aliases — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make `tt start` durations mean what the user typed (`1 30` = 1h30m, up to 999h), show the duration in every start message, check aliases first (names like `15min` are allowed), and add `tt la`.

**Architecture:** Terminal-side changes only. They live in `duration_text.go`, `timer_aliases.go` and `cli_commands.go`. The orchestrator, socket and menu bar are untouched.

**Tech Stack:** Go 1.27, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-07-tt-v2-design.md` (sections "Part 1" and "Settled details"), on top of `docs/superpowers/specs/2026-12-07-tt-menu-bar-timer-design.md`.

## Global Constraints

- Everything stays in `package main` at the repo root. Standard library only.
- Names: functions describe behavior, variables describe intent, and long names are fine. Short idioms (`ctx`, `err`, `d`, `id`) only in small scopes. Comments only for a *why*.
- Errors go to stderr as `tt: <message>` with exit code 1; normal output goes to stdout with exit code 0.
- `maximumTimerDuration = 999 * time.Hour`. Exact error copy: `Unable to start timer above 999h` and `duration must be positive`.
- Alias names: 1–8 characters of `[a-z0-9_-]`, and not all digits.
- Durations print with `formatDurationShort` (`1h30m59s`, `25m`, `120h`).

## Review Focus

1. **Existing unit forms must keep working**: `25 min`, `1 HR 5 Secs`, `1h 30min`, `90 sec`. The new run-together check must not reject a plain number followed by a unit word. Test in Task 1.
2. **A single number stays minutes** (`tt start 25` = 25m), not hours. Test in Task 1.
3. **An alias that looks like a duration takes priority, and the message says so**: alias `15min` = 20m, then `tt start 15min` starts 20m and prints `Started timer alias 15min (20m), id …`. Test in Task 2.
4. **Huge numbers give the 999h error**, never a confusing parse error or a negative-overflow duration: `99999999999999`, `9999999999999999999h`. Test in Task 1.
5. **`120h` as a single word is a duration, not an unknown alias.** `1000h` gives the 999h error, not `unknown alias`. Test in Task 2.

---

### Task 1: Duration parsing — positional numbers, 999h, overflow

**Files:**
- Modify: `duration_text.go`, `duration_text_test.go`

**Interfaces:**
- Produces:
  - `const maximumTimerDuration = 999 * time.Hour`
  - `var errDurationNotPositive = errors.New("duration must be positive")`
  - `var errDurationAboveLimit = errors.New("Unable to start timer above 999h")`
  - `func parseTimerDuration(words []string) (time.Duration, error)` (same signature). Limit violations return exactly those two sentinel errors, unwrapped, so callers can use `errors.Is` and print them as they are.

Parsing rules (fixed by the spec):
- **All words are plain integers (positional form).** 1 → minutes, 2 → hours minutes, 3 → hours minutes seconds. Any value ≥ 0 is allowed. More than 3 gives the error `invalid duration "<words>": use at most 3 numbers (hours minutes seconds)`.
  - Compute the total without overflowing: reject with `errDurationAboveLimit` as soon as any number has more than 7 digits, or the running total passes 999h.
- **Otherwise (unit form).** First, a plain-integer word followed by a word starting with a digit gives the error `invalid duration "<words>": mix of plain numbers and units`. Then join, normalize the unit words, and call `time.ParseDuration`, as today.
  - If `time.ParseDuration` fails but the normalized text is well-formed (matches `^([0-9]+(\.[0-9]+)?(ns|us|µs|ms|s|m|h))+$`), it overflowed: return `errDurationAboveLimit`.
  - Any other failure gives `invalid duration "<words>"`.
- Then: ≤ 0 → `errDurationNotPositive`; > 999h → `errDurationAboveLimit`.

- [ ] **Step 1: Update the tests**

Add to the `TestParseTimerDurationAcceptsAllForms` cases: `"1 30"→90m`, `"1 30 59"→1h30m59s`, `"1 90"→150m`, `"0 0 30"→30s`, `"120h"→120h`, `"999h"→999h`, `"1 30 65"→1h31m5s`. Keep every existing case, including `"25"→25m` and `"1 HR 5 Secs"`.

In `TestParseTimerDurationRejects`, replace `"100h"` with `"1000h"`, and keep the rest.

New test `TestParseTimerDurationErrorMessages`, asserting the exact `err.Error()` and `errors.Is` where it applies:
- `"0"` and `"0 0 0"` → `errors.Is(err, errDurationNotPositive)`, text `duration must be positive`
- `"1000h"`, `"999 0 1"`, `"99999999999999"`, `"9999999999999999999h"` → `errors.Is(err, errDurationAboveLimit)`, text `Unable to start timer above 999h`
- `"1 2 3 4"` → `invalid duration "1 2 3 4": use at most 3 numbers (hours minutes seconds)`
- `"1 30min"` → `invalid duration "1 30min": mix of plain numbers and units`
- `"poms"` → `invalid duration "poms"`

- [ ] **Step 2: Run, verify FAIL** — `go test -run 'ParseTimerDuration' .` Expected: FAIL on the new cases (for example `"1 30"` gives 130m today).

- [ ] **Step 3: Implement the rules above in `duration_text.go`**

- [ ] **Step 4: Run, verify PASS** — `go test -race ./... && go vet ./...`

- [ ] **Step 5: Commit** — `git commit -m "fix: positional h m s durations and 999h limit"`

---

### Task 2: Aliases first, start messages, `tt la`, stop-all message

**Files:**
- Modify: `timer_aliases.go`, `timer_aliases_test.go`, `cli_commands.go`, `cli_commands_test.go`

**Interfaces:**
- Consumes: `parseTimerDuration`, `errDurationNotPositive`, `errDurationAboveLimit`, `formatDurationShort` (Task 1 / existing); `loadTimerAliases` (existing).
- Produces:
  - `func validateAliasName(name string) error` (same signature). It no longer rejects duration-like names. All-digit names get the error `alias name "25" can't be only digits`.
  - `func resolveStartArguments(words []string, aliases map[string]time.Duration) (aliasName string, d time.Duration, err error)` (same signature; the first result is the alias used, or empty).
  - `func formatStartMessage(aliasName string, id int, d time.Duration, orchestratorPID int) string`
  - `func formatAliasTable(aliases map[string]time.Duration) string` — `text/tabwriter` with padding 2, header `NAME`/`DURATION`, sorted by name, durations via `formatDurationShort`. An empty map gives `"No aliases saved\n"`.

Resolution order (fixed by the spec):
1. Exactly one word and a saved alias → the alias.
2. Otherwise `parseTimerDuration(words)`.
3. One word that fails to parse with an error that is *not* `errDurationNotPositive`/`errDurationAboveLimit` → `unknownAliasError` (existing).
4. Any other error is returned as is.

The pure-integer skip in today's code goes away; step 1 handles it, since all-digit aliases can't exist.

Copy (fixed by the spec):
- Duration start: `Timer started with id 4 (1h30m)\nMain pid is 42959\n`
- Alias start: `Started timer alias poms (25m), id 4\nMain pid is 42959\n`
- `tt stop all` when the orchestrator was running: `Stopped all timers`. When none was running: `No timers running`, unchanged.
- `tt la` (no arguments) prints `formatAliasTable(loadTimerAliases(...))`.
- Add the line `  tt la                      list saved aliases` to `usageText`, after the `tt ls` line, aligned with the other descriptions.

- [ ] **Step 1: Update and add tests**

`TestValidateAliasName` — now accepts `poms`, `deep_wrk`, `a-1`, `15min`, `15m`, `1h`. Rejects `""`, `toolongname`, `Poms`, `po ms`, and `25` (error text exactly `alias name "25" can't be only digits`).

`TestResolveStartArguments`, with aliases `{poms: 25m, 15min: 20m}`. Keep the existing assertions (with `poms` still 25m), then add:
- `["15min"]` → `("15min", 20m, nil)`
- `["15", "min"]` → `("", 15m, nil)`
- `["120h"]` → `("", 120h, nil)`
- `["1000h"]` → `errors.Is(err, errDurationAboveLimit)`
- `["0"]` → `errors.Is(err, errDurationNotPositive)`
- `["1", "30"]` → `("", 90m, nil)`

`TestFormatStartMessage`:
- `("", 4, 90m, 42959)` → `"Timer started with id 4 (1h30m)\nMain pid is 42959\n"`
- `("poms", 4, 25m, 42959)` → `"Started timer alias poms (25m), id 4\nMain pid is 42959\n"`

`TestFormatAliasTable`:
- `{poms: 25m, "15min": 20m}` → `"NAME   DURATION\n15min  20m\npoms   25m\n"`
- `nil` → `"No aliases saved\n"`

`TestRunCommandLineListAliases` — with `t.Setenv("HOME", t.TempDir())`: `["la"]` → exit 0, stdout `No aliases saved\n`. Then `["sets", "25min", "poms"]`, then `["la"]` → stdout contains `poms   25m`.

- [ ] **Step 2: Run, verify FAIL** — `go test -run 'ValidateAliasName|ResolveStartArguments|FormatStartMessage|FormatAliasTable|ListAliases' .`

- [ ] **Step 3: Implement** — in `runStart`, print `formatStartMessage(aliasName, response.Timer.ID, duration, response.OrchestratorPID)`. Add the `la` case to `runCommandLine` and the stop-all message to `runStop`.

- [ ] **Step 4: Run, verify PASS** — `go test -race ./... && go vet ./... && go build -o /tmp/tt-part1-check .`

- [ ] **Step 5: Commit** — `git commit -m "feat: aliases first, start messages with duration, tt la"`
