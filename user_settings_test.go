package main

import (
	"strings"
	"testing"
)

func alwaysTrue(string) bool { return true }

func TestParseKeyValueLinesSkipsCommentsAndBlanks(t *testing.T) {
	lines, err := parseKeyValueLines("# c\n\n max_timers = 3 \n")
	want := keyValueLine{3, "max_timers", "3"}
	if err != nil || len(lines) != 1 || lines[0] != want {
		t.Fatalf("got %v, %v", lines, err)
	}
}

func TestParseKeyValueLinesReportsLineNumber(t *testing.T) {
	_, err := parseKeyValueLines("a = 1\nbroken\n")
	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("got %v", err)
	}
}

func TestParseUserSettingsTemplateGivesDefaults(t *testing.T) {
	got, err := parseUserSettings(userSettingsTemplate, alwaysTrue)
	if err != nil || got != defaultUserSettings() {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestParseUserSettingsOverrides(t *testing.T) {
	got, err := parseUserSettings("max_timers = 2\nfinish_sound = none\nfinish_notification = false\novertime_sound_interval = 0", alwaysTrue)
	want := userSettings{maxTimers: 2, finishSound: "none", finishNotificationEnabled: false, overtimeSoundInterval: 0}
	if err != nil || got != want {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestParseUserSettingsRejects(t *testing.T) {
	for _, text := range []string{
		"unknown = 1", "max_timers = 0", "max_timers = x",
		"finish_notification = maybe", "finish_sound = ../evil", "finish_sound = Nope",
		"overtime_sound_interval = -1", "overtime_sound_interval = 3601", "overtime_sound_interval = x",
	} {
		_, err := parseUserSettings("# c\n"+text, func(name string) bool { return name != "Nope" })
		if err == nil || !strings.Contains(err.Error(), "line 2") {
			t.Errorf("%q: got %v", text, err)
		}
	}
}
