package sema

// The tests check each body in a fork of its own, beside the others: the
// race detector (go test -race) sees what forks share.
func init() { parallelChunk = 1 }
