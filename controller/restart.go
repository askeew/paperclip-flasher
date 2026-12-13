package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// The launcher waits for halted.json. Keep it in place until a different
// boot has full cooling, the same fault and a verified low-clock plan.
type restartRequest struct {
	Boot  string
	Fault [32]byte
}

func bootID() string {
	data, _ := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(data))
}

func coolingReady(read func(int) (int, error)) bool {
	for i := 0; i < 2; i++ {
		rpm, err := read(i)
		if err != nil || rpm < 3000 {
			return false
		}
	}
	return true
}

func (c *Controller) restartStopped(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Password string
		Confirm  string
	}
	if decode(r, &q) != nil || q.Confirm != "RESTART" {
		jsonReply(w, 400, map[string]string{"error": "Type RESTART to confirm."})
		return
	}
	if !c.halted || c.pending != nil || c.restartQueued || c.firmware == "" || c.cfg.FallbackPassword != "" {
		jsonReply(w, 409, map[string]string{"error": "Restart unavailable. Check device identity and pending changes."})
		return
	}
	if time.Since(c.restartAttempt) < 5*time.Second {
		jsonReply(w, 429, map[string]string{"error": "Wait five seconds before retrying."})
		return
	}
	c.restartAttempt = time.Now()
	// The stock login service may be stopped along with xminerd. This
	// one operation never creates a session or unlocks any other controls.
	provided, saved := sha256.Sum256([]byte(q.Password)), sha256.Sum256([]byte(c.cfg.AdminPassword))
	if q.Password == "" || subtle.ConstantTimeCompare(provided[:], saved[:]) != 1 {
		jsonReply(w, 401, map[string]string{"error": "Miner password not accepted."})
		return
	}
	if !coolingReady(readFanRPM) {
		jsonReply(w, 409, map[string]string{"error": "Both fans must report at least 3000 RPM."})
		return
	}
	fault, err := os.ReadFile(filepath.Join(c.dir, "halted.json"))
	var record struct{ Reason string }
	boot := bootID()
	if err != nil || json.Unmarshal(fault, &record) != nil || record.Reason == "" || boot == "" {
		jsonReply(w, 409, map[string]string{"error": "Cannot verify the saved stop or boot identity."})
		return
	}
	request := filepath.Join(c.dir, "restart-once.json")
	if err := atomicJSON(request, restartRequest{boot, sha256.Sum256(fault)}); err != nil {
		jsonReply(w, 500, map[string]string{"error": "Cannot save the restart request."})
		return
	}
	c.restartQueued = true
	jsonReply(w, 202, map[string]bool{"restarting": true})
	go func() {
		time.Sleep(time.Second)
		if err := exec.Command("/sbin/reboot").Run(); err == nil {
			time.Sleep(45 * time.Second)
		}
		// If we're still alive, disarm the request instead of silently
		// resuming on a later, unrelated power cycle.
		c.mu.Lock()
		defer c.mu.Unlock()
		if os.Remove(request) == nil {
			c.restartQueued = false
			c.message = "Reboot failed. Safety stop retained."
		}
	}()
}

func (c *Controller) consumeRestart() error {
	file := filepath.Join(c.dir, "restart-once.json")
	b, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var request restartRequest
	if json.Unmarshal(b, &request) != nil {
		return errors.New("invalid restart record")
	}
	boot := bootID()
	if boot == "" || request.Boot == "" || request.Boot == boot {
		return errors.New("waiting for a new boot")
	}
	if err = os.Remove(file); err != nil {
		return err
	}
	c.fans(100)
	for i := 0; i < 6 && !coolingReady(readFanRPM); i++ {
		time.Sleep(time.Second)
	}
	if !coolingReady(readFanRPM) {
		return errors.New("fans not ready")
	}
	return c.restoreStoppedPlan(request, "/usr/config/minerd/settings", "/usr/config/bfgminer")
}

func (c *Controller) restoreStoppedPlan(request restartRequest, settings, miner string) error {
	stop := filepath.Join(c.dir, "halted.json")
	fault, err := os.ReadFile(stop)
	if err != nil || sha256.Sum256(fault) != request.Fault {
		return errors.New("different safety stop")
	}
	safe := Tuning{Clock: 500, Millivolts: c.approved.Millivolts, Fan: 100, Mode: "fixed"}
	if err := writePlan(c.dir, settings, miner, safe, true); err != nil {
		return err
	}
	if err := os.Rename(stop, filepath.Join(c.dir, "last-stop.json")); err != nil {
		return err
	}
	c.approved = safe
	return nil
}
