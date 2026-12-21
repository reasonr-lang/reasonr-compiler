package agg

import (
	"testing"

	"github.com/reasonr-lang/reasonr-compiler/internal/model"
)

// TestNoneInAndOr: && and || are three-valued, as a store's SQL: a
// comparison with none is none, none && true is none (the row does not
// pass), none && false is false, none || true is true, none || false none.
func TestNoneInAndOr(t *testing.T) {
	c := &computer{a: model.NewArena()}
	v := func(x model.Value) *model.AggExpr { return &model.AggExpr{Op: model.AggValue, Value: x} }
	none, yes, no := v(model.None), v(model.Bool(true)), v(model.Bool(false))
	for _, tc := range []struct {
		name string
		e    *model.AggExpr
		want model.Value
	}{
		{"none && true", &model.AggExpr{Op: model.AggAnd, Args: []*model.AggExpr{none, yes}}, model.None},
		{"true && none", &model.AggExpr{Op: model.AggAnd, Args: []*model.AggExpr{yes, none}}, model.None},
		{"none && false", &model.AggExpr{Op: model.AggAnd, Args: []*model.AggExpr{none, no}}, model.Bool(false)},
		{"none || true", &model.AggExpr{Op: model.AggOr, Args: []*model.AggExpr{none, yes}}, model.Bool(true)},
		{"none || false", &model.AggExpr{Op: model.AggOr, Args: []*model.AggExpr{none, no}}, model.None},
		{"true && true", &model.AggExpr{Op: model.AggAnd, Args: []*model.AggExpr{yes, yes}}, model.Bool(true)},
	} {
		got, err := c.eval(tc.e)
		if err != nil {
			t.Fatal(err)
		}
		if got.Kind != tc.want.Kind || got.Kind == model.KindBool && got.Bool() != tc.want.Bool() {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
