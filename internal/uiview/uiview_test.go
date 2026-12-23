package uiview_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	reasonr "github.com/reasonr-lang/reasonr-compiler"
	"github.com/reasonr-lang/reasonr-compiler/internal/golden"
	"github.com/reasonr-lang/reasonr-compiler/internal/uiview"
)

// TestTaxi: the taxi manifests and screen descriptions match the golden
// files; the description hash changes with the language.
func TestTaxi(t *testing.T) {
	m, err := reasonr.Build(filepath.Join("..", "..", "examples", "taxi", "src"), reasonr.Options{Test: true})
	if err != nil {
		t.Fatal(err)
	}
	ui := m.UI()
	b := uiview.New(ui, "Admin")
	for _, c := range []struct {
		name string
		v    any
	}{
		{"admin.manifest.json", b.Manifest("en", "web")},
		{"admin.order.json", b.Screen("AdminOrder", "en", "web")},
		{"admin.orders.json", b.Screen("AdminOrders", "en", "web")},
		{"admin.neworder.json", b.Screen("AdminNewOrder", "en", "web")},
		{"taxi.myorders.json", uiview.New(ui, "Taxi").Screen("MyOrders", "en", "web")},
	} {
		data, err := json.MarshalIndent(c.v, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		golden.Check(t, filepath.Join("testdata", c.name), append(data, '\n'))
	}
	// The description holds only what is on the screen.
	data, _ := json.Marshal(b.Screen("AdminOrder", "en", "web"))
	for _, other := range []string{"BoardRow", "DriverState", "Shift", "OrderMart", "MyOrders", "CustomerProfile"} {
		if strings.Contains(string(data), other) {
			t.Errorf("the AdminOrder description has %s", other)
		}
	}
	if b.Screen("Shift", "en", "web") != nil {
		t.Error("a screen of another app is described")
	}
	if uiview.Hash(b.Screen("AdminOrder", "en", "web")) == uiview.Hash(b.Screen("AdminOrder", "de", "web")) {
		t.Error("the hash does not depend on the language")
	}
}

func TestHumanize(t *testing.T) {
	for in, want := range map[string]string{"placedAt": "Placed at", "status": "Status", "OrderTaxi": "Order taxi"} {
		if got := uiview.Humanize(in); got != want {
			t.Errorf("Humanize(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestPrimitiveCommandMessages: a screen carries the texts of the errors
// and notifications of a command its primitive calls (a board's move), not
// only of the commands and queries its nodes are bound to.
func TestPrimitiveCommandMessages(t *testing.T) {
	dir := t.TempDir()
	src := `role admin

primitive Board<Row>(move(laneId Lane.Id) command = none)
  binds(list<Row>)
  children(Row)

value CardRow
  cardId Card.Id

aggregate Card
  id uuid

  @create
  command(admin) Add()
    added()

  event added()

  query(admin) Cards() list<CardRow>
    return [Card].limit(10).select(CardRow(cardId: id))

aggregate Lane
  id uuid
  open bool

  command(admin) Move()
    if !open
      full()
      return
    moved()
    laneTaken()

  event moved()
    open = false

  @title("The lane is full")
  error full
  @title("Moved to the lane")
  notification laneTaken()

@title("Board")
screen Cards
  Board(Card.Cards, move: Lane.Move)

@title("Admin") @language(en)
app(admin) Admin
  Menu
    Cards
`
	if err := os.WriteFile(filepath.Join(dir, "board.rr"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := reasonr.Build(dir, reasonr.Options{Test: true})
	if err != nil {
		t.Fatal(err)
	}
	s := uiview.New(m.UI(), "Admin").Screen("Cards", "en", "web")
	if s == nil {
		t.Fatal("no screen Cards")
	}
	for key, want := range map[string]string{"Lane.full": "The lane is full", "Lane.laneTaken": "Moved to the lane"} {
		if got := s.Messages[key].Text; got != want {
			t.Errorf("%s: %q, want %q (messages %v)", key, got, want, s.Messages)
		}
	}
	// The board's node keeps its own place: the move control's place
	// (Cards:Card.Cards.move) names no node.
	if got := s.Nodes[0].Place; got != "Admin.Cards:Card.Cards" {
		t.Errorf("the board's place: %q, want Admin.Cards:Card.Cards", got)
	}
}
