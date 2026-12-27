package reasonr

import (
	"bytes"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/bytecode"
	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/vm"
)

// A model file (reasonr build -o) holds a built model: the program, the
// interface program and what the engine asks about the sources (the
// scenarios, the performance checks, the files and their hash). The format
// is the compiler's own: only Encode writes it and only Open
// read it, of the same compiler version.

// fileMagic starts a model file; the digit is the format version. Then
// comes the gob of modelFile, then the program (bytecode.Encode) to the
// end: a large program is not copied into the gob (plan 0052).
const fileMagic = "reasonr-model-2\n"

// modelFile is the content of a model file but its program.
type modelFile struct {
	Extension string
	Test      bool
	program   []byte // after the gob: gob leaves an unexported field out
	UI        *UI
	Scenarios []Scenario
	Perf      map[string][]string
	Files     map[string]string
	Hash      string
	// Words are the scenarios' steps in words by test, then line (Words).
	Words map[string]map[int]string
}

// Encode returns the model file of the model.
func (m *Model) Encode() ([]byte, error) {
	prog, err := bytecode.Encode(m.bc)
	if err != nil {
		return nil, err
	}
	if m.test {
		for _, sc := range m.scenarios {
			m.Words(sc.Name)
		}
	}
	var b bytes.Buffer
	err = writeModelFile(&b, &modelFile{Extension: m.ext, Test: m.test, program: prog, UI: m.UI(),
		Scenarios: m.scenarios, Perf: m.perf, Files: m.files, Hash: m.hash, Words: m.words})
	return b.Bytes(), err
}

// writeModelFile writes a model file: the header, the gob, the program.
func writeModelFile(w io.Writer, f *modelFile) error {
	if _, err := io.WriteString(w, fileMagic); err != nil {
		return err
	}
	if err := gob.NewEncoder(w).Encode(f); err != nil {
		return err
	}
	_, err := w.Write(f.program)
	return err
}

// decode reads a model from a model file's content.
func decode(data []byte) (*Model, error) {
	rest, ok := bytes.CutPrefix(data, []byte(fileMagic))
	if !ok {
		return nil, errors.New("not a model file of this compiler version (reasonr build -o)")
	}
	var f modelFile
	r := bytes.NewReader(rest) // a ByteReader: the gob reads no further than its own
	if err := gob.NewDecoder(r).Decode(&f); err != nil {
		return nil, fmt.Errorf("model file: %w", err)
	}
	f.program = rest[len(rest)-r.Len():]
	bc, err := bytecode.Decode(f.program)
	if err != nil {
		return nil, fmt.Errorf("model file: %w", err)
	}
	mach, err := vm.New(bc, vm.DefaultLimits)
	if err != nil {
		return nil, fmt.Errorf("model file: %w", err)
	}
	m := &Model{bc: bc, mach: mach, ext: f.Extension, test: f.Test, ui: f.UI,
		scenarios: f.Scenarios, perf: f.Perf, files: f.Files, hash: f.Hash, words: f.Words}
	if m.ui == nil {
		m.ui = &UI{}
	}
	return m, nil
}

// DecodeModel reads a model from a model file's content (Encode): an
// engine that receives a model while running.
//
//deadcode:keep an engine kind's API, called outside the release's public modules
func DecodeModel(data []byte) (*Model, error) { return decode(data) }

// Open reads the model file at path (reasonr build -o).
func Open(path string) (*Model, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	m, err := decode(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}
