package reasonr_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	reasonr "github.com/reasonr-lang/reasonr-compiler"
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
		{"words", opened.Words(built.Scenarios()[0].Name), built.Words(built.Scenarios()[0].Name)},
	} {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s differs after the model file", c.name)
		}
	}
	if len(opened.Scenarios()) == 0 {
		t.Fatal("no scenarios")
	}
	if len(opened.Words(opened.Scenarios()[0].Name)) == 0 {
		t.Error("no words of a scenario in the model file")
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

// TestModelFileOfProject: build -o of a project's root writes the model of
// its src (reasonr.yaml), as the build without -o does; it wrote an empty
// model, 0 functions, with no error.
func TestModelFileOfProject(t *testing.T) {
	built, err := reasonr.Build(filepath.Join("examples", "taxi", "src"), reasonr.Options{})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "taxi.rrm")
	var out, errOut strings.Builder
	if code := reasonr.Command([]string{"build", "-o", path, filepath.Join("examples", "taxi")}, &out, &errOut); code != 0 {
		t.Fatalf("build -o: %d %s", code, errOut.String())
	}
	opened, err := reasonr.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if opened.ProgramHash() != built.ProgramHash() {
		t.Errorf("the model file of the project's root is not the model of its src: %s", out.String())
	}
}

// TestUsageScreens: the apps' screens and places are usage units the app
// API marks by name (plan 0057, T3); a node that is no place marks nothing.
func TestUsageScreens(t *testing.T) {
	m, err := reasonr.Build(filepath.Join("examples", "bank", "src"), reasonr.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ui := m.UI()
	app := ui.Apps[0]
	if len(app.Screens) == 0 || len(app.Places) == 0 {
		t.Fatalf("the example's app %s has no screens or places", app.Name)
	}
	u := m.EnableUsage()
	p := app.Places[0]
	m.UsedScreen(app.Name, app.Screens[0])
	m.UsedPlace(app.Name, p.Screen, p.Node)
	m.UsedPlace(app.Name, p.Screen, -1)
	bits := u.Take()
	used := map[string]bool{}
	kinds := map[string]int{}
	for i, x := range u.Units() {
		if x.Kind == "screen" || x.Kind == "place" {
			kinds[x.Kind]++
			if bits[i/8]&(1<<(i%8)) != 0 {
				used[x.Kind+" "+x.Name] = true
			}
		}
	}
	want := map[string]bool{"screen " + app.Name + "." + app.Screens[0]: true, "place " + p.Name: true}
	if len(used) != 2 || !used["screen "+app.Name+"."+app.Screens[0]] || !used["place "+p.Name] {
		t.Errorf("used %v, want %v", used, want)
	}
	if kinds["screen"] < len(app.Screens) || kinds["place"] < len(app.Places) {
		t.Errorf("units %v: fewer than the app's screens and places", kinds)
	}
}
