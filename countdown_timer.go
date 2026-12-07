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

type finishAlertFunc func(timerName string)

func runCountdownTimer(ctx context.Context, timer timerSnapshot, bar menuBar, alertTimerFinished finishAlertFunc, reportFinished func(id int)) {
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
	bar.removeTimerItem(timer.ID)
	alertTimerFinished(timer.Name)
	reportFinished(timer.ID)
}
