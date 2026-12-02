package main

import (
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"
)

// Live associate station screens.
//
// The simulator posts a snapshot of every station once a second (POST /stations). The station
// screens (GET /operator) read it from GET /stations, and send andon calls and defect reports
// back with POST /commands. The simulator collects those with GET /commands and acts on them.

//go:embed web/Operator.html
var operatorHTML []byte

const (
	maxStationsBody = 2 << 20
	maxQueued       = 200
)

var andonKinds = map[string]bool{"maintenance": true, "quality": true, "material": true, "teamlead": true}

// Command is one request from a station screen or the Line HMI.
type Command struct {
	Type    string   `json:"type"`    // andon, cancel, defect or estop (station screens); plant (Line HMI)
	Station string   `json:"station"` // e.g. "L1-sides"
	Kind    string   `json:"kind,omitempty"`
	By      string   `json:"by,omitempty"`
	Action  string   `json:"action,omitempty"` // plant: start, stop, estop, release, reset, target, clear, service, setpoint or guardreset; estop: release or reset
	Value   *float64 `json:"value,omitempty"`  // plant target (cars per hour) or a station setpoint
	Where   string   `json:"where,omitempty"`  // plant estop: the button that was hit
}

// plantActions are the Line HMI's commands. true: the command needs a station.
var plantActions = map[string]bool{
	"start": false, "stop": false, "estop": false, "release": false, "reset": false, "target": false,
	"clear": true, "service": true, "setpoint": true, "guardreset": true,
}

type stationsFeed struct {
	mu       sync.Mutex
	latest   json.RawMessage
	received time.Time
	queue    []Command
}

func (f *stationsFeed) post(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxStationsBody))
	if err != nil || !json.Valid(body) {
		writeError(w, http.StatusBadRequest, "body must be a JSON station snapshot")
		return
	}
	f.mu.Lock()
	f.latest, f.received = body, time.Now().UTC()
	f.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (f *stationsFeed) get(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.latest == nil {
		writeError(w, http.StatusNotFound, "no station data yet: start the plant simulator")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"live":       time.Since(f.received) < staleAfter,
		"receivedAt": f.received,
		"plant":      f.latest,
	})
}

// addCommand queues a request from a station screen for the simulator.
func (f *stationsFeed) addCommand(w http.ResponseWriter, r *http.Request) {
	var c Command
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&c); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if msg := checkCommand(c); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	f.mu.Lock()
	if len(f.queue) >= maxQueued {
		f.mu.Unlock()
		writeError(w, http.StatusServiceUnavailable, "too many requests waiting: is the simulator running?")
		return
	}
	f.queue = append(f.queue, c)
	f.mu.Unlock()
	writeJSON(w, http.StatusAccepted, c)
}

// takeCommands hands every waiting request to the simulator and empties the queue.
func (f *stationsFeed) takeCommands(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	q := f.queue
	f.queue = nil
	f.mu.Unlock()
	if q == nil {
		q = []Command{}
	}
	writeJSON(w, http.StatusOK, q)
}

func serveOperator(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(operatorHTML)
}

// checkCommand returns what is wrong with a command, or "" if it is fine.
func checkCommand(c Command) string {
	if len(c.Station) > 40 || len(c.By) > 60 || len(c.Where) > 60 {
		return "station is 40 characters at most; by and where are 60 at most"
	}
	if c.Type == "plant" {
		needStation, ok := plantActions[c.Action]
		switch {
		case !ok:
			return "action must be start, stop, estop, release, reset, target, clear, service, setpoint or guardreset"
		case needStation && c.Station == "":
			return "station is required for " + c.Action
		case (c.Action == "target" || c.Action == "setpoint") && c.Value == nil:
			return "value is required for " + c.Action
		case c.Action == "target" && (*c.Value < 15 || *c.Value > 40):
			return "target must be 15 to 40 cars per hour"
		}
		return ""
	}
	if c.Type == "estop" { // a station's E-stop button: released and reset at that station
		switch {
		case c.Action != "release" && c.Action != "reset":
			return "action must be release or reset"
		case c.Station == "":
			return "station is required"
		}
		return ""
	}
	switch {
	case c.Type != "andon" && c.Type != "cancel" && c.Type != "defect":
		return "type must be andon, cancel, defect, estop or plant"
	case c.Station == "":
		return "station is required"
	case c.Type != "defect" && !andonKinds[c.Kind]:
		return "kind must be maintenance, quality, material or teamlead"
	}
	return ""
}

//go:embed web/HMI.html
var hmiHTML []byte

func serveHMI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(hmiHTML)
}
