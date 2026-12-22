package translate_test

import (
	"testing"
	"testing/fstest"

	"github.com/reasonr-lang/reasonr-compiler/internal/check"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/model"
	"github.com/reasonr-lang/reasonr-compiler/internal/module"
	"github.com/reasonr-lang/reasonr-compiler/internal/runtime/translate"
	"github.com/reasonr-lang/reasonr-compiler/internal/schemagen"
	"github.com/reasonr-lang/reasonr-compiler/internal/sema"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
)

const oldModel = `role admin

enum Color
  red
  green

value Tag
  label string

aggregate Item
  id uuid
  title string
  count int
  color Color
  tags list<Tag>

  command(admin) Make(t string, n int)
    made(t: t, n: n)

  event made(t string, n int)
    title = t
    count = n
`

// The new version: a type before Item (its number moves), a field moved
// and one renamed, a new field with a default, an enum value renamed and
// one added before it, a new command, a new event argument.
const newModel = `role admin

enum Color
  blue
  @was(red)
  crimson
  green

value Tag
  label string
  weight int = 1

aggregate Apple
  id uuid

aggregate Item
  id uuid
  @was(count)
  amount int
  title string
  color Color
  tags list<Tag>
  rank int = 7

  command(admin) Fix()
    fixed()

  command(admin) Make(t string, n int)
    made(t: t, n: n, by: "")

  event fixed()

  event made(t string, n int, by string)
    title = t
    amount = n
`

func schema(t *testing.T, src string) *model.Schema {
	t.Helper()
	m, diags, err := module.LoadFS(source.NewFileSet(), fstest.MapFS{"m.rr": {Data: []byte(src)}}, "m")
	if err != nil {
		t.Fatal(err)
	}
	p, d, err := m.Program("")
	if err != nil {
		t.Fatal(err)
	}
	info, d2 := sema.Check(p)
	all := append(append(append(diags, d...), d2...), check.Run(p, info, check.All)...)
	if diag.HasErrors(all) {
		for _, x := range all {
			t.Log(x.Message())
		}
		t.Fatal("model errors")
	}
	return schemagen.Generate(p, info)
}

func TestTranslate(t *testing.T) {
	from, to := schema(t, oldModel), schema(t, newModel)
	tr := translate.New(from, to)
	if tr.Same() {
		t.Fatal("the versions differ, Same says they do not")
	}
	item, color, tag := from.Lookup("Item"), from.Lookup("Color"), from.Lookup("Tag")
	nitem, ncolor, ntag := to.Lookup("Item"), to.Lookup("Color"), to.Lookup("Tag")
	if got, ok := tr.Type(item.Ref); !ok || got != nitem.Ref {
		t.Fatalf("Item: %d %v, want %d", got, ok, nitem.Ref)
	}
	if _, ok := tr.Type(from.Lookup("Item").Ref + 100); ok {
		t.Fatal("an unknown type translated")
	}

	src := model.NewArena()
	tags := src.List(src.Record(tag.Ref, src.String("x")).Value())
	state := src.Record(item.Ref, src.String("T"), model.Int(5), model.Enum(color.Ref, 0), tags)
	dst := model.NewArena()
	v, err := tr.Value(dst, src, state.Value())
	if err != nil {
		t.Fatal(err)
	}
	fields := dst.Elems(v)
	if v.Type != nitem.Ref || len(fields) != 5 {
		t.Fatalf("the record: type %d, %d fields", v.Type, len(fields))
	}
	if fields[0].Int() != 5 || dst.Text(fields[1]) != "T" {
		t.Fatalf("amount %d, title %q: want 5 and T", fields[0].Int(), dst.Text(fields[1]))
	}
	if fields[2].Type != ncolor.Ref || fields[2].Index() != 1 {
		t.Fatalf("red: %d of %d, want crimson (1) of %d", fields[2].Index(), fields[2].Type, ncolor.Ref)
	}
	if fields[4].Int() != 7 {
		t.Fatalf("rank: %d, want its default 7", fields[4].Int())
	}
	el := dst.Elems(dst.Elems(fields[3])[0])
	if dst.Elems(fields[3])[0].Type != ntag.Ref || dst.Text(el[0]) != "x" || el[1].Int() != 1 {
		t.Fatalf("the tag: %v", el)
	}

	// green moved from 1 to 2.
	if g, err := tr.Value(dst, src, model.Enum(color.Ref, 1)); err != nil || g.Index() != 2 {
		t.Fatalf("green: %v %v", g, err)
	}

	// The command and the event by name; the event's new argument gets its default.
	make_ := item.Method("Make")
	if m, ok := tr.Method(item.Ref, make_.Ref); !ok || m != nitem.Method("Make").Ref {
		t.Fatalf("Make: %d %v", m, ok)
	}
	made := item.Method("made")
	args := src.Record(0, src.String("a"), model.Int(3))
	na, err := tr.MethodArgs(dst, src, item.Ref, made.Ref, args)
	if err != nil {
		t.Fatal(err)
	}
	if af := dst.Fields(na); len(af) != 3 || dst.Text(af[0]) != "a" || af[1].Int() != 3 || dst.Text(af[2]) != "" {
		t.Fatalf("made's arguments: %v", af)
	}
	if f, ok := tr.Field(item.Ref, item.Fields[1].Ref); !ok || f != nitem.Fields[0].Ref {
		t.Fatalf("count → amount: %d %v", f, ok)
	}

	// Backwards: the new version's added values are gone in the old one.
	back := translate.New(to, from)
	if _, err := back.Value(dst, src, model.Enum(ncolor.Ref, 0)); err == nil {
		t.Fatal("blue translated into a version without it")
	}
	if _, ok := back.Type(to.Lookup("Apple").Ref); ok {
		t.Fatal("Apple translated into a version without it")
	}
	if !translate.New(from, schema(t, oldModel)).Same() {
		t.Fatal("one model built twice: Same says they differ")
	}
}
