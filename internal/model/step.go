package model

import "context"

// StepAt is where a test's step is in the model's sources: its file as
// the module was loaded and its line. A test driver reads it from the
// context of a step's call (StepOf): a lesson's hint is the step's ##
// text at that line (compiler plan 0045).
type StepAt struct {
	File string
	Line int
}

type stepKey struct{}

// WithStep is ctx with the step's place.
func WithStep(ctx context.Context, at StepAt) context.Context {
	return context.WithValue(ctx, stepKey{}, at)
}

// StepOf is the place of the step whose call ctx is, if a test runs it.
func StepOf(ctx context.Context) (StepAt, bool) {
	at, ok := ctx.Value(stepKey{}).(StepAt)
	return at, ok
}
