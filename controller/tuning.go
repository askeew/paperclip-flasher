package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Pool progress and nonce errors are performance statistics, not evidence of a cooling fault.
func (c *Controller) tuningReady() bool {
	return !c.readOnly && !c.halted && c.pending == nil && c.device != nil && time.Since(c.lastGood) <= 10*time.Second
}

// The handler holds mu throughout. pending.json is a crash recovery journal
// compatible with older controllers. It never waits for another user action.
func (c *Controller) saveTuning(expected, next Tuning) error {
	if err := next.Validate(); err != nil {
		return err
	}
	if !c.tuningReady() {
		return errors.New("wait for live miner telemetry before saving")
	}
	if next == c.approved {
		return nil
	}
	if expected != c.approved {
		return errors.New("settings changed elsewhere. Reset edits and try again")
	}
	v, err := c.readSettings()
	if err != nil {
		return err
	}
	journal := filepath.Join(c.dir, "pending.json")
	p := Pending{c.approved, next}
	if err = atomicJSON(journal, p); err != nil {
		return err
	}
	c.pending = &p
	if err = c.writePlan(v, next); err == nil {
		err = atomicJSON(filepath.Join(c.dir, "approved.json"), next)
	}
	if err == nil {
		err = os.Remove(journal)
	}
	if err != nil {
		if rollbackErr := c.rollback("Previous settings restored"); rollbackErr != nil {
			return fmt.Errorf("save failed (%v), recovery failed: %w", err, rollbackErr)
		}
		return fmt.Errorf("save failed, previous settings restored: %w", err)
	}
	c.approved = next
	c.pending = nil
	c.message = "Paperclip safeguards active"
	return nil
}
