// Package contract is a customer's contract with the base (compiler plan
// 0068): what its extension uses of the base's surface — the compiler lists
// it — and what it expects of the base — tests in *.contract.rr that name
// only the surface. The customer gives the owner the contract, not the
// extension's code; the owner checks every contract before a release
// (reasonr contracts verify) and sees which surface items no consumer uses
// (reasonr contracts usage).
package contract

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Version is the version of a contract's JSON.
const Version = 1

// Contract is a consumer's contract.
type Contract struct {
	Version  int    `json:"version"`
	Consumer string `json:"consumer"` // the extension's name
	// Base is the hash of the base's sources the extension was built
	// against: its package's.
	Base string `json:"base,omitempty"`
	// Uses are the surface items the extension names (surface keys).
	Uses []string `json:"uses"`
	// Tests are the *.contract.rr files: the consumer's expectations,
	// in the language.
	Tests []File `json:"tests,omitempty"`
	// Exclusions are the base's tests the extension excludes: where it
	// changes the base's behavior.
	Exclusions []Exclusion `json:"exclusions,omitempty"`
}

// File is a contract test file: its path in the extension and its text.
type File struct {
	Rel  string `json:"rel"`
	Text string `json:"text"`
}

// Exclusion is an excluded base test and why.
type Exclusion struct {
	Test   string `json:"test"`
	Reason string `json:"reason"`
}

// Marshal is the contract's JSON.
func (c *Contract) Marshal() ([]byte, error) {
	sort.Strings(c.Uses)
	b, err := json.MarshalIndent(c, "", "  ")
	return append(b, '\n'), err
}

// Read reads a contract file.
func Read(path string) (*Contract, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Contract
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if c.Version != Version {
		return nil, fmt.Errorf("%s: contract version %d, this compiler reads %d", path, c.Version, Version)
	}
	if c.Consumer == "" {
		return nil, fmt.Errorf("%s: a contract without its consumer", path)
	}
	return &c, nil
}

// Dir reads the contracts in directory dir: *.contract files, one level
// down too (contracts/<consumer>/<name>.contract), by consumer.
func Dir(dir string) ([]*Contract, error) {
	var paths []string
	for _, pattern := range []string{"*.contract", "*/*.contract"} {
		m, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			return nil, err
		}
		paths = append(paths, m...)
	}
	sort.Strings(paths)
	var out []*Contract
	seen := map[string]string{}
	for _, p := range paths {
		c, err := Read(p)
		if err != nil {
			return nil, err
		}
		if other, dup := seen[c.Consumer]; dup {
			return nil, fmt.Errorf("%s: consumer %s has a contract in %s already", p, c.Consumer, other)
		}
		seen[c.Consumer] = p
		out = append(out, c)
	}
	return out, nil
}

// ExtensionName is the name of the extension a contract's tests build as
// beside the base: contract-<consumer>.
func ExtensionName(consumer string) string {
	return "contract-" + strings.ToLower(consumer)
}
