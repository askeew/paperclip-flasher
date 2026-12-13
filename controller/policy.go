package main

import (
	"errors"
	"fmt"
	"math"
)

type Tuning struct {
	Millivolts int    `json:"millivolts"`
	Clock      int    `json:"clock"`
	Fan        int    `json:"fan"`
	Mode       string `json:"mode"`
}

func (t Tuning) Validate() error {
	if t.Millivolts < 400 || t.Millivolts > 430 || t.Millivolts%5 != 0 {
		return errors.New("voltage must be 400–430 mV in 5 mV steps; above-stock voltage is disabled")
	}
	if t.Clock < 500 || t.Clock > 800 || t.Clock%5 != 0 {
		return errors.New("clock must be 500–800 MHz in 5 MHz steps")
	}
	if t.Fan < 40 || (t.Mode == "fixed" && t.Fan < 80) || t.Fan > 100 {
		return errors.New("use 40–100% for curve or 80–100% for fixed speed")
	}
	if t.Mode != "fixed" && t.Mode != "curve" {
		return errors.New("unknown fan mode")
	}
	return nil
}
func (t Tuning) FanAt(temp float64) int {
	if t.Mode == "fixed" {
		return t.Fan
	}
	return int(math.Min(100, math.Max(float64(t.Fan), float64(t.Fan)+(temp-60)*(100-float64(t.Fan))/20)))
}
func (t Tuning) Powerplan() string {
	return fmt.Sprintf("%d MHz %.3f V %d RPM %d RPM", t.Clock, float64(t.Millivolts)/1000, t.Fan, t.Fan)
}
