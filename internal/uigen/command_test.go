package uigen_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/reasonr-lang/reasonr-compiler/internal/model"
	"github.com/reasonr-lang/reasonr-compiler/internal/uigen"
)

// TestCommandParam: a primitive's command parameter is the command's
// binding — the target and the arguments from the row of the node, the
// values the primitive passes by name — and in TypeScript a function of the
// row and those values.
func TestCommandParam(t *testing.T) {
	m := load(t, fstest.MapFS{
		"primitives/board.rr": {Data: []byte(`primitive Board<Row, K enum>(column field<Row, K>, move(to K) command = none)
  binds(list<Row>)
  children(Row)
`)},
		"contexts/Desk/card.rr": {Data: []byte(`role clerk

enum Stage
  fresh
  done

value CardRow
  cardId Card.Id
  stage Stage

aggregate Card
  id uuid
  stage Stage

  command(clerk) Move(to Stage)
    moved(to: to)

  event moved(to Stage)
    stage = to

  query(clerk) Cards() list<CardRow>
    return [Card].limit(100).select(CardRow(cardId: id, stage: stage))
`)},
		"contexts/Desk/ui.rr": {Data: []byte(`@title("Cards")
screen Cards
  Board(Card.Cards, column: stage, move: Card.Move)
`)},
		"apps/Office/app.rr": {Data: []byte(`@title("Office") @language(en)
app(clerk) Office
  Menu
    Cards
`)},
	})
	u := uigen.Generate(m.Info)
	var board *model.UINode
	for _, s := range u.Screens {
		for i := range s.Nodes {
			if s.Nodes[i].Primitive == "Board" {
				board = &s.Nodes[i]
			}
		}
	}
	if board == nil {
		t.Fatal("no Board node")
	}
	var move *model.UIPrimValue
	for i := range board.Params {
		if board.Params[i].Name == "move" {
			move = &board.Params[i]
		}
	}
	if move == nil || move.Command == nil {
		t.Fatalf("no command parameter: %+v", board.Params)
	}
	c := move.Command
	if c.Type != "Desk.Card" || c.Method != "Move" || !c.Command {
		t.Errorf("binding %s.%s command %v", c.Type, c.Method, c.Command)
	}
	if c.Target == nil || c.Target.From != model.UIFromRow || c.Target.Node != board.ID || c.Target.Field != "cardId" {
		t.Errorf("target %+v", c.Target)
	}
	if len(c.Args) != 1 || c.Args[0].From != model.UIFromProvided || c.Args[0].Field != "to" {
		t.Errorf("args %+v", c.Args)
	}
	if strings.Join(move.Provided, ",") != "to" {
		t.Errorf("provided %v", move.Provided)
	}
	// The control that calls the command is a place of its own (plan 0067).
	var place *model.UIPlace
	for i := range u.Apps[0].Places {
		if p := &u.Apps[0].Places[i]; p.Param == "move" {
			place = p
		}
	}
	if place == nil || place.Name != "Office.Cards:Card.Cards.move" || place.Type != "Desk.Card" || place.Method != "Move" || !place.Command || place.Node != board.ID {
		t.Errorf("the place of the command parameter: %+v", place)
	}
	ts := uigen.TypeScript(u)
	var all strings.Builder
	for _, src := range ts {
		all.WriteString(src)
	}
	if want := "move?: (row: Row, to: K) => Promise<boolean>;"; !strings.Contains(all.String(), want) {
		t.Errorf("TypeScript lacks %q:\n%s", want, all.String())
	}
}
