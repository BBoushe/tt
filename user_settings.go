package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type keyValueLine struct {
	lineNumber int
	key, value string
}

func parseKeyValueLines(text string) ([]keyValueLine, error) {
	var lines []keyValueLine
	for index, raw := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		key, value, found := strings.Cut(trimmed, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !found || key == "" || value == "" {
			return nil, fmt.Errorf("line %d: expected key = value", index+1)
		}
		lines = append(lines, keyValueLine{index + 1, key, value})
	}
	return lines, nil
}

type userSettings struct {
	maxTimers                 int
	finishSound               string
	finishNotificationEnabled bool
	overtimeSoundInterval     time.Duration
}

func defaultUserSettings() userSettings {
	return userSettings{maxTimers: 5, finishSound: "Glass", finishNotificationEnabled: true, overtimeSoundInterval: 30 * time.Second}
}

const userSettingsTemplate = `# tt configuration. Uncomment a line to change it.

# How many timers can run at once.
# max_timers = 5

# Sound played when a timer finishes: any name from /System/Library/Sounds, or none.
# finish_sound = Glass

# Show a macOS notification when a timer finishes.
# finish_notification = true

# Seconds between repeats of the finish sound while a timer is in overtime (0 = play once).
# overtime_sound_interval = 30
`

func parseUserSettings(text string, systemSoundExists func(name string) bool) (userSettings, error) {
	settings := defaultUserSettings()
	lines, err := parseKeyValueLines(text)
	if err != nil {
		return settings, err
	}
	for _, line := range lines {
		switch line.key {
		case "max_timers":
			n, convErr := strconv.Atoi(line.value)
			if convErr != nil || n < 1 {
				return settings, fmt.Errorf("line %d: max_timers must be a whole number of at least 1", line.lineNumber)
			}
			settings.maxTimers = n
		case "finish_sound":
			if line.value != "none" && (strings.ContainsAny(line.value, "/\\.") || !systemSoundExists(line.value)) {
				return settings, fmt.Errorf("line %d: unknown sound %q", line.lineNumber, line.value)
			}
			settings.finishSound = line.value
		case "finish_notification":
			enabled, convErr := strconv.ParseBool(line.value)
			if convErr != nil || (line.value != "true" && line.value != "false") {
				return settings, fmt.Errorf("line %d: finish_notification must be true or false", line.lineNumber)
			}
			settings.finishNotificationEnabled = enabled
		case "overtime_sound_interval":
			seconds, convErr := strconv.Atoi(line.value)
			if convErr != nil || seconds < 0 || seconds > 3600 {
				return settings, fmt.Errorf("line %d: overtime_sound_interval must be a whole number of seconds from 0 to 3600", line.lineNumber)
			}
			settings.overtimeSoundInterval = time.Duration(seconds) * time.Second
		default:
			return settings, fmt.Errorf("line %d: unknown setting %q", line.lineNumber, line.key)
		}
	}
	return settings, nil
}

func loadUserSettings(path string) (userSettings, error) {
	text, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return defaultUserSettings(), nil
	}
	if err != nil {
		return userSettings{}, err
	}
	return parseUserSettings(string(text), func(name string) bool {
		_, statErr := os.Stat("/System/Library/Sounds/" + name + ".aiff")
		return statErr == nil
	})
}

func writeSettingsTemplateIfMissing(path string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, writeErr := file.WriteString(userSettingsTemplate)
	return errors.Join(writeErr, file.Close())
}
