// Package types is Thunky's static type checker: Hindley–Milner inference with
// let-polymorphism over the resolved AST. It reads the pure AST and the
// resolver's facts and writes nothing back; types are erased, so nothing after
// this stage sees one. Its outputs are diagnostics and, for --dump-types, the
// inferred type of every binding.
//
// The type language has five forms: the one primitive Number (a TCon over
// syntax.NumberType), named types applied to arguments (TCon), functions (TFun),
// tuples (TTuple) and type variables (TVar). TGen only appears inside a Scheme,
// standing for its i-th quantified variable.
//
// Inference is the classic algorithm with in-place unification on union-find
// variables and level-based generalization (Rémy, as in OCaml): every variable
// records the let-nesting level at which it was created; unifying a variable
// with a type lowers the levels inside that type to its own; when a binding
// group is finished, the variables whose level is still deeper than the
// enclosing one belong to no outer binding and are generalized.
//
// Signatures introduce rigid variables (skolems): a rigid variable unifies only
// with itself or with a flexible variable, which is how "the definition is at
// least as general as its signature" is checked. Rigid variables carry levels
// too, which catches one escaping into an outer binding.
package types

import (
	"fmt"
	"strings"

	"github.com/Castux/thunky/v2/internal/syntax"
)

type Type interface{ isType() }

// TVar is a type variable: flexible (filled in by unification, via Link) or
// rigid (a signature's variable, never bound).
type TVar struct {
	ID    int
	Level int
	Link  Type
	Rigid bool
	Name  string // a rigid variable's source name; empty for flexible ones
}

// TCon is a named type applied to its arguments. Decl is syntax.NumberType for
// Number.
type TCon struct {
	Decl *syntax.TypeDecl
	Args []Type
}

type TFun struct{ From, To Type }

type TTuple struct{ Elems []Type }

// TGen is the i-th quantified variable of the Scheme it appears in.
type TGen struct{ Index int }

// TAlias is an alias applied to its arguments, kept around its expansion Body
// only for printing: prune sees through it, so it is invisible to unification
// and to every other traversal. Messages name the type as it was written.
type TAlias struct {
	Decl *syntax.AliasDecl
	Args []Type
	Body Type
}

func (*TVar) isType()   {}
func (*TCon) isType()   {}
func (*TFun) isType()   {}
func (*TTuple) isType() {}
func (*TGen) isType()   {}
func (*TAlias) isType() {}

// A Scheme is a type quantified over N variables, ∀ t0 … tN-1. Body. Names
// holds a preferred display name for each (a signature's own names), or "".
type Scheme struct {
	N     int
	Names []string
	Body  Type
}

func mono(t Type) *Scheme { return &Scheme{Body: t} }

// prune follows the links of bound variables to the type they stand for.
// noCompress is non-zero during a trial unification (overload.go), whose
// bindings are undone afterwards: path compression would leave links to them.
var noCompress int

func prune(t Type) Type {
	for {
		if a, ok := t.(*TAlias); ok {
			t = a.Body
			continue
		}
		v, ok := t.(*TVar)
		if !ok || v.Link == nil {
			return t
		}
		// Path compression.
		if w, ok := v.Link.(*TVar); ok && w.Link != nil && noCompress == 0 {
			v.Link = w.Link
		}
		t = v.Link
	}
}

// pruneVars follows variable links only, stopping at an alias: the view of
// the printer and of the functions that rebuild types (subst, generalize).
func pruneVars(t Type) Type {
	for {
		v, ok := t.(*TVar)
		if !ok || v.Link == nil {
			return t
		}
		t = v.Link
	}
}

// --- printing ---

// printer names the variables of the types it prints consistently, so that
// two types in one message agree on which variable is which: rigid variables
// keep their source names, flexible and quantified ones get the first unused
// of a, b, c, …
type printer struct {
	names   map[*TVar]string
	gens    []string
	used    map[string]bool
	counter int

	// Two declared types of one name (two local `type T`s) are told apart by
	// their declaration's position: T@line:col.
	declOf    map[string]*syntax.TypeDecl
	ambiguous map[*syntax.TypeDecl]bool

	// The aliases printed so far, in order, for the reminder of their
	// definitions (aliasNotes).
	aliases    []*syntax.AliasDecl
	aliasShown map[*syntax.AliasDecl]bool
}

func newPrinter() *printer {
	return &printer{names: make(map[*TVar]string), used: make(map[string]bool),
		declOf: make(map[string]*syntax.TypeDecl), ambiguous: make(map[*syntax.TypeDecl]bool),
		aliasShown: make(map[*syntax.AliasDecl]bool)}
}

func (p *printer) typeName(d *syntax.TypeDecl) string {
	name := d.Name.Value
	if p.ambiguous[d] && d.Name.Pos.File != nil {
		text := d.Name.Pos.File.Text[:d.Name.Pos.Start]
		line := 1 + strings.Count(text, "\n")
		col := d.Name.Pos.Start - strings.LastIndex(text, "\n")
		name = fmt.Sprintf("%s@%d:%d", name, line, col)
	}
	return name
}

func (p *printer) fresh() string {
	for {
		n := p.counter
		p.counter++
		name := string(rune('a' + n%26))
		if n >= 26 {
			name += fmt.Sprint(n / 26)
		}
		if !p.used[name] {
			p.used[name] = true
			return name
		}
	}
}

// reserve marks the rigid variables' names in t as taken, so that a flexible
// variable is never printed under the name of a rigid one.
func (p *printer) reserve(t Type) {
	switch x := pruneVars(t).(type) {
	case *TAlias:
		for _, a := range x.Args {
			p.reserve(a)
		}
		p.reserve(x.Body)
	case *TVar:
		if x.Rigid {
			p.used[x.Name] = true
		}
	case *TCon:
		if prev, ok := p.declOf[x.Decl.Name.Value]; ok && prev != x.Decl {
			p.ambiguous[prev] = true
			p.ambiguous[x.Decl] = true
		}
		p.declOf[x.Decl.Name.Value] = x.Decl
		for _, a := range x.Args {
			p.reserve(a)
		}
	case *TFun:
		p.reserve(x.From)
		p.reserve(x.To)
	case *TTuple:
		for _, e := range x.Elems {
			p.reserve(e)
		}
	}
}

func (p *printer) varName(v *TVar) string {
	if n, ok := p.names[v]; ok {
		return n
	}
	var n string
	if v.Rigid {
		n = v.Name
	} else {
		n = p.fresh()
	}
	p.names[v] = n
	return n
}

// scheme prints a scheme's body, naming its quantified variables.
func (p *printer) scheme(s *Scheme) string {
	p.reserve(s.Body)
	p.gens = make([]string, s.N)
	for i := range p.gens {
		if i < len(s.Names) && s.Names[i] != "" && !p.used[s.Names[i]] {
			p.gens[i] = s.Names[i]
			p.used[s.Names[i]] = true
		}
	}
	return p.typ(s.Body, 0)
}

// Precedence levels: 0 top (function types bare), 1 function argument,
// 2 type argument.
func (p *printer) typ(t Type, prec int) string {
	switch x := pruneVars(t).(type) {
	case *TAlias:
		if !p.aliasShown[x.Decl] {
			p.aliasShown[x.Decl] = true
			p.aliases = append(p.aliases, x.Decl)
		}
		if len(x.Args) == 0 {
			return x.Decl.Name.Value
		}
		parts := []string{x.Decl.Name.Value}
		for _, a := range x.Args {
			parts = append(parts, p.typ(a, 2))
		}
		s := strings.Join(parts, " ")
		if prec >= 2 {
			return "(" + s + ")"
		}
		return s
	case *TVar:
		return p.varName(x)
	case *TGen:
		if p.gens[x.Index] == "" {
			p.gens[x.Index] = p.fresh()
		}
		return p.gens[x.Index]
	case *TCon:
		if len(x.Args) == 0 {
			return p.typeName(x.Decl)
		}
		parts := []string{p.typeName(x.Decl)}
		for _, a := range x.Args {
			parts = append(parts, p.typ(a, 2))
		}
		s := strings.Join(parts, " ")
		if prec >= 2 {
			return "(" + s + ")"
		}
		return s
	case *TFun:
		s := p.typ(x.From, 1) + " -> " + p.typ(x.To, 0)
		if prec >= 1 {
			return "(" + s + ")"
		}
		return s
	case *TTuple:
		parts := make([]string, len(x.Elems))
		for i, e := range x.Elems {
			parts[i] = p.typ(e, 0)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	return "?"
}

// aliasNotes reminds the definitions of the aliases printed so far, one line
// each, as declared: "\n  (Vector = List Number)".
func (p *printer) aliasNotes() string {
	var sb strings.Builder
	for _, a := range p.aliases {
		head := a.Name.Value
		for _, param := range a.Params {
			head += " " + param.Value
		}
		fmt.Fprintf(&sb, "\n  (%s = %s)", head, syntax.TypeExprString(a.Type))
	}
	return sb.String()
}

// TypeString prints a type on its own.
func TypeString(t Type) string {
	p := newPrinter()
	p.reserve(t)
	return p.typ(t, 0)
}

// SchemeString prints a scheme on its own.
func SchemeString(s *Scheme) string {
	return newPrinter().scheme(s)
}

// IsFunction reports whether s is a function type, seen through aliases.
func IsFunction(s *Scheme) bool {
	if IsError(s) {
		return false
	}
	_, ok := prune(s.Body).(*TFun)
	return ok
}
