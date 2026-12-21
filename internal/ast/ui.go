package ast

import "github.com/reasonr-lang/reasonr-compiler/internal/source"

// AppDecl is an app (RFC §22.2): app(access) Name "Title" [auto], followed
// by language, platforms, default and the root layout (usually a menu).
type AppDecl struct {
	AnnPos  source.Pos // the first annotation above it, or NoPos
	Doc     *CommentGroup
	App     source.Pos
	Access  *AccessList
	Name    *Ident
	Title   *BasicLit  // or nil
	AutoPos source.Pos // NoPos when the layout is written
	Items   []AppItem
	EndPos  source.Pos
}

// IsAuto reports whether the app's UI is built automatically.
func (d *AppDecl) IsAuto() bool { return d.AutoPos.IsValid() }

// AppItem is a line of an app: language, platforms, default or a layout node.
type AppItem interface {
	Node
	appItemNode()
}

// LanguageItem is language en: the base language of the app's layout strings.
type LanguageItem struct {
	Language source.Pos
	Name     *Ident
}

// PlatformsItem — platforms web, mobile.
type PlatformsItem struct {
	Platforms source.Pos
	Names     []*Ident
}

// DefaultDecl is the default primitive for a type: default Type
// Primitive(parameters). It stands at the top level (the whole module) or
// in an app. The type may be a constraint — id, enum, value, set<enum>:
// that is a NamedType with that name.
type DefaultDecl struct {
	Doc     *CommentGroup
	Default source.Pos
	Type    TypeExpr
	Prim    *Ident
	Args    *ArgList   // or nil
	Rparen  source.Pos // the ")" of default(Type, Primitive(…)); NoPos in v0.2
}

// ScreenDecl is a screen (RFC §22.3): screen Name(parameters) "Title" and a layout.
type ScreenDecl struct {
	AnnPos source.Pos // the first annotation above it, or NoPos
	Doc    *CommentGroup
	Screen source.Pos
	Name   *Ident
	Params *ParamList // or nil
	Title  *BasicLit  // or nil
	// Template is the page template the screen is made by (compiler plan
	// 0060): screen Rides = ListPage(Ride.Board, card: RidePage); its Nodes
	// are then the slots it fills (SlotNode). nil — the screen's own layout.
	Template *PrimNode
	Nodes    []UINode
	EndPos   source.Pos
}

// PatternDecl is a pattern or a page template (compiler plan 0060): a named
// layout with parameters, expanded where it is used — a pattern as a
// layout line, a template as a whole screen with slots.
//
//	pattern SearchList(find query, open screen)
//	  Section
//	    Table(find, onOpen: open)
type PatternDecl struct {
	Doc      *CommentGroup
	Keyword  source.Pos
	Template bool // template, else pattern
	Name     *Ident
	Params   *ParamList // or nil; each parameter's type is its kind: query, command, screen, field, text or value
	Nodes    []UINode
	EndPos   source.Pos
}

// TourDecl is a tour of an app (compiler plan 0059): steps anchored to
// its screens' nodes that guide a person through the product.
//
//	@title("Your first dispatch")
//	tour FirstDispatch(dispatcher) in Dispatch
//	  when first visit
//	  step Rides "Rides waiting for a car, the oldest first"
//	  step RidePage at Ride.Assign do "Assign a car"
//	    then "The driver got the offer"
type TourDecl struct {
	AnnPos source.Pos // the first annotation above it, or NoPos
	Doc    *CommentGroup
	Tour   source.Pos
	Access *AccessList // the roles or actors it is for
	Name   *Ident
	InPos  source.Pos
	App    *Ident
	Title  *BasicLit // @title, or nil
	// When starts it: first visit, feature <flag>; NoPos — only by hand.
	WhenPos source.Pos
	First   bool      // when first visit
	Feature *Ident    // when feature <flag>, or nil
	Demo    *BasicLit // @demo("…"): the demo scenario a training tenant starts from, or nil
	Steps   []*TourStep
	EndPos  source.Pos
}

// TourStep is step <Screen> [at <method or field>] [label: "…"] [do] "text"
// [then "text"].
type TourStep struct {
	Step   source.Pos
	Screen *Ident
	AtPos  source.Pos
	At     Expr      // Type.Method or a field, or nil: the screen as a whole
	Label  *BasicLit // which of the nodes, when several match; or nil
	DoPos  source.Pos
	Text   *BasicLit
	Then   *BasicLit // or nil
	EndPos source.Pos
}

// Do reports whether the step waits for the person to act.
func (s *TourStep) Do() bool { return s.DoPos.IsValid() }

func (d *TourDecl) Pos() source.Pos { return annStart(d.AnnPos, d.Tour) }
func (d *TourDecl) End() source.Pos { return d.EndPos }
func (s *TourStep) Pos() source.Pos { return s.Step }
func (s *TourStep) End() source.Pos { return s.EndPos }
func (*TourDecl) declNode()         {}

// SlotNode is a template's slot (slot Actions) with the lines it has by
// default, or a screen's lines for a slot of its template.
type SlotNode struct {
	Slot     source.Pos
	Name     *Ident
	Children []UINode
	EndPos   source.Pos
}

// UINode is a layout line: a primitive, a part or a screen (PrimNode), a
// field (FieldNode), a transition (OnNode).
type UINode interface {
	Node
	uiNode()
}

// PrimNode is a layout line starting with a capital letter: a primitive
// with parameters and a binding, a part of a primitive, or a screen
// (embedding, a navigation item). The check decides which: names are
// globally unique.
type PrimNode struct {
	Hint     *BasicLit // @hint("…") above the line (compiler plan 0059), or nil
	Name     *Ident
	Args     *ArgList // primitive parameters or screen arguments; nil
	Binding  *Binding // or nil
	Label    *BasicLit
	IfPos    source.Pos
	Cond     Expr // or nil
	Children []UINode
	Rparen   source.Pos // ")" of the properties, or NoPos
	EndPos   source.Pos
}

// Binding is a primitive binding: Type.Method(arguments),
// [target].Command(arguments) or Screen(arguments).
type Binding struct {
	Target *BracketExpr // [target] or nil
	Type   *Ident       // the method's type or the screen; nil when Target is set
	Dot    source.Pos   // NoPos for a screen
	Method *Ident       // nil for a screen
	Args   *ArgList     // or nil
}

// IsScreen reports whether the primitive is bound to a screen.
func (b *Binding) IsScreen() bool { return b.Method == nil }

// FieldNode is a layout line starting with a lowercase letter: a data field
// or a parameter input; the primitive is optional.
type FieldNode struct {
	Hint     *BasicLit // @hint("…") above the line (compiler plan 0059), or nil
	Name     *Ident
	Prim     *Ident   // or nil for the type's default primitive
	PrimArgs *ArgList // or nil
	Label    *BasicLit
	IfPos    source.Pos
	Cond     Expr // or nil
	Children []UINode
	Rparen   source.Pos // ")" of the properties, or NoPos
	EndPos   source.Pos
}

// OnNode is a transition on a primitive event: on event Screen(arguments)
// or on event back.
type OnNode struct {
	On      source.Pos
	Event   *Ident
	Screen  *Ident     // nil — back
	Args    *ArgList   // or nil
	BackPos source.Pos // NoPos when the transition goes to a screen
}

// IsBack reports whether the transition returns to the previous screen.
func (n *OnNode) IsBack() bool { return n.Screen == nil }

// BadNode is a layout or app line that could not be parsed.
type BadNode struct {
	From, To source.Pos
}

func (d *AppDecl) Pos() source.Pos       { return annStart(d.AnnPos, d.App) }
func (d *AppDecl) End() source.Pos       { return d.EndPos }
func (d *DefaultDecl) Pos() source.Pos   { return d.Default }
func (d *ScreenDecl) Pos() source.Pos    { return annStart(d.AnnPos, d.Screen) }
func (d *ScreenDecl) End() source.Pos    { return d.EndPos }
func (i *LanguageItem) Pos() source.Pos  { return i.Language }
func (i *LanguageItem) End() source.Pos  { return i.Name.End() }
func (i *PlatformsItem) Pos() source.Pos { return i.Platforms }
func (i *PlatformsItem) End() source.Pos {
	if len(i.Names) == 0 {
		return i.Platforms + source.Pos(len("platforms"))
	}
	return i.Names[len(i.Names)-1].End()
}
func (d *DefaultDecl) End() source.Pos {
	if d.Rparen.IsValid() {
		return d.Rparen + 1
	}
	switch {
	case d.Args != nil:
		return d.Args.End()
	case d.Prim != nil:
		return d.Prim.End()
	}
	return d.Type.End()
}

func (n *PrimNode) Pos() source.Pos  { return n.Name.Pos() }
func (n *PrimNode) End() source.Pos  { return n.EndPos }
func (n *FieldNode) Pos() source.Pos { return n.Name.Pos() }
func (n *FieldNode) End() source.Pos { return n.EndPos }
func (n *OnNode) Pos() source.Pos    { return n.On }
func (n *OnNode) End() source.Pos {
	switch {
	case n.Args != nil:
		return n.Args.End()
	case n.Screen != nil:
		return n.Screen.End()
	case n.BackPos.IsValid():
		return n.BackPos + source.Pos(len("back"))
	}
	return n.Event.End()
}
func (n *BadNode) Pos() source.Pos { return n.From }
func (n *BadNode) End() source.Pos { return n.To }

func (b *Binding) Pos() source.Pos {
	if b.Target != nil {
		return b.Target.Pos()
	}
	return b.Type.Pos()
}
func (b *Binding) End() source.Pos {
	switch {
	case b.Args != nil:
		return b.Args.End()
	case b.Method != nil:
		return b.Method.End()
	}
	return b.Type.End()
}

func (*AppDecl) declNode()     {}
func (*DefaultDecl) declNode() {}
func (*ScreenDecl) declNode()  {}
func (*PatternDecl) declNode() {}

func (d *PatternDecl) Pos() source.Pos { return d.Keyword }
func (d *PatternDecl) End() source.Pos { return d.EndPos }
func (n *SlotNode) Pos() source.Pos    { return n.Slot }
func (n *SlotNode) End() source.Pos    { return n.EndPos }

func (*LanguageItem) appItemNode()  {}
func (*PlatformsItem) appItemNode() {}
func (*DefaultDecl) appItemNode()   {}
func (*PrimNode) appItemNode()      {}
func (*FieldNode) appItemNode()     {}
func (*OnNode) appItemNode()        {}
func (*BadNode) appItemNode()       {}

func (*PrimNode) uiNode()  {}
func (*FieldNode) uiNode() {}
func (*OnNode) uiNode()    {}
func (*BadNode) uiNode()   {}
func (*SlotNode) uiNode()  {}
