package project

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Two downloads of one module at once: both succeed, the module whole.
func TestFetchAtOnce(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "host", "owner", "repo")
	os.MkdirAll(src, 0o755)
	for _, c := range [][]string{{"init", "-q"}, {"config", "user.email", "t@t"}, {"config", "user.name", "t"}} {
		if out, err := exec.Command("git", append([]string{"-C", src}, c...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", c, err, out)
		}
	}
	for i := 0; i < 50; i++ {
		os.WriteFile(filepath.Join(src, fmt.Sprintf("f%d.rr", i)), []byte("x"), 0o644)
	}
	for _, c := range [][]string{{"add", "."}, {"commit", "-qm", "m"}, {"tag", "v1.0.0"}} {
		if out, err := exec.Command("git", append([]string{"-C", src}, c...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", c, err, out)
		}
	}
	t.Setenv("REASONR_GIT_BASE", "file://"+root+"/")
	cache := t.TempDir()
	target := filepath.Join(cache, "m@v1.0.0")
	r := Require{Path: "host/owner/repo", Version: "v1.0.0"}
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		go func() { errs <- fetch(r, target, io.Discard) }()
	}
	for i := 0; i < 4; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := os.ReadDir(target)
	if len(entries) != 50 {
		t.Fatalf("%d files in the module, want 50", len(entries))
	}
	left, _ := filepath.Glob(filepath.Join(cache, ".part-*"))
	if len(left) > 0 {
		t.Fatalf("left behind: %v", left)
	}
	filepath.WalkDir(cache, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			os.Chmod(p, 0o755)
		}
		return nil
	})
}
