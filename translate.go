package reasonr

import "github.com/reasonr-lang/reasonr-compiler/internal/runtime/translate"

// Translator carries the values of one version of a model's schema into
// another's by name (RFC §32): an engine that changes its program while
// running re-encodes the state it keeps in schema numbers with it, and
// translates the calls made under the previous version.
type Translator = translate.Translator

// ErrTranslateGone: a value names a type, method or enum value the target
// schema does not have.
var ErrTranslateGone = translate.ErrGone

// NewTranslator returns the translator from schema from to schema to.
//
//deadcode:keep an engine kind's API, called outside the release's public modules
func NewTranslator(from, to *Schema) *Translator { return translate.New(from, to) }
