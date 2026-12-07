package main

import (
	"fmt"
	"strings"
)

type menuBarColor int

const (
	orangeMenuBarColor menuBarColor = iota
	blueMenuBarColor
	greenMenuBarColor
	pinkMenuBarColor
	purpleMenuBarColor
	tealMenuBarColor
	yellowMenuBarColor
	redMenuBarColor
)

const menuBarColorCount = 8

// automaticMenuBarColor asks the orchestrator to pick the first unused color.
const automaticMenuBarColor menuBarColor = -1

var menuBarColorNames = [menuBarColorCount]string{"orange", "blue", "green", "pink", "purple", "teal", "yellow", "red"}

func (color menuBarColor) String() string {
	if color < 0 || color >= menuBarColorCount {
		return "automatic"
	}
	return menuBarColorNames[color]
}

func parseMenuBarColorName(name string) (menuBarColor, error) {
	for color, candidate := range menuBarColorNames {
		if candidate == name {
			return menuBarColor(color), nil
		}
	}
	return 0, fmt.Errorf("unknown color %q (colors: %s)", name, strings.Join(menuBarColorNames[:], ", "))
}

func pickFirstUnusedColor(colorsInUse []menuBarColor) menuBarColor {
	inUse := map[menuBarColor]bool{}
	for _, color := range colorsInUse {
		inUse[color] = true
	}
	for color := menuBarColor(0); color < menuBarColorCount; color++ {
		if !inUse[color] {
			return color
		}
	}
	return menuBarColor(len(colorsInUse) % menuBarColorCount)
}

type menuBar interface {
	addTimerItem(id int, name string, color menuBarColor)
	showRemainingTime(id int, remainingText string)
	// removeTimerItem also stops the timer's sound and closes its dialog.
	removeTimerItem(id int)
	setTimerColor(id int, color menuBarColor)
	showOvertime(id int, overtimeText string) // red overtime text; the item's Stop entry reads "Dismiss"
	showFinishedDialog(id int, name string)
	playFinishSound(id int, soundName string)
}

// stopTimerFromMenuBar is set by the orchestrator; the AppKit code calls it for Stop, Dismiss and the dialog's OK.
var stopTimerFromMenuBar func(id int)

// changeTimerColorFromMenuBar is set by the orchestrator; the AppKit Color submenu calls it.
var changeTimerColorFromMenuBar func(id int, color menuBarColor)
