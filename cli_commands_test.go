package main

import (
	"bytes"
	"errors"
	"reflect"
	"regexp"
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

func TestResolveNamedStartArguments(t *testing.T) {
	aliases := map[string]time.Duration{"poms": 25 * time.Minute}
	for _, c := range []struct {
		words                []string
		aliasName, timerName string
		d                    time.Duration
	}{
		{[]string{"25"}, "", "", 25 * time.Minute},
		{[]string{"25", "min"}, "", "", 25 * time.Minute},
		{[]string{"1", "30"}, "", "", 90 * time.Minute},
		{[]string{"25", "work"}, "", "work", 25 * time.Minute},
		{[]string{"1", "30", "deploy"}, "", "deploy", 90 * time.Minute},
		{[]string{"25", "min", "tea"}, "", "tea", 25 * time.Minute},
		{[]string{"1h30m", "focus"}, "", "focus", 90 * time.Minute},
		{[]string{"poms"}, "poms", "", 25 * time.Minute},
		{[]string{"poms", "write"}, "poms", "write", 25 * time.Minute},
	} {
		aliasName, timerName, d, err := resolveNamedStartArguments(c.words, aliases)
		if err != nil || aliasName != c.aliasName || timerName != c.timerName || d != c.d {
			t.Errorf("%v: got %q %q %v %v", c.words, aliasName, timerName, d, err)
		}
	}
	for words, wantError := range map[string]string{
		"nope work":         `unknown alias "nope"`,
		"25 waytoolongname": "invalid duration",
		"poms 5":            "invalid duration",
		"1000h work":        "above 999h",
		"0 work":            "must be positive",
	} {
		if _, _, _, err := resolveNamedStartArguments(strings.Fields(words), aliases); err == nil || !strings.Contains(err.Error(), wantError) {
			t.Errorf("%s: got %v, want %q", words, err, wantError)
		}
	}
}

func TestFormatStartMessage(t *testing.T) {
	if got, want := formatStartMessage("", "work", 4, 25*time.Minute, 42959), "Timer work started with id 4 (25m)\nMain pid is 42959\n"; got != want {
		t.Errorf("got %q", got)
	}
	if got, want := formatStartMessage("poms", "write", 4, 25*time.Minute, 42959), "Started timer alias poms as write (25m), id 4\nMain pid is 42959\n"; got != want {
		t.Errorf("got %q", got)
	}
	if got, want := formatStartMessage("", "", 4, 90*time.Minute, 42959), "Timer started with id 4 (1h30m)\nMain pid is 42959\n"; got != want {
		t.Errorf("got %q", got)
	}
	if got, want := formatStartMessage("poms", "", 4, 25*time.Minute, 42959), "Started timer alias poms (25m), id 4\nMain pid is 42959\n"; got != want {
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
		{ID: 3, Name: "long", EndsAt: now.Add(25 * time.Hour)},
		{ID: 4, Name: "late", EndsAt: now.Add(-2 * time.Second)},
	}, now, false)
	want := "ID  NAME  LEFT      ENDS AT\n1   poms  24:13     10:24\n2   t2    04:10     10:04\n3   long  25:00:00  Fri 11:00\n4   late  −00:02    09:59\n"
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

func TestFormatTimerTableColored(t *testing.T) {
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.Local)
	timers := []timerSnapshot{
		{ID: 1, Name: "poms", Color: tealMenuBarColor, EndsAt: now.Add(24*time.Minute + 13*time.Second)},
		{ID: 2, Name: "t2", Color: redMenuBarColor, EndsAt: now.Add(-2 * time.Second)},
	}
	colored := formatTimerTable(timers, now, true)
	if !strings.Contains(colored, colorizeForTerminal("poms", tealMenuBarColor)) {
		t.Fatalf("name not colorized: %q", colored)
	}
	stripped := regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(colored, "")
	if want := formatTimerTable(timers, now, false); stripped != want {
		t.Fatalf("got %q want %q", stripped, want)
	}
}

func TestParseMenuBarColorName(t *testing.T) {
	if color, err := parseMenuBarColorName("teal"); err != nil || color != tealMenuBarColor || color.String() != "teal" {
		t.Fatal(color, err)
	}
	want := `unknown color "TEAL" (colors: orange, blue, green, pink, purple, teal, yellow, red)`
	if _, err := parseMenuBarColorName("TEAL"); err == nil || err.Error() != want {
		t.Fatal(err)
	}
	if _, err := parseMenuBarColorName(""); err == nil {
		t.Fatal("expected error")
	}
	if automaticMenuBarColor.String() != "automatic" {
		t.Fatal(automaticMenuBarColor.String())
	}
}

func TestFormatColorList(t *testing.T) {
	if got, want := formatColorList(false), "orange\nblue\ngreen\npink\npurple\nteal\nyellow\nred\n"; got != want {
		t.Fatalf("got %q", got)
	}
	if first, _, _ := strings.Cut(formatColorList(true), "\n"); first != "\x1b[38;2;255;149;0morange\x1b[0m" {
		t.Fatalf("got %q", first)
	}
}

func TestSplitColorFlag(t *testing.T) {
	for _, c := range []struct {
		words []string
		rest  []string
		color menuBarColor
	}{
		{[]string{"25m", "--color=teal"}, []string{"25m"}, tealMenuBarColor},
		{[]string{"--color=red", "1", "30"}, []string{"1", "30"}, redMenuBarColor},
		{[]string{"25m"}, []string{"25m"}, automaticMenuBarColor},
	} {
		rest, color, err := splitColorFlag(c.words)
		if err != nil || !reflect.DeepEqual(rest, c.rest) || color != c.color {
			t.Errorf("%v: got %v %v %v", c.words, rest, color, err)
		}
	}
	for words, want := range map[string]string{
		"--color=red --color=blue 5m": "--color given more than once",
		"--color= 5m":                 `unknown color "" (colors:`,
		"--color=nope 5m":             `unknown color "nope" (colors:`,
	} {
		if _, _, err := splitColorFlag(strings.Fields(words)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", words, err)
		}
	}
}

func TestRunCommandLineStartColorErrors(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var stdout, stderr bytes.Buffer
	if code := runCommandLine([]string{"start", "--color=nope", "5m"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), `unknown color "nope"`) {
		t.Fatalf("code %d stderr %q", code, stderr.String())
	}
	stderr.Reset()
	if code := runCommandLine([]string{"start", "--color=red"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "usage:") {
		t.Fatalf("code %d stderr %q", code, stderr.String())
	}
}

func TestRunCommandLineRemovesAliases(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	run := func(arguments ...string) (string, string, int) {
		var stdout, stderr bytes.Buffer
		code := runCommandLine(arguments, &stdout, &stderr)
		return stdout.String(), stderr.String(), code
	}
	if out, _, code := run("rm", "all"); code != 0 || out != "No aliases saved\n" {
		t.Fatalf("empty rm all: %q %d", out, code)
	}
	run("sets", "25m", "poms")
	run("sets", "5m", "tea")
	if out, _, code := run("rm", "poms"); code != 0 || out != "Alias poms removed (25m)\n" {
		t.Fatalf("rm poms: %q %d", out, code)
	}
	if _, errOut, code := run("rm", "poms"); code != 1 || !strings.Contains(errOut, `unknown alias "poms" (saved: tea)`) {
		t.Fatalf("rm missing: %q %d", errOut, code)
	}
	run("sets", "1h", "zz")
	if out, _, code := run("rm", "all"); code != 0 || out != "Removed all aliases: tea (5m), zz (1h)\n" {
		t.Fatalf("rm all: %q %d", out, code)
	}
	if out, _, _ := run("la"); out != "No aliases saved\n" {
		t.Fatalf("la after rm all: %q", out)
	}
}
