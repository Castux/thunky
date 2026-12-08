package syntax

import "github.com/Castux/thunky/v2/internal/source"

// The AST is the parser's output and nothing more: it is a faithful, immutable
// picture of the source. No pass writes resolution, slot, type or capture
// information back onto it — resolution facts live in Resolution (resolve.go),
// types in the checker's own tables (internal/types), and slots in the Core IR
// (internal/core). Keeping the AST pure means each pass has a single clear input
// and output, and the tree can be traversed or printed without wondering which
// fields some earlier pass has filled in.
//
// The one exception is structural: a Ctor points back at the TypeDecl that
// declares it (Ctor.Type), set by the parser when it builds both.

type Program struct {
	Imports []*Name
	Body    Expression

	Start, End source.SourcePos
}

// Decls is the content of a binding list (a `let` or a `module`): value
// bindings, signatures, and type and alias declarations, each kept in source
// order within its kind.
type Decls struct {
	Bindings   []*Binding
	Signatures []*Signature
	Types      []*TypeDecl
	Aliases    []*AliasDecl
}

// A Module is `module decls`, optionally followed by `where decls`, its
// internal declarations. Decls is its interface: what an import sees.
// Internal is visible only to the module. Both lists are one scope: every declaration sees every other. An
// internal type or alias that the public declarations name is exported by
// name only (abstract: its constructors stay internal).
type Module struct {
	Name     string
	Imports  []*Name
	Internal Decls
	Decls

	Start, End source.SourcePos
}

// AllBindings returns the module's bindings, internal ones first.
func (m *Module) AllBindings() []*Binding {
	return append(append([]*Binding(nil), m.Internal.Bindings...), m.Bindings...)
}

// AllTypes returns the module's type declarations, internal ones first.
func (m *Module) AllTypes() []*TypeDecl {
	return append(append([]*TypeDecl(nil), m.Internal.Types...), m.Types...)
}

// AllAliases returns the module's aliases, internal ones first.
func (m *Module) AllAliases() []*AliasDecl {
	return append(append([]*AliasDecl(nil), m.Internal.Aliases...), m.Aliases...)
}

// ExportedTypes returns the type and alias names an import of the module sees:
// the public ones, and the internal ones the public declarations name, which
// are exported abstract. Constructors are only those of the public types.
func (m *Module) ExportedTypes() map[string]Node {
	out := make(map[string]Node)
	for _, t := range m.Types {
		out[t.Name.Value] = t
	}
	for _, a := range m.Aliases {
		out[a.Name.Value] = a
	}
	private := make(map[string]Node)
	for _, t := range m.Internal.Types {
		private[t.Name.Value] = t
	}
	for _, a := range m.Internal.Aliases {
		private[a.Name.Value] = a
	}
	if len(private) == 0 {
		return out
	}
	for _, list := range [][]Node{nodes(m.Types), nodes(m.Aliases), nodes(m.Signatures)} {
		for _, n := range list {
			Traverse(n, func(x Node) {
				if t, ok := x.(*TName); ok && t.Module == "" && out[t.Name] == nil && private[t.Name] != nil {
					out[t.Name] = private[t.Name]
				}
			}, nil)
		}
	}
	return out
}

func nodes[T Node](xs []T) []Node {
	out := make([]Node, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}

type Binding struct {
	Name       *Name
	Expression Expression

	End source.SourcePos
}

// A Signature is `name : Type`, an entry of its own in a binding list.
type Signature struct {
	Name *Name
	Type TypeExpr

	End source.SourcePos
}

// A TypeDecl is `type Name a b = C1 … | C2 …`: a nominal algebraic type.
type TypeDecl struct {
	Name   *Upper
	Params []*Name
	Ctors  []*Ctor

	Start source.SourcePos
}

// A Ctor is one constructor of a TypeDecl: its name and positional field types.
// Index is its position in Type.Ctors (its run-time tag).
type Ctor struct {
	Name   *Upper
	Fields []TypeExpr
	Type   *TypeDecl
	Index  int

	End source.SourcePos
}

// An AliasDecl is `alias Name a b = Type`: a synonym, expanded wherever used.
type AliasDecl struct {
	Name   *Upper
	Params []*Name
	Type   TypeExpr

	Start, End source.SourcePos
}

// --- Type expressions ---

type TypeExpr interface {
	Node
	isType()
}

func (TName) isType()  {}
func (TVar) isType()   {}
func (TApp) isType()   {}
func (TFun) isType()   {}
func (TTuple) isType() {}
func (THole) isType()  {}

// TName is a type constructor or alias reference, possibly qualified
// (`module.Name`).
type TName struct {
	Module string
	Name   string

	Start, End source.SourcePos
}

// TVar is a type variable: any lowercase name in a type.
type TVar struct {
	Name string
	Pos  source.SourcePos
}

// TApp is a named type applied to arguments: `List Number`, `Maybe a`.
type TApp struct {
	Head *TName
	Args []TypeExpr

	End source.SourcePos
}

// TFun is a function type A -> B.
type TFun struct {
	From, To TypeExpr

	Start, End source.SourcePos
}

// TTuple is a tuple type [A, B, …] (arity >= 2).
type TTuple struct {
	Elems []TypeExpr

	Start, End source.SourcePos
}

// THole is `_` in a type: a part left for inference to fill in.
type THole struct {
	Pos source.SourcePos
}

// --- Expressions ---

type Expression interface {
	Node
	isExpr()
}

func (x Let) isExpr()           {}
func (x Lambda) isExpr()        {}
func (x Operation) isExpr()     {}
func (x Name) isExpr()          {}
func (x QualifiedName) isExpr() {}
func (x NumberLiteral) isExpr() {}
func (x StringLiteral) isExpr() {}
func (x TupleExpr) isExpr()     {}
func (x List) isExpr()          {}
func (x ConRef) isExpr()        {}
func (x Annot) isExpr()         {}
func (x Wildcard) isExpr()      {}
func (x AsExpr) isExpr()        {}

type Let struct {
	Decls
	Expression Expression

	Start, End source.SourcePos
}

// A Lambda is `p -> e` or `{ p1 -> e1, … }`. Partial marks the `{! … }`
// form: its cases may leave values unhandled, which fail at run time, and the
// binding it is in must be named with a `!` (types/partial.go).
type Lambda struct {
	Cases   []*LambdaCase
	Partial bool

	Start, End source.SourcePos
}

type LambdaCase struct {
	Pattern    Pattern
	Expression Expression

	Start, End source.SourcePos
}

type Operation struct {
	Operator string
	Operands []Expression

	Start, End source.SourcePos
}

// Name is a lowercase identifier: a value, or (in Program/Module imports) a module.
type Name struct {
	Value string
	Pos   source.SourcePos
}

// Upper is an uppercase identifier in a declaration position (a type, alias
// or constructor being declared).
type Upper struct {
	Value string
	Pos   source.SourcePos
}

type QualifiedName struct {
	Module string
	Value  string

	Start, End source.SourcePos
}

// ConRef is a reference to a constructor, possibly qualified (`module.Name`),
// in an expression or a pattern.
type ConRef struct {
	Module string
	Value  string

	Start, End source.SourcePos
}

type NumberLiteral struct {
	Value float64

	Pos source.SourcePos
}

type StringLiteral struct {
	Value string

	Pos source.SourcePos
}

// TupleExpr is a tuple literal [a, b, …]; it always has at least two fields.
type TupleExpr struct {
	SubExpressions []Expression

	Start, End source.SourcePos
}

// List is a list literal: `[]`, `[a]`, `[a; b; c]`. It is sugar for the List
// and Empty constructors in scope where it is written.
type List struct {
	SubExpressions []Expression

	Start, End source.SourcePos
}

// Annot is `(e : T)`: an expression annotated with a type. Erased after checking.
type Annot struct {
	Expr Expression
	Type TypeExpr

	Start, End source.SourcePos
}

// Wildcard is `_` where the parser met it in expression position. It is only
// valid once converted to a pattern; the resolver rejects any that remains.
type Wildcard struct {
	Pos source.SourcePos
}

// AsExpr is `e as x` in expression position; like Wildcard it is only valid as
// a pattern (it becomes an AsPattern).
type AsExpr struct {
	Expr Expression
	Name *Name

	Start, End source.SourcePos
}

// --- Patterns ---

type Pattern interface {
	Node
	isPattern()
}

func (x TuplePattern) isPattern()  {}
func (x ConPattern) isPattern()    {}
func (x AsPattern) isPattern()     {}
func (x Name) isPattern()          {}
func (x Wildcard) isPattern()      {}
func (x NumberLiteral) isPattern() {}

type TuplePattern struct {
	SubPatterns []Pattern

	Start, End source.SourcePos
}

// ConPattern matches a constructor and its fields: `Some x`, `List h t`, `Empty`.
type ConPattern struct {
	Con  *ConRef
	Args []Pattern

	Start, End source.SourcePos
}

// AsPattern is `p as x`: matches p and binds the whole value to x.
type AsPattern struct {
	Pattern Pattern
	Name    *Name

	Start, End source.SourcePos
}
