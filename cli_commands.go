package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
)

const usageText = `usage:
  tt start <duration>        start a timer, e.g. tt start 25 min
  tt start <alias>           start a timer from a saved alias
  tt stop <id>               stop one timer
  tt stop all                stop all timers
  tt ls                      list running timers
  tt la                      list saved aliases
  tt sets <duration> <name>  save a duration alias
  tt config                  edit ~/.tt/config
  tt doctor                  show recorded crashes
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
	case command == "ls" && len(rest) == 0:
		err = runList(stdout)
	case command == "la" && len(rest) == 0:
		err = runListAliases(stdout)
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
	aliasName, duration, err := resolveStartArguments(words, aliases)
	if err != nil {
		return err
	}
	if err := ensureOrchestratorRunning(dir); err != nil {
		return err
	}
	response, err := sendOrchestratorRequest(dir.socketPath(), orchestratorRequest{Kind: "start", Name: aliasName, Duration: duration})
	if err != nil {
		return err
	}
	fmt.Fprint(stdout, formatStartMessage(aliasName, response.Timer.ID, duration, response.OrchestratorPID))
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
	fmt.Fprint(stdout, formatTimerTable(response.Timers, time.Now()))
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

func formatStartMessage(aliasName string, id int, d time.Duration, orchestratorPID int) string {
	if aliasName != "" {
		return fmt.Sprintf("Started timer alias %s (%s), id %d\nMain pid is %d\n", aliasName, formatDurationShort(d), id, orchestratorPID)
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

func formatTimerTable(timers []timerSnapshot, now time.Time) string {
	var out strings.Builder
	table := tabwriter.NewWriter(&out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "ID\tNAME\tLEFT\tENDS AT")
	for _, timer := range timers {
		fmt.Fprintf(table, "%d\t%s\t%s\t%s\n", timer.ID, timer.Name, formatRemainingTime(timer.EndsAt.Sub(now)), timer.EndsAt.Local().Format("15:04"))
	}
	table.Flush()
	return out.String()
}
