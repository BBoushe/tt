package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

var terminalColorRGB = [menuBarColorCount][3]int{
	{255, 149, 0}, {0, 122, 255}, {52, 199, 89}, {255, 45, 85},
	{175, 82, 222}, {48, 176, 199}, {255, 204, 0}, {255, 59, 48},
}

func colorizeForTerminal(text string, color menuBarColor) string {
	rgb := terminalColorRGB[color]
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm%s\x1b[0m", rgb[0], rgb[1], rgb[2], text)
}

func writerSupportsColor(w io.Writer) bool {
	file, ok := w.(*os.File)
	if !ok || os.Getenv("NO_COLOR") != "" {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func formatColorList(useColor bool) string {
	var out strings.Builder
	for color, name := range menuBarColorNames {
		if useColor {
			name = colorizeForTerminal(name, menuBarColor(color))
		}
		out.WriteString(name + "\n")
	}
	return out.String()
}
