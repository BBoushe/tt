package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"sync"
	"syscall"
	"time"
)

const socketConnectionDeadline = 5 * time.Second

var errNoOrchestratorRunning = errors.New("no orchestrator running")

type orchestratorRequest struct {
	Kind     string        `json:"kind"` // "start", "stop" or "list"
	Name     string        `json:"name,omitempty"`
	Duration time.Duration `json:"duration,omitempty"`
	ID       int           `json:"id,omitempty"`
	Color    string        `json:"color,omitempty"` // empty means automatic
}

type orchestratorResponse struct {
	Error           string          `json:"error,omitempty"`
	Timer           *timerSnapshot  `json:"timer,omitempty"`
	Timers          []timerSnapshot `json:"timers,omitempty"`
	OrchestratorPID int             `json:"orchestrator_pid"`
}

func serveOrchestratorRequests(listener net.Listener, orchestrator *timerOrchestrator) {
	var answering sync.WaitGroup
	defer answering.Wait() // let in-flight replies (e.g. the stop that ended the last timer) reach the CLI before exit
	for {
		connection, err := listener.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			log.Printf("accept failed: %v", err)
			continue
		}
		answering.Go(func() { answerOrchestratorRequest(connection, orchestrator) })
	}
}

func answerOrchestratorRequest(connection net.Conn, orchestrator *timerOrchestrator) {
	defer connection.Close()
	connection.SetDeadline(time.Now().Add(socketConnectionDeadline))
	var request orchestratorRequest
	response := orchestratorResponse{OrchestratorPID: os.Getpid()}
	if err := json.NewDecoder(connection).Decode(&request); err != nil {
		response.Error = fmt.Sprintf("invalid request: %v", err)
	} else {
		var err error
		switch request.Kind {
		case "start":
			color := automaticMenuBarColor
			if request.Color != "" {
				color, err = parseMenuBarColorName(request.Color)
			}
			if err == nil {
				var snapshot timerSnapshot
				snapshot, err = orchestrator.startTimer(request.Name, request.Duration, color)
				response.Timer = &snapshot
			}
		case "stop":
			err = orchestrator.stopTimer(request.ID)
		case "list":
			response.Timers = orchestrator.listTimers()
		default:
			err = fmt.Errorf("unknown request kind %q", request.Kind)
		}
		if err != nil {
			response.Error = err.Error()
			response.Timer = nil
		}
	}
	json.NewEncoder(connection).Encode(response)
}

func sendOrchestratorRequest(socketPath string, request orchestratorRequest) (orchestratorResponse, error) {
	connection, err := net.DialTimeout("unix", socketPath, socketConnectionDeadline)
	if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED) {
		return orchestratorResponse{}, errNoOrchestratorRunning
	}
	if err != nil {
		return orchestratorResponse{}, err
	}
	defer connection.Close()
	connection.SetDeadline(time.Now().Add(socketConnectionDeadline))
	if err := json.NewEncoder(connection).Encode(request); err != nil {
		return orchestratorResponse{}, err
	}
	var response orchestratorResponse
	if err := json.NewDecoder(connection).Decode(&response); err != nil {
		return orchestratorResponse{}, err
	}
	if response.Error != "" {
		return response, errors.New(response.Error)
	}
	return response, nil
}
