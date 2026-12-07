package main

import (
	"reflect"
	"testing"
)

const crashLogFixture = `stray line before any header
=== orchestrator 100 started 2026-12-07T10:00:00+01:00
=== orchestrator 200 started 2026-12-07T11:00:00+01:00
panic: boom

goroutine 7 [running]:
runtime.gopanic({0x1, 0x2})
	/usr/local/go/src/runtime/panic.go:800 +0x10
main.runCountdownTimer(0xc000)
	/x/countdown_timer.go:41 +0x1c
=== orchestrator 300 started 2026-12-07T12:00:00+01:00
=== orchestrator 400 started 2026-12-07T13:00:00+01:00
2026/12/07 14:02:11 ERROR timer 2 panic: nil map
=== orchestrator 500 started 2026-12-07T14:00:00+01:00
2026/12/07 14:05:00 ERROR listen unix: address in use
`

func TestSummarizeCrashLog(t *testing.T) {
	got := summarizeCrashLog(crashLogFixture, 3)
	want := []crashReport{
		{"2026-12-07T11:00:00+01:00", 200, "panic: boom", []string{"countdown_timer.go:41 main.runCountdownTimer"}},
		{"2026-12-07T13:00:00+01:00", 400, "timer 2 panic: nil map", nil},
		{"2026-12-07T14:00:00+01:00", 500, "listen unix: address in use", nil},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
	if got := summarizeCrashLog(crashLogFixture, 2); len(got) != 2 || got[0].orchestratorPID != 400 {
		t.Fatalf("limit not applied: %#v", got)
	}
}

func TestFormatCrashReportsEmpty(t *testing.T) {
	if got := formatCrashReports(nil); got != "No crashes recorded\n" {
		t.Fatalf("got %q", got)
	}
}

func TestFormatCrashReports(t *testing.T) {
	reports := []crashReport{
		{"2026-12-07T11:00:00+01:00", 200, "panic: boom", []string{"countdown_timer.go:41 main.runCountdownTimer"}},
		{"2026-12-07T13:00:00+01:00", 400, "timer 2 panic: nil map", nil},
	}
	want := "2026-12-07T11:00:00+01:00  orchestrator 200\n  panic: boom\n  countdown_timer.go:41 main.runCountdownTimer\n\n" +
		"2026-12-07T13:00:00+01:00  orchestrator 400\n  timer 2 panic: nil map\n"
	if got := formatCrashReports(reports); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestSummarizeCrashLogReportsSignalAndNSException(t *testing.T) {
	log := "=== orchestrator 600 started t1\nSIGABRT: abort\nPC=0x1 m=0\n=== orchestrator 700 started t2\n*** Terminating app due to uncaught exception 'X'\n"
	got := summarizeCrashLog(log, 5)
	if len(got) != 2 || got[0].message != "SIGABRT: abort" || got[1].message != "*** Terminating app due to uncaught exception 'X'" {
		t.Fatalf("got %#v", got)
	}
}
