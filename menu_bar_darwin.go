package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=13.0
#cgo LDFLAGS: -framework AppKit
#include <stdlib.h>

void ttRunEventLoop(void);
void ttAddTimerItem(int timerID, const char *name, int colorIndex);
void ttShowRemainingTime(int timerID, const char *remainingText);
void ttRemoveTimerItem(int timerID);
*/
import "C"

import (
	"runtime"
	"unsafe"
)

// AppKit must run on the main OS thread, which is the one main starts on.
func init() { runtime.LockOSThread() }

type appKitMenuBar struct{}

func (appKitMenuBar) addTimerItem(id int, name string, color menuBarColor) {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	C.ttAddTimerItem(C.int(id), cName, C.int(color))
}

func (appKitMenuBar) showRemainingTime(id int, remainingText string) {
	cText := C.CString(remainingText)
	defer C.free(unsafe.Pointer(cText))
	C.ttShowRemainingTime(C.int(id), cText)
}

// Temporary no-op until the AppKit Color submenu lands.
func (appKitMenuBar) setTimerColor(id int, color menuBarColor) {}

// Temporary no-ops until the AppKit overtime UI lands.
func (appKitMenuBar) showOvertime(id int, overtimeText string) {}
func (appKitMenuBar) showFinishedDialog(id int, name string)   {}
func (appKitMenuBar) playFinishSound(id int, soundName string) {}

func (appKitMenuBar) removeTimerItem(id int) { C.ttRemoveTimerItem(C.int(id)) }

// runAppKitEventLoop blocks; call it on the main goroutine.
func runAppKitEventLoop() { C.ttRunEventLoop() }

//export ttMenuBarStopClicked
func ttMenuBarStopClicked(timerID C.int) {
	if stopTimerFromMenuBar != nil {
		stopTimerFromMenuBar(int(timerID))
	}
}
