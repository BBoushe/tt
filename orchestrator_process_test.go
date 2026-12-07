package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newTestLockPath(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "tt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "orchestrator.lock")
}

func TestSecondLockAcquireFails(t *testing.T) {
	lockPath := newTestLockPath(t)
	first, err := acquireOrchestratorLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acquireOrchestratorLock(lockPath); !errors.Is(err, errOrchestratorAlreadyRunning) {
		t.Fatalf("got %v, want errOrchestratorAlreadyRunning", err)
	}
	first.Close()
	if _, running := readRunningOrchestratorPID(lockPath); running {
		t.Fatal("running after lock released")
	}
}

func TestReadRunningOrchestratorPIDWhileHeld(t *testing.T) {
	lockPath := newTestLockPath(t)
	held, err := acquireOrchestratorLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	pid, running := readRunningOrchestratorPID(lockPath)
	if pid != os.Getpid() || !running {
		t.Fatalf("got (%d, %v), want (%d, true)", pid, running, os.Getpid())
	}
}

func TestStopOrchestratorWhenNoneRunning(t *testing.T) {
	dir := userDirectory{rootPath: filepath.Dir(newTestLockPath(t))}
	wasRunning, err := stopOrchestrator(dir)
	if wasRunning || err != nil {
		t.Fatalf("got (%v, %v), want (false, nil)", wasRunning, err)
	}
}
