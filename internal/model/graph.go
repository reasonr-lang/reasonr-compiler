package model

// The graph of an app (compiler plan 0067): its screens joined by the
// transitions a person presses — a menu item, a link, a row opened, a tab,
// a section's tab — and the screens embedded in others, which take no
// press. A UI test's driver walks it from the app's start to the place of
// each step, the data deciding which transitions can be taken; the
// coverage counts the transitions as it counts the places.

// Kinds of UIEdge.Kind.
const (
	UIEdgeMenu    = "menu"    // an item of the app's menu: from the root
	UIEdgeLink    = "link"    // a Link, a Tabs item or a navigation item on a screen
	UIEdgeOpen    = "open"    // a row of a table or a list opened (on open)
	UIEdgeSection = "section" // a section's tab: from one member to another
	UIEdgeEmbed   = "embed"   // an embedded screen: no press
)

// UIEdge is a transition of an app's graph.
type UIEdge struct {
	Kind string `json:"kind"`
	// From is the screen the transition is on; "" — the app's root.
	From string `json:"from,omitempty"`
	// Node is the node on From that makes it: the link, the row's list,
	// the frame; To and Args are where it goes and with what.
	Node int     `json:"node"`
	To   string  `json:"to"`
	Args []UIArg `json:"args,omitempty"`
	// Row is the list node whose row the transition stands in (a row
	// opened, a link in a row): the person picks the row first; 0 — none.
	Row int `json:"row,omitempty"`
	// Label is the test label of what is pressed: link:<To> (in the row
	// when there is one), item:<the list's place>:<row> for a row opened;
	// "" — nothing (an embedded screen).
	Label string `json:"label,omitempty"`
	// Name names the transition in coverage reports:
	// App.From → To (kind, node key).
	Name string `json:"name"`
}

// Graph is the transitions of an app: those from its root, then those of
// its screens in the app's order; nil — no such app.
func (u *UI) Graph(app string) []UIEdge {
	a := u.App(app)
	if a == nil {
		return nil
	}
	var out []UIEdge
	short := func(screen string) string {
		if s := u.Screen(screen); s != nil {
			return screenIn(a, s.Name)
		}
		return screen
	}
	name := func(e UIEdge, key string) string {
		from := a.Name
		if e.From != "" {
			from = a.Name + "." + short(e.From)
		}
		return from + " → " + short(e.To) + " (" + e.Kind + ", " + key + ")"
	}
	placeOf := func(screen string, node int) string {
		for _, p := range a.Places {
			if p.Screen == screen && p.Node == node && p.Param == "" {
				return p.Name
			}
		}
		return ""
	}
	var walk func(from string, nodes []UINode, row, parent int)
	walk = func(from string, nodes []UINode, row, parent int) {
		for i := range nodes {
			n := &nodes[i]
			// The lines of a table's or a list's row stand in its row: the
			// children of a list, the lines of its row part (RowActions).
			inRow := row
			switch {
			case n.Rows && n.Bind != nil:
				inRow = n.ID
			case n.Rows && n.Kind == UIPartNode:
				inRow = parent
			}
			switch {
			case n.Frame && n.Section != nil:
				for _, m := range n.Section.Members {
					if m.Screen == from {
						continue
					}
					e := UIEdge{Kind: UIEdgeSection, From: from, Node: n.ID, To: m.Screen, Args: m.Args, Label: "link:" + m.Screen}
					e.Name = name(e, n.Section.Name)
					out = append(out, e)
				}
			case n.To != nil && n.Kind != UIOnNode:
				kind := UIEdgeLink
				switch {
				case from == "":
					kind = UIEdgeMenu
				case n.Primitive == "EmbedScreen":
					kind = UIEdgeEmbed
				}
				e := UIEdge{Kind: kind, From: from, Node: n.ID, To: n.To.Screen, Args: n.To.Args, Row: row}
				if kind != UIEdgeEmbed {
					e.Label = "link:" + n.To.Screen
				}
				e.Name = name(e, n.Key)
				out = append(out, e)
			}
			// A row opened, by the on open under the table or the list.
			for j := range n.Children {
				c := &n.Children[j]
				if c.Kind == UIOnNode && c.Event == "open" && c.To != nil {
					e := UIEdge{Kind: UIEdgeOpen, From: from, Node: n.ID, To: c.To.Screen, Args: c.To.Args, Row: n.ID,
						Label: "item:" + placeOf(from, n.ID)}
					e.Name = name(e, n.Key)
					out = append(out, e)
				}
			}
			walk(from, n.Children, inRow, n.ID)
		}
	}
	walk("", a.Nodes, 0, 0)
	for _, name := range a.Screens {
		if s := u.Screen(name); s != nil {
			walk(s.Name, s.Nodes, 0, 0)
		}
	}
	return out
}

// screenIn is a screen's name in an app's place and transition names: the
// short one unless another screen of the app has it.
func screenIn(a *UIApp, full string) string {
	s := shortName(full)
	for _, o := range a.Screens {
		if o != full && shortName(o) == s {
			return full
		}
	}
	return s
}
