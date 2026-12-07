package main

import (
	"context"
	"log"
	"runtime/debug"
	"time"
)

type timerSnapshot struct {
	ID     int          `json:"id"`
	Name   string       `json:"name"`
	Color  menuBarColor `json:"color"`
	EndsAt time.Time    `json:"ends_at"`
}

func runCountdownTimer(ctx context.Context, timer timerSnapshot, settings userSettings, bar menuBar, postFinishNotification func(timerName string), reportFinished func(id int)) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("timer %d panic: %v\n%s", timer.ID, recovered, debug.Stack())
			bar.removeTimerItem(timer.ID)
			reportFinished(timer.ID)
		}
	}()

	wait := time.NewTimer(time.Hour)
	defer wait.Stop()
	for {
		remaining := time.Until(timer.EndsAt)
		if remaining <= 0 {
			break
		}
		bar.showRemainingTime(timer.ID, formatRemainingTime(remaining))
		untilNextWholeSecond := remaining % time.Second
		if untilNextWholeSecond == 0 {
			untilNextWholeSecond = time.Second
		}
		wait.Reset(untilNextWholeSecond)
		select {
		case <-ctx.Done():
			bar.removeTimerItem(timer.ID)
			return
		case <-wait.C:
		}
	}
	bar.showFinishedDialog(timer.ID, timer.Name)
	if settings.finishSound != "none" {
		bar.playFinishSound(timer.ID, settings.finishSound)
	}
	if settings.finishNotificationEnabled {
		postFinishNotification(timer.Name)
	}
	// Overtime ends only through ctx, when the orchestrator removes the timer.
	nextSoundAt := settings.overtimeSoundInterval // 0 means never repeat
	for {
		elapsed := time.Since(timer.EndsAt)
		if nextSoundAt > 0 && elapsed >= nextSoundAt && settings.finishSound != "none" {
			bar.playFinishSound(timer.ID, settings.finishSound)
			nextSoundAt = (elapsed/settings.overtimeSoundInterval + 1) * settings.overtimeSoundInterval // skip repeats missed while asleep
		}
		overtimeText := formatRemainingTime(-elapsed)
		if elapsed == 0 {
			overtimeText = "−00:00" // formatRemainingTime(0) has no sign
		}
		bar.showOvertime(timer.ID, overtimeText)
		wait.Reset(time.Second - elapsed%time.Second)
		select {
		case <-ctx.Done():
			bar.removeTimerItem(timer.ID)
			return
		case <-wait.C:
		}
	}
}
