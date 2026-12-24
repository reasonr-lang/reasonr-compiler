package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/reasonr-lang/reasonr-compiler/internal/stats"
)

// statsCmd is reasonr stats [--format text|json] [--by groups,parts,
// contexts,kinds] [path]: the model's size as cloc counts it, by what it is
// for (the program, its tests, its localization, its interface), by part,
// by bounded context and by the language's constructs.
func statsCmd(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("stats", flag.ContinueOnError)
	fl.SetOutput(stderr)
	format := fl.String("format", "text", "text or json")
	by := fl.String("by", "groups,parts,contexts,kinds", "the tables to print, comma-separated")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	path, ok := onePath(fl.Args(), "stats", stderr)
	if !ok {
		return 2
	}
	r, err := stats.Of(path)
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 2
	}
	if *format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(r); err != nil {
			return 1
		}
		return 0
	}
	writeStats(stdout, r, strings.Split(*by, ","))
	return 0
}

func writeStats(w io.Writer, r *stats.Report, by []string) {
	t := r.Total
	fmt.Fprintf(w, "%s: %d files, %d lines — %d code, %d comments, %d blank; %s\n", r.Root, t.Files, t.Lines(), t.Code, t.Comments, t.Blank, size(t.Bytes))
	want := map[string]bool{}
	for _, b := range by {
		want[strings.TrimSpace(b)] = true
	}
	tw := tabwriter.NewWriter(w, 2, 4, 2, ' ', tabwriter.AlignRight)
	table := func(title, head string, rows map[string]stats.Count, order []string) {
		fmt.Fprintf(w, "\n%s\n", title)
		fmt.Fprintf(tw, "%s\tfiles\tcode\tcomments\tblank\tbytes\tcode %%\t\n", head)
		for _, k := range order {
			c := rows[k]
			fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%d\t%s\t%s\t\n", k, c.Files, c.Code, c.Comments, c.Blank, size(c.Bytes), share(c.Code, t.Code))
		}
		fmt.Fprintf(tw, "total\t%d\t%d\t%d\t%d\t%s\t100%%\t\n", t.Files, t.Code, t.Comments, t.Blank, size(t.Bytes))
		tw.Flush()
	}
	if want["groups"] {
		table("By purpose", "purpose", r.Groups, byCode(r.Groups))
	}
	if want["parts"] {
		table("By part", "part", r.Parts, byCode(r.Parts))
	}
	if want["contexts"] {
		parts := byCode(r.Parts)
		fmt.Fprintf(w, "\nBy bounded context (code lines)\n")
		fmt.Fprintf(tw, "context\t%s\ttotal\tcode %%\t\n", strings.Join(parts, "\t"))
		totals := map[string]stats.Count{}
		for ctx, ps := range r.Contexts {
			var c stats.Count
			for _, p := range ps {
				c.Code += p.Code
			}
			totals[ctx] = c
		}
		for _, ctx := range byCode(totals) {
			row := []string{ctx}
			for _, p := range parts {
				row = append(row, fmt.Sprint(r.Contexts[ctx][p].Code))
			}
			fmt.Fprintf(tw, "%s\t%d\t%s\t\n", strings.Join(row, "\t"), totals[ctx].Code, share(totals[ctx].Code, t.Code))
		}
		tw.Flush()
	}
	if want["kinds"] {
		fmt.Fprintf(w, "\nBy construct (its own code lines, not those of the constructs inside it)\n")
		fmt.Fprintf(tw, "construct\tcount\tcode\tbytes\tcode %%\tlines each\t\n")
		for _, k := range byCode(r.Kinds) {
			c := r.Kinds[k]
			each := "-"
			if c.Decls > 0 {
				each = fmt.Sprintf("%.1f", float64(c.Code)/float64(c.Decls))
			}
			fmt.Fprintf(tw, "%s\t%d\t%d\t%s\t%s\t%s\t\n", k, c.Decls, c.Code, size(c.Bytes), share(c.Code, t.Code), each)
		}
		tw.Flush()
	}
}

func byCode(m map[string]stats.Count) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if m[out[i]].Code != m[out[j]].Code {
			return m[out[i]].Code > m[out[j]].Code
		}
		return out[i] < out[j]
	})
	return out
}

func share(n, of int) string {
	if of == 0 {
		return "0%"
	}
	return fmt.Sprintf("%.1f%%", 100*float64(n)/float64(of))
}

func size(b int) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(b)/(1<<10))
	}
	return fmt.Sprintf("%d B", b)
}
