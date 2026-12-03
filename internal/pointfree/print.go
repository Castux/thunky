package pointfree

import (
	"strconv"
	"strings"
)

// Style selects the operators the printer uses for composition and for an
// application chain.
type Style int

const (
	// Forward prints composition with *> and application chains with >:
	// g *> f, and x > g > f for f (g x). Values flow left to right.
	Forward Style = iota
	// Math prints composition with <* and application chains with <:
	// f <* g, and f < g < x for f (g x).
	Math
)

// Print renders a term as Thunky source.
func Print(t Term, style Style) string {
	p := printer{style: style}
	p.term(t, levelTop)
	return p.sb.String()
}

// Syntactic contexts, from loosest to tightest. The four operators share one
// level and do not mix, so an operator chain inside an operand is bracketed.
const (
	levelTop     = iota // anything: lambda, let, operator chain
	levelOperand        // operand of an operator: application or atom
	levelArg            // argument of an application: atom only
)

type printer struct {
	sb    strings.Builder
	style Style
}

func (p *printer) w(s string) { p.sb.WriteString(s) }

func (p *printer) open(cond bool) {
	if cond {
		p.w("(")
	}
}

func (p *printer) close(cond bool) {
	if cond {
		p.w(")")
	}
}

// pipeView reads f1 (f2 (… (fn x))) as the pipeline x > fn > … > f1, and a
// composition in function position the same way: (g *> f) x is x > g > f.
// The innermost plain application stays whole, so f (g x) is not a pipeline
// but f (g (h x)) is h x > g > f. Stages are returned in flow order.
func pipeView(t Term) (Term, []Term) {
	app, ok := t.(App)
	if !ok || len(chain(t)) > 1 {
		return t, nil
	}
	if fs := chain(app.F); len(fs) > 1 {
		val, stages := pipeView(app.X)
		for i := len(fs) - 1; i >= 0; i-- {
			stages = append(stages, fs[i])
		}
		return val, stages
	}
	if _, isLam := app.F.(Lam); isLam {
		return t, nil
	}
	if inner, ok := app.X.(App); ok && len(chain(inner)) == 1 {
		val, stages := pipeView(inner)
		return val, append(stages, app.F)
	}
	return t, nil
}

func (p *printer) term(t Term, level int) {
	// A composition chain: g *> f, or f <* g.
	if fs := chain(t); len(fs) > 1 {
		flow := make([]Term, len(fs))
		for i, f := range fs {
			flow[len(fs)-1-i] = f
		}
		p.open(level > levelTop)
		p.operatorChain(flow, "*>", "<*")
		p.close(level > levelTop)
		return
	}

	switch t := t.(type) {
	case Var:
		p.w(t.Name)
	case Global:
		if t.Module != "" {
			p.w(t.Module + ".")
		}
		p.w(t.Name)
	case Num:
		p.w(strconv.FormatFloat(t.Value, 'f', -1, 64))
	case Str:
		p.w(quote(t.Value))
	case Tuple:
		if elems, ok := listShape(t); ok {
			p.term(List{elems}, level)
			return
		}
		p.elems(t.Elems, ", ", "")
	case List:
		if len(t.Elems) == 1 {
			p.elems(t.Elems, "; ", ";")
		} else {
			p.elems(t.Elems, "; ", "")
		}
	case Lam:
		if len(t.Cases) == 1 {
			p.open(level > levelTop)
			p.lamCase(t.Cases[0])
			p.close(level > levelTop)
			return
		}
		p.w("{ ")
		for i, c := range t.Cases {
			if i > 0 {
				p.w(", ")
			}
			p.lamCase(c)
		}
		p.w(" }")
	case Let:
		p.open(level > levelTop)
		p.w("let ")
		for i, b := range t.Binds {
			if i > 0 {
				p.w(", ")
			}
			p.w(b.Name + " = ")
			p.term(b.Expr, levelTop)
		}
		p.w(" in ")
		p.term(t.Body, levelTop)
		p.close(level > levelTop)
	case App:
		if val, stages := pipeView(t); len(stages) >= 2 {
			// Forward: val > s1 > … > sn.  Math: sn < … < s1 < val.
			p.open(level > levelTop)
			p.operatorChain(append([]Term{val}, stages...), ">", "<")
			p.close(level > levelTop)
			return
		}
		head, args := spine(t)
		p.open(level > levelOperand)
		p.term(head, levelArg)
		for _, a := range args {
			p.w(" ")
			p.term(a, levelArg)
		}
		p.close(level > levelOperand)
	}
}

// operatorChain prints items in flow order (first applied first) with the
// forward operator, or reversed with the mathematical one.
func (p *printer) operatorChain(flow []Term, forward, math string) {
	op := forward
	items := flow
	if p.style == Math {
		op = math
		items = make([]Term, len(flow))
		for i, f := range flow {
			items[len(flow)-1-i] = f
		}
	}
	for i, it := range items {
		if i > 0 {
			p.w(" " + op + " ")
		}
		p.term(it, levelOperand)
	}
}

func (p *printer) elems(ts []Term, sep, trailer string) {
	p.w("[")
	for i, e := range ts {
		if i > 0 {
			p.w(sep)
		}
		p.term(e, levelTop)
	}
	p.w(trailer + "]")
}

func (p *printer) lamCase(c Case) {
	p.pattern(c.Pat)
	p.w(" -> ")
	p.term(c.Body, levelTop)
}

func (p *printer) pattern(pat Pattern) {
	switch q := pat.(type) {
	case PVar:
		p.w(q.Name)
	case PNum:
		p.w(strconv.FormatFloat(q.Value, 'f', -1, 64))
	case PStr:
		p.w(quote(q.Value))
	case PTuple:
		p.w("[")
		for i, e := range q.Elems {
			if i > 0 {
				p.w(", ")
			}
			p.pattern(e)
		}
		p.w("]")
	case PList:
		p.w("[")
		for i, e := range q.Elems {
			if i > 0 {
				p.w("; ")
			}
			p.pattern(e)
		}
		if len(q.Elems) == 1 {
			p.w(";")
		}
		p.w("]")
	}
}

// quote picks a delimiter the string does not contain; the lexer has no
// escapes, and the parser accepted the literal, so one of the two works.
func quote(s string) string {
	if strings.Contains(s, `"`) {
		return "'" + s + "'"
	}
	return `"` + s + `"`
}

// listShape reports whether a tuple is a cons cell ending a list literal:
// [a, []] is [a;] and [a, [b; c]] is [a; b; c].
func listShape(t Tuple) ([]Term, bool) {
	if len(t.Elems) != 2 {
		return nil, false
	}
	switch tail := t.Elems[1].(type) {
	case Tuple:
		if len(tail.Elems) == 0 {
			return []Term{t.Elems[0]}, true
		}
		if rest, ok := listShape(tail); ok {
			return append([]Term{t.Elems[0]}, rest...), true
		}
	case List:
		return append([]Term{t.Elems[0]}, tail.Elems...), true
	}
	return nil, false
}
