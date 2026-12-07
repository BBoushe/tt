package main

import (
	"errors"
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
		"1 30":        90 * time.Minute,
		"1 30 59":     time.Hour + 30*time.Minute + 59*time.Second,
		"1 90":        150 * time.Minute,
		"0 0 30":      30 * time.Second,
		"120h":        120 * time.Hour,
		"999h":        999 * time.Hour,
		"1 30 65":     time.Hour + 31*time.Minute + 5*time.Second,
	}
	for input, want := range cases {
		got, err := parseTimerDuration(strings.Fields(input))
		if err != nil || got != want {
			t.Errorf("parseTimerDuration(%q) = %v, %v; want %v", input, got, err, want)
		}
	}
}

func TestParseTimerDurationRejects(t *testing.T) {
	for _, input := range []string{"", "0", "-5m", "poms", "1000h", "5 bananas"} {
		if got, err := parseTimerDuration(strings.Fields(input)); err == nil {
			t.Errorf("parseTimerDuration(%q) = %v; want error", input, got)
		}
	}
}

func TestParseTimerDurationErrorMessages(t *testing.T) {
	cases := []struct {
		input    string
		sentinel error
		text     string
	}{
		{"0", errDurationNotPositive, "duration must be positive"},
		{"0 0 0", errDurationNotPositive, "duration must be positive"},
		{"1000h", errDurationAboveLimit, "Unable to start timer above 999h"},
		{"999 0 1", errDurationAboveLimit, "Unable to start timer above 999h"},
		{"99999999999999", errDurationAboveLimit, "Unable to start timer above 999h"},
		{"9999999999999999999h", errDurationAboveLimit, "Unable to start timer above 999h"},
		{"1 2 3 4", nil, `invalid duration "1 2 3 4": use at most 3 numbers (hours minutes seconds)`},
		{"1 30min", nil, `invalid duration "1 30min": mix of plain numbers and units`},
		{"1 30 min", nil, `invalid duration "1 30 min": mix of plain numbers and units`},
		{"1 2 h", nil, `invalid duration "1 2 h": mix of plain numbers and units`},
		{"poms", nil, `invalid duration "poms"`},
	}
	for _, c := range cases {
		_, err := parseTimerDuration(strings.Fields(c.input))
		if err == nil || err.Error() != c.text || (c.sentinel != nil && !errors.Is(err, c.sentinel)) {
			t.Errorf("parseTimerDuration(%q) error = %v; want %q (is %v)", c.input, err, c.text, c.sentinel)
		}
	}
}

func TestParseTimerDurationEmptyWordDoesNotPanic(t *testing.T) {
	if got, err := parseTimerDuration([]string{"1", ""}); err == nil {
		t.Errorf("parseTimerDuration([1 \"\"]) = %v; want error", got)
	}
}

func TestFormatRemainingTime(t *testing.T) {
	cases := map[time.Duration]string{
		25 * time.Minute: "25:00",
		24*time.Minute + 59*time.Second + time.Millisecond:     "25:00",
		999 * time.Millisecond:                                 "00:01",
		59*time.Minute + 59*time.Second + 500*time.Millisecond: "1:00:00",
		time.Hour + 2*time.Minute + 3*time.Second:              "1:02:03",
		10 * time.Hour:          "10:00:00",
		-2 * time.Second:        "−00:02",
		-200 * time.Millisecond: "−00:01",
		-time.Hour:              "−1:00:00",
		0:                       "00:00",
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

func TestFormatEndsAt(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local) // a Monday
	cases := map[time.Duration]string{
		2 * time.Hour:              "12:00",
		24 * time.Hour:             "10:00",
		24*time.Hour + time.Minute: "Tue 10:01",
		120 * time.Hour:            "Sat 10:00",
	}
	for offset, want := range cases {
		if got := formatEndsAt(now.Add(offset), now); got != want {
			t.Errorf("formatEndsAt(now+%v) = %q; want %q", offset, got, want)
		}
	}
}
