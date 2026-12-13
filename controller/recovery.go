package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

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
