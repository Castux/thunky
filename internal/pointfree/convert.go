package pointfree

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/Castux/thunky/v2/internal/syntax"
)

// reserved are the names the transformation may emit unqualified. A variable
// bound in the input with one of these names is renamed, so that an emitted
// combinator can never be captured by a lambda that survives into the output.
var reserved = map[string]bool{
	"id": true, "const": true, "flip": true, "compose": true, "ap": true,
	"fork": true, "on": true, "fix": true, "curry": true, "uncurry": true,
	"first": true, "second": true, "pair": true, "dup": true, "applyTo": true,
	"singleton": true,
	"add":       true, "mul": true, "eq": true, "neq": true, "equal": true,
	"lt": true, "gt": true, "lte": true, "gte": true, "map": true,
}

// coreCombinators are the core module's names that a qualified reference
// core.name is normalized from, so the rules recognize them.
var coreCombinators = map[string]bool{
	"id": true, "const": true, "flip": true, "compose": true, "ap": true,
	"fork": true, "on": true, "fix": true, "curry": true, "uncurry": true,
	"first": true, "second": true, "pair": true, "dup": true, "applyTo": true,
}

type converter struct {
	taken   map[string]bool // names in use: reserved, globals, and every binder so far
	globals map[string]bool // unqualified free names met during conversion
	scopes  []map[string]string
}

// convert turns a parsed expression into a Term. Free names that would collide
// with a renamed binder force a second pass with those names reserved too.
func convert(expr syntax.Expression) Term {
	extra := map[string]bool{}
	for {
		c := &converter{taken: map[string]bool{}, globals: map[string]bool{}}
		for n := range reserved {
			c.taken[n] = true
		}
		for n := range extra {
			c.taken[n] = true
		}
		t := c.expr(expr)
		clash := false
		for g := range c.globals {
			if !c.taken[g] {
				continue
			}
			if !extra[g] && !reserved[g] {
				extra[g] = true
				clash = true
			}
		}
		if !clash {
			return t
		}
	}
}

func (c *converter) fresh(name string) string {
	if !c.taken[name] {
		c.taken[name] = true
		return name
	}
	for i := 1; ; i++ {
		n := name + strconv.Itoa(i)
		if !c.taken[n] {
			c.taken[n] = true
			return n
		}
	}
}

func (c *converter) lookup(name string) (string, bool) {
	for i := len(c.scopes) - 1; i >= 0; i-- {
		if n, ok := c.scopes[i][name]; ok {
			return n, true
		}
	}
	return "", false
}

func (c *converter) push() map[string]string {
	s := map[string]string{}
	c.scopes = append(c.scopes, s)
	return s
}

func (c *converter) pop() { c.scopes = c.scopes[:len(c.scopes)-1] }

func (c *converter) expr(e syntax.Expression) Term {
	switch e := e.(type) {
	case *syntax.Name:
		if n, ok := c.lookup(e.Value); ok {
			return Var{n}
		}
		c.globals[e.Value] = true
		return Global{Name: e.Value}
	case *syntax.QualifiedName:
		if e.Module == "core" && coreCombinators[e.Value] {
			return Global{Name: e.Value}
		}
		return Global{Module: e.Module, Name: e.Value}
	case *syntax.NumberLiteral:
		return Num{e.Value}
	case *syntax.ConRef:
		return Global{Module: e.Module, Name: e.Value}
	case *syntax.Annot:
		// Annotations are erased; the point-free form is checked anew.
		return c.expr(e.Expr)
	case *syntax.StringLiteral:
		return Str{e.Value}
	case *syntax.TupleExpr:
		return Tuple{c.exprs(e.SubExpressions)}
	case *syntax.List:
		return List{c.exprs(e.SubExpressions)}
	case *syntax.Lambda:
		cases := make([]Case, len(e.Cases))
		for i, lc := range e.Cases {
			scope := c.push()
			p := c.pattern(lc.Pattern, scope)
			cases[i] = Case{p, c.expr(lc.Expression)}
			c.pop()
		}
		return Lam{Cases: cases, Partial: e.Partial}
	case *syntax.Operation:
		return c.operation(e)
	case *syntax.Let:
		scope := c.push()
		names := make([]string, len(e.Bindings))
		for i, b := range e.Bindings {
			names[i] = c.fresh(b.Name.Value)
			scope[b.Name.Value] = names[i]
		}
		binds := make([]Bind, len(e.Bindings))
		for i, b := range e.Bindings {
			binds[i] = Bind{names[i], c.expr(b.Expression)}
		}
		body := c.expr(e.Expression)
		c.pop()
		return desugarLet(binds, body)
	}
	panic(fmt.Sprintf("pointfree: unexpected expression %T", e))
}

func (c *converter) exprs(es []syntax.Expression) []Term {
	out := make([]Term, len(es))
	for i, e := range es {
		out[i] = c.expr(e)
	}
	return out
}

func (c *converter) pattern(p syntax.Pattern, scope map[string]string) Pattern {
	switch p := p.(type) {
	case *syntax.Name:
		n := c.fresh(p.Value)
		scope[p.Value] = n
		return PVar{n}
	case *syntax.NumberLiteral:
		return PNum{p.Value}
	case *syntax.Wildcard:
		return PWild{}
	case *syntax.AsPattern:
		inner := c.pattern(p.Pattern, scope)
		n := c.fresh(p.Name.Value)
		scope[p.Name.Value] = n
		return PAs{inner, n}
	case *syntax.ConPattern:
		out := make([]Pattern, len(p.Args))
		for i, s := range p.Args {
			out[i] = c.pattern(s, scope)
		}
		return PCon{p.Con.Module, p.Con.Value, out}
	case *syntax.TuplePattern:
		out := make([]Pattern, len(p.SubPatterns))
		for i, s := range p.SubPatterns {
			out[i] = c.pattern(s, scope)
		}
		return PTuple{out}
	}
	panic(fmt.Sprintf("pointfree: unexpected pattern %T", p))
}

// operation desugars application and the four operators:
//
//	a > b > c    = c (b a)
//	a < b < c    = a (b c)
//	a *> b *> c  = compose c (compose b a)
//	a <* b <* c  = compose a (compose b c)
func (c *converter) operation(e *syntax.Operation) Term {
	ops := c.exprs(e.Operands)
	n := len(ops)
	switch e.Operator {
	case "":
		return apps(ops[0], ops[1:]...)
	case ">":
		acc := ops[0]
		for _, f := range ops[1:] {
			acc = App{f, acc}
		}
		return acc
	case "<":
		acc := ops[n-1]
		for i := n - 2; i >= 0; i-- {
			acc = App{ops[i], acc}
		}
		return acc
	case "*>":
		acc := ops[0]
		for _, f := range ops[1:] {
			acc = compose(f, acc)
		}
		return acc
	case "<*":
		acc := ops[n-1]
		for i := n - 2; i >= 0; i-- {
			acc = compose(ops[i], acc)
		}
		return acc
	}
	panic("pointfree: unknown operator " + e.Operator)
}

// desugarLet splits the bindings into strongly connected components and nests
// them in dependency order:
//
//   - a non-recursive binding becomes (x -> rest) e, or is inlined when x is
//     used once and not under a lambda (so no per-call work is duplicated);
//   - a self-recursive binding becomes (x -> rest) (fix (x -> e));
//   - a mutually recursive group stays a Let.
func desugarLet(binds []Bind, body Term) Term {
	sccs := components(binds)
	result := body
	// components returns dependencies first; wrap from the last one outward.
	for i := len(sccs) - 1; i >= 0; i-- {
		group := sccs[i]
		if len(group) > 1 {
			result = Let{group, result}
			continue
		}
		b := group[0]
		rhs := b.Expr
		if occurs(b.Name, rhs) {
			rhs = App{comb("fix"), Lam{Cases: []Case{{PVar{b.Name}, rhs}}}}
		}
		n, inLam := countUses(b.Name, result, false)
		switch {
		case n == 0:
			// Dead binding: dropping it is exactly what laziness would do.
		case n == 1 && !inLam:
			result = subst(b.Name, rhs, result)
		default:
			result = App{Lam{Cases: []Case{{PVar{b.Name}, result}}}, rhs}
		}
	}
	return result
}

// components is Tarjan's algorithm over the "refers to" relation between
// bindings; it yields the SCCs with each one after everything it refers to.
func components(binds []Bind) [][]Bind {
	n := len(binds)
	index := make([]int, n)
	low := make([]int, n)
	onStack := make([]bool, n)
	for i := range index {
		index[i] = -1
	}
	var stack []int
	var out [][]Bind
	counter := 0

	var visit func(v int)
	visit = func(v int) {
		index[v], low[v] = counter, counter
		counter++
		stack = append(stack, v)
		onStack[v] = true
		for w := 0; w < n; w++ {
			if !occurs(binds[w].Name, binds[v].Expr) {
				continue
			}
			if index[w] < 0 {
				visit(w)
				low[v] = min(low[v], low[w])
			} else if onStack[w] {
				low[v] = min(low[v], index[w])
			}
		}
		if low[v] == index[v] {
			var members []int
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				members = append(members, w)
				if w == v {
					break
				}
			}
			// Keep a surviving group in source order.
			slices.Sort(members)
			group := make([]Bind, len(members))
			for i, w := range members {
				group[i] = binds[w]
			}
			out = append(out, group)
		}
	}
	for v := 0; v < n; v++ {
		if index[v] < 0 {
			visit(v)
		}
	}
	return out
}
