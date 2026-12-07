package types

import (
	"fmt"
	"strings"

	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
)

// overload.go chooses among the candidates of an overloaded name: a value or
// constructor that several imports (or an import and the builtin module)
// define, used unqualified. The use gets a fresh type variable and becomes a
// pending choice. At the end of each binding group, every pending choice keeps
// the candidates whose type still unifies with its variable; one left is
// chosen (unified for real, and recorded in the resolution for lowering), none
// left is a type error. Choices that stay ambiguous wait for the enclosing
// group, their variables kept out of generalization; at the top level they are
// an error asking for a qualification or a signature.
//
// Choosing is monotone: unification only ever removes candidates, so choosing
// the single survivor early never changes the outcome.

type candidate struct {
	label  string
	scheme *Scheme
	commit func()
}

type pending struct {
	name  string
	pos   source.SourcePos
	t     Type
	cands []candidate
	done  bool
}

// overloaded returns the type of a use of an overloaded name, and records the
// choice to make.
func (c *Checker) overloaded(name string, pos source.SourcePos, cands []candidate) Type {
	t := c.newVar()
	return c.overloadedAt(name, pos, cands, t)
}

func (c *Checker) overloadedAt(name string, pos source.SourcePos, cands []candidate, t Type) Type {
	c.pending = append(c.pending, &pending{name: name, pos: pos, t: t, cands: cands})
	return t
}

// valueCandidates lists the candidates of an overloaded value name.
func (c *Checker) valueCandidates(n *syntax.Name, facts []syntax.ResolutionFact) []candidate {
	cands := make([]candidate, len(facts))
	for i, f := range facts {
		f := f
		var s *Scheme
		label := syntax.BuiltinModule + "." + n.Value
		if f.Kind == syntax.ResolveBuiltin {
			s = c.builtins[n.Value]
		} else {
			s = c.env[f.Def]
			label = f.Module.Name + "." + n.Value
		}
		if s == nil {
			s = errorScheme
		}
		cands[i] = candidate{label: label, scheme: s, commit: func() { c.res.Uses[n] = f }}
	}
	return cands
}

// ctorCandidates lists the candidates of an overloaded constructor.
func (c *Checker) ctorCandidates(ref *syntax.ConRef, ctors []*syntax.Ctor) []candidate {
	cands := make([]candidate, len(ctors))
	for i, ctor := range ctors {
		ctor := ctor
		cands[i] = candidate{
			label:  c.ctorModule[ctor] + "." + ctor.Name.Value,
			scheme: c.ctors[ctor],
			commit: func() { c.res.Cons[ref] = ctor },
		}
	}
	return cands
}

// fits reports whether an instance of s unifies with t, leaving every type as
// it was.
func (c *Checker) fits(t Type, s *Scheme) bool {
	var trail []func()
	saved := c.trail
	c.trail = &trail
	noCompress++
	err := c.unify(t, c.instantiate(s))
	noCompress--
	c.trail = saved
	for i := len(trail) - 1; i >= 0; i-- {
		trail[i]()
	}
	return err == nil
}

// resolvePending makes every choice it can among the pending choices from
// index start on. With final set, a choice still open is an error.
func (c *Checker) resolvePending(start int, final bool) {
	for progress := true; progress; {
		progress = false
		for _, p := range c.pending[start:] {
			if p.done {
				continue
			}
			var fit []candidate
			for _, cand := range p.cands {
				if c.fits(p.t, cand.scheme) {
					fit = append(fit, cand)
				}
			}
			switch len(fit) {
			case 0:
				p.done = true
				need := newPrinter()
				need.reserve(p.t)
				needed := need.typ(p.t, 0)
				lines, notes := listCandidates(need, p.cands)
				c.report(p.pos, fmt.Sprintf("no %s fits here\n  needed:  %s\n  candidates:\n%s%s",
					p.name, needed, lines, notes))
			case 1:
				p.done = true
				progress = true
				c.unify(p.t, c.instantiate(fit[0].scheme))
				fit[0].commit()
			}
		}
	}
	if final {
		for _, p := range c.pending[start:] {
			if p.done {
				continue
			}
			p.done = true
			var fit []candidate
			for _, cand := range p.cands {
				if c.fits(p.t, cand.scheme) {
					fit = append(fit, cand)
				}
			}
			labels := make([]string, len(fit))
			for i, cand := range fit {
				labels[i] = cand.label
			}
			c.Ambiguities = append(c.Ambiguities, Ambiguity{Pos: p.pos, Name: p.name, Labels: labels})
			lines, notes := listCandidates(newPrinter(), fit)
			c.report(p.pos, fmt.Sprintf("%s is ambiguous here: %d candidates fit\n%s\n  (qualify it, or add a signature that decides)%s",
				p.name, len(fit), lines, notes))
		}
	}
	kept := c.pending[:start]
	for _, p := range c.pending[start:] {
		if !p.done {
			kept = append(kept, p)
		}
	}
	c.pending = kept
	c.checkDeferred()
}

// pinPending keeps the variables of the open choices from index start on out
// of the generalization about to happen at the current level: a choice made
// later must still reach every use of the type.
func (c *Checker) pinPending(start int) {
	for _, p := range c.pending[start:] {
		pin(p.t, c.level)
	}
}

func pin(t Type, level int) {
	switch x := prune(t).(type) {
	case *TVar:
		if x.Level > level {
			x.Level = level
		}
	case *TCon:
		for _, a := range x.Args {
			pin(a, level)
		}
	case *TFun:
		pin(x.From, level)
		pin(x.To, level)
	case *TTuple:
		for _, e := range x.Elems {
			pin(e, level)
		}
	}
}

// checkDeferred runs the exhaustiveness check of the lambdas whose
// constructor patterns have all been chosen since.
func (c *Checker) checkDeferred() {
	kept := c.deferred[:0]
	for _, lam := range c.deferred {
		if c.patternsChosen(lam) {
			c.checkExhaustive(lam)
		} else {
			kept = append(kept, lam)
		}
	}
	c.deferred = kept
}

// patternsChosen reports whether every constructor in lam's patterns is known.
func (c *Checker) patternsChosen(lam *syntax.Lambda) bool {
	ok := true
	for _, lc := range lam.Cases {
		syntax.Traverse(lc.Pattern, func(n syntax.Node) {
			if cp, isCon := n.(*syntax.ConPattern); isCon {
				if _, known := c.res.Cons[cp.Con]; !known {
					ok = false
				}
			}
		}, nil)
	}
	return ok
}

// listCandidates prints the candidates one per line, each with its own
// variable names, then the definitions of the aliases they and the needed
// type (printed by need) show, apart.
func listCandidates(need *printer, cands []candidate) (string, string) {
	lines := make([]string, len(cands))
	notes := need
	for i, cand := range cands {
		p := newPrinter()
		lines[i] = "    " + cand.label + " : " + p.scheme(cand.scheme)
		for _, a := range p.aliases {
			if !notes.aliasShown[a] {
				notes.aliasShown[a] = true
				notes.aliases = append(notes.aliases, a)
			}
		}
	}
	return strings.Join(lines, "\n"), notes.aliasNotes()
}
