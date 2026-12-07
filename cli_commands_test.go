package main

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestResolveStartArguments(t *testing.T) {
	aliases := map[string]time.Duration{"poms": 25 * time.Minute, "15min": 20 * time.Minute}
	if name, d, err := resolveStartArguments([]string{"25", "min"}, aliases); err != nil || name != "" || d != 25*time.Minute {
		t.Fatalf("got %q %v %v", name, d, err)
	}
	if name, d, err := resolveStartArguments([]string{"poms"}, aliases); err != nil || name != "poms" || d != 25*time.Minute {
		t.Fatalf("got %q %v %v", name, d, err)
	}
	if _, _, err := resolveStartArguments([]string{"nope"}, aliases); err == nil || !strings.Contains(err.Error(), `unknown alias "nope" (saved: 15min, poms)`) {
		t.Fatalf("got %v", err)
	}
	if _, _, err := resolveStartArguments([]string{"nope"}, nil); err == nil || !strings.Contains(err.Error(), "(saved: none)") {
		t.Fatalf("got %v", err)
	}
	if _, _, err := resolveStartArguments([]string{"poms", "5"}, aliases); err == nil {
		t.Fatal("expected error")
	}
	for _, c := range []struct {
		words []string
		name  string
		d     time.Duration
	}{
		{[]string{"15min"}, "15min", 20 * time.Minute},
		{[]string{"15", "min"}, "", 15 * time.Minute},
		{[]string{"120h"}, "", 120 * time.Hour},
		{[]string{"1", "30"}, "", 90 * time.Minute},
	} {
		if name, d, err := resolveStartArguments(c.words, aliases); err != nil || name != c.name || d != c.d {
			t.Errorf("%v: got %q %v %v", c.words, name, d, err)
		}
	}
	if _, _, err := resolveStartArguments([]string{"1000h"}, aliases); !errors.Is(err, errDurationAboveLimit) {
		t.Errorf("1000h: %v", err)
	}
	if _, _, err := resolveStartArguments([]string{"0"}, aliases); !errors.Is(err, errDurationNotPositive) {
		t.Errorf("0: %v", err)
	}
}

func TestFormatStartMessage(t *testing.T) {
	if got, want := formatStartMessage("", 4, 90*time.Minute, 42959), "Timer started with id 4 (1h30m)\nMain pid is 42959\n"; got != want {
		t.Errorf("got %q", got)
	}
	if got, want := formatStartMessage("poms", 4, 25*time.Minute, 42959), "Started timer alias poms (25m), id 4\nMain pid is 42959\n"; got != want {
		t.Errorf("got %q", got)
	}
}

func TestFormatAliasTable(t *testing.T) {
	got := formatAliasTable(map[string]time.Duration{"poms": 25 * time.Minute, "15min": 20 * time.Minute})
	if want := "NAME   DURATION\n15min  20m\npoms   25m\n"; got != want {
		t.Errorf("got %q", got)
	}
	if got := formatAliasTable(nil); got != "No aliases saved\n" {
		t.Errorf("got %q", got)
	}
}

func TestRunCommandLineListAliases(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var stdout, stderr bytes.Buffer
	if code := runCommandLine([]string{"la"}, &stdout, &stderr); code != 0 || stdout.String() != "No aliases saved\n" {
		t.Fatal(code, stdout.String(), stderr.String())
	}
	if code := runCommandLine([]string{"sets", "25min", "poms"}, &stdout, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	stdout.Reset()
	if code := runCommandLine([]string{"la"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "poms  25m") {
		t.Fatal(code, stdout.String(), stderr.String())
	}
	if code := runCommandLine([]string{"la", "x"}, &stdout, &stderr); code != 1 {
		t.Fatal(code)
	}
}

func TestFormatTimerTable(t *testing.T) {
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.Local)
	got := formatTimerTable([]timerSnapshot{
		{ID: 1, Name: "poms", EndsAt: now.Add(24*time.Minute + 13*time.Second)},
		{ID: 2, Name: "t2", EndsAt: now.Add(4*time.Minute + 10*time.Second)},
	}, now)
	want := "ID  NAME  LEFT   ENDS AT\n1   poms  24:13  10:24\n2   t2    04:10  10:04\n"
	if got != want {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
}

func TestEditorCommandLine(t *testing.T) {
	for in, want := range map[string][]string{"": {"nano"}, "vim": {"vim"}, "code --wait": {"code", "--wait"}} {
		if got := editorCommandLine(in); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %v", in, got)
		}
	}
}

func TestRunCommandLineUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := runCommandLine([]string{"bogus"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "usage:") {
		t.Fatalf("code %d stderr %q", code, stderr.String())
	}
}

func TestRunCommandLineSetsRejectsBadName(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var stdout, stderr bytes.Buffer
	if code := runCommandLine([]string{"sets", "25m", "Toolong123"}, &stdout, &stderr); code != 1 || stdout.Len() != 0 {
		t.Fatalf("code %d stdout %q", code, stdout.String())
	}
}
