// Package dap is the debugger of the model (plan 0051, G5): a Debug
// Adapter Protocol server over a reader and a writer — breakpoints on the
// model's lines, stepping into, over and out, the variables of the line
// where the run stopped. The run is the caller's (a test, a replay): it
// gets the Debugger to set on its machine.
package dap

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/textproto"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/vm"
)

// Launch runs what the person debugs, with the launch request's arguments,
// its machine stopping for d; out writes the program's output.
type Launch func(ctx context.Context, args map[string]any, d vm.Debugger, out func(string)) error

// Serve answers a debugging session until the client disconnects.
func Serve(ctx context.Context, r io.Reader, w io.Writer, launch Launch) error {
	s := &session{w: w, launch: launch, breaks: map[string]map[int]bool{}, resume: make(chan mode, 1)}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.cancel = cancel
	br := bufio.NewReader(r)
	tp := textproto.NewReader(br)
	for {
		h, err := tp.ReadMIMEHeader()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		n, err := strconv.Atoi(h.Get("Content-Length"))
		if err != nil {
			return fmt.Errorf("dap: no Content-Length")
		}
		body := make([]byte, n)
		if _, err := io.ReadFull(br, body); err != nil {
			return err
		}
		var req request
		if err := json.Unmarshal(body, &req); err != nil {
			continue
		}
		if done := s.handle(ctx, &req); done {
			return nil
		}
	}
}

type request struct {
	Seq       int             `json:"seq"`
	Type      string          `json:"type"`
	Command   string          `json:"command"`
	Arguments json.RawMessage `json:"arguments"`
}

// mode is how a stopped run goes on.
type mode int

const (
	run mode = iota
	stepIn
	stepOver
	stepOut
)

type session struct {
	w      io.Writer
	wmu    sync.Mutex
	seq    int
	launch Launch
	cancel context.CancelFunc
	args   map[string]any

	mu      sync.Mutex
	breaks  map[string]map[int]bool // by the file's path, its lines
	frame   *vm.DebugFrame          // where the run stopped; nil — running
	frames  []vm.DebugFrame         // the call stack, deepest last
	going   mode
	from    int // the depth a step started at
	resume  chan mode
	started bool
}

func (s *session) send(v map[string]any) {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	s.seq++
	v["seq"] = s.seq
	b, _ := json.Marshal(v)
	fmt.Fprintf(s.w, "Content-Length: %d\r\n\r\n%s", len(b), b)
}

func (s *session) respond(req *request, body any) {
	m := map[string]any{"type": "response", "request_seq": req.Seq, "command": req.Command, "success": true}
	if body != nil {
		m["body"] = body
	}
	s.send(m)
}

func (s *session) fail(req *request, msg string) {
	s.send(map[string]any{"type": "response", "request_seq": req.Seq, "command": req.Command, "success": false, "message": msg})
}

func (s *session) event(name string, body any) {
	m := map[string]any{"type": "event", "event": name}
	if body != nil {
		m["body"] = body
	}
	s.send(m)
}

func (s *session) handle(ctx context.Context, req *request) bool {
	switch req.Command {
	case "initialize":
		s.respond(req, map[string]any{"supportsConfigurationDoneRequest": true, "supportsTerminateRequest": true})
		s.event("initialized", nil)
	case "launch":
		_ = json.Unmarshal(req.Arguments, &s.args)
		s.respond(req, nil)
	case "setBreakpoints":
		var a struct {
			Source      struct{ Path string } `json:"source"`
			Breakpoints []struct{ Line int }  `json:"breakpoints"`
		}
		_ = json.Unmarshal(req.Arguments, &a)
		lines := map[int]bool{}
		var out []map[string]any
		for _, b := range a.Breakpoints {
			lines[b.Line] = true
			out = append(out, map[string]any{"verified": true, "line": b.Line})
		}
		s.mu.Lock()
		s.breaks[filepath.ToSlash(a.Source.Path)] = lines
		s.mu.Unlock()
		s.respond(req, map[string]any{"breakpoints": out})
	case "configurationDone":
		s.respond(req, nil)
		s.start(ctx)
	case "threads":
		s.respond(req, map[string]any{"threads": []any{map[string]any{"id": 1, "name": "model"}}})
	case "stackTrace":
		s.mu.Lock()
		var frames []any
		for i := len(s.frames) - 1; i >= 0; i-- {
			f := s.frames[i]
			frames = append(frames, map[string]any{"id": i + 1, "name": f.Func, "line": f.Line, "column": 1,
				"source": map[string]any{"name": filepath.Base(f.File), "path": s.path(f.File)}})
		}
		s.mu.Unlock()
		s.respond(req, map[string]any{"stackFrames": frames, "totalFrames": len(frames)})
	case "scopes":
		var a struct{ FrameID int }
		_ = json.Unmarshal(req.Arguments, &a)
		s.respond(req, map[string]any{"scopes": []any{map[string]any{"name": "Locals", "variablesReference": a.FrameID, "expensive": false}}})
	case "variables":
		var a struct{ VariablesReference int }
		_ = json.Unmarshal(req.Arguments, &a)
		s.mu.Lock()
		var vars []any
		if i := a.VariablesReference - 1; i >= 0 && i < len(s.frames) && s.frames[i].Locals != nil && i == len(s.frames)-1 {
			for _, v := range s.frames[i].Locals() {
				vars = append(vars, map[string]any{"name": v.Name, "value": v.Value, "variablesReference": 0})
			}
		}
		s.mu.Unlock()
		s.respond(req, map[string]any{"variables": vars})
	case "continue":
		s.respond(req, map[string]any{"allThreadsContinued": true})
		s.goOn(run)
	case "next":
		s.respond(req, nil)
		s.goOn(stepOver)
	case "stepIn":
		s.respond(req, nil)
		s.goOn(stepIn)
	case "stepOut":
		s.respond(req, nil)
		s.goOn(stepOut)
	case "pause":
		s.respond(req, nil)
		s.mu.Lock()
		s.going = stepIn // the next line stops
		s.mu.Unlock()
	case "disconnect", "terminate":
		s.respond(req, nil)
		s.cancel()
		s.goOn(run)
		return req.Command == "disconnect"
	default:
		s.fail(req, "not supported: "+req.Command)
	}
	return false
}

// path is a frame's file as the editor knows it: under the launch's
// module directory.
func (s *session) path(file string) string {
	if filepath.IsAbs(file) {
		return file
	}
	if dir, _ := s.args["module"].(string); dir != "" {
		return filepath.Join(dir, filepath.FromSlash(file))
	}
	return file
}

func (s *session) start(ctx context.Context) {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	if stop, _ := s.args["stopOnEntry"].(bool); stop {
		s.going = stepIn
	}
	s.mu.Unlock()
	go func() {
		err := s.launch(ctx, s.args, s, func(text string) {
			s.event("output", map[string]any{"category": "stdout", "output": text})
		})
		if err != nil {
			s.event("output", map[string]any{"category": "stderr", "output": err.Error() + "\n"})
		}
		s.event("terminated", nil)
		code := 0
		if err != nil {
			code = 1
		}
		s.event("exited", map[string]any{"exitCode": code})
	}()
}

func (s *session) goOn(m mode) {
	s.mu.Lock()
	stopped := s.frame != nil
	s.mu.Unlock()
	if stopped {
		select {
		case s.resume <- m:
		default:
		}
	}
}

// Line is vm.Debugger: the run stops at a breakpoint, or where the step
// the person took ends.
func (s *session) Line(f *vm.DebugFrame) {
	s.mu.Lock()
	for len(s.frames) > 0 && s.frames[len(s.frames)-1].Depth >= f.Depth {
		s.frames = s.frames[:len(s.frames)-1]
	}
	s.frames = append(s.frames, *f)
	reason := ""
	switch {
	case s.going == stepIn:
		reason = "step"
	case s.going == stepOver && f.Depth <= s.from:
		reason = "step"
	case s.going == stepOut && f.Depth < s.from:
		reason = "step"
	case s.breakAt(f):
		reason = "breakpoint"
	}
	if reason == "" {
		s.mu.Unlock()
		return
	}
	s.frame = f
	s.mu.Unlock()
	s.event("stopped", map[string]any{"reason": reason, "threadId": 1, "allThreadsStopped": true})
	m := <-s.resume
	s.mu.Lock()
	s.frame, s.going, s.from = nil, m, f.Depth
	s.mu.Unlock()
}

// breakAt reports whether a breakpoint is at the frame's line: the
// editor's path ends with the program's file name.
func (s *session) breakAt(f *vm.DebugFrame) bool {
	file := filepath.ToSlash(f.File)
	for path, lines := range s.breaks {
		if lines[f.Line] && (path == file || strings.HasSuffix(path, "/"+file)) {
			return true
		}
	}
	return false
}
