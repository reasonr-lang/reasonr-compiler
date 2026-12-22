package sema

import (
	"fmt"
	"maps"
	"runtime"
	"runtime/debug"
	"sync"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// Bodies are checked in parallel (plan 0052, P3): each body is checked by
// a fork of the checker, which reads the declarations' state the
// declaration phases left and writes what the body gives — the types of
// its expressions, the names' uses, the calls, its diagnostics — into maps
// of its own; the forks join the checker in the order of their bodies, so
// the result is the sequential check's.

// parallelChunk is how many bodies a fork checks: a fork's maps and its
// join cost little next to a chunk's bodies. 0 — the bodies are checked
// one after another, without forks (the tests' reference).
var parallelChunk = 64

// fork is a checker for checking bodies beside other forks.
func (c *checker) fork() *checker {
	f := *c
	f.parent = c
	f.bag = diag.Bag{}
	f.reported = map[source.Pos]bool{}
	info := *c.info
	info.Types = map[ast.Expr]types.Type{}
	info.Uses = map[*ast.Ident]*Object{}
	info.Calls = map[*ast.CallExpr]*Call{}
	info.TypeRefs = map[ast.Expr]*types.Decl{}
	info.TypeExprs = map[ast.TypeExpr]types.Type{}
	info.Then = map[ast.ThenItem]*types.Method{}
	info.TestAs = map[*ast.TestCall]Access{}
	info.TestQueries = map[*ast.CallExpr]*ast.TestCall{}
	info.Match = map[*ast.MatchStmt]*ast.IfStmt{}
	info.PerfMethods = map[*ast.CallExpr]string{}
	info.On = map[*ast.OnDecl]*OnEvent{}
	info.TestFeatures = map[*ast.TestDecl][]string{}
	info.Names = map[ast.Expr]string{}
	info.TextMatches, info.AggSearches, info.AggCalls, info.Sorts, info.RoleTo = nil, nil, nil, nil, nil
	info.scope = &f
	f.info = &info
	return &f
}

// join merges what the forks gave into c, in their order. Each map is
// merged on a processor of its own, into a map made at its full size.
func (c *checker) join(forks []*checker) {
	for _, f := range forks {
		c.bag.Append(f.bag.List()...)
		maps.Copy(c.reported, f.reported)
	}
	in := c.info
	var wg sync.WaitGroup
	merge := func(fn func()) { wg.Go(fn) }
	merge(func() { in.Types = joinExprTypes(in.Types, forks) })
	merge(func() { in.Uses = joinUses(in.Uses, forks) })
	merge(func() { in.Calls = joinCalls(in.Calls, forks) })
	merge(func() {
		in.TypeExprs = joinTypeExprs(in.TypeExprs, forks)
		for _, f := range forks {
			out := f.info
			maps.Copy(in.TypeRefs, out.TypeRefs)
			maps.Copy(in.Then, out.Then)
			maps.Copy(in.TestAs, out.TestAs)
			maps.Copy(in.TestQueries, out.TestQueries)
			maps.Copy(in.Match, out.Match)
			maps.Copy(in.PerfMethods, out.PerfMethods)
			maps.Copy(in.On, out.On)
			maps.Copy(in.TestFeatures, out.TestFeatures)
			maps.Copy(in.Names, out.Names)
			c.joinLazy(out)
		}
	})
	wg.Wait()
}

func joinExprTypes(into map[ast.Expr]types.Type, forks []*checker) map[ast.Expr]types.Type {
	n := len(into)
	for _, f := range forks {
		n += len(f.info.Types)
	}
	out := into
	if n > 2*len(into) { // at its full size, when the forks add more than there is
		out = make(map[ast.Expr]types.Type, n)
		maps.Copy(out, into)
	}
	for _, f := range forks {
		maps.Copy(out, f.info.Types)
	}
	return out
}

func joinUses(into map[*ast.Ident]*Object, forks []*checker) map[*ast.Ident]*Object {
	n := len(into)
	for _, f := range forks {
		n += len(f.info.Uses)
	}
	out := into
	if n > 2*len(into) { // at its full size, when the forks add more than there is
		out = make(map[*ast.Ident]*Object, n)
		maps.Copy(out, into)
	}
	for _, f := range forks {
		maps.Copy(out, f.info.Uses)
	}
	return out
}

func joinCalls(into map[*ast.CallExpr]*Call, forks []*checker) map[*ast.CallExpr]*Call {
	n := len(into)
	for _, f := range forks {
		n += len(f.info.Calls)
	}
	out := into
	if n > 2*len(into) { // at its full size, when the forks add more than there is
		out = make(map[*ast.CallExpr]*Call, n)
		maps.Copy(out, into)
	}
	for _, f := range forks {
		maps.Copy(out, f.info.Calls)
	}
	return out
}

func joinTypeExprs(into map[ast.TypeExpr]types.Type, forks []*checker) map[ast.TypeExpr]types.Type {
	for _, f := range forks {
		maps.Copy(into, f.info.TypeExprs)
	}
	return into
}

// joinLazy merges the maps a body makes when it needs them: they stay nil
// when none did.
func (c *checker) joinLazy(out *Info) {
	in := c.info
	if len(out.TextMatches) > 0 {
		if in.TextMatches == nil {
			in.TextMatches = map[*ast.CallExpr]*types.Index{}
		}
		maps.Copy(in.TextMatches, out.TextMatches)
	}
	if len(out.AggSearches) > 0 {
		if in.AggSearches == nil {
			in.AggSearches = map[*ast.SearchExpr]*AggSearch{}
		}
		maps.Copy(in.AggSearches, out.AggSearches)
	}
	if len(out.AggCalls) > 0 {
		if in.AggCalls == nil {
			in.AggCalls = map[*ast.CallExpr]*AggCall{}
		}
		maps.Copy(in.AggCalls, out.AggCalls)
	}
	if len(out.Sorts) > 0 {
		if in.Sorts == nil {
			in.Sorts = map[*ast.SearchExpr]*SortChoice{}
		}
		maps.Copy(in.Sorts, out.Sorts)
	}
	if len(out.RoleTo) > 0 {
		if in.RoleTo == nil {
			in.RoleTo = map[ast.Expr]string{}
		}
		maps.Copy(in.RoleTo, out.RoleTo)
	}
}

// parallel checks n bodies, body(f, i) the i-th with fork f, in chunks on
// all processors, and joins the forks in order.
func (c *checker) parallel(n int, body func(f *checker, i int)) {
	if n == 0 {
		return
	}
	if parallelChunk <= 0 {
		for i := range n {
			body(c, i)
		}
		return
	}
	c.warm()
	chunks := (n + parallelChunk - 1) / parallelChunk
	forks := make([]*checker, chunks)
	next := make(chan int, chunks)
	for i := range chunks {
		next <- i
	}
	close(next)
	var wg sync.WaitGroup
	var crash struct {
		sync.Mutex
		value any
		stack []byte
	}
	for range min(runtime.GOMAXPROCS(0), chunks) {
		wg.Go(func() {
			// A panic in a body's check reaches the caller, as it did when
			// the bodies were checked one after another: in a goroutine of
			// its own it would end the process.
			defer func() {
				if v := recover(); v != nil {
					crash.Lock()
					if crash.value == nil {
						crash.value, crash.stack = v, debug.Stack()
					}
					crash.Unlock()
					for range next { // the other workers end too
					}
				}
			}()
			for k := range next {
				f := c.fork()
				for i := k * parallelChunk; i < min(n, (k+1)*parallelChunk); i++ {
					body(f, i)
				}
				forks[k] = f
			}
		})
	}
	wg.Wait()
	if crash.value != nil {
		panic(fmt.Sprintf("%v\n\nin a body's check:\n%s", crash.value, crash.stack))
	}
	c.join(forks)
}

// warm builds the indexes the checker builds on first use, so that the
// forks only read them.
func (c *checker) warm() {
	c.nativeDecls()
	c.info.short.of(c.info.DeclList)
	c.methodsNamed("")
	for _, d := range c.info.DeclList {
		if d.Node != nil {
			c.aggOf(d.Node)
			break
		}
	}
}

// typeExprOf is a resolved type expression: a fork's, or the one the
// declaration phases resolved.
func (c *checker) typeExprOf(t ast.TypeExpr) (types.Type, bool) {
	if rt, ok := c.info.TypeExprs[t]; ok {
		return rt, true
	}
	if c.parent != nil {
		rt, ok := c.parent.info.TypeExprs[t]
		return rt, ok
	}
	return nil, false
}

// onOf is the event an on reaction was resolved to, by a fork or before.
func (c *checker) onOf(on *ast.OnDecl) (*OnEvent, bool) {
	if t, ok := c.info.On[on]; ok {
		return t, true
	}
	if c.parent != nil {
		t, ok := c.parent.info.On[on]
		return t, ok
	}
	return nil, false
}

// wasReported reports whether E1407 was reported at a place, by a fork or
// before.
func (c *checker) wasReported(at source.Pos) bool {
	return c.reported[at] || c.parent != nil && c.parent.reported[at]
}
