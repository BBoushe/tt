package main

import (
	"fmt"
	"sync"
)

type fakeMenuBar struct {
	mu    sync.Mutex
	calls []string
}

func (f *fakeMenuBar) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

func (f *fakeMenuBar) addTimerItem(id int, name string, color menuBarColor) {
	f.record(fmt.Sprintf("add %d %s %d", id, name, color))
}

func (f *fakeMenuBar) showRemainingTime(id int, remainingText string) {
	f.record(fmt.Sprintf("show %d %s", id, remainingText))
}

func (f *fakeMenuBar) removeTimerItem(id int) {
	f.record(fmt.Sprintf("remove %d", id))
}

func (f *fakeMenuBar) setTimerColor(id int, color menuBarColor) {
	f.record(fmt.Sprintf("color %d %d", id, color))
}

func (f *fakeMenuBar) showOvertime(id int, overtimeText string) {
	f.record(fmt.Sprintf("overtime %d %s", id, overtimeText))
}

func (f *fakeMenuBar) showFinishedDialog(id int, name string) {
	f.record(fmt.Sprintf("dialog %d %s", id, name))
}

func (f *fakeMenuBar) playFinishSound(id int, soundName string) {
	f.record(fmt.Sprintf("sound %d %s", id, soundName))
}

func (f *fakeMenuBar) recordedCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}
