package main

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestResolveStartArguments(t *testing.T) {
	aliases := map[string]time.Duration{"poms": 25 * time.Minute}
	if name, d, err := resolveStartArguments([]string{"25", "min"}, aliases); err != nil || name != "" || d != 25*time.Minute {
		t.Fatalf("got %q %v %v", name, d, err)
	}
	if name, d, err := resolveStartArguments([]string{"poms"}, aliases); err != nil || name != "poms" || d != 25*time.Minute {
		t.Fatalf("got %q %v %v", name, d, err)
	}
	if _, _, err := resolveStartArguments([]string{"nope"}, aliases); err == nil || !strings.Contains(err.Error(), `unknown alias "nope" (saved: poms)`) {
		t.Fatalf("got %v", err)
	}
	if _, _, err := resolveStartArguments([]string{"nope"}, nil); err == nil || !strings.Contains(err.Error(), "(saved: none)") {
		t.Fatalf("got %v", err)
	}
	if _, _, err := resolveStartArguments([]string{"poms", "5"}, aliases); err == nil {
		t.Fatal("expected error")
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
