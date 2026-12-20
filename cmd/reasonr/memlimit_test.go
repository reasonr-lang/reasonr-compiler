package main

import (
	"runtime"
	"testing"
)

// TestPhysicalMemory: the machine's memory is known where the limit is set.
func TestPhysicalMemory(t *testing.T) {
	m := physicalMemory()
	if (runtime.GOOS == "darwin" || runtime.GOOS == "linux") && m < 1<<30 {
		t.Fatalf("physical memory %d", m)
	}
	t.Logf("%d GB", m>>30)
}
