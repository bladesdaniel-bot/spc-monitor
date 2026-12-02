package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// maxVisionBody caps one vision report: two 256x256 PNGs as base64 plus a few fields.
const maxVisionBody = 8 << 20

// VisionReport is one inspection from the simulator's AI vision station.
type VisionReport struct {
	Station string  `json:"station"` // e.g. "L1-vision"
	Part    string  `json:"part"`    // e.g. "M42"
	SimTime float64 `json:"simTime"`
	Verdict string  `json:"verdict"` // PASS, REVIEW or REJECT
	Score   float64 `json:"score"`
	Truth   string  `json:"truth"` // what the photo really shows: "good" or a defect type
	Photo   string  `json:"photo,omitempty"`
	Heatmap string  `json:"heatmap,omitempty"`
}

type visionResponse struct {
	VisionReport
	Seq        int       `json:"seq"` // changes with every new inspection, so the dashboard reloads the pictures
	ReceivedAt time.Time `json:"receivedAt"`
}

// visionFeed keeps the latest inspection and its pictures, decoded once.
type visionFeed struct {
	mu       sync.RWMutex
	latest   *VisionReport
	photo    []byte
	heatmap  []byte
	seq      int
	received time.Time
}

func (f *visionFeed) post(w http.ResponseWriter, r *http.Request) {
	var v VisionReport
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxVisionBody)).Decode(&v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	photo, err1 := base64.StdEncoding.DecodeString(v.Photo)
	heat, err2 := base64.StdEncoding.DecodeString(v.Heatmap)
	if err1 != nil || err2 != nil {
		writeError(w, http.StatusBadRequest, "photo and heatmap must be base64 PNGs")
		return
	}
	v.Photo, v.Heatmap = "", ""
	f.mu.Lock()
	f.latest, f.photo, f.heatmap, f.received = &v, photo, heat, time.Now().UTC()
	f.seq++
	f.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (f *visionFeed) get(w http.ResponseWriter, r *http.Request) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.latest == nil {
		writeError(w, http.StatusNotFound, "no inspections yet")
		return
	}
	writeJSON(w, http.StatusOK, visionResponse{VisionReport: *f.latest, Seq: f.seq, ReceivedAt: f.received})
}

// image serves the latest photo or heatmap as a PNG.
func (f *visionFeed) image(heatmap bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.mu.RLock()
		b := f.photo
		if heatmap {
			b = f.heatmap
		}
		f.mu.RUnlock()
		if len(b) == 0 {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(b)
	}
}
