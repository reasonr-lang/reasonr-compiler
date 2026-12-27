package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/pkgfile"
	"github.com/reasonr-lang/reasonr-compiler/internal/surface"
)

// surfaceCmd is reasonr surface [--format text|json] [--against old.json]
// [path | base.pkg]: the base model's surface, what a customer's extension may name
// (plan 0068); with --against, the changes that break the extensions built
// against a previous surface.
func surfaceCmd(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("surface", flag.ContinueOnError)
	fl.SetOutput(stderr)
	format := fl.String("format", "text", "text or json")
	against := fl.String("against", "", "a previous surface (reasonr surface --format json): list the changes that break the customers' extensions built against it")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	path, ok := onePath(fl.Args(), "surface", stderr)
	if !ok {
		return 2
	}
	var s *surface.Surface
	if info, err := os.Stat(path); err == nil && !info.IsDir() && !strings.HasSuffix(path, ".rr") {
		// A package (reasonr build --package): the surface it holds.
		f, err := pkgfile.Read(path)
		if err == nil {
			s, err = surface.Parse(f.Surface)
		}
		if err != nil {
			fmt.Fprintf(stderr, "reasonr: %v\n", err)
			return 2
		}
	} else {
		m, code := loadModelQuiet(path, "", false, stderr)
		if m == nil {
			return code
		}
		s = surface.Of(m.Program, m.Info)
		if f := m.Module.PackageFile; f != nil {
			// A customer's project: its package's surface, made with the
			// base's bodies (a command's errors).
			if ps, err := surface.Parse(f.Surface); err == nil {
				s = ps
			}
		}
	}
	if *against != "" {
		data, err := os.ReadFile(*against)
		if err != nil {
			fmt.Fprintf(stderr, "reasonr: %v\n", err)
			return 2
		}
		old, err := surface.Parse(data)
		if err != nil {
			fmt.Fprintf(stderr, "reasonr: %s: %v\n", *against, err)
			return 2
		}
		changes := surface.Compare(old, s)
		for _, c := range changes {
			fmt.Fprintf(stdout, "%s: %s\n", c.Item, c.What)
		}
		if len(changes) > 0 {
			return 1
		}
		return 0
	}
	var err error
	if *format == "json" {
		err = surface.WriteJSON(stdout, s)
	} else {
		err = surface.WriteText(stdout, s)
	}
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 1
	}
	return 0
}
