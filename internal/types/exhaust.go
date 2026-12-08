package types

import (
	"fmt"
	"strings"

	"github.com/Castux/thunky/v2/internal/syntax"
)

// exhaust.go checks that every match is total and has no unreachable case,
// with Maranget's usefulness algorithm over the pattern matrix (Warnings for
// pattern matching, JFP 2007). A lambda's cases form a one-column matrix; tuple
// and constructor patterns open their fields as further columns, so flattened
// matches over tuples are understood as well as nested ones.
//
// The check needs no types: a constructor pattern names its type declaration,
// which lists the complete signature; a tuple has a single constructor; numbers
// are never complete, so a match on numbers always needs a catch-all case.

type patKind uint8

const (
	pWild patKind = iota
	pCon
	pTuple
	pNum
)

type pat struct {
	kind patKind
	ctor *syntax.Ctor
	num  float64
	args []*pat
}

var wild = &pat{kind: pWild}

func (c *Checker) simplify(p syntax.Pattern) *pat {
	switch x := p.(type) {
	case *syntax.Name, *syntax.Wildcard:
		return wild
	case *syntax.AsPattern:
		return c.simplify(x.Pattern)
	case *syntax.NumberLiteral:
		return &pat{kind: pNum, num: x.Value}
	case *syntax.TuplePattern:
		args := make([]*pat, len(x.SubPatterns))
		for i, s := range x.SubPatterns {
			args[i] = c.simplify(s)
		}
		return &pat{kind: pTuple, args: args}
	case *syntax.ConPattern:
		args := make([]*pat, len(x.Args))
		for i, s := range x.Args {
			args[i] = c.simplify(s)
		}
		return &pat{kind: pCon, ctor: c.res.Cons[x.Con], args: args}
	}
	return wild
}

// head identifies a column's constructor: a declared constructor, a tuple of
// some arity, or a number.
type head struct {
	kind  patKind
	ctor  *syntax.Ctor
	num   float64
	arity int
}

func headOf(p *pat) head {
	switch p.kind {
	case pCon:
		return head{kind: pCon, ctor: p.ctor, arity: len(p.ctor.Fields)}
	case pTuple:
		return head{kind: pTuple, arity: len(p.args)}
	case pNum:
		return head{kind: pNum, num: p.num}
	}
	return head{}
}

func (h head) matches(p *pat) bool {
	switch h.kind {
	case pCon:
		return p.kind == pCon && p.ctor == h.ctor
	case pTuple:
		return p.kind == pTuple
	case pNum:
		return p.kind == pNum && p.num == h.num
	}
	return false
}

// specialize keeps the rows whose first pattern can match h, replacing it by
// its fields (wildcards for a wildcard).
func specialize(rows [][]*pat, h head) [][]*pat {
	var out [][]*pat
	for _, r := range rows {
		first := r[0]
		var fields []*pat
		switch {
		case first.kind == pWild:
			fields = make([]*pat, h.arity)
			for i := range fields {
				fields[i] = wild
			}
		case h.matches(first):
			fields = first.args
		default:
			continue
		}
		row := append(append([]*pat{}, fields...), r[1:]...)
		out = append(out, row)
	}
	return out
}

// defaultRows keeps the rows whose first pattern is a wildcard, minus it.
func defaultRows(rows [][]*pat) [][]*pat {
	var out [][]*pat
	for _, r := range rows {
		if r[0].kind == pWild {
			out = append(out, r[1:])
		}
	}
	return out
}

// heads lists the distinct constructors in the first column, and whether they
// form a complete signature (every constructor of the type, or a tuple).
func heads(rows [][]*pat) ([]head, bool) {
	var hs []head
	seen := func(h head) bool {
		for _, x := range hs {
			if x.kind == h.kind && x.ctor == h.ctor && x.num == h.num {
				return true
			}
		}
		return false
	}
	for _, r := range rows {
		if r[0].kind == pWild {
			continue
		}
		h := headOf(r[0])
		if !seen(h) {
			hs = append(hs, h)
		}
	}
	if len(hs) == 0 {
		return nil, false
	}
	switch hs[0].kind {
	case pTuple:
		return hs[:1], true
	case pCon:
		all := hs[0].ctor.Type.Ctors
		if len(hs) < len(all) {
			return hs, false
		}
		// Complete: list them in declaration order, for stable witnesses.
		ordered := make([]head, len(all))
		for i, ctor := range all {
			ordered[i] = head{kind: pCon, ctor: ctor, arity: len(ctor.Fields)}
		}
		return ordered, true
	}
	return hs, false // numbers
}

// useful reports whether row q matches some value no row of rows matches.
func useful(rows [][]*pat, q []*pat) bool {
	if len(q) == 0 {
		return len(rows) == 0
	}
	if q[0].kind != pWild {
		h := headOf(q[0])
		return useful(specialize(rows, h), specialize([][]*pat{q}, h)[0])
	}
	hs, complete := heads(rows)
	if complete {
		for _, h := range hs {
			if useful(specialize(rows, h), specialize([][]*pat{q}, h)[0]) {
				return true
			}
		}
		return false
	}
	return useful(defaultRows(rows), q[1:])
}

// witness returns a vector of n patterns that no row matches, if there is one.
func witness(rows [][]*pat, n int) ([]*pat, bool) {
	if n == 0 {
		if len(rows) == 0 {
			return nil, true
		}
		return nil, false
	}
	hs, complete := heads(rows)
	if complete {
		for _, h := range hs {
			w, ok := witness(specialize(rows, h), h.arity+n-1)
			if ok {
				p := &pat{kind: h.kind, ctor: h.ctor, args: w[:h.arity]}
				return append([]*pat{p}, w[h.arity:]...), true
			}
		}
		return nil, false
	}
	w, ok := witness(defaultRows(rows), n-1)
	if !ok {
		return nil, false
	}
	first := wild
	if len(hs) > 0 && hs[0].kind == pCon {
		// Name a constructor the rows miss.
		for _, ctor := range hs[0].ctor.Type.Ctors {
			present := false
			for _, h := range hs {
				present = present || h.ctor == ctor
			}
			if !present {
				args := make([]*pat, len(ctor.Fields))
				for i := range args {
					args[i] = wild
				}
				first = &pat{kind: pCon, ctor: ctor, args: args}
				break
			}
		}
	}
	return append([]*pat{first}, w...), true
}

func patString(p *pat, atom bool) string {
	switch p.kind {
	case pWild:
		return "_"
	case pNum:
		return fmt.Sprint(p.num)
	case pTuple:
		parts := make([]string, len(p.args))
		for i, a := range p.args {
			parts[i] = patString(a, false)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case pCon:
		if len(p.args) == 0 {
			return p.ctor.Name.Value
		}
		parts := []string{p.ctor.Name.Value}
		for _, a := range p.args {
			parts = append(parts, patString(a, true))
		}
		s := strings.Join(parts, " ")
		if atom {
			return "(" + s + ")"
		}
		return s
	}
	return "?"
}

// checkExhaustive reports a lambda that does not cover its argument type, and
// each case no value can reach. A partial lambda (`{! … }`) is the reverse: it
// must leave some value unhandled, which fails at run time.
func (c *Checker) checkExhaustive(lam *syntax.Lambda) {
	var rows [][]*pat
	for _, lc := range lam.Cases {
		row := []*pat{c.simplify(lc.Pattern)}
		if !useful(rows, row) {
			c.report(syntax.NodePos(lc.Pattern), "unreachable case: the cases before it match every value it matches")
		}
		rows = append(rows, row)
	}
	span := lam.Cases[0].Pattern.FirstPos().To(lam.Cases[len(lam.Cases)-1].Pattern.LastPos())
	w, ok := witness(rows, 1)
	switch {
	case ok && !lam.Partial:
		c.report(span, "this match does not cover every value\n  missing: "+patString(w[0], false)+
			"\n  (add a case for it, or leave it unhandled on purpose with a partial lambda: {! … })")
	case !ok && lam.Partial:
		c.report(span, "this partial lambda covers every value: write { … }")
	}
}

// MissingCases lists, as pattern text, values that the cases of lam do not
// cover, one pattern per case to add so that they all are, in declaration
// order of the constructors; at most max of them. It repeats the witness
// search with each pattern found added as a case, so the list is complete
// when it is shorter than max. Nil for an exhaustive match.
func (c *Checker) MissingCases(lam *syntax.Lambda, max int) []string {
	var rows [][]*pat
	for _, lc := range lam.Cases {
		rows = append(rows, []*pat{c.simplify(lc.Pattern)})
	}
	var out []string
	for len(out) < max {
		w, ok := witness(rows, 1)
		if !ok {
			break
		}
		out = append(out, patString(w[0], false))
		rows = append(rows, []*pat{w[0]})
	}
	return out
}
