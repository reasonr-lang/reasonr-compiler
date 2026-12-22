package reasonr_test

import (
	"slices"
	"testing"

	reasonr "github.com/reasonr-lang/reasonr-compiler"
)

// TestLinkedNativeTypes: a native module's type registered in init is
// listed among the linked ones, its check kept.
func TestLinkedNativeTypes(t *testing.T) {
	reasonr.RegisterNativeType("Test.Cell", func(s string) bool { return s == "ok" })
	if !slices.Contains(reasonr.LinkedNativeTypes(), "Test.Cell") {
		t.Errorf("Test.Cell is not linked: %v", reasonr.LinkedNativeTypes())
	}
}
