package sema

// ParallelChunk sets how many bodies a fork checks; 0 — no forks.
func ParallelChunk(n int) (restore func()) {
	old := parallelChunk
	parallelChunk = n
	return func() { parallelChunk = old }
}
