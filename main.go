package main

import (
	"os"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "_orchestrator" {
		dir, err := openUserDirectory()
		if err != nil {
			os.Stderr.WriteString("tt: " + err.Error() + "\n")
			os.Exit(1)
		}
		runOrchestratorProcess(dir, appKitMenuBar{}, runAppKitEventLoop)
		return
	}
	os.Exit(runCommandLine(os.Args[1:], os.Stdout, os.Stderr))
}
