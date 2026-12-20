package lsp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The usage report imported into a module (reasonr usage import, plan
// 0051, G6): .reasonr/usage.json beside reasonr.yaml; its unused parts are
// hints at their lines, tagged unnecessary, so the editor greys them.

// UsageFile is where reasonr usage import keeps a module's report.
const UsageFile = ".reasonr/usage.json"

type usageReport struct {
	Window string `json:"window"`
	Unused []struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
		File string `json:"file"`
		Line int    `json:"line"`
	} `json:"unused"`
}

// loadUsage reads a module's imported report; nil — none.
func loadUsage(dir string) *usageReport {
	for d := dir; ; d = filepath.Dir(d) {
		b, err := os.ReadFile(filepath.Join(d, UsageFile))
		if err == nil {
			var r usageReport
			if json.Unmarshal(b, &r) == nil {
				return &r
			}
			return nil
		}
		if _, err := os.Stat(filepath.Join(d, "reasonr.yaml")); err == nil || filepath.Dir(d) == d {
			return nil
		}
	}
}

// at are the hints of a file: its unused parts, a declaration's once.
func (u *usageReport) at(path string) []Diagnostic {
	file := filepath.ToSlash(path)
	seen := map[int]bool{}
	var out []Diagnostic
	for _, x := range u.Unused {
		if x.File == "" || x.Line <= 0 || seen[x.Line] || !strings.HasSuffix(file, "/"+x.File) && file != x.File {
			continue
		}
		seen[x.Line] = true
		what := x.Name
		if x.Kind == "arm" {
			what = "this branch's arm"
		}
		out = append(out, Diagnostic{Range: Range{Start: Position{Line: x.Line - 1}, End: Position{Line: x.Line - 1, Character: 200}},
			Severity: severityHint, Source: "reasonr usage", Tags: []int{1},
			Message: fmt.Sprintf("%s: not used in production for %s (reasonr usage import)", what, u.Window)})
	}
	return out
}
