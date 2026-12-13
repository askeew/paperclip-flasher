package main

import (
	"math"
	"time"
)

// Start after engine warmup. Pre-reload shares cannot qualify a candidate.
type trialWindow struct {
	start, last, progress                 time.Time
	hw, nonces, accepted, initialAccepted float64
}

func (c *Controller) observeTrial(d map[string]any, now time.Time) string {
	for _, key := range []string{"hwerrors", "nonces", "accepted", "hashrate"} {
		n, ok := d[key].(float64)
		if !ok || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
			return "Invalid trial telemetry. Restoring previous settings."
		}
	}
	hw, n, a := number(d["hwerrors"]), number(d["nonces"]), number(d["accepted"])
	w := &c.window
	if w.start.IsZero() {
		*w = trialWindow{start: now, progress: now, hw: hw, nonces: n, accepted: a, initialAccepted: a}
	} else {
		if hw != w.hw || n < w.nonces || a < w.accepted || now.Sub(w.last) > 15*time.Second {
			return "Hardware error, counter reset or telemetry gap. Restoring previous settings."
		}
		if n > w.nonces {
			w.progress = now
		}
	}
	if now.Sub(w.progress) > 30*time.Second || number(d["hashrate"]) == 0 {
		return "Mining stalled. Restoring previous settings."
	}
	w.last, w.nonces, w.accepted = now, n, a
	c.samples++
	return ""
}

func (c *Controller) trialWait(now time.Time) string {
	w := c.window
	switch {
	case c.pending == nil || c.halted || !now.Before(c.deadline):
		return "No active trial"
	case now.Before(c.engineGrace) || w.start.IsZero():
		return "Warming up"
	case now.Sub(w.last) > 10*time.Second || now.Sub(w.progress) > 10*time.Second:
		return "Waiting for fresh work"
	case w.last.Sub(w.start) < 5*time.Minute || c.samples < 60:
		return "Checking five minutes of stable mining"
	case w.accepted <= w.initialAccepted:
		return "Waiting for an accepted share"
	}
	return ""
}
