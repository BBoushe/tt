package main

import (
	"fmt"
	"strings"
	"time"
)

const maximumTimerDuration = 99 * time.Hour

// Longest words first: the replacer takes the first match at each position.
var unitWordsToSingleLetters = strings.NewReplacer(
	"minutes", "m", "minute", "m", "mins", "m", "min", "m",
	"hours", "h", "hour", "h", "hrs", "h", "hr", "h",
	"seconds", "s", "second", "s", "secs", "s", "sec", "s",
)

func parseTimerDuration(words []string) (time.Duration, error) {
	text := unitWordsToSingleLetters.Replace(strings.ToLower(strings.Join(words, "")))
	if text != "" && strings.Trim(text, "0123456789") == "" {
		text += "m"
	}
	duration, err := time.ParseDuration(text)
	if err != nil {
		return 0, fmt.Errorf("invalid duration %q", strings.Join(words, " "))
	}
	if duration <= 0 || duration > maximumTimerDuration {
		return 0, fmt.Errorf("duration %q must be positive and at most %s", strings.Join(words, " "), "99h")
	}
	return duration, nil
}

func formatRemainingTime(remaining time.Duration) string {
	totalSeconds := int((remaining + time.Second - 1) / time.Second)
	hours, minutes, seconds := totalSeconds/3600, totalSeconds/60%60, totalSeconds%60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}
	return fmt.Sprintf("%02d:%02d", minutes, seconds)
}

func formatDurationShort(d time.Duration) string {
	text := d.String()
	if trimmed, found := strings.CutSuffix(text, "m0s"); found {
		text = trimmed + "m"
	} else if trimmed, found := strings.CutSuffix(text, "h0s"); found {
		text = trimmed + "h"
	}
	if trimmed, found := strings.CutSuffix(text, "h0m"); found {
		text = trimmed + "h"
	}
	return text
}
