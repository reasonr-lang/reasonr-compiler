package main

import (
	"os"
	"runtime/debug"
)

// memoryLimit keeps a large model's check or build within the machine
// (plan 0052): without GOMEMLIMIT, the collector lets the heap grow to
// twice what is live, and a 10-million-line model swaps; with a soft limit
// at 60 % of the memory it collects more often near the limit instead.
func memoryLimit() {
	if os.Getenv("GOMEMLIMIT") != "" {
		return
	}
	if total := physicalMemory(); total > 0 {
		debug.SetMemoryLimit(int64(total / 10 * 6))
	}
}
