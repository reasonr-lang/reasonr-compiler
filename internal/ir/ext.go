package ir

import "fmt"

// QueryExt is an extension's addition to a base's list (compiler plan 0068,
// in Board(…)): the parameters the query gets, the conditions, orders and
// columns its search gets. Lowering applies it to the query's function
// when the program has the base's body; linking against a package applies
// it to the base's function there.
type QueryExt struct {
	Target string // the query's function: "Hiring.Application.Board"
	Type   string // the type the search reads: "Hiring.Application"
	// Params are the query's parameters, the base's and the added ones:
	// the base's function gets those after its own.
	Params []Slot
	// Where are the conditions: a Value is a parameter's slot or a
	// constant of Consts.
	Where  []Cond
	Consts []Const
	// Sorts are the orders added after the base's BaseSorts, with the
	// indexes the compiler builds for them.
	Sorts     []SortChoice
	BaseSorts int
	// Row is the rows' value type; Columns the fields of the records each
	// row gets.
	Row     string
	Columns []Column
}

// Column is a field of the record a row of a list gets: its name in the
// row, the record's field and its type.
type Column struct {
	Name  string
	Field string
	Type  *Type
}

// ApplyQueryExt adds an addition to a list's function f.
func ApplyQueryExt(f *Func, e *QueryExt) error {
	if len(e.Params) < f.Params {
		return fmt.Errorf("ir: %s has %d parameters, the addition %d", f.Name, f.Params, len(e.Params))
	}
	if n := len(e.Params) - f.Params; n > 0 {
		InsertParams(f, e.Params[f.Params:])
	}
	var find *FindSpec
	for _, b := range f.Blocks {
		for i := range b.Instrs {
			if s := b.Instrs[i].Find; s != nil && s.Type == e.Type {
				if find != nil {
					return fmt.Errorf("ir: %s searches %s twice", f.Name, e.Type)
				}
				find = s
			}
		}
	}
	if find == nil {
		return fmt.Errorf("ir: %s does not search %s", f.Name, e.Type)
	}
	operand := func(o Operand) Operand {
		if !o.IsConst() {
			return o
		}
		f.Consts = append(f.Consts, e.Consts[o.Const()])
		return ConstOp(len(f.Consts) - 1)
	}
	for _, c := range e.Where {
		c.Value = operand(c.Value)
		find.Where = append(find.Where, c)
	}
	if len(e.Sorts) > 0 {
		if find.SortBy == NoOperand {
			return fmt.Errorf("ir: %s has no orders to add to", f.Name)
		}
		switch len(find.Sorts) {
		case e.BaseSorts:
			find.Sorts = append(find.Sorts, e.Sorts...)
		case e.BaseSorts + len(e.Sorts):
			// The query was lowered with the orders (with the sources).
			copy(find.Sorts[e.BaseSorts:], e.Sorts)
		default:
			return fmt.Errorf("ir: %s has %d orders, the addition expects %d", f.Name, len(find.Sorts), e.BaseSorts)
		}
	}
	if len(e.Columns) > 0 {
		return addColumns(f, e)
	}
	return nil
}

// addColumns gives each row the value of its record's fields: before the
// row is made, the fields are read from the record the select loop holds.
func addColumns(f *Func, e *QueryExt) error {
	for _, b := range f.Blocks {
		for i := 0; i < len(b.Instrs); i++ {
			in := &b.Instrs[i]
			if in.Op != OpValNew || in.Sym != e.Row {
				continue
			}
			rec := NoOperand
			for j := i - 1; j >= 0; j-- {
				x := b.Instrs[j]
				if x.Op == OpGet && x.Dst != NoSlot {
					if t := f.Slots[x.Dst].Type; t != nil && t.Kind == TRecord && t.Name == e.Type {
						rec = SlotOp(x.Dst)
						break
					}
				}
			}
			if rec == NoOperand {
				return fmt.Errorf("ir: %s makes %s without a record of %s", f.Name, e.Row, e.Type)
			}
			var reads []Instr
			for _, c := range e.Columns {
				s := len(f.Slots)
				f.Slots = append(f.Slots, Slot{Type: c.Type})
				reads = append(reads, Instr{Op: OpRecGet, Dst: s, Sym: c.Field, Args: []Operand{rec}, File: in.File, Line: in.Line})
				set := false
				for k, n := range in.Names {
					if n == c.Name {
						in.Args[k], set = SlotOp(s), true
					}
				}
				if !set {
					in.Names = append(in.Names, c.Name)
					in.Args = append(in.Args, SlotOp(s))
				}
			}
			b.Instrs = append(b.Instrs[:i], append(reads, b.Instrs[i:]...)...)
			i += len(reads)
		}
	}
	return nil
}

// InsertParams adds parameters after f's own: the slots from f.Params on
// move up by their number.
func InsertParams(f *Func, params []Slot) {
	at, n := f.Params, len(params)
	move := func(o Operand) Operand {
		if o.IsSlot() && o.Slot() >= at {
			return SlotOp(o.Slot() + n)
		}
		return o
	}
	slots := make([]Slot, 0, len(f.Slots)+n)
	slots = append(slots, f.Slots[:at]...)
	slots = append(slots, params...)
	slots = append(slots, f.Slots[at:]...)
	f.Slots = slots
	f.Params += n
	for _, b := range f.Blocks {
		for i := range b.Instrs {
			in := &b.Instrs[i]
			if in.Dst >= at {
				in.Dst += n
			}
			for k, a := range in.Args {
				in.Args[k] = move(a)
			}
			for k := range in.Subjects {
				in.Subjects[k].ID = move(in.Subjects[k].ID)
			}
			if s := in.Find; s != nil {
				for k := range s.Where {
					s.Where[k].Value = move(s.Where[k].Value)
				}
				s.Page, s.Limit, s.SortBy = move(s.Page), move(s.Limit), move(s.SortBy)
			}
			if s := in.Agg; s != nil {
				for k := range s.Nodes {
					s.Nodes[k].Value = move(s.Nodes[k].Value)
				}
				for k := range s.Aggs {
					s.Aggs[k].Q = move(s.Aggs[k].Q)
				}
				s.Page, s.Limit = move(s.Page), move(s.Limit)
			}
		}
	}
}

func (e *encoder) queryExt(x *QueryExt) {
	e.str(x.Target)
	e.str(x.Type)
	e.uint(uint64(len(x.Params)))
	for _, s := range x.Params {
		e.str(s.Name)
		e.typ(s.Type)
	}
	e.uint(uint64(len(x.Where)))
	for _, c := range x.Where {
		e.strs(c.Path)
		op := byte(c.Op)
		if c.Optional {
			op |= optionalCond
		}
		e.byte(op)
		e.int(int64(c.Value))
	}
	e.consts(x.Consts)
	e.uint(uint64(x.BaseSorts))
	e.uint(uint64(len(x.Sorts)))
	for _, c := range x.Sorts {
		e.str(c.Index)
		e.uint(uint64(len(c.Keys)))
		for _, k := range c.Keys {
			e.strs(k.Path)
			e.bool(k.Desc)
		}
	}
	e.str(x.Row)
	e.uint(uint64(len(x.Columns)))
	for _, c := range x.Columns {
		e.str(c.Name)
		e.str(c.Field)
		e.typ(c.Type)
	}
}

func (d *decoder) queryExt() *QueryExt {
	x := &QueryExt{Target: d.str(), Type: d.str()}
	n := d.count()
	for i := 0; i < n; i++ {
		x.Params = append(x.Params, Slot{Name: d.str(), Type: d.typ(0)})
	}
	n = d.count()
	for i := 0; i < n; i++ {
		path, op := d.strs(), d.byte()
		x.Where = append(x.Where, Cond{Path: path, Op: CondOp(op &^ optionalCond), Optional: op&optionalCond != 0, Value: Operand(d.int32())})
	}
	x.Consts = d.consts()
	x.BaseSorts = int(d.uint())
	n = d.count()
	for i := 0; i < n; i++ {
		c := SortChoice{Index: d.str()}
		m := d.count()
		for j := 0; j < m; j++ {
			c.Keys = append(c.Keys, SortKey{Path: d.strs(), Desc: d.bool()})
		}
		x.Sorts = append(x.Sorts, c)
	}
	x.Row = d.str()
	n = d.count()
	for i := 0; i < n; i++ {
		x.Columns = append(x.Columns, Column{Name: d.str(), Field: d.str(), Type: d.typ(0)})
	}
	return x
}

func (e *encoder) consts(list []Const) {
	e.uint(uint64(len(list)))
	for _, c := range list {
		e.typ(c.Type)
		e.bool(c.None)
		e.str(c.Text)
	}
}

func (d *decoder) consts() []Const {
	var out []Const
	n := d.count()
	for i := 0; i < n; i++ {
		out = append(out, Const{Type: d.typ(0), None: d.bool(), Text: d.str()})
	}
	return out
}
