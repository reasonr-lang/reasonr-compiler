package lsp

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestIndexRefsShowRename(t *testing.T) {
	dir := copyModule(t, "shop")
	x, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	ss := x.Lookup("Order.Cancel")
	if len(ss) != 1 || ss[0].Name != "Order.Cancel" || ss[0].Kind != "command" {
		t.Fatalf("lookup Order.Cancel: %+v", ss)
	}
	// The end of a name finds it too; a field by its owner.
	if ss := x.Lookup("cancelled"); len(ss) < 2 {
		t.Fatalf("lookup cancelled: the event and the enum value, got %+v", ss)
	}
	st := x.Lookup("Order.status")
	if len(st) != 1 || st[0].Kind != "field" {
		t.Fatalf("lookup Order.status: %+v", st)
	}
	refs := x.Refs(st[0])
	if len(refs) < 4 || !refs[0].Decl {
		t.Fatalf("refs of Order.status: %+v", refs)
	}
	var inCancel bool
	for _, r := range refs {
		if r.In == "aggregate Order › command Cancel" && r.Part == "model" {
			inCancel = true
		}
	}
	if !inCancel {
		t.Fatalf("refs of Order.status miss the read in Cancel: %+v", refs)
	}

	// A place in a file: the name under the column.
	text := read(t, filepath.Join(dir, "order.rr"))
	line := strings.Count(text[:strings.Index(text, "    alreadyCancelled()")], "\n") + 1
	if ss := x.Lookup("order.rr:" + itoa(line) + ":7"); len(ss) != 1 || ss[0].Name != "Order.alreadyCancelled" {
		t.Fatalf("lookup by place: %+v", ss)
	}
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	_ = os.Chdir(dir)

	file, from, lines := x.Source(x.Lookup("Order.Cancel")[0])
	if file == "" || from == 0 || lines[0] != "  ## Cancel the order" || !strings.Contains(strings.Join(lines, "\n"), "cancelled(why: note)") {
		t.Fatalf("source of Order.Cancel: %s:%d %q", file, from, lines)
	}

	// A parameter renamed with its named arguments; a clash refused.
	why := x.Lookup("Order.cancelled.why")
	files, n, err := x.Rename(why[0], "because")
	if err != nil || n != 2 {
		t.Fatalf("rename why: %d names, %v", n, err)
	}
	got := string(files[filepath.Join(dir, "order.rr")])
	if !strings.Contains(got, "cancelled(because: note)") || !strings.Contains(got, "event cancelled(because string)") {
		t.Fatalf("renamed text:\n%s", got)
	}
	if _, _, err := x.Rename(st[0], "customer"); err == nil || !strings.Contains(err.Error(), "declared already") {
		t.Fatalf("rename onto a field: %v", err)
	}
	// A rename the checker rejects is refused: a parameter named as a field.
	reason := x.Lookup("Order.Cancel.reason")
	if _, _, err := x.Rename(reason[0], "status"); err == nil || !strings.Contains(err.Error(), "errors") {
		t.Fatalf("rename reason to status: %v", err)
	}
}

func itoa(n int) string {
	return strconv.Itoa(n)
}

// TestIndexShowScreen: a screen's text is the screen alone, from its
// annotations to its last node.
func TestIndexShowScreen(t *testing.T) {
	x, err := Open(copyModule(t, "screens"))
	if err != nil {
		t.Fatal(err)
	}
	ss := x.Lookup("ItemCard")
	if len(ss) != 1 || ss[0].Kind != "screen" {
		t.Fatalf("lookup ItemCard: %+v", ss)
	}
	_, from, lines := x.Source(ss[0])
	if from != 11 || !strings.HasPrefix(lines[0], "screen ItemCard") || strings.Contains(strings.Join(lines, "\n"), "screen ItemList") {
		t.Fatalf("source of ItemCard from %d: %q", from, lines)
	}
}

// A rename renames the texts' keys that name the declaration, and the
// lock's.
func TestRenameTextKeys(t *testing.T) {
	dir := copyModule(t, "shop")
	if err := os.WriteFile(filepath.Join(dir, "texts.de.rr"), []byte("texts de\n  Order.cancelled.why \"Grund\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "texts.lock"), []byte(`{"de": {"Order.cancelled.why": "abc"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	x, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	why := x.Lookup("Order.cancelled.why")
	files, _, err := x.Rename(why[0], "because")
	if err != nil {
		t.Fatal(err)
	}
	if got := string(files[filepath.Join(dir, "texts.de.rr")]); !strings.Contains(got, "Order.cancelled.because \"Grund\"") {
		t.Fatalf("the texts' key:\n%s", got)
	}
	if got := string(files[filepath.Join(dir, "texts.lock")]); !strings.Contains(got, `"Order.cancelled.because"`) {
		t.Fatalf("the lock: %s", got)
	}
}
