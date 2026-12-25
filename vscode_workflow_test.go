package reasonr_test

import (
	"os"
	"strings"
	"testing"
)

// TestVSCodeWorkflowRepeats: the extension's workflow publishes to each
// store only what the store lacks, and Open VSX after a Marketplace failure,
// so a run started again finishes the release. In 0.8.1 the Marketplace
// refused its own version again and Open VSX never ran.
func TestVSCodeWorkflowRepeats(t *testing.T) {
	data, err := os.ReadFile(".github/workflows/vscode.yml")
	if err != nil {
		t.Fatal(err)
	}
	var publishes int
	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, "vsce") && strings.Contains(line, " publish") || strings.Contains(line, "ovsx publish") {
			publishes++
			if !strings.Contains(line, "--skip-duplicate") {
				t.Errorf("a publish without --skip-duplicate: %s", strings.TrimSpace(line))
			}
		}
	}
	if publishes != 2 {
		t.Errorf("%d publish commands, want the Marketplace's and Open VSX's", publishes)
	}
	if !strings.Contains(string(data), "if: ${{ !cancelled() }}") {
		t.Error("Open VSX does not run after a Marketplace failure")
	}
	if !strings.Contains(string(data), "workflow_dispatch:") {
		t.Error("the workflow cannot be started again by hand")
	}
}
