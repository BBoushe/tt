package main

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
	removeTimerItem(id int)
}

// stopTimerFromMenuBar is set by the orchestrator; the AppKit code calls it when the user clicks "Stop".
var stopTimerFromMenuBar func(id int)
