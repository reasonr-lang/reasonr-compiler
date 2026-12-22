package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestRun: a small synthetic model measured phase by phase, its report
// written and compared with itself as the baseline, the profiles kept.
func TestRun(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "report.json")
	prof := filepath.Join(dir, "prof")
	if err := run("2k", 1, filepath.Join(dir, "model"), prof, "", out, false); err != nil {
		t.Fatal(err)
	}
	var rep Report
	data, err := os.ReadFile(out)
	if err != nil || json.Unmarshal(data, &rep) != nil || len(rep.Totals) == 0 {
		t.Fatalf("the report: %v\n%s", err, data)
	}
	if entries, _ := os.ReadDir(prof); len(entries) == 0 {
		t.Error("no profiles")
	}
	// The model is there now: measured again, against the first report.
	if err := run("2k", 1, filepath.Join(dir, "model"), "", out, filepath.Join(dir, "again.json"), false); err != nil {
		t.Fatalf("against the baseline: %v", err)
	}
}
