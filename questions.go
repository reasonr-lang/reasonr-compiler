package reasonr

import "github.com/reasonr-lang/reasonr-compiler/internal/training"

// Question is a question of a knowledge check, made from the model
// (compiler plan 0045, T2): its text, the choices, the right one and where
// in the model the answer comes from.
type Question = training.Question

// Questions are the model's questions about the types of the bounded
// contexts named (all of the model's own, without any): its state
// machines' guards and moves, and who may run its public commands. The
// same model gives the same questions in the same order.
func (m *Model) Questions(contexts ...string) []Question {
	return training.Questions(m.Schema(), contexts...)
}
