package dap_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/textproto"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	reasonr "github.com/reasonr-lang/reasonr-compiler"
)

const model = `value Total
  n int

aggregate Box
  id uuid

  @mcp(hidden)
  query Sum(upTo int) Total
    let s = upTo * 2
    let t = s + 1
    return Total(n: t)
`

// TestSession: a breakpoint on a query's line stops the run there, its
// variables are read, a step goes to the next line, continue ends it.
func TestSession(t *testing.T) {
	mod, err := reasonr.LoadFS(fstest.MapFS{"m.rr": {Data: []byte(model)}}, "m")
	if err != nil {
		t.Fatal(err)
	}
	m, err := mod.Build(reasonr.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := m.Schema()
	box := s.Lookup("Box")
	launch := func(ctx context.Context, args map[string]any, d reasonr.Debugger, out func(string)) error {
		m.SetDebugger(d)
		defer m.SetDebugger(nil)
		a := reasonr.NewArena()
		res, err := m.Query(ctx, reasonr.QueryCall{Type: box.Ref, Query: box.Method("Sum").Ref, Args: a.Record(0, reasonr.Int(3)), Arena: a,
			Caller: reasonr.Caller{Kind: reasonr.CallerMigration}}, nil)
		if err != nil {
			return err
		}
		out(res.Arena.Format(res.Result) + "\n")
		return nil
	}
	cr, cw := io.Pipe()
	sr, sw := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- reasonr.ServeDAP(context.Background(), cr, sw, launch) }()
	in := bufio.NewReader(sr)
	seq := 0
	send := func(command string, args any) {
		seq++
		b, _ := json.Marshal(map[string]any{"seq": seq, "type": "request", "command": command, "arguments": args})
		fmt.Fprintf(cw, "Content-Length: %d\r\n\r\n%s", len(b), b)
	}
	msgs := make(chan map[string]any, 100)
	go func() {
		tp := textproto.NewReader(in)
		for {
			h, err := tp.ReadMIMEHeader()
			if err != nil {
				close(msgs)
				return
			}
			n, _ := strconv.Atoi(h.Get("Content-Length"))
			b := make([]byte, n)
			if _, err := io.ReadFull(in, b); err != nil {
				close(msgs)
				return
			}
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			msgs <- m
		}
	}()
	// until reads messages up to one that matches.
	until := func(match func(map[string]any) bool) map[string]any {
		t.Helper()
		timeout := time.After(5 * time.Second)
		for {
			select {
			case m, ok := <-msgs:
				if !ok {
					t.Fatal("the session ended")
				}
				if match(m) {
					return m
				}
			case <-timeout:
				t.Fatal("no such message")
			}
		}
	}
	isEvent := func(name string) func(map[string]any) bool {
		return func(m map[string]any) bool { return m["type"] == "event" && m["event"] == name }
	}
	isResponse := func(cmd string) func(map[string]any) bool {
		return func(m map[string]any) bool { return m["type"] == "response" && m["command"] == cmd }
	}
	send("initialize", map[string]any{})
	until(isEvent("initialized"))
	send("launch", map[string]any{})
	send("setBreakpoints", map[string]any{"source": map[string]any{"path": "/x/m/m.rr"}, "breakpoints": []any{map[string]any{"line": 10}}})
	until(isResponse("setBreakpoints"))
	send("configurationDone", map[string]any{})
	stop := until(isEvent("stopped"))
	if stop["body"].(map[string]any)["reason"] != "breakpoint" {
		t.Fatalf("stopped: %v", stop)
	}
	send("stackTrace", map[string]any{"threadId": 1})
	st := until(isResponse("stackTrace"))
	frames := st["body"].(map[string]any)["stackFrames"].([]any)
	if top := frames[0].(map[string]any); top["line"].(float64) != 10 {
		t.Fatalf("the top frame: %v", top)
	}
	send("variables", map[string]any{"variablesReference": len(frames)})
	vars := until(isResponse("variables"))
	text, _ := json.Marshal(vars)
	if !strings.Contains(string(text), `"name":"upTo"`) || !strings.Contains(string(text), `"name":"s"`) {
		t.Errorf("the variables: %s", text)
	}
	send("next", map[string]any{"threadId": 1})
	if s2 := until(isEvent("stopped")); s2["body"].(map[string]any)["reason"] != "step" {
		t.Fatalf("after next: %v", s2)
	}
	send("setBreakpoints", map[string]any{"source": map[string]any{"path": "/x/m/m.rr"}, "breakpoints": []any{}})
	until(isResponse("setBreakpoints"))
	send("continue", map[string]any{"threadId": 1})
	out := until(isEvent("output"))
	if !strings.Contains(fmt.Sprint(out["body"]), "7") {
		t.Errorf("the output: %v", out)
	}
	until(isEvent("terminated"))
	send("disconnect", map[string]any{})
	cw.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
