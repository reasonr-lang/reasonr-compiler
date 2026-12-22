package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/schemagen"
	"github.com/reasonr-lang/reasonr-compiler/internal/training"
)

// trainingCmd is reasonr training questions [--context C,…] [--format
// text|json] [path]: the knowledge check's questions the model makes
// (compiler plan 0045, T2), each with its right answer and its place in the
// model. The exam of the Training module asks them.
func trainingCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "questions" {
		fmt.Fprintln(stderr, "Usage: reasonr training questions [--context C,…] [--format text|json] [path]")
		return 2
	}
	fl := flag.NewFlagSet("training questions", flag.ContinueOnError)
	fl.SetOutput(stderr)
	contexts := fl.String("context", "", "only the types of these bounded contexts (comma-separated)")
	format := fl.String("format", "text", "text or json")
	if err := fl.Parse(args[1:]); err != nil {
		return 2
	}
	if *format != "text" && *format != "json" {
		fmt.Fprintf(stderr, "reasonr: training questions: unknown format %q\n", *format)
		return 2
	}
	path, ok := onePath(fl.Args(), "training questions", stderr)
	if !ok {
		return 2
	}
	m, code := loadModel(path, "", false, stderr)
	if m == nil {
		return code
	}
	var only []string
	for _, c := range strings.Split(*contexts, ",") {
		if c = strings.TrimSpace(c); c != "" {
			only = append(only, c)
		}
	}
	qs := training.Questions(schemagen.Generate(m.Program, m.Info), only...)
	if *format == "json" {
		if qs == nil {
			qs = []training.Question{}
		}
		out, _ := json.MarshalIndent(qs, "", "  ")
		fmt.Fprintln(stdout, string(out))
		return 0
	}
	for i, q := range qs {
		fmt.Fprintf(stdout, "%d. %s\n", i+1, q.Text)
		for j, c := range q.Choices {
			mark := " "
			if j == q.Answer {
				mark = "*"
			}
			fmt.Fprintf(stdout, "   %s %c) %s\n", mark, 'a'+j, c)
		}
		fmt.Fprintf(stdout, "   (%s)\n\n", q.From)
	}
	return 0
}
