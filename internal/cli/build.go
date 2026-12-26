package cli

import (
	"bufio"
	"cmp"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/codegen"
	"github.com/reasonr-lang/reasonr-compiler/internal/ir"
	"github.com/reasonr-lang/reasonr-compiler/internal/lower"
	"github.com/reasonr-lang/reasonr-compiler/internal/pipeline"
	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/bytecode"
	"github.com/reasonr-lang/reasonr-compiler/internal/schemagen"
	"github.com/reasonr-lang/reasonr-compiler/internal/uigen"
)

// buildCmd is reasonr build [--extension t] [--dump-ir] [--dump-schema] [--dump-bytecode] [-o file [--test]] [path].
func buildCmd(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("build", flag.ContinueOnError)
	fl.SetOutput(stderr)
	ext := fl.String("extension", "", "build the model with an extension: the base model and extensions/<name>/")
	dumpIR := fl.Bool("dump-ir", false, "print the IR")
	dumpSchema := fl.Bool("dump-schema", false, "print the model schema as JSON (for check --against)")
	dumpBytecode := fl.Bool("dump-bytecode", false, "print the disassembled bytecode")
	dumpUI := fl.Bool("dump-ui", false, "print the UI program as JSON")
	uiTypes := fl.Bool("ui-types", false, "print the interfaces of primitive implementations (TypeScript): index.ts and a file per bounded context")
	uiDir := fl.String("ui-dir", "", "--ui-types: write the files into this directory instead of printing them")
	platform := fl.String("platform", "web", "the platform for --ui-types: web")
	dumpImpact := fl.Bool("dump-impact", false, "print the test impact analysis graph as JSON: nodes with hashes, the nodes of each test")
	out := fl.String("o", "", "write the model file the engine runs (reasonrd --model file)")
	test := fl.Bool("test", false, "-o, --go: the test program, with tests, scenarios and fakes")
	contractOut := fl.Bool("contract", false, "-o: write the contract of the extension (--extension) with the base: the surface items it uses, its *.contract.rr tests, its exclusions (plan 0068)")
	pkg := fl.Bool("package", false, "-o: write the base model's package, which customers' extensions build and test against without the sources (plan 0068): the surface, the declarations without bodies, the programs, the scenarios")
	goDir := fl.String("go", "", "write the programs compiled to Go into this directory (reasonr-build --compiled links them): the base model's and each extension's, or --extension's; with -o the model file carries no code for the interpreter")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	path, ok := onePath(fl.Args(), "build", stderr)
	if !ok {
		return 2
	}
	// The model file and the Go are written from the module the other
	// outputs load: a project's root is its src.
	path, code := moduleDir(path, stderr)
	if path == "" {
		return code
	}
	if *contractOut {
		if *out == "" {
			fmt.Fprintln(stderr, "reasonr: --contract writes a file: give -o")
			return 2
		}
		return writeContract(path, *ext, *out, stdout, stderr)
	}
	if *pkg {
		if *out == "" {
			fmt.Fprintln(stderr, "reasonr: --package writes a file: give -o")
			return 2
		}
		return writePackage(path, *out, stdout, stderr)
	}
	if *dumpImpact {
		// The graph is built from the test model: tests are its functions.
		tm, code := loadModel(path, *ext, false, stderr)
		if tm == nil {
			return code
		}
		data, _ := json.MarshalIndent(pipeline.Graph(tm), "", "  ")
		_, _ = stdout.Write(append(data, '\n'))
		return 0
	}
	if *goDir != "" {
		b, n, err := GenerateGo(path, *ext, *test, *goDir)
		_, _ = stderr.Write(b.Diagnostics)
		if err != nil || b.HasErrors {
			if err == nil {
				return 1
			}
			fmt.Fprintf(stderr, "reasonr: %v\n", err)
			return 2
		}
		fmt.Fprintf(stdout, "%s: %d functions compiled to Go, %d files in %s\n", path, b.Funcs, n, *goDir)
		if *out == "" {
			return 0
		}
	}
	if *out != "" && !*dumpIR && !*dumpSchema && !*dumpBytecode && !*dumpUI && !*uiTypes {
		return writeModel(path, *ext, *test, *goDir != "", *out, stdout, stderr)
	}
	m, code := loadModel(path, *ext, true, stderr)
	if m == nil {
		return code
	}
	p, info := m.Program, m.Info

	// A customer's extension links with its package's base (plan 0068).
	prog, schema, err := pipeline.Linked(m, lower.Program(p, info, m.Checks), schemagen.Generate(p, info))
	if err == nil {
		err = ir.Verify(prog)
	}
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: compiler failure: %v\n", err)
		return 2
	}
	if *dumpIR {
		if err := ir.Print(stdout, prog); err != nil {
			fmt.Fprintf(stderr, "reasonr: %v\n", err)
			return 2
		}
	}
	bc, err := codegen.Generate(prog, schema)
	if err == nil {
		err = bytecode.Verify(bc)
	}
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: compiler failure: %v\n", err)
		return 2
	}
	if *dumpBytecode {
		if err := bytecode.Disassemble(stdout, bc); err != nil {
			fmt.Fprintf(stderr, "reasonr: %v\n", err)
			return 2
		}
	}
	if *dumpSchema {
		data, err := schema.MarshalIndent()
		if err == nil {
			_, err = stdout.Write(data)
		}
		if err != nil {
			fmt.Fprintf(stderr, "reasonr: %v\n", err)
			return 2
		}
	}
	if *dumpUI {
		data, err := json.MarshalIndent(uigen.Generate(info), "", "  ")
		if err == nil {
			_, err = stdout.Write(append(data, '\n'))
		}
		if err != nil {
			fmt.Fprintf(stderr, "reasonr: %v\n", err)
			return 2
		}
	}
	if *uiTypes {
		if *platform != "web" {
			fmt.Fprintf(stderr, "reasonr: --ui-types: platform %q is not supported, there is web\n", *platform)
			return 2
		}
		files := uigen.TypeScript(uigen.Generate(info))
		if *uiDir != "" {
			if err := writeUITypes(*uiDir, files); err != nil {
				fmt.Fprintf(stderr, "reasonr: --ui-dir: %v\n", err)
				return 2
			}
		} else {
			for _, name := range uiFileNames(files) {
				fmt.Fprintf(stdout, "// file: %s\n%s\n", name, files[name])
			}
		}
	}
	if *out != "" {
		// The model file the engine runs without the sources (reasonrd --model file).
		f, err := os.Create(*out)
		if err == nil {
			w := bufio.NewWriterSize(f, 1<<20)
			var b Built
			if b, err = EncodeModel(path, *ext, *test, *goDir != "", w); err == nil && b.HasErrors {
				err = errors.New("the model has errors")
			}
			if err == nil {
				err = w.Flush()
			}
			if cerr := f.Close(); err == nil {
				err = cerr
			}
		}
		if err != nil {
			fmt.Fprintf(stderr, "reasonr: %v\n", err)
			return 2
		}
	}
	if !*dumpIR && !*dumpSchema && !*dumpBytecode && !*dumpUI && !*uiTypes {
		hash := ir.Hash(prog)
		fmt.Fprintf(stdout, "%s: %d functions, IR sha256 %s\n", m.Module.Dir, len(prog.Funcs), hex.EncodeToString(hash[:]))
	}
	return 0
}

// EncodeModel writes the model file of a module to w (reasonr build -o):
// one build, in parts; the public package sets it, which builds models and
// imports this one.
var EncodeModel = func(dir, ext string, test, strip bool, w io.Writer) (Built, error) {
	return Built{}, errors.New("no model builder")
}

// EncodePackage writes the package of a module's base model to w
// (reasonr build --package, plan 0068); the public package sets it.
var EncodePackage = func(dir string, w io.Writer) (Built, error) {
	return Built{}, errors.New("no package builder")
}

// GenerateGo writes the Go code of a module's programs into a directory
// (reasonr build --go): the base model's and each extension's, or ext's;
// it returns the files' count.
var GenerateGo = func(dir, ext string, test bool, out string) (Built, int, error) {
	return Built{}, 0, errors.New("no model builder")
}

// Built is what a model file's build says: the model's diagnostics (as
// reasonr check prints them), whether it has errors (then there is no
// file), its IR's functions and hash.
type Built struct {
	Diagnostics []byte
	HasErrors   bool
	Funcs       int
	IRHash      [32]byte
}

// writeModel is reasonr build -o file without dumps: the model file alone,
// built once.
func writeModel(path, ext string, test, strip bool, out string, stdout, stderr io.Writer) int {
	f, err := os.Create(out)
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 2
	}
	w := bufio.NewWriterSize(f, 1<<20)
	b, err := EncodeModel(path, ext, test, strip, w)
	if err == nil {
		err = w.Flush()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	_, _ = stderr.Write(b.Diagnostics)
	if err != nil || b.HasErrors {
		os.Remove(out)
		if err == nil {
			return 1
		}
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 2
	}
	fmt.Fprintf(stdout, "%s: %d functions, IR sha256 %s\n", path, b.Funcs, hex.EncodeToString(b.IRHash[:]))
	return 0
}

// writePackage is reasonr build --package -o file.
func writePackage(path, out string, stdout, stderr io.Writer) int {
	f, err := os.Create(out)
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 2
	}
	w := bufio.NewWriterSize(f, 1<<20)
	b, err := EncodePackage(path, w)
	if err == nil {
		err = w.Flush()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	_, _ = stderr.Write(b.Diagnostics)
	if err != nil || b.HasErrors {
		os.Remove(out)
		if err == nil {
			return 1
		}
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 2
	}
	fmt.Fprintf(stdout, "%s: package %s, %d functions in the test program, IR sha256 %s\n", path, out, b.Funcs, hex.EncodeToString(b.IRHash[:]))
	return 0
}

// uiFileNames are the names of the interface files: index.ts, then the
// bounded contexts' files in alphabetical order.
func uiFileNames(files map[string]string) []string {
	names := slices.Sorted(maps.Keys(files))
	slices.SortStableFunc(names, func(a, b string) int {
		return cmp.Compare(boolInt(b == "index.ts"), boolInt(a == "index.ts"))
	})
	return names
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// generatedTS is the first line of an interface file: a file with it in the
// directory that the model no longer gives (a removed context) is deleted.
const generatedTS = "// Generated by reasonr build --ui-types"

// writeUITypes writes the interface files into dir and deletes the
// generated files the model no longer gives.
func writeUITypes(dir string, files map[string]string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".ts") || files[name] != "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err == nil && strings.HasPrefix(string(data), generatedTS) {
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				return err
			}
		}
	}
	for name, text := range files {
		path := filepath.Join(dir, name)
		if old, err := os.ReadFile(path); err == nil && string(old) == text {
			continue // unchanged: tools watching the directory see no change
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return err
		}
	}
	return nil
}
