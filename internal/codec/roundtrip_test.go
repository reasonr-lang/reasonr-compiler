package codec_test

import (
	"fmt"
	"reflect"
	"testing"
	"testing/fstest"
	"time"

	reasonr "github.com/reasonr-lang/reasonr-compiler"
	"github.com/reasonr-lang/reasonr-compiler/internal/codec"
	"github.com/reasonr-lang/reasonr-compiler/internal/model"
)

// tok is a token of a format: what a Writer is called with, what a Reader gives.
type tok struct {
	op  string
	s   string
	n   int64
	f   float64
	t   time.Time
	d   time.Duration
	u   [16]byte
	b   bool
	raw []byte
}

// tape is a format that keeps the tokens in order: a Writer appends; a
// reader (rtape) replays them.
type tape struct{ toks []tok }

type rtape struct {
	toks []tok
	at   int
}

func (w *tape) put(t tok)                  { w.toks = append(w.toks, t) }
func (w *tape) Object(n int)               { w.put(tok{op: "object", n: int64(n)}) }
func (w *tape) Field(name string, num int) { w.put(tok{op: "field", s: name, n: int64(num)}) }
func (w *tape) List(n int)                 { w.put(tok{op: "list", n: int64(n)}) }
func (w *tape) Map(n int)                  { w.put(tok{op: "map", n: int64(n)}) }
func (w *tape) End()                       { w.put(tok{op: "end"}) }
func (w *tape) Null()                      { w.put(tok{op: "null"}) }
func (w *tape) Bool(v bool)                { w.put(tok{op: "bool", b: v}) }
func (w *tape) Int(v int64)                { w.put(tok{op: "int", n: v}) }
func (w *tape) Float(v float64)            { w.put(tok{op: "float", f: v}) }
func (w *tape) Decimal(v string)           { w.put(tok{op: "decimal", s: v}) }
func (w *tape) String(v string)            { w.put(tok{op: "string", s: v}) }
func (w *tape) Bytes(v []byte)             { w.put(tok{op: "bytes", raw: v}) }
func (w *tape) Time(v time.Time)           { w.put(tok{op: "time", t: v}) }
func (w *tape) Duration(v time.Duration)   { w.put(tok{op: "duration", d: v}) }
func (w *tape) UUID(v [16]byte)            { w.put(tok{op: "uuid", u: v}) }
func (w *tape) Enum(name string, num int)  { w.put(tok{op: "enum", s: name, n: int64(num)}) }

func (r *rtape) next(op string) (tok, error) {
	if r.at >= len(r.toks) {
		return tok{}, fmt.Errorf("want %s, the tape ended", op)
	}
	t := r.toks[r.at]
	if t.op != op {
		return tok{}, fmt.Errorf("want %s, got %s at %d", op, t.op, r.at)
	}
	r.at++
	return t, nil
}

func (r *rtape) Null() (bool, error) {
	if r.at < len(r.toks) && r.toks[r.at].op == "null" {
		r.at++
		return true, nil
	}
	return false, nil
}
func (r *rtape) Object() error { _, err := r.next("object"); return err }
func (r *rtape) Field() (string, int, bool, error) {
	if r.at < len(r.toks) && r.toks[r.at].op == "end" {
		r.at++
		return "", 0, false, nil
	}
	t, err := r.next("field")
	return t.s, int(t.n), err == nil, err
}
func (r *rtape) List() error { _, err := r.next("list"); return err }
func (r *rtape) Map() error  { _, err := r.next("map"); return err }
func (r *rtape) More() (bool, error) {
	if r.at < len(r.toks) && r.toks[r.at].op == "end" {
		r.at++
		return false, nil
	}
	return r.at < len(r.toks), nil
}
func (r *rtape) Skip() error {
	depth := 0
	for {
		t := r.toks[r.at]
		r.at++
		switch t.op {
		case "object", "list", "map":
			depth++
		case "end":
			depth--
		}
		if depth == 0 {
			return nil
		}
	}
}
func (r *rtape) Bool() (bool, error)              { t, err := r.next("bool"); return t.b, err }
func (r *rtape) Int() (int64, error)              { t, err := r.next("int"); return t.n, err }
func (r *rtape) Float() (float64, error)          { t, err := r.next("float"); return t.f, err }
func (r *rtape) Decimal() (string, error)         { t, err := r.next("decimal"); return t.s, err }
func (r *rtape) String() (string, error)          { t, err := r.next("string"); return t.s, err }
func (r *rtape) Bytes() ([]byte, error)           { t, err := r.next("bytes"); return t.raw, err }
func (r *rtape) Time() (time.Time, error)         { t, err := r.next("time"); return t.t, err }
func (r *rtape) Duration() (time.Duration, error) { t, err := r.next("duration"); return t.d, err }
func (r *rtape) UUID() ([16]byte, error)          { t, err := r.next("uuid"); return t.u, err }
func (r *rtape) Enum() (string, int, error)       { t, err := r.next("enum"); return t.s, int(t.n), err }

const roundModel = `role admin

enum Color
  red
  green

value Inner
  n int
  note string?

value All
  i int
  big bigint
  b bool
  s string
  d decimal
  f float
  day date
  at timestamp
  t time
  dur duration
  c Color
  l list<int>
  st set<string>
  m map<string, int>
  o string?
  inner Inner
  thing Thing.Id
  things list<Thing.Id>

aggregate Thing
  id uuid
  name string

  query(admin) Echo(all All) All
    return all
`

func schema(t *testing.T) *model.Schema {
	t.Helper()
	m, err := reasonr.LoadFS(fstest.MapFS{"m.rr": {Data: []byte(roundModel)}}, "m")
	if err != nil {
		t.Fatal(err)
	}
	mach, err := m.Build(reasonr.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return mach.Schema()
}

// TestRoundTrip: a value of every kind decoded from a format's tokens and
// encoded again gives the same tokens; the field numbers are the
// declaration's; a field the type has not is skipped when asked; a wrong
// token is an error.
func TestRoundTrip(t *testing.T) {
	s := schema(t)
	all := s.Lookup("All")
	if all == nil {
		t.Fatal("no All")
	}
	typ := model.Type{Kind: model.KindRecord, Ref: all.Ref}
	day := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	id := [16]byte{1, 2, 3, 4, 5, 6, 7, 0x40, 0x80, 10, 11, 12, 13, 14, 15, 16}
	in := &tape{}
	in.Object(18)
	field := func(name string, num int) { in.Field(name, num) }
	field("i", 1)
	in.Int(42)
	field("big", 2)
	in.Int(1 << 40)
	field("b", 3)
	in.Bool(true)
	field("s", 4)
	in.String("Ann")
	field("d", 5)
	in.Decimal("12.5")
	field("f", 6)
	in.Float(0.25)
	field("day", 7)
	in.Time(day)
	field("at", 8)
	in.Time(day.Add(90 * time.Minute))
	field("t", 9)
	in.Duration(8*time.Hour + 30*time.Minute)
	field("dur", 10)
	in.Duration(90 * time.Second)
	field("c", 11)
	in.Enum("green", 2)
	field("l", 12)
	in.List(2)
	in.Int(1)
	in.Int(2)
	in.End()
	field("st", 13)
	in.List(1)
	in.String("x")
	in.End()
	field("m", 14)
	in.Map(1)
	in.String("k")
	in.Int(7)
	in.End()
	field("o", 15)
	in.Null()
	field("inner", 16)
	in.Object(2)
	in.Field("n", 1)
	in.Int(3)
	in.Field("note", 2)
	in.String("in")
	in.End()
	field("thing", 17)
	in.UUID(id)
	field("things", 18)
	in.List(1)
	in.UUID(id)
	in.End()
	in.End()

	a := model.NewArena()
	v, err := codec.Decode(s, typ, &rtape{toks: in.toks}, a, codec.Options{})
	if err != nil {
		t.Fatal(err)
	}
	out := &tape{}
	if err := codec.Encode(s, typ, v, a, out, codec.Options{}); err != nil {
		t.Fatal(err)
	}
	if len(out.toks) != len(in.toks) {
		t.Fatalf("%d tokens, want %d:\n%+v", len(out.toks), len(in.toks), out.toks)
	}
	for i := range in.toks {
		w, g := in.toks[i], out.toks[i]
		if w.op == "object" || w.op == "list" || w.op == "map" {
			w.n, g.n = 0, 0 // the counts a writer gets may be the encoder's own
		}
		if !reflect.DeepEqual(w, g) && !(w.op == "time" && w.t.Equal(g.t)) {
			t.Errorf("token %d: %+v, want %+v", i, g, w)
		}
	}

	// A field the type has not is skipped for a newer writer, an error otherwise.
	extra := &tape{}
	extra.Object(2)
	extra.Field("nope", 99)
	extra.Object(1)
	extra.Field("x", 1)
	extra.List(0)
	extra.End()
	extra.End()
	extra.Field("n", 1)
	extra.Int(5)
	extra.End()
	inner := model.Type{Kind: model.KindRecord, Ref: s.Lookup("Inner").Ref}
	if _, err := codec.Decode(s, inner, &rtape{toks: extra.toks}, model.NewArena(), codec.Options{IgnoreUnknown: true}); err != nil {
		t.Errorf("an unknown field from a newer writer: %v", err)
	}
	if _, err := codec.Decode(s, inner, &rtape{toks: extra.toks}, model.NewArena(), codec.Options{}); err == nil {
		t.Error("an unknown field decodes")
	}
	// A wrong token names where it stands.
	bad := &tape{}
	bad.Object(1)
	bad.Field("n", 1)
	bad.String("three")
	bad.End()
	if _, err := codec.Decode(s, inner, &rtape{toks: bad.toks}, model.NewArena(), codec.Options{}); err == nil {
		t.Error("a string for an int decodes")
	}
	// The arguments of a method, by its parameters.
	echo := s.Lookup("Thing")
	var params []model.FieldInfo
	for _, mi := range echo.Methods {
		if mi.Name == "Echo" {
			params = mi.Params
		}
	}
	args := &tape{}
	args.Object(1)
	args.Field("all", 1)
	args.toks = append(args.toks, in.toks...)
	args.End()
	rec, err := codec.DecodeArgs(s, params, &rtape{toks: args.toks}, a)
	if err != nil {
		t.Fatal(err)
	}
	again := &tape{}
	if err := codec.EncodeArgs(s, params, rec, a, again); err != nil {
		t.Fatal(err)
	}
	if len(again.toks) != len(args.toks) {
		t.Errorf("the arguments: %d tokens, want %d", len(again.toks), len(args.toks))
	}
}
