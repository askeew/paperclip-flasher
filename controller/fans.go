package main

import "time"

// A cold engine can report RPM before the commanded fan speed has settled.
// Recheck at full duty for up to six seconds during spin-up.
func fanReady(read func() (int, error), startup bool, wait func(time.Duration), duty int) bool {
	minimum := max(1500, 3000*duty/100)
	for attempt := 0; ; attempt++ {
		rpm, err := read()
		if err == nil && rpm >= minimum {
			return true
		}
		if !startup || attempt == 3 {
			return false
		}
		wait(2 * time.Second)
	}
}
