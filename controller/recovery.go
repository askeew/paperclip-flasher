package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

// Goldshell 2.2.3 can regenerate empty engine files at boot or on a
// power-plan change. Leave any native pool selection untouched.
func (c *Controller) restoreEmptyEnginePool() error {
	if c.firmware != "2.2.3" || c.halted || c.pending != nil || c.restartQueued || c.poolRestoredFor == c.engineGrace {
		return nil
	}
	base := filepath.Dir(c.dir)
	if _, err := os.Stat(filepath.Join(c.dir, "halted.json")); !os.IsNotExist(err) {
		return nil
	}
	type file struct {
		path   string
		before []byte
		config map[string]any
	}
	var files []file
	for _, name := range []string{"bfgminer.json", ".bfgminer.json"} {
		path := filepath.Join(base, "bfgminer", name)
		raw, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			return nil
		}
		var cfg map[string]any
		if err != nil || json.Unmarshal(raw, &cfg) != nil || cfg["set"] == nil {
			return errPoolRead
		}
		if pools, exists := cfg["pools"]; exists {
			if list, ok := pools.([]any); !ok || len(list) != 0 {
				return nil
			}
		}
		if _, benchmark := cfg["benchmark"]; benchmark || !reflect.DeepEqual(cfg["malgo"], []any{"blake2b"}) {
			return nil
		}
		files = append(files, file{path, raw, cfg})
	}
	if !reflect.DeepEqual(files[0].config, files[1].config) {
		return errPoolRead
	}
	primary, err := os.ReadFile(c.poolPath("pools.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	list, err := parsePools(primary)
	if err != nil || len(list) == 0 {
		return err
	}
	mirror, err := os.ReadFile(c.poolPath(".pools.json"))
	other, parseErr := parsePools(mirror)
	if err != nil || parseErr != nil || !samePools(list, other) {
		return errPoolRead
	}
	p := list[0]
	if p["legal"] != true || other[0]["legal"] != true || p["pool-priority"] != float64(0) ||
		other[0]["pool-priority"] != float64(0) || !validPool(p["url"].(string), p["user"].(string)) {
		return errPoolRead
	}
	pass, _ := p["pass"].(string)
	for i := len(files) - 1; i >= 0; i-- {
		f := files[i]
		saved, err := os.ReadFile(c.poolPath("pools.json"))
		if err != nil || !bytes.Equal(saved, primary) {
			return errPoolRead
		}
		current, err := os.ReadFile(f.path)
		if err != nil || !bytes.Equal(current, f.before) {
			return errPoolRead
		}
		f.config["pools"] = []map[string]any{{"url": p["url"], "user": p["user"], "pass": pass, "pool-priority": 0}}
		if err := atomicJSON(f.path, f.config); err != nil {
			return err
		}
	}
	c.poolRestoredFor = c.engineGrace
	return nil
}

// Native API setters require xminerd; restore disk parameters before it starts.
func diskRecover(dir, settingsDir, minerDir string) error {
	b, e := os.ReadFile(filepath.Join(dir, "pending.json"))
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	var p Pending
	if e = json.Unmarshal(b, &p); e != nil {
		return e
	}
	if p.Previous.Millivolts == 0 {
		p.Previous.Millivolts = 430
	}
	if e = p.Previous.Validate(); e != nil {
		return e
	}
	return writeDiskPlan(dir, settingsDir, minerDir, p.Previous)
}

func writeDiskPlan(dir, settingsDir, minerDir string, plan Tuning) error {
	return writePlan(dir, settingsDir, minerDir, plan, false)
}
func writePlan(dir, settingsDir, minerDir string, plan Tuning, restart bool) error {
	if err := plan.Validate(); err != nil {
		return err
	}
	for _, name := range []string{"cpbsetting.json", ".cpbsetting.json"} {
		path := filepath.Join(settingsDir, name)
		b, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		var v map[string]any
		if e = json.Unmarshal(b, &v); e != nil {
			return e
		}
		v["manualPowerplan"] = plan.Powerplan()
		v["powerplans"] = []any{map[string]any{"level": 0, "info": plan.Powerplan()}}
		v["select"] = 0
		v["manual"] = false
		v["tempcontrol"] = true
		if e = atomicJSON(path, v); e != nil {
			return e
		}
	}
	for _, name := range []string{"bfgminer.json", ".bfgminer.json"} {
		path := filepath.Join(minerDir, name)
		b, e := os.ReadFile(path)
		first := restart && os.IsNotExist(e)
		if first {
			// Firmware 2.2.3 may not have materialized an engine file before
			// the first pool. Only use the native template on an inspected restart.
			template := "temp_bfgminer.json"
			if name[0] == '.' {
				template = "." + template
			}
			b, e = os.ReadFile(filepath.Join(minerDir, template))
		}
		if os.IsNotExist(e) && strings.HasPrefix(name, ".") {
			continue
		}
		if e != nil {
			return e
		}
		var v map[string]any
		if e = json.Unmarshal(b, &v); e != nil {
			return e
		}
		settings, ok := v["set"].([]any)
		if first {
			if old, present := v["pools"]; present {
				if rows, ok := old.([]any); !ok || len(rows) > 0 {
					return errPoolRead
				}
			}
			raw, err := os.ReadFile(filepath.Join(settingsDir, "pools.json"))
			pools, parseErr := parsePools(raw)
			if err != nil || parseErr != nil || len(pools) == 0 {
				return errPoolRead
			}
			p := pools[0]
			address, _ := p["url"].(string)
			worker, _ := p["user"].(string)
			if !validPool(address, worker) {
				return errPoolRead
			}
			v["pools"] = []map[string]any{{"url": address, "user": worker, "pass": p["pass"], "pool-priority": 0}}
		}
		if !ok {
			return fmt.Errorf("missing native hardware settings")
		}
		found := false
		for i, setting := range settings {
			if text, ok := setting.(string); ok && strings.HasPrefix(text, "intchains_qomo:vfff=") {
				settings[i] = fmt.Sprintf("intchains_qomo:vfff=%.6f:%d:%d:%d", float64(plan.Millivolts)/1000, plan.Clock, plan.Fan, plan.Fan)
				found = true
			}
		}
		if !found {
			return fmt.Errorf("missing native voltage/clock entry")
		}
		v["set"] = settings
		if e = atomicJSON(path, v); e != nil {
			return e
		}
	}
	return atomicJSON(filepath.Join(dir, "approved.json"), plan)
}
