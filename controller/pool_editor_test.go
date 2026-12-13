package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPoolEditor(t *testing.T) {
	for _, mode := range []string{"online", "unavailable", "stopped", "retained"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			c := Controller{dir: filepath.Join(dir, "paperclip"), firmware: "2.2.3", halted: mode == "stopped" || mode == "retained", readOnly: mode == "retained", sessions: map[string]Session{"valid": {time.Now().Add(time.Minute)}}}
			if os.MkdirAll(c.dir, 0700) != nil || os.MkdirAll(c.poolPath(""), 0700) != nil {
				t.Fatal("fixture")
			}
			if c.halted {
				atomicJSON(filepath.Join(c.dir, "halted.json"), map[string]string{"reason": "test stop"})
			}
			if err := atomicJSON(c.poolPath("pools.json"), poolList{}); err != nil {
				t.Fatal(err)
			}
			writes := 0
			native := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if c.halted {
					t.Error("stock engine called while stopped")
					w.WriteHeader(500)
					return
				}
				switch {
				case r.URL.Path == "/user/login":
					w.Write([]byte(`{"JWT Token":"ok"}`))
				case r.URL.Path == "/mcb/pools" && r.Method == "GET":
					if mode == "unavailable" {
						w.WriteHeader(500)
						return
					}
					b, _ := os.ReadFile(c.poolPath("pools.json"))
					w.Write(b)
				case r.URL.Path == "/mcb/newpool" && r.Method == "PUT" && r.Header.Get("Authorization") == "Bearer ok":
					writes++
					list, _ := c.savedPools()
					var entry map[string]any
					if json.NewDecoder(r.Body).Decode(&entry) != nil || atomicJSON(c.poolPath("pools.json"), append(list, entry)) != nil {
						w.WriteHeader(500)
					}
				case r.URL.Path == "/mcb/pools" && r.Method == "PUT" && r.Header.Get("Authorization") == "Bearer ok":
					writes++
					var list poolList
					if json.NewDecoder(r.Body).Decode(&list) != nil || atomicJSON(c.poolPath("pools.json"), list) != nil {
						w.WriteHeader(500)
						return
					}
				default:
					t.Errorf("unexpected call %s", r.URL.Path)
					w.WriteHeader(500)
				}
			}))
			defer native.Close()
			c.backend = native.URL
			c.client = native.Client()
			call := func(action *poolChange, session string, code int) string {
				t.Helper()
				method, path := "GET", "pool-status"
				if action != nil {
					method, path = "POST", "pool-edit"
				}
				body, _ := json.Marshal(action)
				r := httptest.NewRequest(method, "http://miner/api/"+path, bytes.NewReader(body))
				r.Header.Set("Content-Type", "application/json")
				r.AddCookie(&http.Cookie{Name: "paperclip", Value: session})
				w := httptest.NewRecorder()
				c.handler(w, r)
				if w.Code != code || strings.Contains(w.Body.String(), "private") {
					t.Fatalf("%s %d %s", path, w.Code, w.Body.String())
				}
				var v struct{ Revision string }
				json.Unmarshal(w.Body.Bytes(), &v)
				return v.Revision
			}
			version := func() string { return call(nil, "valid", 200) }
			pass := "private"
			q := poolChange{Action: "add", Revision: version(), URL: "stratum+tcp://pool.example:1234", User: "worker", Pass: &pass}
			if call(nil, "", 200) != "" {
				t.Fatal("public revision")
			}
			call(&q, "", 401)
			call(&q, "valid", 200)
			call(&q, "valid", 409)
			q.Action = "edit"
			q.User = "edited"
			q.Revision = version()
			q.Pass = nil
			call(&q, "valid", 200)
			saved, err := c.savedPools()
			if err != nil || len(saved) != 1 || saved[0]["pass"] != pass || saved[0]["user"] != "edited" {
				t.Fatal("edit lost credentials")
			}
			q.Action = "add"
			q.User = "backup"
			q.Revision = version()
			call(&q, "valid", 200)
			call(&poolChange{Action: "up", Index: 1, Revision: version()}, "valid", 200)
			saved, _ = c.savedPools()
			if saved[0]["user"] != "backup" {
				t.Fatal("wrong priority")
			}
			call(&poolChange{Action: "remove", Index: 0, Revision: version()}, "valid", 200)
			call(&poolChange{Action: "remove", Index: 0, Revision: version()}, "valid", 400)
			if c.halted {
				if writes != 0 || c.restartQueued {
					t.Fatal("stopped write touched miner")
				}
				if _, err := os.Stat(filepath.Join(c.dir, "halted.json")); err != nil {
					t.Fatal("lost latch")
				}
				if b, _ := os.ReadFile(c.poolPath(".pools.json")); !bytes.Contains(b, []byte(pass)) {
					t.Fatal("mirror missing")
				}
			} else if writes != 5 {
				t.Fatal("unexpected writes", writes)
			}
			old := version()
			os.WriteFile(c.poolPath("pools.json"), []byte("broken"), 0600)
			call(nil, "valid", 502)
			call(&poolChange{Action: "edit", Revision: old}, "valid", 409)
		})
	}
}

func TestConfirmEmptyPoolList(t *testing.T) {
	root := t.TempDir()
	c := Controller{dir: filepath.Join(root, "paperclip")}
	if _, err := c.savedPools(); err == nil {
		t.Fatal("missing storage treated as empty")
	}
	dir := filepath.Join(root, "bfgminer")
	os.MkdirAll(dir, 0700)
	file := filepath.Join(dir, "bfgminer.json")
	atomicJSON(file, map[string]any{"set": []string{"a"}, "pools": []any{map[string]any{"url": "saved"}}})
	if _, err := c.savedPools(); err == nil {
		t.Fatal("ignored existing pool")
	}
	atomicJSON(file, map[string]any{"set": []string{"a"}})
	if list, err := c.savedPools(); err != nil || len(list) != 0 {
		t.Fatal("new miner unavailable")
	}
}

func TestFirstPoolBeforeInspectedRestart(t *testing.T) {
	root := t.TempDir()
	c := Controller{dir: filepath.Join(root, "paperclip"), halted: true}
	engine := filepath.Join(root, "bfgminer")
	settings := c.poolPath("")
	for _, d := range []string{engine, settings, c.dir} {
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	atomicJSON(filepath.Join(c.dir, "halted.json"), map[string]string{"reason": "no telemetry"})
	for _, prefix := range []string{"", "."} {
		atomicJSON(filepath.Join(engine, prefix+"temp_bfgminer.json"), map[string]any{"set": []string{"intchains_qomo:vfff=0.430000:740:100:100"}})
		atomicJSON(filepath.Join(settings, prefix+"cpbsetting.json"), map[string]any{})
	}
	list, err := c.savedPools()
	if err != nil || len(list) != 0 {
		t.Fatal("missing first-run editor", err)
	}
	plan := Tuning{430, 500, 100, "fixed"}
	if writePlan(c.dir, settings, engine, plan, true) == nil {
		t.Fatal("started without a pool")
	}
	next, err := (poolChange{Action: "add", URL: "stratum+tcp://pool.example:3333", User: "worker"}).apply(list)
	if err != nil {
		t.Fatal(err)
	}
	if err = c.saveStoppedPools(next, "session", poolRevision(list, "session", true, true)); err != nil {
		t.Fatal(err)
	}
	if err = writePlan(c.dir, settings, engine, plan, true); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"bfgminer.json", ".bfgminer.json"} {
		b, err := os.ReadFile(filepath.Join(engine, name))
		if err != nil || !bytes.Contains(b, []byte(":500:100:100")) || !bytes.Contains(b, []byte("worker")) {
			t.Fatal("missing safe plan or pool")
		}
	}
}
