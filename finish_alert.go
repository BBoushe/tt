package main

import (
	"fmt"
	"log"
	"os/exec"
)

func playFinishAlert(timerName string, settings userSettings) {
	if settings.finishSound != "none" {
		if err := exec.Command("afplay", "/System/Library/Sounds/"+settings.finishSound+".aiff").Run(); err != nil {
			log.Printf("finish sound failed: %v", err)
		}
	}
	if settings.finishNotificationEnabled {
		script := fmt.Sprintf(`display notification "%s finished" with title "tt"`, timerName)
		if err := exec.Command("osascript", "-e", script).Run(); err != nil {
			log.Printf("finish notification failed: %v", err)
		}
	}
}
