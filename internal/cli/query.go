package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/lsp"
	"github.com/reasonr-lang/reasonr-compiler/internal/module"
)

// openIndex opens the one module under path for questions about its names.
func openIndex(path, cmd string, stderr io.Writer) (*lsp.Index, int) {
	dirs, err := module.Find(path)
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return nil, 2
	}
	if len(dirs) != 1 {
		fmt.Fprintf(stderr, "reasonr %s: %s must hold one module, found %d\n", cmd, path, len(dirs))
		return nil, 2
	}
	x, err := lsp.Open(dirs[0])
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return nil, 2
	}
	return x, 0
}

// lookup finds the declarations a name means, or says why there is none.
func lookup(x *lsp.Index, name, cmd string, stderr io.Writer) []lsp.Symbol {
	ss := x.Lookup(name)
	if len(ss) == 0 {
		fmt.Fprintf(stderr, "reasonr %s: no declaration named %s (a full name Context.Type.member, its end, or file.rr:line:col)\n", cmd, name)
		if n := len(x.Errors()); n > 0 {
			fmt.Fprintf(stderr, "reasonr %s: the module has %d errors, so some names may not resolve (reasonr check)\n", cmd, n)
		}
	}
	return ss
}

// refsCmd is reasonr refs [--part model,test,ui,fake,demo] [--format text|json]
// Name|file.rr:line:col [path]: every use of a declaration, by the
// compiler's name resolution — what an agent asks grep for.
func refsCmd(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("refs", flag.ContinueOnError)
	fl.SetOutput(stderr)
	part := fl.String("part", "", "only the uses in these parts: model, test, ui, fake, demo (comma-separated)")
	format := fl.String("format", "text", "text or json")
	args, err := parseAll(fl, args)
	if err != nil {
		return 2
	}
	if len(args) < 1 || len(args) > 2 {
		fmt.Fprintln(stderr, "usage: reasonr refs [--part model,test,ui,fake,demo] [--format text|json] Name|file.rr:line:col [path]")
		return 2
	}
	path, ok := onePath(args[1:], "refs", stderr)
	if !ok {
		return 2
	}
	x, code := openIndex(path, "refs", stderr)
	if x == nil {
		return code
	}
	ss := lookup(x, args[0], "refs", stderr)
	if len(ss) == 0 {
		return 1
	}
	parts := map[string]bool{}
	for _, p := range strings.Split(*part, ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts[p] = true
		}
	}
	type result struct {
		lsp.Symbol
		Refs []lsp.Ref `json:"refs"`
	}
	var out []result
	for _, s := range ss {
		var rs []lsp.Ref
		for _, r := range x.Refs(s) {
			if len(parts) == 0 || parts[r.Part] {
				rs = append(rs, r)
			}
		}
		out = append(out, result{s, rs})
	}
	if *format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return exitOn(enc.Encode(out), stderr)
	}
	for i, r := range out {
		if i > 0 {
			fmt.Fprintln(stdout)
		}
		counts := map[string]int{}
		uses := 0
		for _, u := range r.Refs {
			if !u.Decl {
				counts[u.Part]++
				uses++
			}
		}
		fmt.Fprintf(stdout, "%s %s  %s:%d:%d\n", r.Kind, r.Name, r.File, r.Line, r.Col)
		fmt.Fprintf(stdout, "%d uses%s\n", uses, partCounts(counts))
		for _, u := range r.Refs {
			if u.Decl {
				continue
			}
			fmt.Fprintf(stdout, "%s:%d:%d\t%s\t%s\t%s\n", u.File, u.Line, u.Col, u.Part, u.In, u.Text)
		}
	}
	return 0
}

func partCounts(c map[string]int) string {
	if len(c) == 0 {
		return ""
	}
	keys := make([]string, 0, len(c))
	for k := range c {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(":")
	for i, k := range keys {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, " %s %d", k, c[k])
	}
	return b.String()
}

// showCmd is reasonr show [--refs] Name|file.rr:line:col [path]: the text
// of a declaration — a type, a member, a field — with its comments,
// annotations and line numbers, instead of reading the file.
func showCmd(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("show", flag.ContinueOnError)
	fl.SetOutput(stderr)
	refs := fl.Bool("refs", false, "list the uses after the text")
	args, err := parseAll(fl, args)
	if err != nil {
		return 2
	}
	if len(args) < 1 || len(args) > 2 {
		fmt.Fprintln(stderr, "usage: reasonr show [--refs] Name|file.rr:line:col [path]")
		return 2
	}
	path, ok := onePath(args[1:], "show", stderr)
	if !ok {
		return 2
	}
	x, code := openIndex(path, "show", stderr)
	if x == nil {
		return code
	}
	ss := lookup(x, args[0], "show", stderr)
	if len(ss) == 0 {
		return 1
	}
	for i, s := range ss {
		if i > 0 {
			fmt.Fprintln(stdout)
		}
		file, from, lines := x.Source(s)
		fmt.Fprintf(stdout, "%s %s  %s:%d\n", s.Kind, s.Name, file, from)
		for k, l := range lines {
			fmt.Fprintf(stdout, "%5d  %s\n", from+k, l)
		}
		if *refs {
			for _, u := range x.Refs(s) {
				if !u.Decl {
					fmt.Fprintf(stdout, "  %s:%d:%d\t%s\t%s\n", u.File, u.Line, u.Col, u.Part, u.In)
				}
			}
		}
	}
	return 0
}

// renameCmd is reasonr rename [-w] Name|file.rr:line:col newName [path]:
// renames a declaration with all its uses — in the model, the screens, the
// tests, the fakes, the titles' {placeholders} — and checks the module
// after it; without -w it prints the files it would change.
func renameCmd(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("rename", flag.ContinueOnError)
	fl.SetOutput(stderr)
	write := fl.Bool("w", false, "write the files")
	args, err := parseAll(fl, args)
	if err != nil {
		return 2
	}
	if len(args) < 2 || len(args) > 3 {
		fmt.Fprintln(stderr, "usage: reasonr rename [-w] Name|file.rr:line:col newName [path]")
		return 2
	}
	path, ok := onePath(args[2:], "rename", stderr)
	if !ok {
		return 2
	}
	x, code := openIndex(path, "rename", stderr)
	if x == nil {
		return code
	}
	ss := lookup(x, args[0], "rename", stderr)
	switch {
	case len(ss) == 0:
		return 1
	case len(ss) > 1:
		fmt.Fprintf(stderr, "reasonr rename: %s means %d declarations; give the full name:\n", args[0], len(ss))
		for _, s := range ss {
			fmt.Fprintf(stderr, "  %s %s  %s:%d:%d\n", s.Kind, s.Name, s.File, s.Line, s.Col)
		}
		return 2
	}
	files, n, err := x.Rename(ss[0], args[1])
	if err != nil {
		fmt.Fprintf(stderr, "reasonr rename: %v\n", err)
		return 1
	}
	names := make([]string, 0, len(files))
	for f := range files {
		names = append(names, f)
	}
	sort.Strings(names)
	verb := "would change"
	if *write {
		verb = "changed"
		for _, f := range names {
			if err := os.WriteFile(f, files[f], 0o644); err != nil {
				fmt.Fprintf(stderr, "reasonr rename: %v\n", err)
				return 1
			}
		}
	}
	fmt.Fprintf(stdout, "%s %s → %s: %d names in %d files %s\n", ss[0].Kind, ss[0].Name, args[1], n, len(files), verb)
	for _, f := range names {
		fmt.Fprintf(stdout, "  %s\n", wdRel(f))
	}
	return 0
}

func wdRel(p string) string {
	if wd, err := os.Getwd(); err == nil && strings.HasPrefix(p, wd+string(os.PathSeparator)) {
		return p[len(wd)+1:]
	}
	return p
}

// parseAll parses flags standing before, between and after the names:
// reasonr show Share.Revoke --refs.
func parseAll(fl *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fl.Parse(args); err != nil {
			return nil, err
		}
		args = fl.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func exitOn(err error, stderr io.Writer) int {
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 1
	}
	return 0
}
