package main

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSocketStartListStop(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "tt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socketPath := filepath.Join(dir, "tt.sock")
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	o, _ := startOrchestrator(t, &fakeMenuBar{}, defaultSettingsLoader, noAlert, testGracePeriod)
	go serveOrchestratorRequests(listener, o)

	response, err := sendOrchestratorRequest(socketPath, orchestratorRequest{Kind: "start", Name: "poms", Duration: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if response.Timer == nil || response.Timer.ID != 1 || response.OrchestratorPID != os.Getpid() {
		t.Fatalf("unexpected start response %+v", response)
	}
	response, err = sendOrchestratorRequest(socketPath, orchestratorRequest{Kind: "list"})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Timers) != 1 || response.Timers[0].Name != "poms" {
		t.Fatalf("unexpected list response %+v", response)
	}
	// A second timer keeps the orchestrator running after timer 1 is stopped.
	if _, err = sendOrchestratorRequest(socketPath, orchestratorRequest{Kind: "start", Duration: time.Hour}); err != nil {
		t.Fatal(err)
	}
	if _, err = sendOrchestratorRequest(socketPath, orchestratorRequest{Kind: "stop", ID: 1}); err != nil {
		t.Fatal(err)
	}
	_, err = sendOrchestratorRequest(socketPath, orchestratorRequest{Kind: "stop", ID: 1})
	if err == nil || err.Error() != "No timer with id 1" {
		t.Fatalf("got %v", err)
	}
	response, err = sendOrchestratorRequest(socketPath, orchestratorRequest{Kind: "start", Duration: time.Hour, Color: "blue"})
	if err != nil || response.Timer.Color != blueMenuBarColor {
		t.Fatalf("got %+v %v", response, err)
	}
	_, err = sendOrchestratorRequest(socketPath, orchestratorRequest{Kind: "start", Duration: time.Hour, Color: "nope"})
	if err == nil || !strings.Contains(err.Error(), `unknown color "nope"`) {
		t.Fatalf("got %v", err)
	}
	_, err = sendOrchestratorRequest(socketPath, orchestratorRequest{Kind: "bogus"})
	if err == nil || err.Error() != `unknown request kind "bogus"` {
		t.Fatalf("got %v", err)
	}
}

func TestSendOrchestratorRequestWithoutServer(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "tt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	_, err = sendOrchestratorRequest(filepath.Join(dir, "none.sock"), orchestratorRequest{Kind: "list"})
	if !errors.Is(err, errNoOrchestratorRunning) {
		t.Fatalf("got %v", err)
	}
}
