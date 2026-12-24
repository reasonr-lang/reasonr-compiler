package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/tools"
	"github.com/reasonr-lang/reasonr-compiler/internal/uigen"
)

// mapCmd is reasonr map [--surface C,…] [--files C] [--find text]
// [--format text|json] [path]: the model's map for an agent (plan 0051,
// G4), a context's surface, its files, a search.
func mapCmd(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("map", flag.ContinueOnError)
	fl.SetOutput(stderr)
	surface := fl.String("surface", "", "the public surface of these bounded contexts, comma-separated")
	files := fl.String("files", "", "the files of this bounded context")
	find := fl.String("find", "", "search the model by name and by its texts")
	format := fl.String("format", "text", "text or json")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	path, ok := onePath(fl.Args(), "map", stderr)
	if !ok {
		return 2
	}
	m, code := loadModelQuiet(path, "", false, stderr)
	if m == nil {
		return code
	}
	var v any
	var text func(io.Writer) error
	switch {
	case *surface != "":
		s := tools.Surface(m.Info, strings.Split(*surface, ","))
		v, text = s, func(w io.Writer) error { return tools.WriteSurface(w, s) }
	case *files != "":
		f := tools.ContextFiles(m.Program, *files)
		v, text = f, func(w io.Writer) error { _, err := io.WriteString(w, strings.Join(f, "\n")+"\n"); return err }
	case *find != "":
		h := tools.Find(m.Program, m.Info, *find, 20)
		v, text = h, func(w io.Writer) error {
			for _, x := range h {
				fmt.Fprintf(w, "%s %s (%s:%d) %s\n", x.Kind, x.Name, x.File, x.Line, x.Doc)
			}
			return nil
		}
	default:
		mm := tools.BuildMap(m.Program, m.Info)
		v, text = mm, func(w io.Writer) error { return tools.WriteMap(w, mm) }
	}
	var err error
	if *format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		err = enc.Encode(v)
	} else {
		err = text(stdout)
	}
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 1
	}
	return 0
}

// mcpCmd is reasonr mcp --dev [path]: the compiler's knowledge of the
// model as tools of an MCP server on stdin and stdout (plan 0051, G4) —
// the map, the surfaces, the files, a search, a command's callers, an
// entity's tests — built from the current sources on each call.
func mcpCmd(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dev := fl.Bool("dev", false, "the developer's tools over the model's sources")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if !*dev {
		fmt.Fprintln(stderr, "reasonr mcp --dev [path]: the model's tools for an agent (the engine's MCP is reasonrd mcp)")
		return 2
	}
	path, ok := onePath(fl.Args(), "mcp", stderr)
	if !ok {
		return 2
	}
	return serveMCP(path, stdin, stdout, stderr)
}

// devTools are the tools of reasonr mcp --dev.
var devTools = []map[string]any{
	tool("model_map", "The model's map, loaded first: its bounded contexts with their aggregates, the ACLs between them, the apps", nil),
	tool("context_surface", "The public surface of bounded contexts the feature touches or calls: commands and queries with their signatures, events, errors, the ACLs they hold and who reacts to their events",
		map[string]any{"contexts": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "the bounded contexts"}}, "contexts"),
	tool("context_files", "The files of a bounded context the feature changes: its sources and tests, to read in full",
		map[string]any{"context": map[string]any{"type": "string"}}, "context"),
	tool("find", "Search the model by name and by meaning — names, titles, descriptions, comments: where is a booking made, who emits Ride.completed",
		map[string]any{"text": map[string]any{"type": "string"}, "limit": map[string]any{"type": "integer"}}, "text"),
	tool("refs", "Every use of a declaration by the compiler's name resolution, instead of searching the text: a type, a command, an event, a field, a parameter (Context.Type.member.param), an enum value; each use with the declaration it stands in and its part (model, ui, test, fake, demo)",
		map[string]any{"name": map[string]any{"type": "string", "description": "a full name (Conversations.Share.Revoke), its end (Share.Revoke) or file.rr:line:col"}, "part": map[string]any{"type": "string", "description": "only these parts, comma-separated: model, ui, test, fake, demo"}}, "name"),
	tool("show", "The text of a declaration with its comments, annotations and line numbers, instead of reading its file",
		map[string]any{"name": map[string]any{"type": "string"}, "refs": map[string]any{"type": "boolean", "description": "list the uses after the text"}}, "name"),
	tool("rename", "Rename a declaration with all its uses in the model, the screens, the tests and the fakes, and the {placeholders} of a parameter's titles; refused when the module would have more errors after it. Without write it lists the files it would change",
		map[string]any{"name": map[string]any{"type": "string"}, "to": map[string]any{"type": "string"}, "write": map[string]any{"type": "boolean"}}, "name", "to"),
	tool("explain", "What a type or a method does: its access, checks, actions in order, who calls it, its UI places",
		map[string]any{"name": map[string]any{"type": "string", "description": "Context.Type or Context.Type.method"}}, "name"),
	tool("callers", "The commands, reactions and rules that call a command (Context.Type.Command)",
		map[string]any{"command": map[string]any{"type": "string"}}, "command"),
	tool("tests_of", "The tests that name a type or a member (Context.Type or Context.Type.member)",
		map[string]any{"name": map[string]any{"type": "string"}}, "name"),
	tool("scenarios", "The tests in words for a person to read and approve: of a bounded context, or the one named, in a language of the apps' texts",
		map[string]any{"context": map[string]any{"type": "string"}, "test": map[string]any{"type": "string"}, "lang": map[string]any{"type": "string"}}),
	tool("unused", "The parts of the model production did not use in the usage window (reasonr usage import): candidates to remove, with the tests and migrations they affect", nil),
}

func tool(name, desc string, props map[string]any, required ...string) map[string]any {
	schema := map[string]any{"type": "object", "properties": map[string]any{}}
	if props != nil {
		schema["properties"] = props
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return map[string]any{"name": name, "description": desc, "inputSchema": schema}
}

// serveMCP answers MCP's JSON-RPC messages, a line each.
func serveMCP(path string, stdin io.Reader, stdout, stderr io.Writer) int {
	in := bufio.NewScanner(stdin)
	in.Buffer(make([]byte, 1<<20), 16<<20)
	enc := json.NewEncoder(stdout)
	for in.Scan() {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(in.Bytes(), &req) != nil {
			continue
		}
		if len(req.ID) == 0 {
			continue // a notification
		}
		var result any
		var rpcErr map[string]any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{"tools": map[string]any{}},
				"serverInfo":   map[string]any{"name": "reasonr-dev", "version": "1"},
				"instructions": "The model's map first (model_map); then the surface of the contexts the feature touches (context_surface); then the files of only the ones to change (context_files); before finishing, reasonr check over the whole model."}
		case "tools/list":
			result = map[string]any{"tools": devTools}
		case "tools/call":
			var p struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &p)
			text, err := callDevTool(path, p.Name, p.Arguments)
			if err != nil {
				result = map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": err.Error()}}}
			} else {
				result = map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}}
			}
		case "ping":
			result = map[string]any{}
		default:
			rpcErr = map[string]any{"code": -32601, "message": "no method " + req.Method}
		}
		resp := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		if rpcErr != nil {
			resp["error"] = rpcErr
		} else {
			resp["result"] = result
		}
		if err := enc.Encode(resp); err != nil {
			fmt.Fprintf(stderr, "reasonr mcp: %v\n", err)
			return 1
		}
	}
	return 0
}

// callDevTool runs a tool on the model as it is now.
func callDevTool(path, name string, args map[string]any) (string, error) {
	str0 := func(k string) string { s, _ := args[k].(string); return s }
	switch name {
	case "refs", "show", "rename":
		var out, errs bytes.Buffer
		var code int
		switch name {
		case "refs":
			a := []string{str0("name"), path}
			if p := str0("part"); p != "" {
				a = append([]string{"--part", p}, a...)
			}
			code = refsCmd(a, &out, &errs)
		case "show":
			a := []string{str0("name"), path}
			if r, _ := args["refs"].(bool); r {
				a = append([]string{"--refs"}, a...)
			}
			code = showCmd(a, &out, &errs)
		case "rename":
			a := []string{str0("name"), str0("to"), path}
			if w, _ := args["write"].(bool); w {
				a = append([]string{"-w"}, a...)
			}
			code = renameCmd(a, &out, &errs)
		}
		if code != 0 {
			return "", fmt.Errorf("%s", strings.TrimSpace(errs.String()))
		}
		return out.String(), nil
	}
	var log bytes.Buffer
	m, _ := loadModel(path, "", false, &log)
	if m == nil {
		return "", fmt.Errorf("the model does not build: %s", strings.TrimSpace(log.String()))
	}
	str := func(k string) string { s, _ := args[k].(string); return s }
	var b bytes.Buffer
	switch name {
	case "model_map":
		if err := tools.WriteMap(&b, tools.BuildMap(m.Program, m.Info)); err != nil {
			return "", err
		}
	case "context_surface":
		var cs []string
		if xs, ok := args["contexts"].([]any); ok {
			for _, x := range xs {
				if s, ok := x.(string); ok {
					cs = append(cs, s)
				}
			}
		}
		if err := tools.WriteSurface(&b, tools.Surface(m.Info, cs)); err != nil {
			return "", err
		}
	case "context_files":
		for _, f := range tools.ContextFiles(m.Program, str("context")) {
			fmt.Fprintln(&b, f)
		}
	case "find":
		limit := 20
		if n, ok := args["limit"].(float64); ok && n > 0 {
			limit = int(n)
		}
		for _, h := range tools.Find(m.Program, m.Info, str("text"), limit) {
			fmt.Fprintf(&b, "%s %s (%s:%d) %s\n", h.Kind, h.Name, h.File, h.Line, h.Doc)
		}
	case "explain":
		out, err := tools.Explain(m, str("name"))
		if err != nil {
			return "", err
		}
		b.WriteString(out)
	case "callers":
		for _, c := range tools.Callers(m.Info, str("command")) {
			fmt.Fprintln(&b, c)
		}
	case "tests_of":
		for _, c := range tools.TestsOf(m.Program, str("name")) {
			fmt.Fprintln(&b, c)
		}
	case "scenarios":
		scs, _ := tools.Scenarios(m.Program, m.Info, uigen.Generate(m.Info), str("lang"))
		var pick []tools.Scenario
		for _, sc := range scs {
			if (str("context") == "" || sc.Context == str("context")) && (str("test") == "" || sc.Name == str("test")) {
				pick = append(pick, sc)
			}
		}
		if err := tools.WriteScenarios(&b, pick, "md"); err != nil {
			return "", err
		}
	case "unused":
		data, err := os.ReadFile(filepath.Join(moduleRoot(path), ".reasonr", "usage.json"))
		if err != nil {
			return "", fmt.Errorf("no usage report in the module: reasonrd usage report --format json, then reasonr usage import")
		}
		var rep struct {
			Window string `json:"window"`
			Unused []struct {
				Name, Kind, File string
				Line             int
			} `json:"unused"`
		}
		if err := json.Unmarshal(data, &rep); err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "Never ran in production in %s:\n", rep.Window)
		for _, u := range rep.Unused {
			fmt.Fprintf(&b, "%s:%d %s %s\n", u.File, u.Line, u.Kind, u.Name)
		}
	default:
		return "", fmt.Errorf("no tool %s", name)
	}
	if b.Len() == 0 {
		return "none", nil
	}
	return b.String(), nil
}

// usageCmd is reasonr usage import report.json [path]: the report of
// reasonrd usage report kept in the module (.reasonr/usage.json), so the
// editor greys the parts production did not use and reasonr mcp --dev
// gives them to an agent (plan 0051, G6).
func usageCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) < 2 || args[0] != "import" || len(args) > 3 {
		fmt.Fprintln(stderr, "reasonr usage import report.json [path]: the report of reasonrd usage report --format json, kept in the module")
		return 2
	}
	data, err := os.ReadFile(args[1])
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 2
	}
	var rep struct {
		Unused []json.RawMessage `json:"unused"`
	}
	if json.Unmarshal(data, &rep) != nil {
		fmt.Fprintln(stderr, "reasonr: not a report of reasonrd usage report --format json")
		return 2
	}
	path, ok := onePath(args[2:], "usage import", stderr)
	if !ok {
		return 2
	}
	dir := moduleRoot(path)
	dst := filepath.Join(dir, ".reasonr", "usage.json")
	err = os.MkdirAll(filepath.Dir(dst), 0o755)
	if err == nil {
		err = os.WriteFile(dst, data, 0o644)
	}
	if err != nil {
		fmt.Fprintf(stderr, "reasonr: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "reasonr usage import: %d unused parts kept in %s\n", len(rep.Unused), dst)
	return 0
}

// moduleRoot is the directory of the module's reasonr.yaml above path, or
// path itself.
func moduleRoot(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	for d := abs; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "reasonr.yaml")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			return abs
		}
	}
}
