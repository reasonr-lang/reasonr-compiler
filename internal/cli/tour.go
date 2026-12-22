package cli

import (
	"flag"
	"fmt"
	"io"

	"github.com/reasonr-lang/reasonr-compiler/internal/tools"
	"github.com/reasonr-lang/reasonr-compiler/internal/uigen"
)

// tourCmd is reasonr tour draft --from "<lesson>" [path]: a tour written
// from a lesson's steps and their ## texts, to edit (compiler plan 0059, R6).
func tourCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "draft" {
		fmt.Fprintf(stderr, "reasonr: usage: reasonr tour draft --from \"<lesson>\" [path]\n")
		return 2
	}
	fl := flag.NewFlagSet("tour draft", flag.ContinueOnError)
	fl.SetOutput(stderr)
	from := fl.String("from", "", "the title of the lesson (@lesson) to draft the tour from")
	if err := fl.Parse(args[1:]); err != nil {
		return 2
	}
	if *from == "" {
		fmt.Fprintf(stderr, "reasonr: tour draft: --from \"<lesson>\" is required\n")
		return 2
	}
	path, ok := onePath(fl.Args(), "tour draft", stderr)
	if !ok {
		return 2
	}
	m, code := loadModel(path, "", false, stderr)
	if m == nil {
		return code
	}
	text, err := tools.TourDraft(m.Program, m.Info, uigen.Generate(m.Info), *from)
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: tour draft: %v\n", err)
		return 1
	}
	_, _ = io.WriteString(stdout, text)
	return 0
}
