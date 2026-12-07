package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

var aliasNamePattern = regexp.MustCompile(`^[a-z0-9_-]{1,8}$`)

func validateAliasName(name string) error {
	if !aliasNamePattern.MatchString(name) {
		return fmt.Errorf("alias name %q must be 1-8 characters of a-z, 0-9, _ or -", name)
	}
	if name == "all" {
		return fmt.Errorf(`alias name "all" is reserved (tt rm all removes every alias)`)
	}
	if isPlainInteger(name) {
		return fmt.Errorf("alias name %q can't be only digits", name)
	}
	return nil
}

func loadTimerAliases(path string) (map[string]time.Duration, error) {
	aliases := map[string]time.Duration{}
	text, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return aliases, nil
	}
	if err != nil {
		return nil, err
	}
	lines, err := parseKeyValueLines(string(text))
	if err != nil {
		return nil, err
	}
	for _, line := range lines {
		if err := validateAliasName(line.key); err != nil {
			return nil, fmt.Errorf("line %d: %w", line.lineNumber, err)
		}
		d, err := parseTimerDuration(strings.Fields(line.value))
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line.lineNumber, err)
		}
		aliases[line.key] = d
	}
	return aliases, nil
}

func saveTimerAlias(path, name string, d time.Duration) (replacedExisting bool, err error) {
	if err := validateAliasName(name); err != nil {
		return false, err
	}
	aliases, err := loadTimerAliases(path)
	if err != nil {
		return false, err
	}
	_, replacedExisting = aliases[name]
	aliases[name] = d
	return replacedExisting, writeTimerAliases(path, aliases)
}

// removeTimerAliases removes one alias, or every alias when name is "all", and returns what it removed.
func removeTimerAliases(path, name string) (removed map[string]time.Duration, err error) {
	aliases, err := loadTimerAliases(path)
	if err != nil {
		return nil, err
	}
	if name == "all" {
		return aliases, writeTimerAliases(path, map[string]time.Duration{})
	}
	d, found := aliases[name]
	if !found {
		return nil, unknownAliasError(name, aliases)
	}
	delete(aliases, name)
	return map[string]time.Duration{name: d}, writeTimerAliases(path, aliases)
}

func writeTimerAliases(path string, aliases map[string]time.Duration) error {
	var out strings.Builder
	for _, aliasName := range slices.Sorted(maps.Keys(aliases)) {
		fmt.Fprintf(&out, "%s = %s\n", aliasName, formatDurationShort(aliases[aliasName]))
	}
	// rename is atomic so a failed write never truncates saved aliases
	temporaryPath := path + ".tmp"
	if err := os.WriteFile(temporaryPath, []byte(out.String()), 0o600); err != nil {
		return err
	}
	return os.Rename(temporaryPath, path)
}
