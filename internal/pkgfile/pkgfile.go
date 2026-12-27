// Package pkgfile reads and writes a package (reasonr build --package,
// compiler plan 0068): a base model built for its customers' extensions,
// which are checked, built and tested against it without the base's
// sources.
package pkgfile

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"io"
	"os"

	"github.com/reasonr-lang/reasonr-compiler/internal/module"
)

// magic starts a package file; the digit is the format version.
const magic = "reasonr-package-1\n"

// File is a package: the surface (what an extension may name), the base's
// declarations without their bodies (what the compiler checks an extension
// against), the base's programs — the production one and the test one,
// with the tests compiled — with their schemas. It holds no body of a
// command, a query, a rule, a reaction or a test: those are in the
// programs.
type File struct {
	Hash    string
	Surface []byte // surface.WriteJSON
	Prod    Program
	Test    Program
	// Tests are the base's tests by name, true for @required.
	Tests map[string]bool
	// Scenarios are the scenarios, their words and the courses, as the
	// reasonr package encodes them.
	Scenarios []byte
}

// Program is a base's program: its declarations, its IR (ir.Encode) and
// its schema's JSON.
type Program struct {
	Decls  []module.DeclFile
	IR     []byte
	Schema []byte
}

// Write writes a package.
func Write(w io.Writer, f *File) error {
	if _, err := io.WriteString(w, magic); err != nil {
		return err
	}
	return gob.NewEncoder(w).Encode(f)
}

// Read reads the package at path.
func Read(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	rest, ok := bytes.CutPrefix(data, []byte(magic))
	if !ok {
		return nil, fmt.Errorf("%s: not a package of this compiler version (reasonr build --package)", path)
	}
	var f File
	if err := gob.NewDecoder(bytes.NewReader(rest)).Decode(&f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &f, nil
}
