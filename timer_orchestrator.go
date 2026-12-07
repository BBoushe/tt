package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"
)

const defaultStartupGracePeriod = 5 * time.Second

var errOrchestratorStopped = errors.New("timer orchestrator has stopped")

type runningTimer struct {
	snapshot timerSnapshot
	cancel   context.CancelFunc
}

type startRequest struct {
	name  string
	d     time.Duration
	color menuBarColor
	reply chan startReply
}

type startReply struct {
	snapshot timerSnapshot
	err      error
}

type stopRequest struct {
	id    int
	reply chan error
}

type setColorRequest struct {
	id    int
	color menuBarColor
	reply chan error
}

type listRequest struct {
	reply chan []timerSnapshot
}

// timerOrchestrator's run goroutine is the only one that touches the timers map and nextID.
type timerOrchestrator struct {
	startRequests    chan startRequest
	stopRequests     chan stopRequest
	setColorRequests chan setColorRequest
	listRequests     chan listRequest
	finishedTimerIDs chan int
	done             chan struct{}

	bar                menuBar
	loadSettings       func() (userSettings, error)
	alertTimerFinished func(timerName string, settings userSettings)
	startupGracePeriod time.Duration
}

func newTimerOrchestrator(bar menuBar, loadSettings func() (userSettings, error), alertTimerFinished func(timerName string, settings userSettings), startupGracePeriod time.Duration) *timerOrchestrator {
	return &timerOrchestrator{
		startRequests:      make(chan startRequest),
		stopRequests:       make(chan stopRequest),
		setColorRequests:   make(chan setColorRequest),
		listRequests:       make(chan listRequest),
		finishedTimerIDs:   make(chan int),
		done:               make(chan struct{}),
		bar:                bar,
		loadSettings:       loadSettings,
		alertTimerFinished: alertTimerFinished,
		startupGracePeriod: startupGracePeriod,
	}
}

func (o *timerOrchestrator) run(ctx context.Context) {
	timers := map[int]runningTimer{}
	nextID := 1
	defer func() {
		for _, timer := range timers {
			timer.cancel()
		}
		close(o.done)
	}()

	grace := time.NewTimer(o.startupGracePeriod)
	defer grace.Stop()
	removeTimer := func(id int) {
		if timer, ok := timers[id]; ok {
			timer.cancel()
			delete(timers, id)
		}
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-grace.C:
			if len(timers) == 0 {
				return
			}
		case request := <-o.startRequests:
			snapshot, err := o.startTimerGoroutine(ctx, timers, nextID, request)
			if err == nil {
				nextID++
			}
			request.reply <- startReply{snapshot, err}
		case request := <-o.stopRequests:
			if _, ok := timers[request.id]; !ok {
				request.reply <- fmt.Errorf("No timer with id %d", request.id)
				continue
			}
			removeTimer(request.id)
			request.reply <- nil
			if len(timers) == 0 {
				return
			}
		case request := <-o.setColorRequests:
			timer, ok := timers[request.id]
			if !ok {
				request.reply <- fmt.Errorf("No timer with id %d", request.id)
				continue
			}
			timer.snapshot.Color = request.color
			timers[request.id] = timer
			o.bar.setTimerColor(request.id, request.color)
			request.reply <- nil
		case request := <-o.listRequests:
			snapshots := make([]timerSnapshot, 0, len(timers))
			for _, timer := range timers {
				snapshots = append(snapshots, timer.snapshot)
			}
			sort.Slice(snapshots, func(i, j int) bool { return snapshots[i].ID < snapshots[j].ID })
			request.reply <- snapshots
		case id := <-o.finishedTimerIDs:
			if _, ok := timers[id]; !ok {
				continue
			}
			removeTimer(id)
			if len(timers) == 0 {
				return
			}
		}
	}
}

func (o *timerOrchestrator) startTimerGoroutine(ctx context.Context, timers map[int]runningTimer, id int, request startRequest) (timerSnapshot, error) {
	settings, err := o.loadSettings()
	if err != nil {
		return timerSnapshot{}, err
	}
	if len(timers) >= settings.maxTimers {
		return timerSnapshot{}, fmt.Errorf("max_timers (%d) reached — stop one with tt stop <id> or raise it with tt config", settings.maxTimers)
	}
	var colorsInUse []menuBarColor
	for _, timer := range timers {
		colorsInUse = append(colorsInUse, timer.snapshot.Color)
	}
	name := request.name
	if name == "" {
		name = fmt.Sprintf("t%d", id)
	}
	color := request.color
	if color == automaticMenuBarColor {
		color = pickFirstUnusedColor(colorsInUse)
	}
	snapshot := timerSnapshot{
		ID:    id,
		Name:  name,
		Color: color,
		// Round(0) strips the monotonic reading so time the Mac spends asleep counts.
		EndsAt: time.Now().Add(request.d).Round(0),
	}
	timerCtx, cancel := context.WithCancel(ctx)
	timers[id] = runningTimer{snapshot, cancel}
	o.bar.addTimerItem(id, name, snapshot.Color)
	go runCountdownTimer(timerCtx, snapshot, o.bar,
		func(timerName string) { o.alertTimerFinished(timerName, settings) },
		func(id int) {
			select {
			case o.finishedTimerIDs <- id:
			case <-o.done:
			}
		})
	return snapshot, nil
}

func (o *timerOrchestrator) startTimer(name string, d time.Duration, color menuBarColor) (timerSnapshot, error) {
	reply := make(chan startReply, 1)
	select {
	case o.startRequests <- startRequest{name, d, color, reply}:
		result := <-reply
		return result.snapshot, result.err
	case <-o.done:
		return timerSnapshot{}, errOrchestratorStopped
	}
}

func (o *timerOrchestrator) stopTimer(id int) error {
	reply := make(chan error, 1)
	select {
	case o.stopRequests <- stopRequest{id, reply}:
		return <-reply
	case <-o.done:
		return errOrchestratorStopped
	}
}

func (o *timerOrchestrator) setTimerColor(id int, color menuBarColor) error {
	reply := make(chan error, 1)
	select {
	case o.setColorRequests <- setColorRequest{id, color, reply}:
		return <-reply
	case <-o.done:
		return errOrchestratorStopped
	}
}

func (o *timerOrchestrator) listTimers() []timerSnapshot {
	reply := make(chan []timerSnapshot, 1)
	select {
	case o.listRequests <- listRequest{reply}:
		return <-reply
	case <-o.done:
		return nil
	}
}
