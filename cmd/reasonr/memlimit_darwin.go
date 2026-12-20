package main

import (
	"encoding/binary"
	"syscall"
)

// physicalMemory is the machine's memory in bytes; 0 — unknown.
func physicalMemory() uint64 {
	s, err := syscall.Sysctl("hw.memsize")
	if err != nil {
		return 0
	}
	b := []byte(s)
	if len(b) < 8 { // the value's trailing zero bytes are cut
		b = append(b, make([]byte, 8-len(b))...)
	}
	return binary.LittleEndian.Uint64(b[:8])
}
