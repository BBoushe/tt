package main

import (
	"context"
	"reflect"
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

func TestCountdownTimerFinishesInOrder(t *testing.T) {
	bar := &fakeMenuBar{}
	timer := timerSnapshot{ID: 7, Name: "poms", EndsAt: time.Now().Add(1200 * time.Millisecond)}
	bar.addTimerItem(timer.ID, timer.Name, timer.Color)
	alertCalls := 0
	runCountdownTimer(context.Background(), timer, bar,
		func(name string) {
			if name != "poms" {
				t.Errorf("alert name = %q", name)
			}
			bar.record("alert")
			alertCalls++
		},
		func(id int) { bar.record("finished") })

	want := []string{"add 7 poms 0", "show 7 00:02", "show 7 00:01", "remove 7", "alert", "finished"}
	if got := bar.recordedCalls(); !reflect.DeepEqual(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

func TestCountdownTimerCancelledRemovesItemWithoutAlert(t *testing.T) {
	bar := &fakeMenuBar{}
	timer := timerSnapshot{ID: 3, Name: "x", EndsAt: time.Now().Add(time.Minute)}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	runCountdownTimer(ctx, timer, bar,
		func(string) { t.Error("alert must not be called") },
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
	runCountdownTimer(context.Background(), timer, bar,
		func(string) { panic("boom") },
		func(id int) { reported++ })
	if reported != 1 {
		t.Errorf("reportFinished called %d times, want 1", reported)
	}
}
