package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/format"
	"github.com/reasonr-lang/reasonr-compiler/internal/pipeline"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
	"github.com/reasonr-lang/reasonr-compiler/internal/std"
	"github.com/reasonr-lang/reasonr-compiler/internal/uigen"
	"github.com/reasonr-lang/reasonr-compiler/internal/uiview"
)

// The translation workflow (plan 0053, U2): reasonr texts export writes
// what a language misses — the texts the apps read and the runtime's own —
// for a translator or an agent; reasonr texts import writes their
// translations into the model's texts files; reasonr texts check (and
// reasonr check --texts) fails on a text missing in a language or
// translated from a base text that has changed since (texts.lock).

// TextUnit is a text to translate.
type TextUnit struct {
	Key    string `json:"key"`
	Source string `json:"source"`
	Target string `json:"target,omitempty"`
	// State is missing (no text in the language), stale (translated from
	// another base text) or done.
	State string `json:"state"`
	// Where is the file and line of the translation, if there is one.
	Where string `json:"where,omitempty"`
}

// TextsFile is an export: the units of one language.
type TextsFile struct {
	Lang  string     `json:"lang"`
	Base  string     `json:"base"`
	Texts []TextUnit `json:"texts"`
}

const textsLock = "texts.lock"

func textsCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: reasonr texts export|import|check [flags] [path]")
		return 2
	}
	switch args[0] {
	case "export":
		return textsExportCmd(args[1:], stdout, stderr)
	case "import":
		return textsImportCmd(args[1:], stdout, stderr)
	case "check":
		return textsCheckCmd(args[1:], stdout, stderr)
	}
	fmt.Fprintf(stderr, "reasonr: unknown texts command %q\n", args[0])
	return 2
}

func textsExportCmd(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("texts export", flag.ContinueOnError)
	fl.SetOutput(stderr)
	lang := fl.String("lang", "", "the language to translate into")
	apps := fl.String("app", "", "only the texts of these apps, comma-separated; all apps by default")
	all := fl.Bool("all", false, "the translated texts too, not only the missing and the stale ones")
	form := fl.String("format", "json", "json or xliff (XLIFF 2.0)")
	out := fl.String("o", "", "the file to write; the standard output by default")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if *lang == "" || *form != "json" && *form != "xliff" {
		fmt.Fprintln(stderr, "reasonr: texts export needs --lang and a format json or xliff")
		return 2
	}
	path, ok := onePath(fl.Args(), "texts export", stderr)
	if !ok {
		return 2
	}
	m, code := loadModel(path, "", false, io.Discard)
	if m == nil {
		return code
	}
	tf := textUnits(m, *lang, splitList(*apps))
	if !*all {
		var keep []TextUnit
		for _, u := range tf.Texts {
			if u.State != "done" {
				keep = append(keep, u)
			}
		}
		tf.Texts = keep
	}
	var data []byte
	var err error
	if *form == "xliff" {
		data, err = writeXLIFF(tf)
	} else {
		data, err = json.MarshalIndent(tf, "", "  ")
		data = append(data, '\n')
	}
	if err == nil {
		if *out == "" {
			_, err = stdout.Write(data)
		} else {
			err = os.WriteFile(*out, data, 0o644)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 2
	}
	return 0
}

func textsCheckCmd(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("texts check", flag.ContinueOnError)
	fl.SetOutput(stderr)
	lang := fl.String("lang", "", "the languages to check, comma-separated")
	apps := fl.String("app", "", "only the texts of these apps, comma-separated")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	path, ok := onePath(fl.Args(), "texts check", stderr)
	if !ok || *lang == "" {
		fmt.Fprintln(stderr, "reasonr: texts check needs --lang")
		return 2
	}
	m, code := loadModel(path, "", false, io.Discard)
	if m == nil {
		return code
	}
	return checkTexts(m, splitList(*lang), splitList(*apps), stdout)
}

// checkTexts reports the texts missing or stale in each language: 1 when
// there are any.
func checkTexts(m *pipeline.Model, langs, apps []string, w io.Writer) int {
	code := 0
	for _, lang := range langs {
		tf := textUnits(m, lang, apps)
		missing, stale := 0, 0
		for _, u := range tf.Texts {
			switch u.State {
			case "missing":
				missing++
				fmt.Fprintf(w, "%s: missing: %s %q\n", lang, u.Key, u.Source)
			case "stale":
				stale++
				fmt.Fprintf(w, "%s: %s: stale: %s, translated from another text than %q\n", u.Where, lang, u.Key, u.Source)
			}
		}
		fmt.Fprintf(w, "%s: %d texts, %d missing, %d stale\n", lang, len(tf.Texts), missing, stale)
		if missing+stale > 0 {
			code = 1
		}
	}
	return code
}

// textUnits are the texts of a language: what the apps read and the
// runtime's own, each with its state.
func textUnits(m *pipeline.Model, lang string, apps []string) *TextsFile {
	ui := uigen.Generate(m.Info)
	tf := &TextsFile{Lang: lang}
	sources := map[string]string{}
	alts := map[string][]string{}
	for _, a := range ui.Apps {
		if len(apps) > 0 && !slices.Contains(apps, a.Name) {
			continue
		}
		if tf.Base == "" {
			tf.Base = a.Language
		}
		for k, v := range uiview.UsedTexts(ui, a.Name) {
			sources[k] = v.Source
			alts[k] = v.Keys
		}
	}
	if tf.Base == "" {
		tf.Base = "en"
	}
	rt := std.RuntimeTexts()
	for k, v := range rt["en"] {
		if s, ok := ui.Texts[tf.Base][k]; ok {
			v = s
		} else if s, ok := rt[tf.Base][k]; ok {
			v = s
		}
		sources[k] = v
	}
	where := translationLines(m, lang)
	lock := readLock(m.Module.Dir)
	keys := make([]string, 0, len(sources))
	for k := range sources {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		u := TextUnit{Key: k, Source: sources[k], State: "missing"}
		for _, alt := range append([]string{k}, alts[k]...) {
			if t, ok := ui.Texts[lang][alt]; ok {
				u.Target, u.State, u.Where = t, "done", where[alt]
				if h, ok := lock[lang][alt]; ok && h != textHash(u.Source) {
					u.State = "stale"
				}
				break
			}
		}
		if t, ok := rt[lang][k]; ok && u.State == "missing" {
			u.Target, u.State = t, "done"
		}
		tf.Texts = append(tf.Texts, u)
	}
	return tf
}

// translationLines are the file and line of each text of a language.
func translationLines(m *pipeline.Model, lang string) map[string]string {
	out := map[string]string{}
	fset := m.Module.FileSet
	for _, d := range m.Program.Decls {
		td, ok := d.(*ast.TextsDecl)
		if !ok || td.Lang.Name != lang {
			continue
		}
		for _, e := range td.Entries {
			p := fset.Position(e.Pos())
			out[e.Key.String()] = fmt.Sprintf("%s:%d", p.Filename, p.Line)
		}
	}
	return out
}

func textsImportCmd(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("texts import", flag.ContinueOnError)
	fl.SetOutput(stderr)
	if err := fl.Parse(args); err != nil {
		return 2
	}
	rest := fl.Args()
	if len(rest) < 1 || len(rest) > 2 {
		fmt.Fprintln(stderr, "usage: reasonr texts import file [path]")
		return 2
	}
	data, err := os.ReadFile(rest[0])
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 2
	}
	tf, err := readTexts(data)
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %s: %v\n", rest[0], err)
		return 2
	}
	m, code := loadModel(firstOr(rest[1:], defaultPath()), "", false, io.Discard)
	if m == nil {
		return code
	}
	n, files, err := importTexts(m, tf)
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "%s: %d texts into %d files\n", tf.Lang, n, len(files))
	return 0
}

// importTexts writes the translated units: a text the language has in
// its line, a new one at the end of the language's file of the key's
// context or app (made when there is none); then the texts' lock.
func importTexts(m *pipeline.Model, tf *TextsFile) (int, []string, error) {
	sources := map[string]string{}
	for _, u := range textUnits(m, tf.Lang, nil).Texts {
		sources[u.Key] = u.Source
	}
	where := translationLines(m, tf.Lang)
	edits := map[string]map[int]string{} // file → line → the new line
	adds := map[string][]string{}        // file → new lines
	lock := readLock(m.Module.Dir)
	if lock[tf.Lang] == nil {
		lock[tf.Lang] = map[string]string{}
	}
	n := 0
	for _, u := range tf.Texts {
		if u.Target == "" {
			continue
		}
		line := "  " + u.Key + " " + quoteText(u.Target)
		if w, ok := where[u.Key]; ok {
			i := strings.LastIndexByte(w, ':')
			var ln int
			fmt.Sscan(w[i+1:], &ln)
			if edits[w[:i]] == nil {
				edits[w[:i]] = map[int]string{}
			}
			edits[w[:i]][ln] = line
		} else {
			f := textsFileFor(m.Module.Dir, u.Key, tf.Lang)
			adds[f] = append(adds[f], line)
		}
		if s, ok := sources[u.Key]; ok {
			lock[tf.Lang][u.Key] = textHash(s)
		}
		n++
	}
	var files []string
	for f, lines := range edits {
		data, err := os.ReadFile(f)
		if err != nil {
			return 0, nil, err
		}
		all := strings.Split(string(data), "\n")
		for ln, l := range lines {
			if ln >= 1 && ln <= len(all) {
				all[ln-1] = l
			}
		}
		if err := writeRR(f, strings.Join(all, "\n")); err != nil {
			return 0, nil, err
		}
		files = append(files, f)
	}
	for f, lines := range adds {
		sort.Strings(lines)
		data, err := os.ReadFile(f)
		text := string(data)
		if os.IsNotExist(err) {
			rel, _ := filepath.Rel(m.Module.Dir, f)
			text = fmt.Sprintf("# %s\n# The %s translation (RFC §22.11): the texts the apps show.\n\ntexts %s\n", filepath.ToSlash(rel), tf.Lang, tf.Lang)
			if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
				return 0, nil, err
			}
		} else if err != nil {
			return 0, nil, err
		}
		text = strings.TrimRight(text, "\n") + "\n" + strings.Join(lines, "\n") + "\n"
		if err := writeRR(f, text); err != nil {
			return 0, nil, err
		}
		files = append(files, f)
	}
	return n, files, writeLock(m.Module.Dir, lock)
}

// textsFileFor is the file a new text of a key goes to: its context's
// i18n/texts.<lang>.rr in a project, its app's texts.<lang>.rr, the
// runtime's and a used module's in the project's i18n/; texts.<lang>.rr
// at a flat module's root.
func textsFileFor(dir, key, lang string) string {
	name := "texts." + lang + ".rr"
	head, _, _ := strings.Cut(strings.Split(key, ":")[0], ".")
	if fi, err := os.Stat(filepath.Join(dir, "contexts")); err == nil && fi.IsDir() {
		if fi, err := os.Stat(filepath.Join(dir, "contexts", head)); err == nil && fi.IsDir() {
			return filepath.Join(dir, "contexts", head, "i18n", name)
		}
		if fi, err := os.Stat(filepath.Join(dir, "apps", head)); err == nil && fi.IsDir() {
			return filepath.Join(dir, "apps", head, name)
		}
		return filepath.Join(dir, "i18n", name)
	}
	return filepath.Join(dir, name)
}

// writeRR writes a file of the model formatted.
func writeRR(path, text string) error {
	out, diags := format.Source(source.NewFileSet(), path, []byte(text))
	if len(diags) > 0 {
		out = []byte(text)
	}
	return os.WriteFile(path, out, 0o644)
}

// quoteText is a text as a string of the language: its placeholders and
// ICU arguments stay, quotes and backslashes escaped.
func quoteText(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`)
	return `"` + r.Replace(s) + `"`
}

func textHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:6])
}

// readLock is the module's texts.lock: by language, the hash of the base
// text each translation was made from.
func readLock(dir string) map[string]map[string]string {
	out := map[string]map[string]string{}
	if data, err := os.ReadFile(filepath.Join(dir, textsLock)); err == nil {
		_ = json.Unmarshal(data, &out)
	}
	return out
}

func writeLock(dir string, lock map[string]map[string]string) error {
	data, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, textsLock), append(data, '\n'), 0o644)
}

// readTexts reads an export, JSON or XLIFF 2.0, back.
func readTexts(data []byte) (*TextsFile, error) {
	trimmed := strings.TrimSpace(string(data))
	if strings.HasPrefix(trimmed, "<") {
		var x xliffDoc
		if err := xml.Unmarshal(data, &x); err != nil {
			return nil, err
		}
		tf := &TextsFile{Lang: x.Trg, Base: x.Src}
		for _, f := range x.Files {
			for _, u := range f.Units {
				tf.Texts = append(tf.Texts, TextUnit{Key: u.ID, Source: u.Segment.Source, Target: u.Segment.Target})
			}
		}
		return tf, nil
	}
	var tf TextsFile
	if err := json.Unmarshal(data, &tf); err != nil {
		return nil, err
	}
	if tf.Lang == "" {
		return nil, fmt.Errorf("no lang")
	}
	return &tf, nil
}

type xliffDoc struct {
	XMLName xml.Name    `xml:"urn:oasis:names:tc:xliff:document:2.0 xliff"`
	Version string      `xml:"version,attr"`
	Src     string      `xml:"srcLang,attr"`
	Trg     string      `xml:"trgLang,attr"`
	Files   []xliffFile `xml:"file"`
}

type xliffFile struct {
	ID    string      `xml:"id,attr"`
	Units []xliffUnit `xml:"unit"`
}

type xliffUnit struct {
	ID      string       `xml:"id,attr"`
	Segment xliffSegment `xml:"segment"`
}

type xliffSegment struct {
	State  string `xml:"state,attr,omitempty"`
	Source string `xml:"source"`
	Target string `xml:"target,omitempty"`
}

func writeXLIFF(tf *TextsFile) ([]byte, error) {
	doc := xliffDoc{Version: "2.0", Src: tf.Base, Trg: tf.Lang, Files: []xliffFile{{ID: "model"}}}
	for _, u := range tf.Texts {
		state := "initial"
		if u.State == "done" {
			state = "translated"
		}
		doc.Files[0].Units = append(doc.Files[0].Units, xliffUnit{ID: u.Key, Segment: xliffSegment{State: state, Source: u.Source, Target: u.Target}})
	}
	data, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), append(data, '\n')...), nil
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func firstOr(list []string, def string) string {
	if len(list) > 0 {
		return list[0]
	}
	return def
}
