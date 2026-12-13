package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

type poolList []map[string]any

var errPoolRead = errors.New("Saved pools could not be verified. No settings were changed")

func parsePools(b []byte) (poolList, error) {
	var list poolList
	if json.Unmarshal(b, &list) != nil || list == nil || len(list) > 10 {
		return nil, errPoolRead
	}
	for _, p := range list {
		url, u := p["url"].(string)
		worker, w := p["user"].(string)
		if !u || !w || url == "" || worker == "" {
			return nil, errPoolRead
		}
		if v, ok := p["pass"]; ok {
			if _, ok := v.(string); !ok {
				return nil, errPoolRead
			}
		}
		for _, key := range []string{"mining", "telemetry_available", "connected", "accepted"} {
			delete(p, key)
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return number(list[i]["pool-priority"]) < number(list[j]["pool-priority"]) })
	return list, nil
}

func (c *Controller) poolPath(name string) string {
	return filepath.Join(filepath.Dir(c.dir), "minerd", "settings", name)
}

// A failed HTTP read is never evidence of an empty configuration.
func (c *Controller) savedPools() (poolList, error) {
	for _, name := range []string{"pools.json", ".pools.json"} {
		b, err := os.ReadFile(c.poolPath(name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, errPoolRead
		}
		return parsePools(b)
	}
	// A new unit can stop before the first pool file is created. Only
	// initialize it if a readable engine configuration confirms no pools.
	base := filepath.Join(filepath.Dir(c.dir), "bfgminer")
	found := false
	for _, name := range []string{"bfgminer.json", ".bfgminer.json", "temp_bfgminer.json", ".temp_bfgminer.json"} {
		b, e := os.ReadFile(filepath.Join(base, name))
		if os.IsNotExist(e) {
			continue
		}
		if name[0] != '.' {
			found = true
		}
		var cfg map[string]json.RawMessage
		if e != nil || json.Unmarshal(b, &cfg) != nil || cfg["set"] == nil {
			return nil, errPoolRead
		}
		if raw, ok := cfg["pools"]; ok {
			if pools, e := parsePools(raw); e != nil || len(pools) > 0 {
				return nil, errPoolRead
			}
		}
	}
	if !found {
		return nil, errPoolRead
	}
	return poolList{}, nil
}

func (c *Controller) poolList() (poolList, bool, error) {
	if !c.halted {
		b, err := c.native("GET", "/mcb/pools", nil, false)
		if err == nil {
			list, e := parsePools(b)
			return list, false, e
		}
	}
	list, e := c.savedPools()
	return list, true, e
}

// Session-bound revision includes passwords without returning them to the UI.
var revisionKey = make([]byte, 32)

func init() { rand.Read(revisionKey) }
func poolRevision(list poolList, session string, offline, halted bool) string {
	mac := hmac.New(sha256.New, revisionKey)
	_ = json.NewEncoder(mac).Encode([]any{session, list, offline, halted})
	return hex.EncodeToString(mac.Sum(nil))
}

func (c *Controller) poolView(w http.ResponseWriter, session string) {
	list, disk, err := c.poolList()
	if err != nil {
		jsonReply(w, 502, map[string]string{"error": err.Error()})
		return
	}
	b, _ := json.Marshal(list)
	if !disk {
		b = poolTelemetry(b)
	}
	rows, err := publicPools(b)
	if err != nil {
		jsonReply(w, 502, map[string]string{"error": errPoolRead.Error()})
		return
	}
	view := map[string]any{"editable": session != "", "pools": rows, "saved": disk, "stopped": c.halted}
	if session != "" {
		view["revision"] = poolRevision(list, session, disk, c.halted)

	}
	jsonReply(w, 200, view)
}

type poolChange struct {
	Revision  string
	Action    string
	Index     int
	URL, User string
	Pass      *string
}

func (q poolChange) apply(list poolList) (poolList, error) {
	i := q.Index
	invalid := errors.New("Invalid pool change")
	if i < 0 || i >= len(list) && q.Action != "add" {
		return nil, invalid
	}
	switch q.Action {
	case "add", "edit":
		if !validPool(q.URL, q.User) || q.Pass != nil && (len(*q.Pass) > 256 || strings.ContainsAny(*q.Pass, "\r\n\x00")) {
			return nil, errors.New("Check the stratum URL, port, worker and password")
		}
		if q.Action == "add" {
			if len(list) >= 10 {
				return nil, errors.New("Maximum of 10 pools")
			}
			i = len(list)
			list = append(list, map[string]any{"pass": "", "legal": true, "active": false})
		}
		for j, p := range list {
			if i != j && p["url"] == q.URL && p["user"] == q.User {
				return nil, errors.New("Pool and worker already saved")
			}
		}
		list[i]["url"], list[i]["user"] = q.URL, q.User
		if q.Pass != nil {
			list[i]["pass"] = *q.Pass
		}
	case "remove":
		if len(list) <= 1 {
			return nil, errors.New("Keep at least one pool")
		}
		list = slices.Delete(list, i, i+1)
	case "up", "down":
		j := i + 1
		if q.Action == "up" {
			j = i - 1
		}
		if j < 0 || j >= len(list) {
			return nil, invalid
		}
		list[i], list[j] = list[j], list[i]
	default:
		return nil, invalid
	}
	for i, p := range list {
		p["pool-priority"] = i
		p["dragid"] = i
	}
	return list, nil
}

func samePools(a, b poolList) bool {
	if len(a) != len(b) {
		return false
	}
	for i, p := range a {
		for _, k := range []string{"url", "user", "pass"} {
			if p[k] != b[i][k] {
				return false
			}
		}
	}
	return true
}

func (c *Controller) editPools(w http.ResponseWriter, r *http.Request, session string) {
	var q poolChange
	if decode(r, &q) != nil || c.pending != nil || c.restartQueued {
		jsonReply(w, 409, map[string]string{"error": "Cannot edit pools during another change"})
		return
	}
	list, disk, err := c.poolList()
	if err != nil || q.Revision != poolRevision(list, session, disk, c.halted) {
		jsonReply(w, 409, map[string]string{"error": "Pool settings changed. Reload the list before saving"})
		return
	}
	next, err := q.apply(list)
	if err != nil {
		jsonReply(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if c.halted {
		// The stock engine is stopped. Keep the safety latch untouched and
		// update its saved configuration for the next inspected restart.
		err = c.saveStoppedPools(next, session, q.Revision)
	} else {
		c.token, err = c.login(c.cfg.AdminPassword)
		if err == nil {
			if q.Action == "add" {
				p := next[len(next)-1]
				_, err = c.native("PUT", "/mcb/newpool", map[string]any{"url": p["url"], "user": p["user"], "pass": p["pass"]}, true)
			} else {
				_, err = c.native("PUT", "/mcb/pools", next, true)
			}
			if err == nil {
				c.engineGrace = time.Now().Add(90 * time.Second)
			}
		}
	}
	if err == nil {
		saved, _, e := c.poolList()
		if e == nil && samePools(next, saved) {
			jsonReply(w, 200, map[string]bool{"ok": true})
			return
		}
	}
	jsonReply(w, 502, map[string]string{"error": "Could not confirm the save. Reload and check the list before retrying"})
}

func (c *Controller) saveStoppedPools(next poolList, session, revision string) error {
	if _, err := os.Stat(filepath.Join(c.dir, "halted.json")); err != nil {
		return err
	}
	previous, err := c.savedPools()
	if err != nil || poolRevision(previous, session, true, true) != revision {
		return errPoolRead
	}
	primary, mirror := c.poolPath("pools.json"), c.poolPath(".pools.json")
	if b, e := os.ReadFile(mirror); e == nil {
		other, e := parsePools(b)
		if e != nil || !samePools(previous, other) {
			return errPoolRead
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	if err := atomicJSON(filepath.Join(c.dir, "pools-before-edit.json"), previous); err != nil {
		return err
	}
	if err := atomicJSON(mirror, next); err != nil {
		return err
	}
	if err := atomicJSON(primary, next); err != nil {
		if rollback := atomicJSON(mirror, previous); rollback != nil {
			return rollback
		}
		return err
	}
	return nil
}
