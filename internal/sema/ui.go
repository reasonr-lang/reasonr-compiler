package sema

import (
	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/constant"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
	"strings"
)

// The model UI (RFC §22; RFC §22): apps, screens,
// primitives, default primitives and texts, the result of checking the
// layout. The UI program is built from it (stage U2); the LSP, explain and
// the UI test runner work from it.

// UI is the model UI.
type UI struct {
	Apps       []*App
	Screens    []*Screen
	Primitives []*Primitive // the standard catalog, then the module's primitives
	// Defaults are the top-level default primitives: the module's, then the catalog's.
	Defaults []*Default
	// Texts are texts by language and key.
	Texts map[string]map[string]*Text
	// Titles are the @title texts of errors, notifications and events by
	// full key (Booking.Ride.noRates): the base text when no texts block
	// gives one.
	Titles map[string]string
	// Nodes are the resolved layout lines.
	Nodes map[ast.UINode]*Node
	// Tours are the apps' tours (compiler plan 0059).
	Tours []*Tour
	// Sections are the sections of screens, an ACL's imported ones too
	// (compiler plan 0066).
	Sections []*Section

	apps    map[string]*App
	screens map[string]*Screen
	// find looks up a screen by name from the place it is written (namespaces, scope.go).
	find func(at ast.Node, name string) *Screen
	// section looks up a section by name from the place it is written (plan 0066).
	section func(at ast.Node, name string) *Section
	prims   map[string]*Primitive
	// prim looks up a primitive by name from the place it is written: the
	// bounded context's own, then a shared or the catalog's one.
	prim  func(at ast.Node, name string) *Primitive
	ctxOf func(at ast.Node) string
}

// PrimitiveAt returns the primitive a name means where it is written: the
// bounded context's own, then a shared or the catalog's one; or nil.
func (u *UI) PrimitiveAt(at ast.Node, name string) *Primitive { return u.prim(at, name) }

// Visible returns the primitives a layout written at at may use by their
// short names: the catalog's, the shared ones and its context's own.
func (u *UI) Visible(at ast.Node) []*Primitive {
	ctx := u.ctxOf(at)
	var out []*Primitive
	for _, p := range u.Primitives {
		if p.Decl == nil || p.Decl.Context == "" || p.Decl.Context == ctx {
			out = append(out, p)
		}
	}
	return out
}

// Short is a primitive's name as layouts write it: RideMap for Booking.RideMap.
func (p *Primitive) Short() string { return p.Name[strings.LastIndex(p.Name, ".")+1:] }

// App returns an app by name or nil.
func (u *UI) App(name string) *App { return u.apps[name] }

// Screen returns a screen by name or nil.
func (u *UI) Screen(name string) *Screen { return u.screens[name] }

// Primitive returns a primitive by its full name (Booking.RideMap for a
// bounded context's own) or nil.
func (u *UI) Primitive(name string) *Primitive { return u.prims[name] }

// App is an app: who enters, the base language, platforms, the menu and screens.
type App struct {
	Name      string
	Decl      *types.Decl
	Node      *ast.AppDecl
	Title     string
	Language  string   // the base language of layout strings; en by default
	Platforms []string // web by default
	Auto      bool
	// Module is the dependency module the app comes from (its path); "" for
	// the project's own apps.
	Module string
	Roles  []string      // the roles that enter
	Actors []*types.Decl // the actor types that enter
	// Me is the app's actor type (the identifier for me) or nil.
	Me       *types.Decl
	Defaults []*Default
	Nodes    []*Node   // the root layout
	Screens  []*Screen // the screens that can be reached, in traversal order
	Places   []*Place
	// AutoSource is the layout the automatic UI built (app … auto): reasonr
	// ui eject prints it.
	AutoSource []byte
	// imported are the screens the app reaches through an ACL's import,
	// by the import that led to them first (compiler plan 0066).
	imported map[*Screen]ast.Node
}

// Screen is a screen: parameters, a title, a layout.
type Screen struct {
	Name   string
	Decl   *types.Decl
	Node   *ast.ScreenDecl
	Params []*types.Var
	Title  string
	Nodes  []*Node
	// Apps are the apps from which the screen can be reached.
	Apps []*App
	// Me is the type of me on the screen: the actor of all its apps, or nil.
	Me *types.Decl
	// Import is an ACL's imported screen: another context's screen under
	// a local name, its parameters translated (compiler plan 0066); such a
	// screen has no layout and belongs to no app: a node that names it
	// goes to the screen it imports.
	Import *Import
	// Section is the section the screen is a member of (screen X in
	// Settings(order: 60)), its order there; nil — none.
	Section *Section
	Order   int
	Icon    string
	// Exported: other contexts may import the screen (@exported).
	Exported bool
}

// Import is the screen or the section an ACL imports, with the
// translation of its parameters: by the target's parameter, the local
// parameter whose value it takes or a constant (compiler plan 0066).
type Import struct {
	Screen  *Screen
	Section *Section
	Args    map[string]*ImportArg
}

// ImportArg is a translated parameter: the value of a local parameter as
// is (an identifier or an enum translated 1:1), or a constant.
type ImportArg struct {
	Local string
	Const *Expr
}

// Section is a section of screens (compiler plan 0066): a frame primitive
// its members are put into, its title (read from Reads, when the section
// has a record) and its members by order. An ACL's imported section has
// Import and no members of its own: the members it gets go to the section
// it imports.
type Section struct {
	Name   string
	Decl   *types.Decl
	Node   *ast.SectionDecl
	Params []*types.Var
	Title  string
	Icon   string
	// Frame is the primitive the members go into, its parameters' values.
	Frame       *Primitive
	FrameParams map[string]*PrimValue
	// Reads is the query the title reads, bound to the section's parameters.
	ReadsOwner  *types.Decl
	ReadsMethod *types.Method
	ReadsArgs   []*Arg
	Exported    bool
	Import      *Import
	Members     []*Screen
}

// Real is the section a member goes to: the imported one for an ACL's.
func (s *Section) Real() *Section {
	if s.Import != nil && s.Import.Section != nil {
		return s.Import.Section
	}
	return s
}

// NodeKind is what a layout line turned out to be.
type NodeKind uint8

const (
	NodePrimitive NodeKind = iota // a primitive
	NodePart                      // a part of the parent primitive
	NodeScreen                    // a nested screen or a navigation item
	NodeField                     // a data field or an input
	NodeOn                        // a transition on an event
)

// Role is displaying a value or an input.
type Role uint8

const (
	RoleShow Role = iota
	RoleInput
)

// Node is a resolved layout line.
type Node struct {
	Kind   NodeKind
	AST    ast.UINode
	Screen *Screen // nil for the app root layout
	Parent *Node

	Prim  *Primitive
	Subst map[string]types.Type // the inferred type variables of the primitive
	// Params are the values of the primitive's parameters by name.
	Params map[string]*PrimValue
	// Default: the field's primitive comes from default.
	Default *Default

	Part *Part // NodePart

	// The binding to a method: the type, the command or query, the arguments and the command target.
	Owner  *types.Decl
	Method *types.Method
	Args   []*Arg
	Target *Arg // the command target; nil for queries
	// To is the screen of a binding (Link), an embedding, a navigation item or a transition.
	To     *Screen
	ToArgs []*Arg

	// A field: name, type and role; TextKey is the model text key that labels
	// the field: OrderRow.placedAt or Customer.OrderTaxi.requestedClass.
	Field     string
	FieldType types.Type
	Role      Role
	TextKey   string

	Event *PrimEvent // NodeOn; nil for back
	Back  bool

	Label string
	Cond  *Expr // the visibility condition or nil
	// Auto lists the parts and children the automatic UI fills: part names,
	// "children" for children.
	Auto []string
	// Key is the node key in texts without a screen: Order.Edit, Table#2, status.
	Key string
	// Section is the section of a frame node (Frame: the primitive its
	// member's lines go into) or of a menu item that opens it (compiler
	// plan 0066); Members are the links to its members, their parameters
	// from the scope.
	Section *Section
	Frame   bool
	Members []*MemberLink

	Children []*Node

	s subst // the inferred type variables
}

// Bound reports whether the node is bound to a command or a query: such a
// node is a place. A section's frame reads its title's query, but it is
// not a place: it is on every member.
func (n *Node) Bound() bool { return n.Method != nil && !n.Frame }

// MemberLink is a link to a member of a section: its screen and its
// parameters' values.
type MemberLink struct {
	Screen *Screen
	Args   []*Arg
}

// SourceKind is where the value of an argument, a target or a screen parameter comes from.
type SourceKind uint8

const (
	SrcExpr      SourceKind = iota // an expression in the binding
	SrcParam                       // a screen parameter
	SrcMe                          // me
	SrcNew                         // new: a new identifier
	SrcData                        // a field of the primitive's query data
	SrcRow                         // a field of a table or list row
	SrcForm                        // a value of the command form
	SrcEvent                       // the event data
	SrcProvided                    // a value the primitive passes (text for search)
	SrcPrimitive                   // the primitive fills it: PageRequest
	SrcInput                       // an input: a query filter or a form field
)

var sourceNames = [...]string{
	SrcExpr: "expression", SrcParam: "screen parameter", SrcMe: "me", SrcNew: "new", SrcData: "data",
	SrcRow: "row", SrcForm: "form", SrcEvent: "event", SrcProvided: "primitive value",
	SrcPrimitive: "primitive", SrcInput: "input",
}

func (k SourceKind) String() string { return sourceNames[k] }

// Fixed reports whether the value is fixed: it is not in the form (RFC §22.4).
func (k SourceKind) Fixed() bool {
	switch k {
	case SrcExpr, SrcParam, SrcMe, SrcNew, SrcProvided, SrcPrimitive:
		return true
	}
	return false
}

// Arg is a method argument or a screen parameter and its source.
type Arg struct {
	Name   string
	Type   types.Type
	Source SourceKind
	From   *Node    // the data, row or form node; nil for the rest
	Field  string   // the name of the value in the source
	Expr   ast.Expr // as written in the binding: SrcExpr, SrcNew, an explicit name
	Code   *Expr    // SrcExpr: the expression the server evaluates
	// Input: the user enters the value: SrcInput, or a command argument from
	// data, a row, a form or an event, and then Source gives the initial
	// input value (RFC §22.4, item 3).
	Input bool
	// Default: the input has the parameter's default value.
	Default bool
	// Param is the method or screen parameter; nil for a command target.
	Param *types.Var
}

// Expr is a layout expression the server evaluates (RFC §22,
// decision 4): an if condition, an expression in an argument or a primitive
// parameter. Uses are the scope values it reads, in order of first
// occurrence: these are the parameters of its bytecode function (Vars). A
// constant needs no function: its value is Const.
type Expr struct {
	X       ast.Expr
	Type    types.Type
	Uses    []*Arg
	Vars    []*types.Var
	Const   constant.Value
	IsConst bool
	// Func is the name of the bytecode function: ui.<screen or app>:<node key>.<what>.
	Func string
}

// Place is a place: a layout node bound to a command or a query (RFC
// §22.10): Admin.AdminOrder:Order.Edit, the second such node is #2.
type Place struct {
	Name   string
	App    *App
	Screen *Screen // nil for the app root
	Node   *Node
	// Param is a command parameter the node's primitive calls (compiler
	// plan 0067): the place is the control that calls it, Node.param.
	Param *PrimValue
}

// Method is the place's type and method: the node's binding, or the
// command its primitive calls.
func (p *Place) Method() (*types.Decl, *types.Method) {
	if p.Param != nil {
		return p.Param.Owner, p.Param.Method
	}
	return p.Node.Owner, p.Node.Method
}

// Methods are the commands and queries the UI binds to: layout nodes, query
// parameters of primitives and default.
func (u *UI) Methods() []*types.Method {
	seen := map[*types.Method]bool{}
	var out []*types.Method
	add := func(m *types.Method) {
		if m != nil && !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	params := func(vals map[string]*PrimValue) {
		for _, v := range vals {
			add(v.Method)
		}
	}
	var walk func([]*Node)
	walk = func(nodes []*Node) {
		for _, n := range nodes {
			add(n.Method)
			params(n.Params)
			walk(n.Children)
		}
	}
	for _, a := range u.Apps {
		walk(a.Nodes)
		for _, d := range a.Defaults {
			params(d.Params)
		}
	}
	for _, s := range u.Screens {
		walk(s.Nodes)
	}
	for _, d := range u.Defaults {
		params(d.Params)
	}
	return out
}

// LineName is a name that can be written as a field line under a node.
type LineName struct {
	Name string
	Type types.Type
}

// LineNames is what lowercase lines under a node mean: value fields, query
// filters or command inputs (RFC §22.7).
func (n *Node) LineNames() []LineName {
	pt, owner := (*Part)(nil), n
	switch {
	case n.Kind == NodePart:
		pt, owner = n.Part, n.Parent
	case n.Prim != nil:
		pt = n.Prim.Children
	}
	if pt == nil || owner == nil {
		return nil
	}
	var out []LineName
	switch pt.Binds {
	case PartType:
		if v := n.LineValue(); v != nil {
			for _, f := range v.Decl.Fields {
				out = append(out, LineName{Name: f.Name, Type: f.Type})
			}
		}
	case PartParams, PartInputs:
		for _, a := range owner.allArgs() {
			if a.Input {
				out = append(out, LineName{Name: a.Name, Type: a.Type})
			}
		}
	}
	return out
}

// LineValue is the value whose fields lowercase lines under a node name: a
// table's row, a card's data; nil when the lines name something else.
func (n *Node) LineValue() *types.Value {
	pt, owner := (*Part)(nil), n
	switch {
	case n.Kind == NodePart:
		pt, owner = n.Part, n.Parent
	case n.Prim != nil:
		pt = n.Prim.Children
	}
	if pt == nil || owner == nil || pt.Binds != PartType {
		return nil
	}
	v, _ := apply(pt.Type, owner.subst()).(*types.Value)
	return v
}
