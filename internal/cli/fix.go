package cli

import (
	"bytes"
	"flag"
	"fmt"
	"go/format"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The framework's move from github.com/tycheg to github.com/reasonr-lang
// with release 0.8.0 (plan 0062): a project made before names the old
// module paths in reasonr.yaml and its integrations' go.mod and imports,
// and the old npm packages in package.json and its sources.
// oldOwner is spelled in two parts so that the move of the framework's own
// sources leaves these rules alone.
const oldOwner = "tyc" + "heg"

var moveRules = [][2]string{
	{"@" + oldOwner + "/reasonr-auth-web", "@reasonr/auth-web"},
	{"@" + oldOwner + "/reasonr-std-mobile", "@reasonr/std-mobile"},
	{"@" + oldOwner + "/reasonr-std-ui", "@reasonr/std-ui"},
	{"@" + oldOwner + "/reasonr-runtime", "@reasonr/runtime"},
	{"@" + oldOwner + "/reasonr-mobile", "@reasonr/mobile"},
	{"@" + oldOwner + "/reasonr-core", "@reasonr/core"},
	{"@" + oldOwner + "/reasonr-vite", "@reasonr/vite"},
	{"github.com/" + oldOwner + "/", "github.com/reasonr-lang/"},
	{"ghcr.io/" + oldOwner + "/", "ghcr.io/reasonr-lang/"},
}

// moveExts are the files the move rewrites.
var moveExts = map[string]bool{".yaml": true, ".yml": true, ".mod": true, ".sum": true, ".go": true, ".json": true, ".ts": true, ".tsx": true,
	".js": true, ".mjs": true, ".md": true, "": true}

// fixCmd is reasonr fix --move-owner [-n] [path]: a project made before
// 0.8.0 moved to the framework's new owner.
func fixCmd(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("fix", flag.ContinueOnError)
	fl.SetOutput(stderr)
	mv := fl.Bool("move-owner", false, "the module paths, images and npm packages of github.com/tycheg moved to github.com/reasonr-lang and @reasonr (release 0.8.0)")
	dry := fl.Bool("n", false, "list the files, write nothing")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if !*mv {
		fmt.Fprintln(stderr, "reasonr fix: say what to fix: --move-owner")
		return 2
	}
	root := "."
	if fl.NArg() > 0 {
		root = fl.Arg(0)
	}
	n := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "dist", ".reasonr":
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !moveExts[filepath.Ext(name)] && name != "Makefile" && name != "Dockerfile" {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil || bytes.IndexByte(raw, 0) >= 0 {
			return err
		}
		text := string(raw)
		if name == "go.sum" {
			var keep []string
			for _, l := range strings.SplitAfter(text, "\n") {
				if !strings.HasPrefix(l, "github.com/"+oldOwner+"/") {
					keep = append(keep, l)
				}
			}
			text = strings.Join(keep, "") // go mod tidy writes the new paths' sums
		}
		for _, r := range moveRules {
			text = strings.ReplaceAll(text, r[0], r[1])
		}
		if text == string(raw) {
			return nil
		}
		if strings.HasSuffix(name, ".go") {
			if f, err := format.Source([]byte(text)); err == nil {
				text = string(f)
			}
		}
		n++
		fmt.Fprintln(stdout, path)
		if *dry {
			return nil
		}
		return os.WriteFile(path, []byte(text), 0o644)
	})
	if err != nil {
		fmt.Fprintf(stderr, "reasonr fix: %v\n", err)
		return 1
	}
	if n > 0 && !*dry {
		fmt.Fprintf(stdout, "%d files moved to github.com/reasonr-lang: run go mod tidy in the Go modules and npm install, then reasonr mod download\n", n)
	}
	return 0
}
