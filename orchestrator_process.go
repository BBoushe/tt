package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var errOrchestratorAlreadyRunning = errors.New("orchestrator already running")

const orchestratorPollInterval = 20 * time.Millisecond
const orchestratorWaitLimit = 2 * time.Second

func acquireOrchestratorLock(lockPath string) (*os.File, error) {
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errOrchestratorAlreadyRunning
		}
		return nil, err
	}
	// Truncate only after winning the lock, so a loser never wipes the holder's pid.
	if err := file.Truncate(0); err != nil {
		file.Close()
		return nil, err
	}
	if _, err := file.WriteString(strconv.Itoa(os.Getpid())); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func readRunningOrchestratorPID(lockPath string) (pid int, running bool) {
	file, err := os.Open(lockPath)
	if err != nil {
		return 0, false
	}
	defer file.Close()
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err == nil {
		return 0, false // we got the lock, so nobody holds it
	}
	text, err := os.ReadFile(lockPath)
	if err != nil {
		return 0, false
	}
	pid, err = strconv.Atoi(strings.TrimSpace(string(text)))
	return pid, err == nil && pid > 0
}

func ensureOrchestratorRunning(dir userDirectory) error {
	_, err := sendOrchestratorRequest(dir.socketPath(), orchestratorRequest{Kind: "list"})
	if err == nil {
		return nil
	}
	if !errors.Is(err, errNoOrchestratorRunning) {
		return err
	}
	executablePath, err := os.Executable()
	if err != nil {
		return err
	}
	crashLog, err := os.OpenFile(dir.crashLogPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer crashLog.Close()
	command := exec.Command(executablePath, "_orchestrator")
	command.Stdout, command.Stderr = crashLog, crashLog
	command.Dir = dir.rootPath
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := command.Start(); err != nil {
		return err
	}
	command.Process.Release()
	for deadline := time.Now().Add(orchestratorWaitLimit); time.Now().Before(deadline); time.Sleep(orchestratorPollInterval) {
		if _, err := sendOrchestratorRequest(dir.socketPath(), orchestratorRequest{Kind: "list"}); err == nil {
			return nil
		}
	}
	return fmt.Errorf("orchestrator did not start; see %s", dir.crashLogPath())
}

func stopOrchestrator(dir userDirectory) (wasRunning bool, err error) {
	pid, running := readRunningOrchestratorPID(dir.lockPath())
	if !running {
		return false, nil
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
		return true, err
	}
	for deadline := time.Now().Add(orchestratorWaitLimit); time.Now().Before(deadline); time.Sleep(orchestratorPollInterval) {
		if _, stillRunning := readRunningOrchestratorPID(dir.lockPath()); !stillRunning {
			return true, nil
		}
	}
	return true, fmt.Errorf("orchestrator %d did not stop", pid)
}

func runOrchestratorProcess(dir userDirectory, bar menuBar, runMenuBarEventLoop func()) {
	crashLog, err := os.OpenFile(dir.crashLogPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	log.SetOutput(crashLog)
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("ERROR ")
	fmt.Fprintf(crashLog, "=== orchestrator %d started %s\n", os.Getpid(), time.Now().Format(time.RFC3339))

	lockFile, err := acquireOrchestratorLock(dir.lockPath())
	if err != nil {
		if !errors.Is(err, errOrchestratorAlreadyRunning) {
			log.Print(err)
			os.Exit(1)
		}
		os.Exit(0) // another orchestrator won the race
	}
	defer lockFile.Close()

	os.Remove(dir.socketPath())
	listener, err := net.Listen("unix", dir.socketPath())
	if err != nil {
		log.Print(err)
		os.Exit(1)
	}

	ctx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stopSignals()
	orchestrator := newTimerOrchestrator(bar, func() (userSettings, error) { return loadUserSettings(dir.configPath()) }, postFinishNotification, defaultStartupGracePeriod)
	stopTimerFromMenuBar = func(id int) { go orchestrator.stopTimer(id) }
	changeTimerColorFromMenuBar = func(id int, color menuBarColor) { go orchestrator.setTimerColor(id, color) }
	served := make(chan struct{})
	go func() { serveOrchestratorRequests(listener, orchestrator); close(served) }()
	go func() {
		orchestrator.run(ctx)
		listener.Close()
		os.Remove(dir.socketPath())
		<-served
		os.Exit(0)
	}()
	runMenuBarEventLoop()
}
