package pointfree

// eliminator carries the simplifier applied to each lambda as soon as it is
// eliminated, so that enclosing abstractions work on small terms. Raw mode uses
// the identity instead.
type eliminator struct{ simp func(Term) Term }

// eliminate removes every lambda it can, innermost first, by bracket
// abstraction. A lambda it cannot remove is kept, with its body eliminated.
func (e eliminator) eliminate(t Term) Term {
	switch t := t.(type) {
	case App:
		return App{e.eliminate(t.F), e.eliminate(t.X)}
	case Tuple:
		return Tuple{e.eliminateAll(t.Elems)}
	case List:
		return List{e.eliminateAll(t.Elems)}
	case Let:
		binds := make([]Bind, len(t.Binds))
		for i, b := range t.Binds {
			binds[i] = Bind{b.Name, e.eliminate(b.Expr)}
		}
		return Let{binds, e.eliminate(t.Body)}
	case Lam:
		if len(t.Cases) == 1 {
			c := t.Cases[0]
			switch p := c.Pat.(type) {
			case PVar:
				body := e.eliminate(c.Body)
				if r, ok := e.abstract(p.Name, body); ok {
					return e.simp(r)
				}
				return Lam{Cases: []Case{{p, body}}}
			case PTuple:
				// [a, b] -> e  =  uncurry (a -> b -> e), when a and b are
				// themselves eliminable patterns. Both force the argument to a
				// 2-tuple when applied, so strictness is unchanged.
				if len(p.Elems) == 2 && curryable(p.Elems[0]) && curryable(p.Elems[1]) {
					inner := Lam{Cases: []Case{{p.Elems[0], Lam{Cases: []Case{{p.Elems[1], c.Body}}}}}}
					return e.simp(App{comb("uncurry"), e.eliminate(inner)})
				}
			}
		}
		cases := make([]Case, len(t.Cases))
		for i, c := range t.Cases {
			cases[i] = Case{c.Pat, e.eliminate(c.Body)}
		}
		return Lam{Cases: cases, Partial: t.Partial}
	}
	return t
}

func (e eliminator) eliminateAll(ts []Term) []Term {
	out := make([]Term, len(ts))
	for i, t := range ts {
		out[i] = e.eliminate(t)
	}
	return out
}

func curryable(p Pattern) bool {
	switch p := p.(type) {
	case PVar:
		return true
	case PTuple:
		return len(p.Elems) == 2 && curryable(p.Elems[0]) && curryable(p.Elems[1])
	}
	return false
}

// abstract computes a term equal to (x -> t) with no x in it, or reports that
// it cannot. t has already been through eliminate, so any lambda left in it is
// one that could not be removed.
//
//	x -> e        = const e                 (x not in e)
//	x -> x        = id
//	x -> f x      = f                       (x not in f; eta)
//	x -> f a      = compose f (x -> a)      (x only in a)
//	x -> f a      = flip (x -> f) a         (x only in f)
//	x -> f a      = ap (x -> f) (x -> a)    (x in both)
func (e eliminator) abstract(x string, t Term) (Term, bool) {
	if !occurs(x, t) {
		return App{comb("const"), t}, true
	}
	switch t := t.(type) {
	case Var:
		return comb("id"), true
	case App:
		inF, inX := occurs(x, t.F), occurs(x, t.X)
		if !inF {
			if v, ok := t.X.(Var); ok && v.Name == x {
				return t.F, true
			}
			a, ok := e.abstract(x, t.X)
			if !ok {
				return nil, false
			}
			return apps(comb("compose"), t.F, a), true
		}
		f, ok := e.abstract(x, t.F)
		if !ok {
			return nil, false
		}
		if !inX {
			return apps(comb("flip"), f, t.X), true
		}
		a, ok := e.abstract(x, t.X)
		if !ok {
			return nil, false
		}
		return apps(comb("ap"), f, a), true
	case Tuple:
		if len(t.Elems) == 2 {
			return e.abstract(x, apps(comb("pair"), t.Elems[0], t.Elems[1]))
		}
		return nil, false
	case List:
		// [a; b] is List a (List b Empty), which the output assumes are the
		// builtin module's.
		var acc Term = comb("Empty")
		for i := len(t.Elems) - 1; i >= 0; i-- {
			acc = apps(comb("List"), t.Elems[i], acc)
		}
		return e.abstract(x, acc)
	case Lam:
		// x -> { p1 -> e1, … }  =  flip { p1 -> x -> e1, … }
		// Applied to x then y, both match y and reduce to ei. This takes x
		// inside a lambda that stays, leaving its branches point-free.
		cases := make([]Case, len(t.Cases))
		for i, c := range t.Cases {
			b, ok := e.abstract(x, c.Body)
			if !ok {
				return nil, false
			}
			cases[i] = Case{c.Pat, e.simp(b)}
		}
		return App{comb("flip"), Lam{Cases: cases, Partial: t.Partial}}, true
	}
	return nil, false
}
