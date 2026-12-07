package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const crashHeaderPrefix = "=== orchestrator "

type crashReport struct {
	startedAt       string
	orchestratorPID int
	message         string
	ownFrames       []string
}

// summarizeCrashLog returns the last maximumReports reportable startup blocks, most recent last.
func summarizeCrashLog(logText string, maximumReports int) []crashReport {
	var reports []crashReport
	var current *crashReport
	flush := func() {
		if current != nil && current.message != "" {
			reports = append(reports, *current)
		}
	}
	lines := strings.Split(logText, "\n")
	for i, line := range lines {
		if rest, isHeader := strings.CutPrefix(line, crashHeaderPrefix); isHeader {
			flush()
			current = &crashReport{}
			pid, startedAt, _ := strings.Cut(rest, " started ")
			current.orchestratorPID, _ = strconv.Atoi(pid)
			current.startedAt = strings.TrimSpace(startedAt)
			continue
		}
		if current == nil {
			continue
		}
		if current.message == "" {
			if _, message, isLogged := strings.Cut(line, " ERROR "); isLogged {
				current.message = message
			} else if strings.HasPrefix(line, "panic:") || strings.HasPrefix(line, "fatal error:") ||
				strings.HasPrefix(line, "SIG") || strings.Contains(line, "*** Terminating app") {
				current.message = line
			}
		}
		if strings.HasPrefix(line, "main.") && i+1 < len(lines) && strings.HasPrefix(lines[i+1], "\t") {
			if frame, ok := ownFrame(line, lines[i+1]); ok {
				current.ownFrames = append(current.ownFrames, frame)
			}
		}
	}
	flush()
	if len(reports) > maximumReports {
		reports = reports[len(reports)-maximumReports:]
	}
	return reports
}

// ownFrame turns "main.f(0x1)" + "\t/path/file.go:41 +0x1c" into "file.go:41 main.f".
func ownFrame(functionLine, locationLine string) (string, bool) {
	paren := strings.LastIndex(functionLine, "(")
	location, _, _ := strings.Cut(strings.TrimSpace(locationLine), " ")
	if paren < 0 || !strings.Contains(location, ".go:") {
		return "", false
	}
	return filepath.Base(location) + " " + functionLine[:paren], true
}

func formatCrashReports(reports []crashReport) string {
	if len(reports) == 0 {
		return "No crashes recorded\n"
	}
	var out strings.Builder
	for i, report := range reports {
		if i > 0 {
			out.WriteString("\n")
		}
		fmt.Fprintf(&out, "%s  orchestrator %d\n  %s\n", report.startedAt, report.orchestratorPID, report.message)
		for _, frame := range report.ownFrames {
			fmt.Fprintf(&out, "  %s\n", frame)
		}
	}
	return out.String()
}

func runDoctor(stdout io.Writer) error {
	dir, err := openUserDirectory()
	if err != nil {
		return err
	}
	logBytes, err := os.ReadFile(dir.crashLogPath())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	fmt.Fprint(stdout, formatCrashReports(summarizeCrashLog(string(logBytes), 3)))
	return nil
}
