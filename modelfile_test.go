package reasonr_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	reasonr "github.com/tycheg/reasonr-compiler"
)

// TestModelFile: a model read from its model file answers like the model
// built from the sources: the schema, the interface, the scenarios, the
// performance checks, the files, the compatibility; its tests run.
func TestModelFile(t *testing.T) {
	built, err := reasonr.Build(filepath.Join("examples", "taxi", "src"), reasonr.Options{Extension: "acme", Test: true})
	if err != nil {
		t.Fatal(err)
	}
	data, err := built.Encode()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "taxi.rrm")
	if err := writeFile(path, data); err != nil {
		t.Fatal(err)
	}
	opened, err := reasonr.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name      string
		got, want any
	}{
		{"extension", opened.Extension(), built.Extension()},
		{"test", opened.Test(), built.Test()},
		{"schema", opened.Schema(), built.Schema()},
		{"ui", opened.UI(), built.UI()},
		{"scenarios", opened.Scenarios(), built.Scenarios()},
		{"tests", opened.Tests(), built.Tests()},
		{"files", opened.Files(), built.Files()},
		{"hash", opened.SourceHash(), built.SourceHash()},
		{"reads", opened.CommandReads(), built.CommandReads()},
		{"primitives", opened.Primitives("web"), built.Primitives("web")},
		{"manifest", opened.Manifest("Admin", "en", "web"), built.Manifest("Admin", "en", "web")},
	} {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s differs after the model file", c.name)
		}
	}
	if len(opened.Scenarios()) == 0 {
		t.Fatal("no scenarios")
	}
	if opened.Compatible(built.Schema()) != nil {
		t.Error("the model is incompatible with its own schema")
	}
	bad := filepath.Join(t.TempDir(), "bad.model")
	if err := writeFile(bad, []byte("not a model")); err != nil {
		t.Fatal(err)
	}
	if _, err := reasonr.Open(bad); err == nil {
		t.Error("a file without the header is read")
	}
}

func writeFile(path string, data []byte) error { return os.WriteFile(path, data, 0o644) }

// TestModelFileInParts: reasonr build -o builds the model file in parts,
// letting each part go, and gives the program of the whole build.
func TestModelFileInParts(t *testing.T) {
	src := filepath.Join("examples", "taxi", "src")
	for _, test := range []bool{false, true} {
		built, err := reasonr.Build(src, reasonr.Options{Test: test})
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "taxi.rrm")
		args := []string{"build", "-o", path, src}
		if test {
			args = []string{"build", "--test", "-o", path, src}
		}
		var out, errOut strings.Builder
		if code := reasonr.Command(args, &out, &errOut); code != 0 {
			t.Fatalf("build -o: %d %s", code, errOut.String())
		}
		opened, err := reasonr.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if opened.ProgramHash() != built.ProgramHash() || !reflect.DeepEqual(opened.Scenarios(), built.Scenarios()) ||
			!reflect.DeepEqual(opened.Manifest("Admin", "en", "web"), built.Manifest("Admin", "en", "web")) {
			t.Errorf("test %v: the model file built in parts differs from the build", test)
		}
		if !strings.Contains(out.String(), " functions, IR sha256 ") {
			t.Errorf("the build's summary: %q", out.String())
		}
	}
}
