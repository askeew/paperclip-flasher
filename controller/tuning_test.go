package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCurveFloor(t *testing.T) {
	v := Tuning{430, 525, 40, "curve"}
	if v.Validate() != nil || v.FanAt(60) != 40 || v.FanAt(70) != 70 || v.FanAt(80) != 100 {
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

func TestDirectSave(t *testing.T) {
	old := Tuning{430, 500, 100, "fixed"}
	next := Tuning{410, 650, 40, "curve"}
	for _, mode := range []string{"save", "unchanged", "conflict", "stale", "stopped", "invalid", "mismatch", "putFailure", "reloadFailure", "journalFailure"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			journal := filepath.Join(dir, "pending.json")
			saved := filepath.Join(dir, "approved.json")
			if err := atomicJSON(saved, old); err != nil {
				t.Fatal(err)
			}
			plan := old.Powerplan()
			writes, reloads := 0, 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/user/login" {
					w.Write([]byte(`{"JWT Token":"test"}`))
					return
				}
				if r.URL.Path != "/mcb/setting" {
					http.NotFound(w, r)
					return
				}
				if r.Method == "PUT" {
					var p Pending
					b, err := os.ReadFile(journal)
					if err != nil || json.Unmarshal(b, &p) != nil || p.Previous != old || p.Candidate != next {
						t.Error("missing recovery journal before write")
					}
					writes++
					var v struct {
						Plan string `json:"manualPowerplan"`
					}
					if json.NewDecoder(r.Body).Decode(&v) != nil {
						t.Error("invalid settings")
					}
					if mode != "mismatch" || writes > 1 {
						plan = v.Plan
					}
					if mode == "putFailure" && writes == 1 {
						w.WriteHeader(503)
						return
					}
				}
				json.NewEncoder(w).Encode(map[string]string{"manualPowerplan": plan})
			}))
			defer server.Close()
			now := time.Now()
			c := Controller{dir: dir, approved: old, backend: server.URL, client: server.Client(), sessions: map[string]Session{"test": {now.Add(time.Minute)}}, lastGood: now,
				device: map[string]any{"hwerrors": 11.0, "nonces": 5800.0, "accepted": 0.0},
				reload: func() error {
					reloads++
					if mode == "reloadFailure" && reloads == 1 {
						return os.ErrInvalid
					}
					return nil
				}}
			want, expected, input := old, old, next
			status, puts, starts := 400, 0, 0
			switch mode {
			case "save":
				want, status, puts, starts = next, 200, 1, 1
			case "unchanged":
				input, status = old, 200
			case "conflict":
				expected = next
			case "stale":
				c.lastGood = now.Add(-time.Minute)
			case "stopped":
				c.halted = true
			case "invalid":
				input.Millivolts = 435
			case "mismatch", "putFailure":
				puts, starts = 2, 1
			case "reloadFailure":
				puts, starts = 2, 2
			case "journalFailure":
				if err := os.Mkdir(journal+".new", 0700); err != nil {
					t.Fatal(err)
				}
			}
			data, _ := json.Marshal(struct {
				Tuning
				Expected Tuning `json:"expected"`
			}{input, expected})
			r := httptest.NewRequest("POST", "http://miner/api/tuning", bytes.NewReader(data))
			r.Header.Set("Content-Type", "application/json")
			r.AddCookie(&http.Cookie{Name: "paperclip", Value: "test"})
			w := httptest.NewRecorder()
			c.handler(w, r)
			server.Close()
			var persisted Tuning
			b, err := os.ReadFile(saved)
			if w.Code != status || writes != puts || reloads != starts || err != nil || json.Unmarshal(b, &persisted) != nil || persisted != want || plan != want.Powerplan() || c.approved != want || c.pending != nil {
				t.Fatalf("status %d %s, writes %d, reloads %d, saved %v, native %s", w.Code, w.Body.String(), writes, reloads, persisted, plan)
			}
			if _, err = os.Stat(journal); !os.IsNotExist(err) {
				t.Fatal("journal left behind")
			}
			if starts > 0 && c.tuningReady() {
				t.Fatal("old telemetry reused after reload")
			}
		})
	}
}
