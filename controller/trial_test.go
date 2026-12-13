package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTrialWindow(t *testing.T) {
	start := time.Now()
	c := Controller{pending: &Pending{}, deadline: start.Add(10 * time.Minute)}
	d := map[string]any{"hwerrors": 2.0, "accepted": 3.0, "hashrate": 500000.0}
	for i := 0; i <= 100; i++ {
		d["nonces"] = float64(i * 10)
		if r := c.observeTrial(d, start.Add(time.Duration(i)*3*time.Second)); r != "" {
			t.Fatal(r)
		}
	}
	now := start.Add(301 * time.Second)
	if c.trialWait(now) == "" {
		t.Fatal("credited old shares")
	}
	d["accepted"] = 4.0
	if c.observeTrial(d, now) != "" || c.trialWait(now) != "" {
		t.Fatal("clean trial blocked")
	}
	for k, v := range map[string]any{"accepted": 3.0, "hwerrors": 3.0, "nonces": 2.0, "hashrate": nil} {
		old := d[k]
		d[k] = v
		if c.observeTrial(d, now) == "" {
			t.Fatal(k)
		}
		d[k] = old
	}
	if c.observeTrial(d, now.Add(time.Minute)) == "" {
		t.Fatal("gap")
	}
}
func TestCurveFloor(t *testing.T) {
	v := Tuning{430, 525, 40, "curve"}
	if v.Validate(v) != nil || v.FanAt(60) != 40 || v.FanAt(70) != 70 || v.FanAt(80) != 100 {
		t.Fatal(v)
	}
	if !fanReady(func() (int, error) { return 1900, nil }, false, time.Sleep, 40) {
		t.Fatal("low duty")
	}
}

// The optional hardware fixture reads existing files without changing miner state.
func TestStoppedStatus(t *testing.T) {
	dir := os.Getenv("PAPERCLIP_STOP_FIXTURE")
	if dir == "" {
		dir = t.TempDir()
		if _, err := saveStop(filepath.Join(dir, "halted.json"), "Thermal stop", nil); err != nil {
			t.Fatal(err)
		}
	}
	var stop struct{ Reason string }
	b, err := os.ReadFile(filepath.Join(dir, "halted.json"))
	if err != nil || json.Unmarshal(b, &stop) != nil || stop.Reason == "" {
		t.Fatal("stop unavailable")
	}
	c := Controller{dir: dir, halted: true, readOnly: true, message: stop.Reason}
	for _, method := range []string{"GET", "POST"} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "http://miner/api/status", nil)
		r.Header.Set("Content-Type", "application/json")
		c.handler(w, r)
		if method == "GET" {
			var result struct {
				Halted  bool
				Message string
				StopAt  string `json:"stop_at"`
			}
			if json.Unmarshal(w.Body.Bytes(), &result) != nil || !result.Halted || result.StopAt == "" || result.Message != stop.Reason {
				t.Fatal(w.Code)
			}
			t.Log(result.Message)
		} else if w.Code != 503 {
			t.Fatal(w.Code)
		}
	}
}
