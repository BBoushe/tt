package main

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const maximumTimerDuration = 999 * time.Hour

var (
	errDurationNotPositive = errors.New("duration must be positive")
	errDurationAboveLimit  = errors.New("Unable to start timer above 999h")
)

var wellFormedDuration = regexp.MustCompile(`^([0-9]+(\.[0-9]+)?(ns|us|µs|ms|s|m|h))+$`)

// Longest words first: the replacer takes the first match at each position.
var unitWordsToSingleLetters = strings.NewReplacer(
	"minutes", "m", "minute", "m", "mins", "m", "min", "m",
	"hours", "h", "hour", "h", "hrs", "h", "hr", "h",
	"seconds", "s", "second", "s", "secs", "s", "sec", "s",
)

func isPlainInteger(word string) bool {
	return word != "" && strings.Trim(word, "0123456789") == ""
}

func parseTimerDuration(words []string) (time.Duration, error) {
	joined := strings.Join(words, " ")
	invalid := func(reason string) error {
		if reason == "" {
			return fmt.Errorf("invalid duration %q", joined)
		}
		return fmt.Errorf("invalid duration %q: %s", joined, reason)
	}
	allPlain := len(words) > 0
	for _, word := range words {
		allPlain = allPlain && isPlainInteger(word)
	}

	var duration time.Duration
	if allPlain {
		if len(words) > 3 {
			return 0, invalid("use at most 3 numbers (hours minutes seconds)")
		}
		secondsPerPosition := [][]int64{{60}, {3600, 60}, {3600, 60, 1}}[len(words)-1]
		var totalSeconds int64
		for i, word := range words {
			if len(word) > 7 {
				return 0, errDurationAboveLimit
			}
			number, _ := strconv.ParseInt(word, 10, 64)
			totalSeconds += number * secondsPerPosition[i]
			if totalSeconds > int64(maximumTimerDuration/time.Second) {
				return 0, errDurationAboveLimit
			}
		}
		duration = time.Duration(totalSeconds) * time.Second
	} else {
		for i, word := range words[:max(len(words)-1, 0)] {
			if isPlainInteger(word) && strings.IndexAny(words[i+1], "0123456789") == 0 {
				return 0, invalid("mix of plain numbers and units")
			}
		}
		text := unitWordsToSingleLetters.Replace(strings.ToLower(strings.Join(words, "")))
		var err error
		if duration, err = time.ParseDuration(text); err != nil {
			if wellFormedDuration.MatchString(text) {
				return 0, errDurationAboveLimit // well-formed but ParseDuration failed: overflow
			}
			return 0, invalid("")
		}
	}
	if duration <= 0 {
		return 0, errDurationNotPositive
	}
	if duration > maximumTimerDuration {
		return 0, errDurationAboveLimit
	}
	return duration, nil
}

func formatRemainingTime(remaining time.Duration) string {
	if remaining < 0 {
		return "−" + formatRemainingTime(-remaining)
	}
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
	}
	if trimmed, found := strings.CutSuffix(text, "h0m"); found {
		text = trimmed + "h"
	}
	return text
}

func formatEndsAt(endsAt, now time.Time) string {
	if endsAt.Sub(now) > 24*time.Hour {
		return endsAt.Local().Format("Mon 15:04")
	}
	return endsAt.Local().Format("15:04")
}
