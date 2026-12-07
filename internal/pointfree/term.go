// Package pointfree rewrites Thunky lambda expressions into point-free form,
// built from the combinators of the standard library's core module (id, const,
// flip, compose, ap, fork, on, fix, uncurry, first, second) and printed with
// Thunky's composition and pipe operators.
//
// The pipeline is: parse (internal/syntax) → convert to Term (rename bound
// variables apart, desugar operators and let) → eliminate lambdas by bracket
// abstraction → simplify with rewrite rules → print.
//
// Not every lambda can be eliminated. A lambda whose pattern is anything but a
// name or a (nested) 2-tuple of names, or whose body needs a tuple of arity 3 or
// more, or a mutually recursive let, is kept as written; the variables it binds
// stay named and everything around it is still made point-free.
package pointfree

// Term is the working representation: the AST with operators and let desugared
// to application, and with every bound variable given a name unique in the whole
// expression, so substitution and abstraction never capture.
type Term interface{ isTerm() }

// Var is a reference to a variable bound inside the expression.
type Var struct{ Name string }

// Global is a reference to a name not bound inside the expression: a builtin, a
// library binding, or a qualified name. The combinators the abstraction emits
// are Globals with an empty Module.
type Global struct{ Module, Name string }

type Num struct{ Value float64 }

type Str struct{ Value string }

type App struct{ F, X Term }

// Lam is a lambda with one or more cases. Only a single case whose pattern is a
// name (or a 2-tuple of such, via uncurry) is eliminated.
// Lam is a lambda; Partial marks the `{! … }` form, whose cases may leave
// values unhandled.
type Lam struct {
	Cases   []Case
	Partial bool
}

type Case struct {
	Pat  Pattern
	Body Term
}

// Tuple and List keep their literal shape for printing; abstraction desugars
// them into cons/some applications only when a variable must be pulled out.
type Tuple struct{ Elems []Term }

type List struct{ Elems []Term }

// Let survives conversion only for a mutually recursive group of two or more
// bindings; everything else is desugared to application and fix.
type Let struct {
	Binds []Bind
	Body  Term
}

type Bind struct {
	Name string
	Expr Term
}

func (Var) isTerm()    {}
func (Global) isTerm() {}
func (Num) isTerm()    {}
func (Str) isTerm()    {}
func (App) isTerm()    {}
func (Lam) isTerm()    {}
func (Tuple) isTerm()  {}
func (List) isTerm()   {}
func (Let) isTerm()    {}

type Pattern interface{ isPattern() }

type PVar struct{ Name string }
type PNum struct{ Value float64 }
type PTuple struct{ Elems []Pattern }
type PWild struct{}

// PCon is a constructor pattern, `Some x` or `List h t`.
type PCon struct {
	Module, Name string
	Args         []Pattern
}

// PAs is `p as x`.
type PAs struct {
	Pat  Pattern
	Name string
}

func (PVar) isPattern()   {}
func (PNum) isPattern()   {}
func (PTuple) isPattern() {}
func (PWild) isPattern()  {}
func (PCon) isPattern()   {}
func (PAs) isPattern()    {}

// --- construction helpers ---

func comb(name string) Term { return Global{Name: name} }

func apps(f Term, args ...Term) Term {
	for _, a := range args {
		f = App{f, a}
	}
	return f
}

func compose(f, g Term) Term { return apps(comb("compose"), f, g) }

// spine splits an application into its head and arguments: f a b c → f, [a b c].
func spine(t Term) (Term, []Term) {
	var args []Term
	for {
		app, ok := t.(App)
		if !ok {
			break
		}
		args = append(args, app.X)
		t = app.F
	}
	for i, j := 0, len(args)-1; i < j; i, j = i+1, j-1 {
		args[i], args[j] = args[j], args[i]
	}
	return t, args
}

// isComb reports whether t is the combinator (or builtin) of that name.
func isComb(t Term, name string) bool {
	g, ok := t.(Global)
	return ok && g.Module == "" && g.Name == name
}

// combName returns the name of a combinator/builtin head, or "".
func combName(t Term) string {
	if g, ok := t.(Global); ok && g.Module == "" {
		return g.Name
	}
	return ""
}

// --- variables ---

func patVars(p Pattern, out map[string]bool) {
	switch p := p.(type) {
	case PVar:
		out[p.Name] = true
	case PTuple:
		for _, e := range p.Elems {
			patVars(e, out)
		}
	case PCon:
		for _, e := range p.Args {
			patVars(e, out)
		}
	case PAs:
		out[p.Name] = true
		patVars(p.Pat, out)
	}
}

// occurs reports whether variable x occurs free in t. Bound names are unique,
// so no binder can shadow x and the check needs no scope tracking.
func occurs(x string, t Term) bool {
	switch t := t.(type) {
	case Var:
		return t.Name == x
	case App:
		return occurs(x, t.F) || occurs(x, t.X)
	case Lam:
		for _, c := range t.Cases {
			if occurs(x, c.Body) {
				return true
			}
		}
	case Tuple:
		for _, e := range t.Elems {
			if occurs(x, e) {
				return true
			}
		}
	case List:
		for _, e := range t.Elems {
			if occurs(x, e) {
				return true
			}
		}
	case Let:
		for _, b := range t.Binds {
			if occurs(x, b.Expr) {
				return true
			}
		}
		return occurs(x, t.Body)
	}
	return false
}

// countUses counts occurrences of x in t, and reports whether any is under a
// lambda (where inlining could duplicate work per call).
func countUses(x string, t Term, underLam bool) (n int, inLam bool) {
	switch t := t.(type) {
	case Var:
		if t.Name == x {
			return 1, underLam
		}
	case App:
		n1, l1 := countUses(x, t.F, underLam)
		n2, l2 := countUses(x, t.X, underLam)
		return n1 + n2, l1 || l2
	case Lam:
		for _, c := range t.Cases {
			k, l := countUses(x, c.Body, true)
			n += k
			inLam = inLam || l
		}
	case Tuple:
		for _, e := range t.Elems {
			k, l := countUses(x, e, underLam)
			n += k
			inLam = inLam || l
		}
	case List:
		for _, e := range t.Elems {
			k, l := countUses(x, e, underLam)
			n += k
			inLam = inLam || l
		}
	case Let:
		// Let bindings are recursive thunks: treat them like lambdas, so a
		// use inside one is never inlined into it.
		for _, b := range t.Binds {
			k, l := countUses(x, b.Expr, true)
			n += k
			inLam = inLam || l
		}
		k, l := countUses(x, t.Body, underLam)
		n += k
		inLam = inLam || l
	}
	return
}

// subst replaces variable x by r in t. Names are unique and r is only ever
// moved inward past binders that cannot clash with its free variables.
func subst(x string, r, t Term) Term {
	switch t := t.(type) {
	case Var:
		if t.Name == x {
			return r
		}
	case App:
		return App{subst(x, r, t.F), subst(x, r, t.X)}
	case Lam:
		cases := make([]Case, len(t.Cases))
		for i, c := range t.Cases {
			cases[i] = Case{c.Pat, subst(x, r, c.Body)}
		}
		return Lam{Cases: cases, Partial: t.Partial}
	case Tuple:
		return Tuple{substAll(x, r, t.Elems)}
	case List:
		return List{substAll(x, r, t.Elems)}
	case Let:
		binds := make([]Bind, len(t.Binds))
		for i, b := range t.Binds {
			binds[i] = Bind{b.Name, subst(x, r, b.Expr)}
		}
		return Let{binds, subst(x, r, t.Body)}
	}
	return t
}

func substAll(x string, r Term, ts []Term) []Term {
	out := make([]Term, len(ts))
	for i, e := range ts {
		out[i] = subst(x, r, e)
	}
	return out
}

// equalTerm is structural equality.
func equalTerm(a, b Term) bool {
	switch a := a.(type) {
	case Var:
		b, ok := b.(Var)
		return ok && a == b
	case Global:
		b, ok := b.(Global)
		return ok && a == b
	case Num:
		b, ok := b.(Num)
		return ok && a == b
	case Str:
		b, ok := b.(Str)
		return ok && a == b
	case App:
		b, ok := b.(App)
		return ok && equalTerm(a.F, b.F) && equalTerm(a.X, b.X)
	case Tuple:
		b, ok := b.(Tuple)
		return ok && equalTerms(a.Elems, b.Elems)
	case List:
		b, ok := b.(List)
		return ok && equalTerms(a.Elems, b.Elems)
	}
	// Lambdas and lets are never compared by the rewrite rules.
	return false
}

func equalTerms(a, b []Term) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !equalTerm(a[i], b[i]) {
			return false
		}
	}
	return true
}

// isAtomic: duplicating it duplicates no work.
func isAtomic(t Term) bool {
	switch t.(type) {
	case Var, Global, Num:
		return true
	}
	return false
}
