package main

import (
	"context"
	"errors"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

const testGracePeriod = time.Minute

func noAlert(string) {}

func defaultSettingsLoader() (userSettings, error) { return defaultUserSettings(), nil }

// startOrchestrator runs the orchestrator and returns it with a channel closed when run returns.
func startOrchestrator(t *testing.T, bar menuBar, load func() (userSettings, error), alert func(string), grace time.Duration) (*timerOrchestrator, <-chan struct{}) {
	t.Helper()
	o := newTimerOrchestrator(bar, load, alert, grace)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	returned := make(chan struct{})
	go func() { o.run(ctx); close(returned) }()
	return o, returned
}

// settledGoroutineCount waits for goroutines from earlier tests to exit.
func settledGoroutineCount() int {
	count, equalSamples := runtime.NumGoroutine(), 1
	for equalSamples < 5 {
		time.Sleep(10 * time.Millisecond)
		if next := runtime.NumGoroutine(); next == count {
			equalSamples++
		} else {
			count, equalSamples = next, 1
		}
	}
	return count
}

func waitForGoroutineCount(t *testing.T, want int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for runtime.NumGoroutine() != want {
		if time.Now().After(deadline) {
			t.Fatalf("goroutines = %d, want %d", runtime.NumGoroutine(), want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitForReturn(t *testing.T, returned <-chan struct{}) {
	t.Helper()
	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("run did not return within 1s")
	}
}

func TestStartTimerAssignsIncrementingIDsNamesAndColors(t *testing.T) {
	bar := &fakeMenuBar{}
	o, _ := startOrchestrator(t, bar, defaultSettingsLoader, noAlert, testGracePeriod)
	wantNames := []string{"t1", "poms", "t3"}
	passedNames := []string{"", "poms", ""}
	wantColors := []menuBarColor{orangeMenuBarColor, blueMenuBarColor, greenMenuBarColor}
	for i := range passedNames {
		snapshot, err := o.startTimer(passedNames[i], time.Hour, automaticMenuBarColor)
		if err != nil {
			t.Fatal(err)
		}
		if snapshot.ID != i+1 || snapshot.Name != wantNames[i] || snapshot.Color != wantColors[i] {
			t.Errorf("snapshot %d = %+v", i, snapshot)
		}
	}
	var adds []string
	for _, call := range bar.recordedCalls() {
		if len(call) > 3 && call[:3] == "add" {
			adds = append(adds, call)
		}
	}
	want := []string{"add 1 t1 0", "add 2 poms 1", "add 3 t3 2"}
	if !reflect.DeepEqual(adds, want) {
		t.Errorf("adds = %v, want %v", adds, want)
	}
}

func TestStartTimerRefusesPastMaxTimers(t *testing.T) {
	load := func() (userSettings, error) { s := defaultUserSettings(); s.maxTimers = 2; return s, nil }
	o, _ := startOrchestrator(t, &fakeMenuBar{}, load, noAlert, testGracePeriod)
	for range 2 {
		if _, err := o.startTimer("", time.Hour, automaticMenuBarColor); err != nil {
			t.Fatal(err)
		}
	}
	_, err := o.startTimer("", time.Hour, automaticMenuBarColor)
	want := "max_timers (2) reached — stop one with tt stop <id> or raise it with tt config"
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}

func TestStartTimerReturnsSettingsError(t *testing.T) {
	settingsErr := errors.New("bad settings")
	o, _ := startOrchestrator(t, &fakeMenuBar{}, func() (userSettings, error) { return userSettings{}, settingsErr }, noAlert, testGracePeriod)
	if _, err := o.startTimer("", time.Hour, automaticMenuBarColor); !errors.Is(err, settingsErr) {
		t.Errorf("err = %v, want %v", err, settingsErr)
	}
}

func TestGoroutineCountIsBaselinePlusRunningTimers(t *testing.T) {
	o, returned := startOrchestrator(t, &fakeMenuBar{}, defaultSettingsLoader, noAlert, testGracePeriod)
	// Wait until run is scheduled so the baseline includes it.
	o.listTimers()
	baseline := settledGoroutineCount()

	for range 3 {
		if _, err := o.startTimer("", time.Hour, automaticMenuBarColor); err != nil {
			t.Fatal(err)
		}
	}
	waitForGoroutineCount(t, baseline+3)
	for _, id := range []int{1, 2} {
		if err := o.stopTimer(id); err != nil {
			t.Fatal(err)
		}
	}
	waitForGoroutineCount(t, baseline+1)
	if err := o.stopTimer(3); err != nil {
		t.Fatal(err)
	}
	waitForReturn(t, returned)
	waitForGoroutineCount(t, baseline-1)
}

// waitForCall polls the fake until a call with the given prefix is recorded.
func waitForCall(t *testing.T, bar *fakeMenuBar, prefix string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !slices.ContainsFunc(bar.recordedCalls(), func(call string) bool { return strings.HasPrefix(call, prefix) }) {
		if time.Now().After(deadline) {
			t.Fatalf("no %q call; calls = %v", prefix, bar.recordedCalls())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestOvertimeTimerStaysUntilStopped(t *testing.T) {
	bar := &fakeMenuBar{}
	o, returned := startOrchestrator(t, bar, defaultSettingsLoader, noAlert, testGracePeriod)
	if _, err := o.startTimer("", 50*time.Millisecond, automaticMenuBarColor); err != nil {
		t.Fatal(err)
	}
	waitForCall(t, bar, "overtime ")
	select {
	case <-returned:
		t.Fatal("run returned while a timer was in overtime")
	default:
	}
	if got := o.listTimers(); len(got) != 1 {
		t.Fatalf("timers = %v", got)
	}
	if err := o.stopTimer(1); err != nil {
		t.Fatal(err)
	}
	waitForReturn(t, returned)
}

func TestOvertimeKeepsOneGoroutinePerTimer(t *testing.T) {
	bar := &fakeMenuBar{}
	o, returned := startOrchestrator(t, bar, defaultSettingsLoader, noAlert, testGracePeriod)
	o.listTimers()
	baseline := settledGoroutineCount()
	if _, err := o.startTimer("", 20*time.Millisecond, automaticMenuBarColor); err != nil {
		t.Fatal(err)
	}
	waitForCall(t, bar, "overtime ")
	waitForGoroutineCount(t, baseline+1)
	if err := o.stopTimer(1); err != nil {
		t.Fatal(err)
	}
	waitForReturn(t, returned)
}

func TestRunExitsAfterStartupGraceWithoutTimers(t *testing.T) {
	_, returned := startOrchestrator(t, &fakeMenuBar{}, defaultSettingsLoader, noAlert, 50*time.Millisecond)
	waitForReturn(t, returned)
}

func TestStopRacingFinishLeavesNoGoroutines(t *testing.T) {
	o, _ := startOrchestrator(t, &fakeMenuBar{}, defaultSettingsLoader, noAlert, testGracePeriod)
	o.listTimers()
	baseline := settledGoroutineCount()
	if _, err := o.startTimer("keepalive", time.Hour, automaticMenuBarColor); err != nil {
		t.Fatal(err)
	}
	for range 20 {
		snapshot, err := o.startTimer("", 5*time.Millisecond, automaticMenuBarColor)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(4 * time.Millisecond)
		o.stopTimer(snapshot.ID) // may legitimately report "No timer" if the finish won
	}
	waitForGoroutineCount(t, baseline+1)
}

func TestMethodsReturnErrOrchestratorStoppedAfterRun(t *testing.T) {
	o, returned := startOrchestrator(t, &fakeMenuBar{}, defaultSettingsLoader, noAlert, time.Millisecond)
	waitForReturn(t, returned)
	if _, err := o.startTimer("", time.Hour, automaticMenuBarColor); !errors.Is(err, errOrchestratorStopped) {
		t.Errorf("err = %v", err)
	}
}

func TestStartTimerUsesRequestedColor(t *testing.T) {
	o, _ := startOrchestrator(t, &fakeMenuBar{}, defaultSettingsLoader, noAlert, testGracePeriod)
	first, _ := o.startTimer("", time.Hour, redMenuBarColor)
	second, _ := o.startTimer("", time.Hour, automaticMenuBarColor)
	if first.Color != redMenuBarColor || second.Color != orangeMenuBarColor {
		t.Fatalf("got %v %v", first.Color, second.Color)
	}
}

func TestSetTimerColorUpdatesSnapshotAndMenuBar(t *testing.T) {
	bar := &fakeMenuBar{}
	o, _ := startOrchestrator(t, bar, defaultSettingsLoader, noAlert, testGracePeriod)
	if _, err := o.startTimer("", time.Hour, automaticMenuBarColor); err != nil {
		t.Fatal(err)
	}
	if err := o.setTimerColor(1, tealMenuBarColor); err != nil {
		t.Fatal(err)
	}
	if got := o.listTimers()[0].Color; got != tealMenuBarColor {
		t.Fatalf("got %v", got)
	}
	if !slices.Contains(bar.recordedCalls(), "color 1 5") {
		t.Fatalf("calls %v", bar.recordedCalls())
	}
	if err := o.setTimerColor(9, tealMenuBarColor); err == nil || err.Error() != "No timer with id 9" {
		t.Fatalf("got %v", err)
	}
}
