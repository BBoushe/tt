package main

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPickFirstUnusedColor(t *testing.T) {
	all := []menuBarColor{0, 1, 2, 3, 4, 5, 6, 7}
	cases := []struct {
		inUse []menuBarColor
		want  menuBarColor
	}{
		{nil, orangeMenuBarColor},
		{[]menuBarColor{orangeMenuBarColor}, blueMenuBarColor},
		{[]menuBarColor{orangeMenuBarColor, greenMenuBarColor}, blueMenuBarColor},
		{all, orangeMenuBarColor},
	}
	for _, c := range cases {
		if got := pickFirstUnusedColor(c.inUse); got != c.want {
			t.Errorf("pickFirstUnusedColor(%v) = %d, want %d", c.inUse, got, c.want)
		}
	}
}

// runUntilCall runs the timer, cancels its context once the fake records wantCall, and returns after the timer exits.
func runUntilCall(t *testing.T, timer timerSnapshot, settings userSettings, bar *fakeMenuBar, notify func(string), wantCall func(call string) bool) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan struct{})
	go func() {
		runCountdownTimer(ctx, timer, settings, bar, notify, func(int) { t.Error("reportFinished must not be called") })
		close(finished)
	}()
	deadline := time.After(3 * time.Second)
	for !slices.ContainsFunc(bar.recordedCalls(), wantCall) {
		select {
		case <-deadline:
			cancel()
			t.Fatalf("expected call never recorded; calls = %v", bar.recordedCalls())
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("timer did not exit after cancel")
	}
}

func TestCountdownTimerEntersOvertime(t *testing.T) {
	bar := &fakeMenuBar{}
	timer := timerSnapshot{ID: 7, Name: "poms", EndsAt: time.Now().Add(1200 * time.Millisecond)}
	settings := userSettings{finishSound: "Glass", finishNotificationEnabled: true, overtimeSoundInterval: time.Second}
	var notified []string
	runUntilCall(t, timer, settings, bar, func(name string) { notified = append(notified, name) },
		func(call string) bool { return call == "overtime 7 −00:02" })

	want := []string{"show 7 00:02", "show 7 00:01", "dialog 7 poms", "sound 7 Glass", "overtime 7 −00:01", "sound 7 Glass", "overtime 7 −00:02", "remove 7"}
	if got := bar.recordedCalls(); !reflect.DeepEqual(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(notified, []string{"poms"}) {
		t.Errorf("notifications = %v", notified)
	}
}

func TestCountdownTimerSilentOvertime(t *testing.T) {
	bar := &fakeMenuBar{}
	timer := timerSnapshot{ID: 1, Name: "quiet", EndsAt: time.Now().Add(100 * time.Millisecond)}
	settings := userSettings{finishSound: "none", overtimeSoundInterval: time.Second}
	runUntilCall(t, timer, settings, bar, func(string) { t.Error("notification must not be posted") },
		func(call string) bool { return strings.HasPrefix(call, "overtime ") })

	calls := bar.recordedCalls()
	if !slices.Contains(calls, "dialog 1 quiet") {
		t.Errorf("no dialog in %v", calls)
	}
	for _, call := range calls {
		if strings.HasPrefix(call, "sound ") {
			t.Errorf("unexpected %q", call)
		}
	}
}

func TestCountdownTimerSkipsMissedRepeatsAfterSleep(t *testing.T) {
	bar := &fakeMenuBar{}
	timer := timerSnapshot{ID: 2, Name: "slept", EndsAt: time.Now().Add(-10 * time.Second)}
	settings := userSettings{finishSound: "Glass", overtimeSoundInterval: 3 * time.Second}
	runUntilCall(t, timer, settings, bar, func(string) {},
		func(call string) bool { return strings.HasPrefix(call, "overtime ") })

	sounds := 0
	for _, call := range bar.recordedCalls() {
		if strings.HasPrefix(call, "sound ") {
			sounds++
		}
	}
	if sounds != 2 {
		t.Errorf("sounds = %d, want 2 (calls %v)", sounds, bar.recordedCalls())
	}
}

func TestCountdownTimerCancelledRemovesItemWithoutAlert(t *testing.T) {
	bar := &fakeMenuBar{}
	timer := timerSnapshot{ID: 3, Name: "x", EndsAt: time.Now().Add(time.Minute)}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	runCountdownTimer(ctx, timer, defaultUserSettings(), bar,
		func(string) { t.Error("notification must not be posted") },
		func(int) { t.Error("reportFinished must not be called") })

	want := []string{"show 3 01:00", "remove 3"}
	if got := bar.recordedCalls(); !reflect.DeepEqual(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

func TestCountdownTimerPanicInAlertStillReportsFinished(t *testing.T) {
	bar := &fakeMenuBar{}
	timer := timerSnapshot{ID: 4, Name: "x", EndsAt: time.Now().Add(-time.Second)}
	reported := 0
	runCountdownTimer(context.Background(), timer, defaultUserSettings(), bar,
		func(string) { panic("boom") },
		func(id int) { reported++ })
	if reported != 1 {
		t.Errorf("reportFinished called %d times, want 1", reported)
	}
}
