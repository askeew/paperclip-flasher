package main

import (
	"crypto/sha256"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestartChecks(t *testing.T) {
	c := Controller{dir: t.TempDir(), firmware: "2.2.3", halted: true, readOnly: true, cfg: Config{AdminPassword: "test"}}
	for _, tc := range []struct {
		body string
		code int
	}{
		{`{"confirm":"no","password":"test"}`, 400},
		{`{"confirm":"RESTART","password":"incorrect"}`, 401},
		{`{"confirm":"RESTART","password":"test"}`, 429},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "http://miner/api/restart-stopped", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		c.handler(w, r)
		if w.Code != tc.code || c.restartQueued || len(c.sessions) > 0 {
			t.Fatal(w.Code)
		}
	}
	if coolingReady(func(i int) (int, error) { return []int{5000, 2999}[i], nil }) {
		t.Fatal("one slow fan")
	}
}

func TestStoppedPlan(t *testing.T) {
	dir := t.TempDir()
	c := Controller{dir: dir, approved: Tuning{425, 650, 85, "curve"}}
	stop := filepath.Join(dir, "halted.json")
	if _, err := saveStop(stop, "Lost telemetry", nil); err != nil {
		t.Fatal(err)
	}
	fault, _ := os.ReadFile(stop)
	req := restartRequest{Boot: "previous", Fault: sha256.Sum256(fault)}
	if c.restoreStoppedPlan(req, dir, dir) == nil {
		t.Fatal("missing settings accepted")
	}
	if _, err := os.Stat(stop); err != nil {
		t.Fatal("stop lost on failure")
	}
	for _, name := range []string{"cpbsetting.json", ".cpbsetting.json", "bfgminer.json", ".bfgminer.json"} {
		if err := atomicJSON(filepath.Join(dir, name), map[string]any{"set": []string{"intchains_qomo:vfff=0.425000:650:85:85"}}); err != nil {
			t.Fatal(err)
		}
	}
	if c.restoreStoppedPlan(restartRequest{}, dir, dir) == nil {
		t.Fatal("different fault accepted")
	}
	if err := c.restoreStoppedPlan(req, dir, dir); err != nil {
		t.Fatal(err)
	}
	var saved Tuning
	b, _ := os.ReadFile(filepath.Join(dir, "approved.json"))
	if json.Unmarshal(b, &saved) != nil || saved != (Tuning{425, 500, 100, "fixed"}) || saved != c.approved {
		t.Fatal(saved)
	}
	archived, err := os.ReadFile(filepath.Join(dir, "last-stop.json"))
	if err != nil || string(archived) != string(fault) {
		t.Fatal("missing original stop")
	}
	if _, err := os.Stat(stop); !os.IsNotExist(err) {
		t.Fatal("still halted")
	}
}
