package main

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// staleAfter is how long a production snapshot counts as live. The simulator
// sends one every couple of seconds, so a gap this long means it stopped.
const staleAfter = 10 * time.Second

// LineStats is one production line's numbers at the moment of the snapshot.
type LineStats struct {
	ID     string   `json:"id"`
	Short  string   `json:"short"`
	Name   string   `json:"name"`
	Unit   string   `json:"unit"`
	Good   int      `json:"good"`
	Scrap  int      `json:"scrap"`
	Rework int      `json:"rework"`
	WIP    int      `json:"wip"`
	FPY    *float64 `json:"fpy"`
	OEE    *float64 `json:"oee"`
	JPH    *float64 `json:"jph"`
	Target float64  `json:"target"` // this line's own target per hour (Line 1: 4 modules per vehicle)
}

// StationInfo names a measured station, so the dashboard can show
// "Cell test" instead of the series name "L1-test".
type StationInfo struct {
	Series         string `json:"series"`
	Name           string `json:"name"`
	Line           string `json:"line"`
	Characteristic string `json:"characteristic"`
}

// VisionCounts are the AI vision station's running totals.
type VisionCounts struct {
	Online    bool `json:"online"`
	Inspected int  `json:"inspected"`
	Pass      int  `json:"pass"`
	Review    int  `json:"review"`
	Reject    int  `json:"reject"`
	Skipped   int  `json:"skipped"`
}

// Production is a plant-wide snapshot sent by the simulator.
type Production struct {
	SimTime      float64       `json:"simTime"`
	Running      bool          `json:"running"`
	Speed        float64       `json:"speed"`
	Auto         bool          `json:"auto"`
	TargetJPH    float64       `json:"targetJPH"`
	Shipped      int           `json:"shipped"`
	Mode         string        `json:"mode"`         // running, stopping, stopped or estop
	EstopAt      *float64      `json:"estopAt"`      // sim time the E-stop was pressed
	EstopWhere   string        `json:"estopWhere"`   // the E-stop button that was hit, e.g. "L2 Coolant fill"
	EstopBy      string        `json:"estopBy"`      // the operator at that button
	EstopLatched bool          `json:"estopLatched"` // the button is still pushed in (not yet released)
	EstopStation string        `json:"estopStation"` // station key of that button, "" for the console or Line HMI
	Lines        []LineStats   `json:"lines"`
	Stations     []StationInfo `json:"stations"`
	Vision       *VisionCounts `json:"vision"` // running totals from the AI vision station
	Holds        int           `json:"holds"`  // modules on quality hold
}

type productionResponse struct {
	Production
	ReceivedAt time.Time `json:"receivedAt"`
	Live       bool      `json:"live"`
}

// productionFeed keeps the latest snapshot. Only the newest one matters.
type productionFeed struct {
	mu       sync.RWMutex
	latest   *Production
	received time.Time
}

func (f *productionFeed) post(w http.ResponseWriter, r *http.Request) {
	var p Production
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	f.mu.Lock()
	f.latest, f.received = &p, time.Now().UTC()
	f.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (f *productionFeed) get(w http.ResponseWriter, r *http.Request) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.latest == nil {
		writeError(w, http.StatusNotFound, "no production data yet: start the plant simulator")
		return
	}
	writeJSON(w, http.StatusOK, productionResponse{
		Production: *f.latest,
		ReceivedAt: f.received,
		Live:       time.Since(f.received) < staleAfter,
	})
}
