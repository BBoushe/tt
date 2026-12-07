package main

import (
	"strings"
	"testing"
	"time"
)

func TestParseTimerDurationAcceptsAllForms(t *testing.T) {
	cases := map[string]time.Duration{
		"25":          25 * time.Minute,
		"25m":         25 * time.Minute,
		"25 min":      25 * time.Minute,
		"25 minutes":  25 * time.Minute,
		"90s":         90 * time.Second,
		"90 sec":      90 * time.Second,
		"1h 30min":    90 * time.Minute,
		"1h30m":       90 * time.Minute,
		"2 hours":     2 * time.Hour,
		"1 HR 5 Secs": time.Hour + 5*time.Second,
	}
	for input, want := range cases {
		got, err := parseTimerDuration(strings.Fields(input))
		if err != nil || got != want {
			t.Errorf("parseTimerDuration(%q) = %v, %v; want %v", input, got, err, want)
		}
	}
}

func TestParseTimerDurationRejects(t *testing.T) {
	for _, input := range []string{"", "0", "-5m", "poms", "100h", "5 bananas"} {
		if got, err := parseTimerDuration(strings.Fields(input)); err == nil {
			t.Errorf("parseTimerDuration(%q) = %v; want error", input, got)
		}
	}
}

func TestFormatRemainingTime(t *testing.T) {
	cases := map[time.Duration]string{
		25 * time.Minute: "25:00",
		24*time.Minute + 59*time.Second + time.Millisecond:     "25:00",
		999 * time.Millisecond:                                 "00:01",
		59*time.Minute + 59*time.Second + 500*time.Millisecond: "1:00:00",
		time.Hour + 2*time.Minute + 3*time.Second:              "1:02:03",
		10 * time.Hour:   "10:00:00",
		-2 * time.Second: "00:00",
	}
	for input, want := range cases {
		if got := formatRemainingTime(input); got != want {
			t.Errorf("formatRemainingTime(%v) = %q; want %q", input, got, want)
		}
	}
}

func TestFormatDurationShort(t *testing.T) {
	cases := map[time.Duration]string{
		25 * time.Minute:          "25m",
		90 * time.Minute:          "1h30m",
		90 * time.Second:          "1m30s",
		2 * time.Hour:             "2h",
		time.Hour + 5*time.Second: "1h0m5s",
	}
	for input, want := range cases {
		if got := formatDurationShort(input); got != want {
			t.Errorf("formatDurationShort(%v) = %q; want %q", input, got, want)
		}
	}
}
