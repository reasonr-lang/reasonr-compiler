// Package sema collects the symbols of a model and resolves names
// (RFC §28):
//
//  1. global names: declaring types, roles, migrations, tests (E0101);
//  2. the members of each type by namespace (E0102);
//  3. the types of fields, parameters and results, identifiers (E0107–E0111);
//  4. the names of parameters and variables: they do not match fields, do
//     not repeat, do not shadow, do not take built-in names (E0103, E0104, E0108);
//  5. name style (E0106);
//  6. access lists (E06xx).
//
// Names in expressions are resolved together with type checking (stage 6).
package sema

import (
	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/constant"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/module"
	"github.com/reasonr-lang/reasonr-compiler/internal/source"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

// Info is the result of the analysis: the model symbols and the resolved names.
type Info struct {
	// SensitiveResults are, by query, the fields of the values its answer
	// builds that carry sensitive data — Type.field — whatever the value
	// type marks (plan 0054): the engine's egress guard masks them. The
	// personal data analysis (check.PII) fills it.
	SensitiveResults map[ast.Node][]string
	// FreeTextResults are, by query, the fields its answer's values take
	// from @freetext fields or parameters: the guard scans them.
	FreeTextResults map[ast.Node][]string
	// Decls are the declaring types by name; DeclList is in declaration order.
	Decls    map[string]*types.Decl
	DeclList []*types.Decl
	short    declIndex // DeclList by short name (index.go)
	// Roles are the project roles by name: roles are shared by all bounded contexts.
	Roles map[string]*ast.RoleDecl
	// RoleTo are the recipients to: role(r) of notifications (plan 0027):
	// the expression → the role.
	RoleTo map[ast.Expr]string
	// TextMatches are the conditions index.matches(term) of searches (plan 0026).
	TextMatches map[*ast.CallExpr]*types.Index
	// Sorts are the searches whose order a parameter chooses (plan 0026).
	Sorts map[*ast.SearchExpr]*SortChoice
	// AggSearches are the aggregate searches (plan 0047) and AggCalls their
	// aggregates.
	AggSearches map[*ast.SearchExpr]*AggSearch
	AggCalls    map[*ast.CallExpr]*AggCall
	// CallerZone are the query parameters whose default is callerZone, the
	// zone of the caller's app (plan 0047).
	CallerZone map[*types.Var]bool
	// Rollups are the rollups by full name (plan 0047).
	Rollups map[string]*Rollup
	// RoleNames are the role names.
	RoleNames map[*ast.RoleDecl]string
	// Features are the feature flags by full name ("Ordering.tips"; "tips"
	// in a flat module); FeatureNames are the full names of the declarations.
	Features     map[string]*ast.FeatureDecl
	FeatureNames map[*ast.FeatureDecl]string
	// TestFeatures are the flags a test turns on with a feature line: full names.
	TestFeatures map[*ast.TestDecl][]string
	// PerfMethods are the methods of stats.of(Type.method) in then of
	// performance tests: full names.
	PerfMethods map[*ast.CallExpr]string
	// On are the ACL reactions to events of the source bounded context (on
	// Ordering.Order.placed): the entity and the event.
	On map[*ast.OnDecl]*OnEvent
	// Match is the if chain each match statement is checked and lowered as (plan 0031).
	Match map[*ast.MatchStmt]*ast.IfStmt
	// ACLs are the anti-corruption layers in declaration order.
	ACLs []*ACL
	// TypeExprs are the resolved type expressions.
	TypeExprs map[ast.TypeExpr]types.Type
	// Types are the types of expressions in bodies.
	Types map[ast.Expr]types.Type
	// Uses are what names in expressions refer to.
	Uses map[*ast.Ident]*Object
	// Calls are the resolved calls.
	Calls map[*ast.CallExpr]*Call
	// UI is the UI: apps, screens, primitives, texts (RFC §22).
	UI *UI
	// TestAs is on whose behalf a call in a test is made.
	TestAs map[*ast.TestCall]Access
	// Added are the parameters an extension's additions give the base's
	// methods (plan 0068), by declaration.
	Added map[ast.Node]bool
	// TestQueries are a test's queries in expressions with their caller:
	// let rows = Ride.Days().as(admin) is the step Ride.Days() as admin.
	TestQueries map[*ast.CallExpr]*ast.TestCall
	// Then is what then checks refer to: an error, a notification, an external system request.
	Then map[ast.ThenItem]*types.Method
	// Access holds the resolved access list elements.
	Access map[*ast.Ident]Access
	// Owner is the declaration a member belongs to.
	Owner map[ast.Member]*types.Decl
	// Defaults are the default values: fields of entities, projections and
	// value objects (explicit or the type's value), parameters with "= value".
	Defaults map[*types.Var]constant.Value
	// TypeRefs are the declaring types of searches [Type] and all Type.
	TypeRefs map[ast.Expr]*types.Decl
	// Names are the Permission and Scope literals (plan 0029): the
	// expression → the full name it stands for, a string at run time.
	Names map[ast.Expr]string
	// Permissions are the model's permissions by full path, sorted; groups
	// are the permissions(…) declarations.
	Permissions      []string
	PermissionGroups []*PermissionGroup

	scope *checker // name lookup by namespace (Resolve, Namespace)
	// Impls are request implementations in fakes: the declared system request.
	Impls map[*ast.RequestDecl]*types.Method
	// Streams are the external systems' streams (plan 0065): the query
	// whose access admits a subscriber.
	Streams map[*ast.RequestDecl]*Stream
}

// Stream is an external system's stream: its key's type and the query of
// that type a subscriber must be allowed to call with the key.
type Stream struct {
	Key   *types.Decl // the type whose id is the key
	Reads *types.Decl
	Query *types.Method
}

// OnEvent is the event of an ACL reaction: the source entity and its event.
type OnEvent struct {
	Model *types.Decl
	Event *types.Method
}

// AccessKind is what an access list element turned out to be.
type AccessKind uint8

const (
	AccessSelf AccessKind = iota
	AccessField
	AccessActor
	AccessRole
)

// Access is a resolved access list element.
type Access struct {
	Kind  AccessKind
	Field *types.Var    // AccessField
	Actor *types.Decl   // AccessActor
	Role  *ast.RoleDecl // AccessRole
}

type checker struct {
	parent   *checker          // the checker a fork checks bodies for (parallel.go); nil — none
	natives  []*ast.NativeDecl // the native declarations (nativeType); nil — not gathered yet
	prog     *module.Program
	info     *Info
	bag      diag.Bag
	files    []*source.File
	orphans  map[ast.Member]*types.Method // repeated methods that did not go into the type
	std      map[ast.Node]bool            // declarations of the standard UI catalog
	stdPrims []*types.Decl                // catalog primitives: they are not in Decls
	fixtures map[string]*Object           // shared test lets
	// Default values of value objects: the computation state and the value.
	defaults      map[*types.Decl]int
	defaultValues map[*types.Decl]constant.Struct
	evaluating    map[*types.Var]bool // fields whose value is being computed now
	// Namespaces (scope.go): files with bounded contexts, bounded contexts,
	// ACLs and the places E1407 was already reported for.
	ctxFiles []ctxFile
	contexts map[string]bool
	aclDecls []*ast.ACLDecl
	reported map[source.Pos]bool
	// Declaration indexes (index.go).
	methods methodIndex
	aggs    aggIndex
}

// Check analyzes an effective model.
func Check(p *module.Program) (*Info, []*diag.Diagnostic) {
	c := &checker{info: &Info{
		Decls:        map[string]*types.Decl{},
		Roles:        map[string]*ast.RoleDecl{},
		RoleNames:    map[*ast.RoleDecl]string{},
		Features:     map[string]*ast.FeatureDecl{},
		FeatureNames: map[*ast.FeatureDecl]string{},
		TestFeatures: map[*ast.TestDecl][]string{},
		On:           map[*ast.OnDecl]*OnEvent{},
		Match:        map[*ast.MatchStmt]*ast.IfStmt{},
		PerfMethods:  map[*ast.CallExpr]string{},
		TypeExprs:    map[ast.TypeExpr]types.Type{},
		Types:        map[ast.Expr]types.Type{},
		Uses:         map[*ast.Ident]*Object{},
		Calls:        map[*ast.CallExpr]*Call{},
		TestAs:       map[*ast.TestCall]Access{},
		TestQueries:  map[*ast.CallExpr]*ast.TestCall{},
		Then:         map[ast.ThenItem]*types.Method{},
		Access:       map[*ast.Ident]Access{},
		Owner:        map[ast.Member]*types.Decl{},
		Defaults:     map[*types.Var]constant.Value{},
		CallerZone:   map[*types.Var]bool{},
		Impls:        map[*ast.RequestDecl]*types.Method{},
		Streams:      map[*ast.RequestDecl]*Stream{},
		TypeRefs:     map[ast.Expr]*types.Decl{},
		Names:        map[ast.Expr]string{},
	}}
	c.prog = p
	c.info.Added = p.AddedParams
	c.orphans = map[ast.Member]*types.Method{}
	c.std = map[ast.Node]bool{}
	for _, d := range p.Std {
		c.std[d] = true
	}
	for _, f := range p.Files {
		c.files = append(c.files, f.Src)
	}
	c.initScope()
	c.info.scope = c
	c.collectStd(p.Std)
	c.collectGlobals(p.Decls)
	for _, d := range c.info.DeclList {
		c.resolveID(d)
	}
	for _, d := range c.info.DeclList {
		c.collectMembers(d)
	}
	c.checkInnerIDs()
	c.checkLocals(p.Decls)
	for _, d := range c.info.DeclList {
		c.resolveAccess(d)
	}
	c.checkACLs()
	c.systemAnswers()
	c.configurables()
	c.textIndexes()
	c.permissions()
	c.checkGroups()
	c.checkRollups(p.Decls)
	c.checkBodies(p.Decls)
	c.checkUI()
	c.checkFeatureTests()
	list := c.bag.List()
	diag.Sort(list)
	return c.info, list
}

func rangeOf(n ast.Node) source.Range { return source.Range{Start: n.Pos(), End: n.End()} }

var (
	noteDeclared = "declared here"
	noteStd      = "declared in the standard UI catalog"
	textUpper    = "an uppercase"
	textLower    = "a lowercase"
)

// collectGlobals collects declaring types and roles; it checks that the
// names of migrations and tests do not repeat.
func (c *checker) collectGlobals(decls []ast.Decl) {
	first := map[string]*ast.Ident{} // global name → first declaration
	var inner []*types.Decl          // inner entities of aggregates
	migrations := map[string]*ast.Ident{}
	tests := map[string]*ast.BasicLit{}
	for _, d := range withImports(decls) {
		switch d := d.(type) {
		case *ast.MigrationDecl:
			if prev := migrations[d.Name.Name]; prev != nil {
				c.bag.Add(diag.E0101, rangeOf(d.Name), d.Name.Name, "migration names must be unique").
					Note(rangeOf(prev), noteDeclared)
				continue
			}
			migrations[d.Name.Name] = d.Name
			continue
		case *ast.TestDecl:
			if prev := tests[d.Name.Value]; prev != nil {
				c.bag.Add(diag.E0101, rangeOf(d.Name), d.Name.Value, "test names must be unique").
					Note(rangeOf(prev), noteDeclared)
				continue
			}
			tests[d.Name.Value] = d.Name
			continue
		}
		if f, ok := d.(*ast.FeatureDecl); ok {
			c.collectFeature(f)
			continue
		}
		if g, ok := d.(*ast.PermissionsDecl); ok {
			c.collectGroup(g)
			continue
		}
		if r, ok := d.(*ast.RoleDecl); ok {
			c.lowerName(r.Name, kindRole)
			full := r.Name.Name
			if prev, dup := c.info.Roles[full]; dup {
				c.bag.Add(diag.E0101, rangeOf(r.Name), r.Name.Name, "roles of a project must be unique").
					Note(rangeOf(prev.Name), noteDeclared)
				continue
			}
			c.info.Roles[full] = r
			c.info.RoleNames[r] = full
			continue
		}
		kind, name, ok := declKind(d)
		if !ok {
			continue
		}
		c.upperName(name, kindDecl[kind])
		ctx := c.ctxOf(d)
		full := qualify(ctx, name.Name)
		if e, ok := d.(*ast.EntityDecl); ok && e.Owner != nil {
			full = qualify(ctx, e.Owner.Name+"."+name.Name)
		} else if ok && !e.IsAggregate && !e.IsActor {
			c.topEntity(e)
		}
		if prev := first[full]; prev != nil {
			c.bag.Add(diag.E0101, rangeOf(name), name.Name,
				"names of entities, projections, values, enums, external systems, apps, screens and primitives must be unique").
				Note(rangeOf(prev), noteDeclared)
			continue
		}
		if kind.IsUI() {
			if std := c.stdPrim(name.Name); std != nil {
				c.bag.Add(diag.E0101, rangeOf(name), name.Name,
					"names of the standard UI catalog cannot be redeclared").
					Note(rangeOf(std.Node.(*ast.PrimitiveDecl).Name), noteStd)
				continue
			}
		}
		first[full] = name
		td := &types.Decl{Kind: kind, Name: full, Short: name.Name, Context: ctx, Node: d}
		c.info.Decls[full] = td
		c.info.DeclList = append(c.info.DeclList, td)
		if e, ok := d.(*ast.EntityDecl); ok && e.Owner != nil {
			inner = append(inner, td)
		}
	}
	c.linkInner(inner)
	c.checkNamespaces()
}

// collectStd collects the primitives of the standard catalog. They are not
// in the model's global namespace: a model type may be named like a catalog
// primitive (value Row), since a type and a primitive are written in
// different places; a screen, an app and an own primitive may not.
func (c *checker) collectStd(decls []ast.Decl) {
	for _, d := range decls {
		if n, ok := d.(*ast.PrimitiveDecl); ok {
			c.stdPrims = append(c.stdPrims, &types.Decl{Kind: types.PrimitiveDecl, Name: n.Name.Name, Node: n})
		}
	}
}

func (c *checker) stdPrim(name string) *types.Decl {
	for _, d := range c.stdPrims {
		if d.Name == name {
			return d
		}
	}
	return nil
}

// declKind returns the kind and the name of a declaring type.
func declKind(d ast.Decl) (types.DeclKind, *ast.Ident, bool) {
	switch d := d.(type) {
	case *ast.EntityDecl:
		if d.IsActor {
			return types.ActorDecl, d.Name, true
		}
		return types.EntityDecl, d.Name, true
	case *ast.ProjectionDecl:
		return types.ProjectionDecl, d.Name, true
	case *ast.ValueDecl:
		return types.ValueDecl, d.Name, true
	case *ast.EnumDecl:
		return types.EnumDecl, d.Name, true
	case *ast.ExternalDecl:
		return types.ExternalDecl, d.Name, true
	case *ast.AppDecl:
		return types.AppDecl, d.Name, true
	case *ast.ScreenDecl:
		return types.ScreenDecl, d.Name, true
	case *ast.PrimitiveDecl:
		return types.PrimitiveDecl, d.Name, true
	case *ast.SectionDecl:
		return types.SectionDecl, d.Name, true
	}
	return 0, nil, false
}

// Kind names for name style messages.
var (
	kindDecl = map[types.DeclKind]string{
		types.EntityDecl:     "Entity name",
		types.ActorDecl:      "Actor name",
		types.ProjectionDecl: "Projection name",
		types.ValueDecl:      "Value type name",
		types.EnumDecl:       "Enum name",
		types.ExternalDecl:   "External system name",
		types.AppDecl:        "App name",
		types.ScreenDecl:     "Screen name",
		types.PrimitiveDecl:  "Primitive name",
		types.SectionDecl:    "Section name",
	}
	kindRole      = "Role name"
	kindFeature   = "Flag name"
	kindField     = "Field name"
	kindParam     = "Parameter name"
	kindVar       = "Variable name"
	kindIndex     = "Index name"
	kindEvent     = "Event name"
	kindNotif     = "Notification name"
	kindError     = "Error name"
	kindRule      = "Rule name"
	kindMethod    = "Method name"
	kindRequest   = "External request name"
	kindEnumValue = "Enum value"
	kindTypeVar   = "Type variable"
	kindPart      = "Part name"
)

func (c *checker) upperName(id *ast.Ident, kind string) {
	if id.Name != "" && !types.IsUpper(id.Name) {
		c.bag.Add(diag.E0106, rangeOf(id), kind, id.Name, textUpper)
	}
}

func (c *checker) lowerName(id *ast.Ident, kind string) {
	if id.Name != "" && types.IsUpper(id.Name) {
		c.bag.Add(diag.E0106, rangeOf(id), kind, id.Name, textLower)
	}
}

// withImports are the declarations and the screens and sections ACLs import
// (compiler plan 0066): an imported one is a declaration of the ACL's own
// context, by its local name.
func withImports(decls []ast.Decl) []ast.Decl {
	out := decls
	for _, d := range decls {
		a, ok := d.(*ast.ACLDecl)
		if !ok {
			continue
		}
		for _, m := range a.Members {
			switch m := m.(type) {
			case *ast.ScreenDecl:
				out = append(out[:len(out):len(out)], m)
			case *ast.SectionDecl:
				out = append(out[:len(out):len(out)], m)
			}
		}
	}
	return out
}
