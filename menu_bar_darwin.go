package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=13.0
#cgo LDFLAGS: -framework AppKit
#include <stdlib.h>

void ttRunEventLoop(void);
void ttAddTimerItem(int timerID, const char *name, int colorIndex);
void ttShowRemainingTime(int timerID, const char *remainingText);
void ttRemoveTimerItem(int timerID);
void ttShowOvertime(int timerID, const char *overtimeText);
void ttSetTimerColor(int timerID, int colorIndex);
void ttShowFinishedDialog(int timerID, const char *name);
void ttPlayFinishSound(int timerID, const char *soundName);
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

func (appKitMenuBar) setTimerColor(id int, color menuBarColor) {
	C.ttSetTimerColor(C.int(id), C.int(color))
}

func (appKitMenuBar) showOvertime(id int, overtimeText string) {
	cText := C.CString(overtimeText)
	defer C.free(unsafe.Pointer(cText))
	C.ttShowOvertime(C.int(id), cText)
}

func (appKitMenuBar) showFinishedDialog(id int, name string) {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	C.ttShowFinishedDialog(C.int(id), cName)
}

func (appKitMenuBar) playFinishSound(id int, soundName string) {
	cName := C.CString(soundName)
	defer C.free(unsafe.Pointer(cName))
	C.ttPlayFinishSound(C.int(id), cName)
}

func (appKitMenuBar) removeTimerItem(id int) { C.ttRemoveTimerItem(C.int(id)) }

// runAppKitEventLoop blocks; call it on the main goroutine.
func runAppKitEventLoop() { C.ttRunEventLoop() }

//export ttMenuBarStopClicked
func ttMenuBarStopClicked(timerID C.int) {
	if stopTimerFromMenuBar != nil {
		stopTimerFromMenuBar(int(timerID))
	}
}

//export ttMenuBarColorPicked
func ttMenuBarColorPicked(timerID C.int, colorIndex C.int) {
	// An out-of-range color would later panic `tt ls` coloring.
	if changeTimerColorFromMenuBar == nil || colorIndex < 0 || colorIndex >= menuBarColorCount {
		return
	}
	changeTimerColorFromMenuBar(int(timerID), menuBarColor(colorIndex))
}
