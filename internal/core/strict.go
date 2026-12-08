package core

import (
	"github.com/Castux/thunky/v2/internal/syntax"
	"github.com/Castux/thunky/v2/internal/value"
)

// Strictness analysis. A function is strict in an argument when a saturated
// call to it, evaluated to WHNF, certainly forces that argument (or does not
// terminate). The argument can then be evaluated before the call instead of
// being passed as a thunk: the callee would force it anyway, so only the order
// of evaluation changes, never whether a program terminates.
//
// The analysis is first order and works on the syntax tree, before lowering,
// so that a call site can consult its callee whatever the order the bindings
// are lowered in. It covers named bindings whose right-hand side is a lambda
// (module bindings and lets); a call is analysed only when its head is such a
// name and it is saturated (as many arguments as the lambda has layers).
//
// Recursion is handled by a fixpoint that starts from "strict in every
// argument" and only weakens: a function that loops on an argument is
// semantically strict in it, so the start is sound, and each round can only
// turn a strict argument lazy.

// strictness holds, for each analysed binding, one flag per lambda layer.
type strictness struct {
	res *syntax.Resolution
	sv  map[*syntax.Binding][]bool
}

func analyzeStrictness(program *syntax.Program, modules map[string]*syntax.Module, res *syntax.Resolution) *strictness {
	a := &strictness{res: res, sv: make(map[*syntax.Binding][]bool)}
	var bindings []*syntax.Binding
	collect := func(b *syntax.Binding) {
		if lam, ok := unannotate(b.Expression).(*syntax.Lambda); ok {
			if d := lambdaDepth(lam); d > 0 {
				flags := make([]bool, d)
				for i := range flags {
					flags[i] = true
				}
				a.sv[b] = flags
				bindings = append(bindings, b)
			}
		}
	}
	visit := func(n syntax.Node) {
		syntax.Traverse(n, func(n syntax.Node) {
			if let, ok := n.(*syntax.Let); ok {
				for _, b := range let.Bindings {
					collect(b)
				}
			}
		}, nil)
	}
	for _, mod := range modules {
		for _, b := range mod.AllBindings() {
			collect(b)
			visit(b.Expression)
		}
	}
	visit(program.Body)

	for changed := true; changed; {
		changed = false
		for _, b := range bindings {
			old := a.sv[b]
			now := a.lambdaFlags(unannotate(b.Expression).(*syntax.Lambda), len(old))
			for i := range old {
				if old[i] && !now[i] {
					old[i] = false
					changed = true
				}
			}
		}
	}
	return a
}

// lambdaDepth is the number of lambda layers every reachable case goes
// through: `x -> y -> e` has two, `{ 0 -> z -> e, n -> e }` one.
func lambdaDepth(lam *syntax.Lambda) int {
	inner := -1
	for _, c := range reachableCases(lam) {
		d := 0
		if l, ok := unannotate(c.Expression).(*syntax.Lambda); ok {
			d = lambdaDepth(l)
		}
		if inner < 0 || d < inner {
			inner = d
		}
	}
	return 1 + max(inner, 0)
}

// reachableCases are the cases a match may select: those up to and including
// the first irrefutable one.
func reachableCases(lam *syntax.Lambda) []*syntax.LambdaCase {
	for i, c := range lam.Cases {
		if !refutable(c.Pattern) {
			return lam.Cases[:i+1]
		}
	}
	return lam.Cases
}

// refutable reports whether matching a pattern forces the subject: anything
// but a variable, a wildcard, or an as-pattern over one of those. (A tuple
// pattern forces its subject too: the machine tests that it is a tuple.)
func refutable(p syntax.Pattern) bool {
	switch p := p.(type) {
	case *syntax.Name, *syntax.Wildcard:
		return false
	case *syntax.AsPattern:
		return refutable(p.Pattern)
	}
	return true
}

// wholeName is the variable a pattern binds to the whole subject, if any.
func wholeName(p syntax.Pattern) *syntax.Name {
	switch p := p.(type) {
	case *syntax.Name:
		return p
	case *syntax.AsPattern:
		return p.Name
	}
	return nil
}

// lambdaFlags computes the strictness of the first depth layers of lam.
func (a *strictness) lambdaFlags(lam *syntax.Lambda, depth int) []bool {
	cases := reachableCases(lam)
	first := cases[0]
	flags := make([]bool, depth)
	flags[0] = refutable(first.Pattern)
	if x := wholeName(first.Pattern); x != nil && !flags[0] {
		flags[0] = a.forcesApplied(first.Expression, x, depth-1)
	}
	if depth == 1 {
		return flags
	}
	// A deeper argument is forced only if every case the match may select
	// forces it.
	for i := 1; i < depth; i++ {
		flags[i] = true
	}
	for _, c := range cases {
		inner, ok := unannotate(c.Expression).(*syntax.Lambda)
		if !ok {
			return make([]bool, depth) // not reached: depth counts layers
		}
		sub := a.lambdaFlags(inner, depth-1)
		for i := 1; i < depth; i++ {
			flags[i] = flags[i] && sub[i-1]
		}
	}
	return flags
}

// forcesApplied reports whether e, applied to n more arguments (n lambda
// layers of it) and evaluated to WHNF, certainly forces x.
func (a *strictness) forcesApplied(e syntax.Expression, x *syntax.Name, n int) bool {
	if n == 0 {
		return a.forces(e, x)
	}
	lam, ok := unannotate(e).(*syntax.Lambda)
	if !ok {
		return a.forces(e, x)
	}
	for _, c := range reachableCases(lam) {
		if !a.forcesApplied(c.Expression, x, n-1) {
			return false
		}
	}
	return true
}

// forces reports whether evaluating e to WHNF certainly forces the variable
// whose binding occurrence is x.
func (a *strictness) forces(e syntax.Expression, x *syntax.Name) bool {
	switch e := unannotate(e).(type) {
	case *syntax.Name:
		fact := a.res.Uses[e]
		return fact.Kind == syntax.ResolveLocal && fact.Def == x
	case *syntax.Let:
		return a.forces(e.Expression, x)
	case *syntax.Operation:
		switch e.Operator {
		case "":
			return a.callForces(e.Operands[0], e.Operands[1:], x)
		case ">":
			n := len(e.Operands)
			return a.callForces(e.Operands[n-1], []syntax.Expression{pipeRest(">", e.Operands[:n-1])}, x)
		case "<":
			return a.callForces(e.Operands[0], []syntax.Expression{pipeRest("<", e.Operands[1:])}, x)
		}
	}
	// Literals, constructors, tuples, lists, lambdas and compositions are
	// values: evaluating them forces nothing.
	return false
}

// pipeRest is the argument a pipe stage receives: the rest of the chain.
func pipeRest(op string, operands []syntax.Expression) syntax.Expression {
	if len(operands) == 1 {
		return operands[0]
	}
	return &syntax.Operation{Operator: op, Operands: operands}
}

// callForces reports whether evaluating `head args…` to WHNF certainly forces x.
func (a *strictness) callForces(head syntax.Expression, args []syntax.Expression, x *syntax.Name) bool {
	head = unannotate(head)
	if op, ok := head.(*syntax.Operation); ok && op.Operator == "" {
		return a.callForces(op.Operands[0], append(append([]syntax.Expression(nil), op.Operands[1:]...), args...), x)
	}
	if a.forces(head, x) {
		return true
	}
	for i, ok := range a.strictArgs(head, len(args)) {
		if ok && a.forces(args[i], x) {
			return true
		}
	}
	return false
}

// strictArgs returns which of n arguments a call to head certainly forces, or
// nil if it is not known.
func (a *strictness) strictArgs(head syntax.Expression, n int) []bool {
	switch h := unannotate(head).(type) {
	case *syntax.Name:
		fact := a.res.Uses[h]
		switch fact.Kind {
		case syntax.ResolveBuiltin:
			// A saturated builtin forces every operand (seq its second after
			// returning it, as the evaluation goes on).
			b := value.InitialBuiltins[h.Value]
			if b == nil || n < b.Arity {
				return nil
			}
			flags := make([]bool, n)
			for i := 0; i < b.Arity; i++ {
				flags[i] = true
			}
			return flags
		default:
			if b, ok := fact.Def.(*syntax.Binding); ok {
				return saturated(a.sv[b], n)
			}
		}
	case *syntax.QualifiedName:
		if name, ok := a.res.BuiltinQuals[h]; ok {
			return a.strictArgs(name, n)
		}
		return saturated(a.sv[a.res.Quals[h]], n)
	case *syntax.Lambda:
		d := lambdaDepth(h)
		if n < d {
			return nil
		}
		return saturated(a.lambdaFlags(h, d), n)
	}
	return nil
}

// saturated extends a binding's flags to a call with n arguments, or returns
// nil if the call does not reach every layer.
func saturated(flags []bool, n int) []bool {
	if flags == nil || n < len(flags) {
		return nil
	}
	out := make([]bool, n)
	copy(out, flags)
	return out
}
