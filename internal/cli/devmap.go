package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/tycheg/reasonr-compiler/internal/tools"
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
	m, code := loadModel(path, "", false, stderr)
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
				fmt.Fprintf(w, "%s %s (%s) %s\n", x.Kind, x.Name, x.File, x.Doc)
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
	tool("callers", "The commands, reactions and rules that call a command (Context.Type.Command)",
		map[string]any{"command": map[string]any{"type": "string"}}, "command"),
	tool("tests_of", "The tests that name a type or a member (Context.Type or Context.Type.member)",
		map[string]any{"name": map[string]any{"type": "string"}}, "name"),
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
			fmt.Fprintf(&b, "%s %s (%s) %s\n", h.Kind, h.Name, h.File, h.Doc)
		}
	case "callers":
		for _, c := range tools.Callers(m.Info, str("command")) {
			fmt.Fprintln(&b, c)
		}
	case "tests_of":
		for _, c := range tools.TestsOf(m.Program, str("name")) {
			fmt.Fprintln(&b, c)
		}
	default:
		return "", fmt.Errorf("no tool %s", name)
	}
	if b.Len() == 0 {
		return "none", nil
	}
	return b.String(), nil
}
