package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"
)

const usageText = `usage:
  tt start <duration> [name]   start a timer, optionally named (1-8 chars)
  tt start <alias> [name]      start a timer from a saved alias
  tt start ... --color=<name>  pick a timer color (see tt colors)
  tt stop <id>                 stop one timer
  tt stop all                  stop all timers
  tt ls                        list running timers
  tt colors                    list timer colors
  tt la                        list saved aliases
  tt rm <alias>|all            remove a saved alias, or all of them
  tt sets <duration> <name>    save a duration alias
  tt config                    edit ~/.tt/config
  tt doctor                    show recorded crashes

durations:
  25                           a single number is minutes
  1 30                         hours minutes
  1 30 15                      hours minutes seconds
  25m, 1h30m, 90s, 25 min      with units (up to 999h)
`

func runCommandLine(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) == 0 {
		fmt.Fprint(stderr, usageText)
		return 1
	}
	command, rest := arguments[0], arguments[1:]
	var err error
	switch {
	case command == "start" && len(rest) > 0:
		err = runStart(rest, stdout)
	case command == "stop" && len(rest) == 1:
		err = runStop(rest[0], stdout)
	case command == "colors" && len(rest) == 0:
		fmt.Fprint(stdout, formatColorList(writerSupportsColor(stdout)))
	case command == "ls" && len(rest) == 0:
		err = runList(stdout)
	case command == "la" && len(rest) == 0:
		err = runListAliases(stdout)
	case command == "rm" && len(rest) == 1:
		err = runRemoveAliases(rest[0], stdout)
	case command == "sets" && len(rest) >= 2:
		err = runSets(rest, stdout)
	case command == "config" && len(rest) == 0:
		err = runConfig(stdout, stderr)
	case command == "doctor" && len(rest) == 0:
		err = runDoctor(stdout)
	default:
		fmt.Fprint(stderr, usageText)
		return 1
	}
	if err != nil {
		fmt.Fprintf(stderr, "tt: %v\n", err)
		return 1
	}
	return 0
}

func isOrchestratorGone(err error) bool {
	return errors.Is(err, errNoOrchestratorRunning) || err.Error() == errOrchestratorStopped.Error()
}

func runStart(words []string, stdout io.Writer) error {
	words, color, err := splitColorFlag(words)
	if err != nil {
		return err
	}
	if len(words) == 0 {
		return errors.New(strings.TrimSuffix(usageText, "\n"))
	}
	dir, err := openUserDirectory()
	if err != nil {
		return err
	}
	if _, err := loadUserSettings(dir.configPath()); err != nil {
		return err
	}
	aliases, err := loadTimerAliases(dir.aliasesPath())
	if err != nil {
		return err
	}
	aliasName, timerName, duration, err := resolveNamedStartArguments(words, aliases)
	if err != nil {
		return err
	}
	colorRequestName := ""
	if color != automaticMenuBarColor {
		colorRequestName = color.String()
	}
	if err := ensureOrchestratorRunning(dir); err != nil {
		return err
	}
	response, err := sendOrchestratorRequest(dir.socketPath(), orchestratorRequest{Kind: "start", Name: cmp.Or(timerName, aliasName), Duration: duration, Color: colorRequestName})
	if err != nil {
		return err
	}
	fmt.Fprint(stdout, formatStartMessage(aliasName, timerName, response.Timer.ID, duration, response.OrchestratorPID))
	return nil
}

func runStop(target string, stdout io.Writer) error {
	dir, err := openUserDirectory()
	if err != nil {
		return err
	}
	if target == "all" {
		wasRunning, err := stopOrchestrator(dir)
		if err == nil && wasRunning {
			fmt.Fprintln(stdout, "Stopped all timers")
		} else if err == nil {
			fmt.Fprintln(stdout, "No timers running")
		}
		return err
	}
	id, err := strconv.Atoi(target)
	if err != nil {
		return fmt.Errorf("invalid timer id %q\n%s", target, usageText)
	}
	_, err = sendOrchestratorRequest(dir.socketPath(), orchestratorRequest{Kind: "stop", ID: id})
	if err != nil && isOrchestratorGone(err) {
		return fmt.Errorf("No timer with id %d", id)
	}
	return err
}

func runList(stdout io.Writer) error {
	dir, err := openUserDirectory()
	if err != nil {
		return err
	}
	response, err := sendOrchestratorRequest(dir.socketPath(), orchestratorRequest{Kind: "list"})
	if err != nil && !isOrchestratorGone(err) {
		return err
	}
	if err != nil || len(response.Timers) == 0 {
		fmt.Fprintln(stdout, "No timers running")
		return nil
	}
	fmt.Fprint(stdout, formatTimerTable(response.Timers, time.Now(), writerSupportsColor(stdout)))
	return nil
}

func runListAliases(stdout io.Writer) error {
	dir, err := openUserDirectory()
	if err != nil {
		return err
	}
	aliases, err := loadTimerAliases(dir.aliasesPath())
	if err != nil {
		return err
	}
	fmt.Fprint(stdout, formatAliasTable(aliases))
	return nil
}

func runRemoveAliases(name string, stdout io.Writer) error {
	dir, err := openUserDirectory()
	if err != nil {
		return err
	}
	removed, err := removeTimerAliases(dir.aliasesPath(), name)
	if err != nil {
		return err
	}
	if name != "all" {
		fmt.Fprintf(stdout, "Alias %s removed (%s)\n", name, formatDurationShort(removed[name]))
		return nil
	}
	if len(removed) == 0 {
		fmt.Fprintln(stdout, "No aliases saved")
		return nil
	}
	descriptions := []string{}
	for _, aliasName := range slices.Sorted(maps.Keys(removed)) {
		descriptions = append(descriptions, fmt.Sprintf("%s (%s)", aliasName, formatDurationShort(removed[aliasName])))
	}
	fmt.Fprintf(stdout, "Removed all aliases: %s\n", strings.Join(descriptions, ", "))
	return nil
}

func runSets(rest []string, stdout io.Writer) error {
	name, durationWords := rest[len(rest)-1], rest[:len(rest)-1]
	if err := validateAliasName(name); err != nil {
		return err
	}
	duration, err := parseTimerDuration(durationWords)
	if err != nil {
		return err
	}
	dir, err := openUserDirectory()
	if err != nil {
		return err
	}
	replaced, err := saveTimerAlias(dir.aliasesPath(), name, duration)
	if err != nil {
		return err
	}
	verb := "saved"
	if replaced {
		verb = "updated"
	}
	fmt.Fprintf(stdout, "Alias %s %s (%s)\n", name, verb, formatDurationShort(duration))
	return nil
}

func runConfig(stdout, stderr io.Writer) error {
	dir, err := openUserDirectory()
	if err != nil {
		return err
	}
	if err := writeSettingsTemplateIfMissing(dir.configPath()); err != nil {
		return err
	}
	command := append(editorCommandLine(os.Getenv("EDITOR")), dir.configPath())
	editor := exec.Command(command[0], command[1:]...)
	editor.Stdin, editor.Stdout, editor.Stderr = os.Stdin, stdout, stderr
	return editor.Run()
}

func editorCommandLine(editorEnvironmentValue string) []string {
	if fields := strings.Fields(editorEnvironmentValue); len(fields) > 0 {
		return fields
	}
	return []string{"nano"}
}

func resolveStartArguments(words []string, aliases map[string]time.Duration) (aliasName string, d time.Duration, err error) {
	if len(words) == 1 {
		if d, found := aliases[words[0]]; found {
			return words[0], d, nil
		}
	}
	d, err = parseTimerDuration(words)
	if err != nil && len(words) == 1 && !errors.Is(err, errDurationNotPositive) && !errors.Is(err, errDurationAboveLimit) {
		return "", 0, unknownAliasError(words[0], aliases)
	}
	return "", d, err
}

// resolveNamedStartArguments reads "<duration|alias> [name]": the words as a whole win, then the last word is tried as the timer name.
func resolveNamedStartArguments(words []string, aliases map[string]time.Duration) (aliasName, timerName string, d time.Duration, err error) {
	aliasName, d, err = resolveStartArguments(words, aliases)
	if err == nil || len(words) < 2 || validateAliasName(words[len(words)-1]) != nil {
		return aliasName, "", d, err
	}
	aliasName, d, err = resolveStartArguments(words[:len(words)-1], aliases)
	if err != nil {
		return "", "", 0, err
	}
	return aliasName, words[len(words)-1], d, nil
}

func formatStartMessage(aliasName, timerName string, id int, d time.Duration, orchestratorPID int) string {
	switch {
	case aliasName != "" && timerName != "":
		return fmt.Sprintf("Started timer alias %s as %s (%s), id %d\nMain pid is %d\n", aliasName, timerName, formatDurationShort(d), id, orchestratorPID)
	case aliasName != "":
		return fmt.Sprintf("Started timer alias %s (%s), id %d\nMain pid is %d\n", aliasName, formatDurationShort(d), id, orchestratorPID)
	case timerName != "":
		return fmt.Sprintf("Timer %s started with id %d (%s)\nMain pid is %d\n", timerName, id, formatDurationShort(d), orchestratorPID)
	}
	return fmt.Sprintf("Timer started with id %d (%s)\nMain pid is %d\n", id, formatDurationShort(d), orchestratorPID)
}

func formatAliasTable(aliases map[string]time.Duration) string {
	if len(aliases) == 0 {
		return "No aliases saved\n"
	}
	names := make([]string, 0, len(aliases))
	for name := range aliases {
		names = append(names, name)
	}
	slices.Sort(names)
	var out strings.Builder
	table := tabwriter.NewWriter(&out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "NAME\tDURATION")
	for _, name := range names {
		fmt.Fprintf(table, "%s\t%s\n", name, formatDurationShort(aliases[name]))
	}
	table.Flush()
	return out.String()
}

func unknownAliasError(name string, aliases map[string]time.Duration) error {
	saved := make([]string, 0, len(aliases))
	for aliasName := range aliases {
		saved = append(saved, aliasName)
	}
	slices.Sort(saved)
	list := "none"
	if len(saved) > 0 {
		list = strings.Join(saved, ", ")
	}
	return fmt.Errorf("unknown alias %q (saved: %s)", name, list)
}

func splitColorFlag(words []string) (remainingWords []string, color menuBarColor, err error) {
	color = automaticMenuBarColor
	seen := false
	for _, word := range words {
		value, isFlag := strings.CutPrefix(word, "--color=")
		if !isFlag {
			remainingWords = append(remainingWords, word)
			continue
		}
		if seen {
			return nil, 0, errors.New("--color given more than once")
		}
		seen = true
		if color, err = parseMenuBarColorName(value); err != nil {
			return nil, 0, err
		}
	}
	return remainingWords, color, nil
}

func formatTimerTable(timers []timerSnapshot, now time.Time, useColor bool) string {
	rows := [][]string{{"ID", "NAME", "LEFT", "ENDS AT"}}
	for _, timer := range timers {
		rows = append(rows, []string{strconv.Itoa(timer.ID), timer.Name, formatRemainingTime(timer.EndsAt.Sub(now)), formatEndsAt(timer.EndsAt, now)})
	}
	var widths [3]int
	for _, row := range rows {
		for column := range widths {
			widths[column] = max(widths[column], utf8.RuneCountInString(row[column]))
		}
	}
	var out strings.Builder
	for rowIndex, row := range rows {
		for column, cell := range row {
			text := cell
			if useColor && column == 1 && rowIndex > 0 {
				text = colorizeForTerminal(cell, timers[rowIndex-1].Color)
			}
			out.WriteString(text)
			if column < len(widths) {
				out.WriteString(strings.Repeat(" ", widths[column]-utf8.RuneCountInString(cell)+2))
			}
		}
		out.WriteString("\n")
	}
	return out.String()
}
