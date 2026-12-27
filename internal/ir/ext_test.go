package ir

import (
	"reflect"
	"testing"
)

// TestQueryExt: an addition to a list survives the encoding, and applied
// to a base's function without its parameters it moves the slots up and
// joins the search (compiler plan 0068).
func TestQueryExt(t *testing.T) {
	rec := &Type{Kind: TRecord, Name: "A"}
	row := &Type{Kind: TValue, Name: "Row"}
	f := &Func{Kind: FuncQuery, Name: "A.Board", Owner: "A", Params: 1,
		Slots: []Slot{{Name: "order", Type: Optional(&Type{Kind: TEnum, Name: "ABoardSort"})}, {Type: &Type{Kind: TList, Elem: rec}}, {Type: rec}, {Type: Basic(TString)}, {Type: row}},
		Blocks: []*Block{{Instrs: []Instr{
			{Op: OpFind, Dst: 1, Find: &FindSpec{Type: "A", Page: NoOperand, Limit: NoOperand, SortBy: SlotOp(0), Sorts: []SortChoice{{Keys: []SortKey{{Path: []string{"name"}}}}}}},
			{Op: OpGet, Dst: 2, Args: []Operand{SlotOp(1), SlotOp(1)}},
			{Op: OpRecGet, Dst: 3, Sym: "name", Args: []Operand{SlotOp(2)}},
			{Op: OpValNew, Dst: 4, Sym: "Row", Names: []string{"name"}, Args: []Operand{SlotOp(3)}},
			{Op: OpRetVal, Dst: NoSlot, Args: []Operand{SlotOp(4)}},
		}}}}
	x := &QueryExt{Target: "A.Board", Type: "A", Params: []Slot{f.Slots[0], {Name: "minScore", Type: Optional(Basic(TInt))}},
		Where:  []Cond{{Path: []string{"score"}, Op: CondGe, Value: SlotOp(1), Optional: true}, {Path: []string{"kind"}, Op: CondEq, Value: ConstOp(0)}},
		Consts: []Const{{Type: Basic(TString), Text: "full"}}, BaseSorts: 1,
		Sorts: []SortChoice{{Index: "acmeBoardBest", Keys: []SortKey{{Path: []string{"score"}, Desc: true}}}},
		Row:   "Row", Columns: []Column{{Name: "score", Field: "score", Type: Optional(Basic(TInt))}}}
	p := &Program{Funcs: []*Func{{Kind: FuncRule, Name: "A.r", Blocks: []*Block{{Instrs: []Instr{{Op: OpRet, Dst: NoSlot}}}}}}, Extends: []*QueryExt{x}}
	back, err := Decode(Encode(p))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back.Extends, p.Extends) {
		t.Errorf("the addition differs after the encoding:\n%+v\n%+v", back.Extends[0], x)
	}
	if err := ApplyQueryExt(f, x); err != nil {
		t.Fatal(err)
	}
	find := f.Blocks[0].Instrs[0].Find
	switch {
	case f.Params != 2 || f.Slots[1].Name != "minScore":
		t.Errorf("parameters: %d %+v", f.Params, f.Slots)
	case f.Blocks[0].Instrs[0].Dst != 2:
		t.Errorf("the find's slot did not move: %d", f.Blocks[0].Instrs[0].Dst)
	case len(find.Where) != 2 || find.Where[0].Value != SlotOp(1) || find.Where[1].Value != ConstOp(0) || f.Consts[0].Text != "full":
		t.Errorf("conditions: %+v consts %+v", find.Where, f.Consts)
	case len(find.Sorts) != 2 || find.Sorts[1].Index != "acmeBoardBest":
		t.Errorf("orders: %+v", find.Sorts)
	}
	var made *Instr
	for i := range f.Blocks[0].Instrs {
		if f.Blocks[0].Instrs[i].Op == OpValNew {
			made = &f.Blocks[0].Instrs[i]
		}
	}
	if made == nil || !reflect.DeepEqual(made.Names, []string{"name", "score"}) {
		t.Fatalf("the row: %+v", made)
	}
	if err := Verify(&Program{Funcs: []*Func{f}}); err != nil {
		t.Error(err)
	}
}
