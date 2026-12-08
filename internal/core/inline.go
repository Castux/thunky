package core

import (
	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
)

// Inlining. A saturated call to a small module function that is not on a
// recursive cycle is lowered as the function's body, in the caller's frame,
// instead of as an application: `if c t e` becomes the match
// `c > { True -> t, False -> e }`, with no closure applied, no argument frames
// and no thunks for the branches.
//
// Each lambda layer of the function takes one argument:
//   - a single case binding a variable (or `_`) binds the parameter: an
//     argument used at most once, and not under a lambda, is substituted, lowered
//     where the parameter occurs; an atom (a name, a literal) is substituted
//     however often it occurs; any other argument is bound to a `let` slot, so it
//     stays shared and lazy; an unused one is dropped;
//   - any other layer is a match on the argument (core.Match).
//
// Names are resolved by their definition, not their text, so substitution
// cannot capture: an argument means what it meant at the call site.

const (
	inlineMaxSize  = 30 // syntax nodes in the function's right-hand side
	inlineMaxDepth = 8  // nested inlinings
)

// substitution is an argument standing for a parameter: the caller's
// expression, lowered in the caller's name for partial-lambda errors.
type substitution struct {
	expr  syntax.Expression
	owner string
}

// findInlinable returns the module bindings worth inlining.
func findInlinable(modules map[string]*syntax.Module, res *syntax.Resolution) map[*syntax.Binding]bool {
	out := make(map[*syntax.Binding]bool)
	for _, mod := range modules {
		for _, b := range mod.AllBindings() {
			lam, ok := unannotate(b.Expression).(*syntax.Lambda)
			if !ok || lambdaDepth(lam) == 0 || nodeCount(b.Expression) > inlineMaxSize {
				continue
			}
			if !reaches(b, b, res, map[*syntax.Binding]bool{}) {
				out[b] = true
			}
		}
	}
	return out
}

func nodeCount(n syntax.Node) int {
	count := 0
	syntax.Traverse(n, func(syntax.Node) { count++ }, nil)
	return count
}

// reaches reports whether from's right-hand side refers, directly or through
// other module bindings, to target.
func reaches(from, target *syntax.Binding, res *syntax.Resolution, seen map[*syntax.Binding]bool) bool {
	found := false
	syntax.Traverse(from.Expression, func(n syntax.Node) {
		if found {
			return
		}
		var b *syntax.Binding
		switch n := n.(type) {
		case *syntax.Name:
			if fact := res.Uses[n]; fact.Kind == syntax.ResolveModule {
				b, _ = fact.Def.(*syntax.Binding)
			}
		case *syntax.QualifiedName:
			b = res.Quals[n]
		}
		if b == nil {
			return
		}
		if b == target {
			found = true
		} else if !seen[b] {
			seen[b] = true
			found = reaches(b, target, res, seen)
		}
	}, nil)
	return found
}

// inlinee returns the function a call head names, if it is to be inlined.
func (l *Lowerer) inlinee(head syntax.Expression) (*syntax.Binding, *syntax.Lambda) {
	var b *syntax.Binding
	switch h := unannotate(head).(type) {
	case *syntax.Name:
		if fact := l.res.Uses[h]; fact.Kind == syntax.ResolveModule {
			b, _ = fact.Def.(*syntax.Binding)
		}
	case *syntax.QualifiedName:
		b = l.res.Quals[h]
	}
	if b == nil || !l.inlinable[b] || l.inlineDepth >= inlineMaxDepth {
		return nil, nil
	}
	return b, unannotate(b.Expression).(*syntax.Lambda)
}

// tryInline lowers `head args…` by inlining head, if it is an inlinable
// function and the call saturates it.
func (l *Lowerer) tryInline(head syntax.Expression, args []syntax.Expression, pos source.SourcePos) (Expr, bool) {
	b, lam := l.inlinee(head)
	if b == nil {
		return nil, false
	}
	d := lambdaDepth(lam)
	if len(args) < d {
		return nil, false
	}
	layerArgs := make([]inlineArg, d)
	for i, a := range args[:d] {
		layerArgs[i] = inlineArg{expr: a}
	}
	// The body's binders are lowered again at each inlining, and one inlining
	// may run inside another of the same function (through an argument): the
	// inner one must not leave the outer one's binders pointing at its slots.
	saved := map[syntax.Node]localDef{}
	syntax.Traverse(lam, func(n syntax.Node) {
		if def, ok := l.locals[n]; ok {
			saved[n] = def
		}
	}, nil)
	caller := l.owner
	l.inlineDepth++
	l.owner = b.Name.Value
	body := l.inlineLayers(lam, layerArgs, caller)
	l.owner = caller
	l.inlineDepth--
	for n, def := range saved {
		l.locals[n] = def
	}
	if len(args) == d {
		return body, true
	}
	var extra []Expr
	for _, a := range args[d:] {
		extra = append(extra, l.lowerArg(a))
	}
	return App{Head: body, Args: extra, Pos: pos}, true
}

// inlineArg is the argument of one layer: the caller's expression, or the slot
// it was already bound to.
type inlineArg struct {
	expr syntax.Expression
	def  *localDef
}

// inlineLayers lowers lam applied to args (one per layer), in the current
// frame. args are the caller's expressions, lowered in caller's name.
func (l *Lowerer) inlineLayers(lam *syntax.Lambda, args []inlineArg, caller string) Expr {
	cases := reachableCases(lam)
	arg, rest := args[0], args[1:]
	continueWith := func(e syntax.Expression) Expr {
		if len(rest) == 0 {
			return l.lowerTail(e)
		}
		return l.inlineLayers(unannotate(e).(*syntax.Lambda), rest, caller)
	}

	if len(cases) == 1 {
		switch p := cases[0].Pattern.(type) {
		case *syntax.Wildcard:
			return continueWith(cases[0].Expression)
		case *syntax.Name:
			uses, underLambda := countUses(cases[0].Expression, len(rest), p, l.res)
			switch {
			case uses == 0:
				return continueWith(cases[0].Expression)
			case arg.def != nil:
				restore := l.bindParam(p, nil, *arg.def)
				body := continueWith(cases[0].Expression)
				restore()
				return body
			case l.isAtom(arg.expr) || (uses == 1 && !underLambda):
				restore := l.bindParam(p, &substitution{expr: arg.expr, owner: caller}, localDef{})
				body := continueWith(cases[0].Expression)
				restore()
				return body
			default:
				// The argument is lowered before the parameter is bound: it may
				// inline this same function, rebinding the parameter meanwhile.
				bind := l.bindArg(arg.expr, p.Value, caller)
				restore := l.bindParam(p, nil, localDef{frame: l.current, slot: bind.Slot})
				body := continueWith(cases[0].Expression)
				restore()
				return Let{Binds: []Bind{bind}, Body: body}
			}
		}
	}

	var subject Expr
	if arg.def != nil {
		subject = Var{Addr: l.current.resolveUpvalue(arg.def.frame, arg.def.slot)}
	} else {
		subject = l.asCaller(caller, func() Expr { return l.lowerArg(arg.expr) })
		if t, ok := subject.(Thunk); ok && refutable(cases[0].Pattern) {
			t.Strict = true
			subject = t
		}
	}

	// Each case lowers the layers that follow: their arguments are bound
	// before the match, once, rather than lowered again in every case.
	var binds []Bind
	if len(cases) > 1 {
		rest = append([]inlineArg(nil), rest...)
		for i, a := range rest {
			if a.def == nil && !l.isAtom(a.expr) {
				bind := l.bindArg(a.expr, "", caller)
				binds = append(binds, bind)
				rest[i].def = &localDef{frame: l.current, slot: bind.Slot}
			}
		}
	}

	out := make([]Case, len(cases))
	for i, c := range cases {
		out[i] = Case{Pattern: l.lowerPattern(c.Pattern), Body: continueWith(c.Expression)}
	}
	var match Expr = Match{Subject: subject, Cases: out, NoMatch: noMatchPos(lam), Owner: l.owner}
	if len(binds) > 0 {
		match = Let{Binds: binds, Body: match}
	}
	return match
}

// bindArg lowers an argument, in the caller's name, to a thunk bound to a new
// slot of the current frame.
func (l *Lowerer) bindArg(arg syntax.Expression, name, caller string) Bind {
	thunk := Thunk{Body: l.asCaller(caller, func() Expr { return l.lowerTail(arg) }), Name: name, Pos: syntax.NodePos(arg)}
	slot := l.current.allocate()
	l.current.setSlotName(slot, name)
	return Bind{Slot: slot, Name: name, Body: thunk}
}

// bindParam binds an inlined function's parameter, to a substitution or to a
// slot, for the lowering of its body, and returns what restores the binding it
// had: the same function may be inlined within itself (in an argument).
func (l *Lowerer) bindParam(p *syntax.Name, sub *substitution, def localDef) func() {
	oldSub, hadSub := l.subst[p]
	oldDef, hadDef := l.locals[p]
	if sub != nil {
		l.subst[p] = *sub
	} else {
		delete(l.subst, p)
		l.locals[p] = def
	}
	return func() {
		if hadSub {
			l.subst[p] = oldSub
		} else {
			delete(l.subst, p)
		}
		if hadDef {
			l.locals[p] = oldDef
		} else if sub == nil {
			delete(l.locals, p)
		}
	}
}

// asCaller lowers with owner set to the caller's binding.
func (l *Lowerer) asCaller(owner string, f func() Expr) Expr {
	saved := l.owner
	l.owner = owner
	e := f()
	l.owner = saved
	return e
}

// substituted returns the argument a parameter stands for, if any.
func (l *Lowerer) substituted(e syntax.Expression) (substitution, bool) {
	n, ok := e.(*syntax.Name)
	if !ok || len(l.subst) == 0 {
		return substitution{}, false
	}
	fact := l.res.Uses[n]
	if fact.Kind != syntax.ResolveLocal {
		return substitution{}, false
	}
	p, ok := fact.Def.(*syntax.Name)
	if !ok {
		return substitution{}, false
	}
	s, ok := l.subst[p]
	return s, ok
}

// isAtom reports whether an argument can be substituted at every use: lowering
// it again builds no work to share. A name that is itself a substituted
// parameter is an atom only if what it stands for is.
func (l *Lowerer) isAtom(e syntax.Expression) bool {
	if s, ok := l.substituted(unannotate(e)); ok {
		return l.isAtom(s.expr)
	}
	switch unannotate(e).(type) {
	case *syntax.Name, *syntax.QualifiedName, *syntax.NumberLiteral, *syntax.StringLiteral:
		return true
	case *syntax.ConRef:
		return true
	}
	return false
}

// countUses counts the uses of the variable x in e, and reports whether one of
// them is under a lambda that is not matched on the spot (a lambda literal in
// head position of a one-argument application or a pipe stage, which lowering
// turns into an inline match). The first layers lambdas of e are the inlined
// function's next parameters, lowered on the spot too.
func countUses(e syntax.Expression, layers int, x *syntax.Name, res *syntax.Resolution) (int, bool) {
	transparent := map[*syntax.Lambda]bool{}
	var markLayers func(e syntax.Expression, n int)
	markLayers = func(e syntax.Expression, n int) {
		if lam, ok := unannotate(e).(*syntax.Lambda); ok && n > 0 {
			transparent[lam] = true
			for _, c := range reachableCases(lam) {
				markLayers(c.Expression, n-1)
			}
		}
	}
	markLayers(e, layers)
	var lambdas []*syntax.Lambda
	var uses []source.SourcePos
	syntax.Traverse(e, func(n syntax.Node) {
		switch n := n.(type) {
		case *syntax.Operation:
			switch n.Operator {
			case ">":
				for _, o := range n.Operands[1:] {
					if lam, ok := unannotate(o).(*syntax.Lambda); ok {
						transparent[lam] = true
					}
				}
			case "<":
				for _, o := range n.Operands[:len(n.Operands)-1] {
					if lam, ok := unannotate(o).(*syntax.Lambda); ok {
						transparent[lam] = true
					}
				}
			case "":
				if lam, ok := unannotate(n.Operands[0]).(*syntax.Lambda); ok && len(n.Operands) == 2 {
					transparent[lam] = true
				}
			}
		case *syntax.Lambda:
			lambdas = append(lambdas, n)
		case *syntax.Name:
			if fact := res.Uses[n]; fact.Kind == syntax.ResolveLocal && fact.Def == x {
				uses = append(uses, n.Pos)
			}
		}
	}, nil)
	under := false
	for _, lam := range lambdas {
		if transparent[lam] {
			continue
		}
		span := syntax.NodePos(lam)
		for _, u := range uses {
			if u.Start >= span.Start && u.Start < span.Start+span.Length {
				under = true
			}
		}
	}
	return len(uses), under
}
