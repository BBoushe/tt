package main

import (
	"fmt"
	"log"
	"os/exec"
)

func postFinishNotification(timerName string) {
	script := fmt.Sprintf(`display notification "%s finished" with title "tt"`, timerName)
	if err := exec.Command("osascript", "-e", script).Run(); err != nil {
		log.Printf("finish notification failed: %v", err)
	}
}
