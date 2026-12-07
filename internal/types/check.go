package types

import (
	"fmt"
	"sort"

	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
)

// Checker holds the state of one type-checking run.
type Checker struct {
	res *syntax.Resolution

	level  int
	nextID int

	env      map[syntax.Node]*Scheme // *Binding or pattern *Name → its type
	ctors    map[*syntax.Ctor]*Scheme
	builtins map[string]*Scheme

	tyvars    []map[string]*TVar // signature variables in scope, innermost last
	expanding []*syntax.AliasDecl
	badSigs   map[*syntax.Binding]bool // signatures that failed to convert

	// Overloaded names (overload.go): the choices still to make, the lambdas
	// whose exhaustiveness waits on a constructor choice, each constructor's
	// module (for messages), and the undo log of a trial unification.
	pending    []*pending
	deferred   []*syntax.Lambda
	ctorModule map[*syntax.Ctor]string
	trail      *[]func()

	Errors int

	// Bindings records every binding checked, with its final type, for
	// --dump-types.
	Bindings []BindingType

	// Facts behind some diagnostics, for tools that offer fixes (the language
	// server): each ambiguous use with the candidates that fit, each unused
	// import, and each binding whose `!` mark disagrees with what it can reach.
	Ambiguities []Ambiguity
	Unused      []*syntax.Name
	Marks       []Mark
}

// An Ambiguity is a use of an overloaded name that several candidates fit at
// the top level. Labels are the candidates' qualified names ("list.remove").
type Ambiguity struct {
	Pos    source.SourcePos
	Name   string
	Labels []string
}

// A Mark is a binding whose `!` mark is wrong: Partial tells which way.
type Mark struct {
	Binding *syntax.Binding
	Partial bool // the binding is partial and lacks its `!`
}

// SchemeOf is the type of a binding or a pattern variable, or nil.
func (c *Checker) SchemeOf(n syntax.Node) *Scheme { return c.env[n] }

// CtorScheme is the type of a constructor.
func (c *Checker) CtorScheme(ctor *syntax.Ctor) *Scheme { return c.ctors[ctor] }

// BuiltinScheme is the type of a builtin, or nil.
func (c *Checker) BuiltinScheme(name string) *Scheme { return c.builtins[name] }

// IsError reports whether s stands for a type that could not be inferred.
func IsError(s *Scheme) bool { return s == nil || s == errorScheme }

// BindingType is one binding's type as checked: inferred, or declared by its
// signature.
type BindingType struct {
	Binding *syntax.Binding
	Scheme  *Scheme
	Module  *syntax.Module // nil for a local binding or the program's
}

// abort is the panic value that abandons the binding group being checked
// after an error has been reported.
type abort struct{}

func (c *Checker) report(pos source.SourcePos, msg string) {
	source.Log(msg, pos, source.SeverityError)
	c.Errors++
}

// fail reports an error and abandons the current binding group.
func (c *Checker) fail(pos source.SourcePos, msg string) {
	c.report(pos, msg)
	panic(abort{})
}

// guard runs f, absorbing an abort and restoring the level and the type
// variable scope. It reports whether f completed.
func (c *Checker) guard(f func()) (ok bool) {
	level, depth, pend := c.level, len(c.tyvars), len(c.pending)
	defer func() {
		if r := recover(); r != nil {
			if _, isAbort := r.(abort); !isAbort {
				panic(r)
			}
			c.level, c.tyvars = level, c.tyvars[:depth]
			if len(c.pending) > pend {
				c.pending = c.pending[:pend]
			}
			ok = false
		}
	}()
	f()
	return true
}

// errorScheme is given to a binding whose definition failed to check: ∀a. a
// fits every use, so one error does not cascade into its users.
var errorScheme = &Scheme{N: 1, Body: &TGen{Index: 0}}

// Check type-checks a resolved program and its modules.
func Check(program *syntax.Program, modules map[string]*syntax.Module, res *syntax.Resolution) *Checker {
	c := &Checker{
		res:   res,
		env:   make(map[syntax.Node]*Scheme),
		ctors: make(map[*syntax.Ctor]*Scheme),

		badSigs:    make(map[*syntax.Binding]bool),
		ctorModule: make(map[*syntax.Ctor]string),
	}

	names := make([]string, 0, len(modules))
	for n := range modules {
		names = append(names, n)
	}
	sort.Strings(names)

	// Every type declaration, wherever it is, before any expression.
	var typeDecls []*syntax.TypeDecl
	var aliasDecls []*syntax.AliasDecl
	collect := func(root syntax.Node) {
		syntax.Traverse(root, func(n syntax.Node) {
			switch d := n.(type) {
			case *syntax.TypeDecl:
				typeDecls = append(typeDecls, d)
			case *syntax.AliasDecl:
				aliasDecls = append(aliasDecls, d)
			}
		}, nil)
	}
	for _, n := range names {
		collect(modules[n])
		for _, t := range modules[n].AllTypes() {
			for _, ctor := range t.Ctors {
				c.ctorModule[ctor] = n
			}
		}
	}
	collect(program)
	c.declareTypes(typeDecls, aliasDecls)
	c.builtinSchemes()

	// Module bindings of the whole program form one graph: imports may be
	// circular, so components are computed across modules.
	var all []*syntax.Binding
	for _, n := range names {
		all = append(all, modules[n].AllBindings()...)
	}
	c.checkGroups(all, true)

	c.guard(func() { c.infer(program.Body) })
	c.resolvePending(0, true)
	if c.Errors == 0 {
		c.checkPartial(modules, program)
	}
	if c.Errors == 0 {
		c.warnUnusedImports(program, modules)
	}
	return c
}

// isFull reports whether a binding has a signature without holes: such a
// binding enters the environment with its declared scheme before its group is
// checked, which cuts its incoming edges (and gives polymorphic recursion).
func (c *Checker) isFull(b *syntax.Binding) bool {
	sig, ok := c.res.Sigs[b]
	return ok && !hasHoles(sig.Type)
}

// checkGroups checks a list of mutually visible bindings (a let's, or every
// module's): it splits them into strongly connected components of the
// reference graph and checks them in dependency order, generalizing after each.
func (c *Checker) checkGroups(binds []*syntax.Binding, top bool) {
	inGroup := make(map[*syntax.Binding]bool, len(binds))
	for _, b := range binds {
		inGroup[b] = true
	}

	// Fully annotated bindings are known before anything is checked.
	for _, b := range binds {
		if c.isFull(b) {
			b := b
			c.env[b] = errorScheme
			if !c.guard(func() {
				c.level++
				t, _ := c.signatureType(c.res.Sigs[b].Type)
				c.level--
				c.env[b] = c.generalize(t)
			}) {
				// The signature is broken and already reported: its binding
				// keeps the error scheme, and its body is checked on its own.
				c.badSigs[b] = true
			}
		}
	}

	edges := func(b *syntax.Binding) []*syntax.Binding {
		var out []*syntax.Binding
		syntax.Traverse(b.Expression, func(n syntax.Node) {
			var def *syntax.Binding
			switch x := n.(type) {
			case *syntax.Name:
				if fact, ok := c.res.Uses[x]; ok && fact.Kind != syntax.ResolveBuiltin {
					def, _ = fact.Def.(*syntax.Binding)
				}
				for _, fact := range c.res.Overloads[x] {
					if d, isB := fact.Def.(*syntax.Binding); isB && inGroup[d] && !c.isFull(d) {
						out = append(out, d)
					}
				}
			case *syntax.QualifiedName:
				def = c.res.Quals[x]
			}
			if def != nil && inGroup[def] && !c.isFull(def) {
				out = append(out, def)
			}
		}, nil)
		return out
	}

	for _, comp := range sccs(binds, edges) {
		c.checkComponent(comp, top)
	}
}

func (c *Checker) checkComponent(comp []*syntax.Binding, top bool) {
	var mod *syntax.Module
	if top {
		mod = c.res.ModuleOf[comp[0]]
	}
	start := len(c.pending)
	ok := c.guard(func() {
		c.level++
		monos := make(map[*syntax.Binding]Type)
		scopes := make(map[*syntax.Binding]map[string]*TVar)
		for _, b := range comp {
			if c.isFull(b) {
				continue
			}
			v := c.newVar()
			monos[b] = v
			c.env[b] = mono(v)
			if sig, has := c.res.Sigs[b]; has {
				t, own := c.signatureType(sig.Type)
				c.unifyAt(syntax.NodePos(sig.Type), v, t, "signature")
				scopes[b] = own
			}
		}
		for _, b := range comp {
			if c.badSigs[b] {
				c.infer(b.Expression)
				continue
			}
			if c.isFull(b) {
				expected, own := c.instantiateRigid(c.env[b])
				c.tyvars = append(c.tyvars, own)
				actual := c.infer(b.Expression)
				c.matchSignature(b, expected, actual)
				c.tyvars = c.tyvars[:len(c.tyvars)-1]
				continue
			}
			c.tyvars = append(c.tyvars, scopes[b])
			actual := c.infer(b.Expression)
			if sig, has := c.res.Sigs[b]; has {
				c.matchSignature(b, monos[b], actual)
				_ = sig
			} else {
				c.unifyAt(syntax.NodePos(b.Expression), monos[b], actual, "recursive use")
			}
			c.tyvars = c.tyvars[:len(c.tyvars)-1]
		}
		c.resolvePending(start, top)
		c.level--
		c.pinPending(start)
		for _, b := range comp {
			if !c.isFull(b) {
				c.env[b] = c.generalize(monos[b])
			}
		}
	})
	for _, b := range comp {
		if !ok && !c.isFull(b) {
			c.env[b] = errorScheme
		}
		c.Bindings = append(c.Bindings, BindingType{Binding: b, Scheme: c.env[b], Module: mod})
	}
}

// matchSignature checks a definition's type against its signature's.
func (c *Checker) matchSignature(b *syntax.Binding, expected, actual Type) {
	if err := c.unify(expected, actual); err != nil {
		p := newPrinter()
		p.reserve(expected)
		p.reserve(actual)
		exp, act := p.typ(expected, 0), p.typ(actual, 0)
		msg := fmt.Sprintf("%s does not match its signature\n  signature:  %s\n  definition: %s", b.Name.Value, exp, act)
		msg += c.detail(p, err, exp, act) + p.aliasNotes()
		c.fail(syntax.NodePos(b.Expression), msg)
	}
}

// unifyAt unifies expected with actual, failing at pos with a message naming
// what was being checked.
func (c *Checker) unifyAt(pos source.SourcePos, expected, actual Type, what string) {
	if err := c.unify(expected, actual); err != nil {
		p := newPrinter()
		p.reserve(expected)
		p.reserve(actual)
		exp, act := p.typ(expected, 0), p.typ(actual, 0)
		msg := fmt.Sprintf("type mismatch in %s\n  expected: %s\n  found:    %s", what, exp, act)
		msg += c.detail(p, err, exp, act) + p.aliasNotes()
		c.fail(pos, msg)
	}
}

// detail explains the innermost clash, when it is not the whole types.
func (c *Checker) detail(p *printer, err *unifyError, exp, act string) string {
	switch err.reason {
	case "infinite":
		return fmt.Sprintf("\n  (%s would have to contain itself)", p.typ(err.a, 0))
	case "escape":
		return fmt.Sprintf("\n  (type variable %s of a signature would escape its scope)", p.typ(err.b, 0))
	}
	a, b := pruneVars(err.a), pruneVars(err.b)
	if v, ok := prune(a).(*TVar); ok && v.Rigid {
		return fmt.Sprintf("\n  (%s is a variable of the signature: the definition must work for every %s, not only %s)", v.Name, v.Name, p.typ(b, 0))
	}
	if v, ok := prune(b).(*TVar); ok && v.Rigid {
		return fmt.Sprintf("\n  (%s is a variable of the signature: the definition must work for every %s, not only %s)", v.Name, v.Name, p.typ(a, 0))
	}
	x, y := p.typ(a, 0), p.typ(b, 0)
	if (x == exp && y == act) || (x == act && y == exp) {
		return ""
	}
	return fmt.Sprintf("\n  (%s does not match %s)", x, y)
}

// --- expressions ---

func (c *Checker) infer(expr syntax.Expression) Type {
	switch e := expr.(type) {
	case *syntax.NumberLiteral:
		return numberType

	case *syntax.StringLiteral:
		t := Type(&TCon{Decl: c.res.List, Args: []Type{numberType}})
		if c.res.String != nil {
			t = &TAlias{Decl: c.res.String, Body: t}
		}
		return t

	case *syntax.Name:
		if facts, ok := c.res.Overloads[e]; ok {
			return c.overloaded(e.Value, e.Pos, c.valueCandidates(e, facts))
		}
		fact := c.res.Uses[e]
		if fact.Kind == syntax.ResolveBuiltin {
			return c.instantiate(c.builtins[e.Value])
		}
		s := c.env[fact.Def]
		if s == nil {
			panic("types: no type for " + e.Value)
		}
		return c.instantiate(s)

	case *syntax.QualifiedName:
		if n, ok := c.res.BuiltinQuals[e]; ok {
			return c.instantiate(c.builtins[n.Value])
		}
		s := c.env[c.res.Quals[e]]
		if s == nil {
			panic("types: no type for " + e.Module + "." + e.Value)
		}
		return c.instantiate(s)

	case *syntax.ConRef:
		if ctors, ok := c.res.ConOverloads[e]; ok {
			return c.overloaded(e.Value, e.Start, c.ctorCandidates(e, ctors))
		}
		return c.instantiate(c.ctors[c.res.Cons[e]])

	case *syntax.TupleExpr:
		elems := make([]Type, len(e.SubExpressions))
		for i, sub := range e.SubExpressions {
			elems[i] = c.inferRecover(sub)
		}
		return &TTuple{Elems: elems}

	case *syntax.List:
		elem := c.newVar()
		for i, sub := range e.SubExpressions {
			what := "list element"
			if i > 0 {
				what = "list element (the elements before it decide the list's type)"
			}
			c.guard(func() { c.unifyAt(syntax.NodePos(sub), elem, c.infer(sub), what) })
		}
		return &TCon{Decl: c.res.List, Args: []Type{elem}}

	case *syntax.Lambda:
		return c.inferLambda(e)

	case *syntax.Operation:
		return c.inferOperation(e)

	case *syntax.Let:
		c.checkGroups(e.Bindings, false)
		return c.infer(e.Expression)

	case *syntax.Annot:
		c.level++
		t, own := c.signatureType(e.Type)
		c.tyvars = append(c.tyvars, own)
		actual := c.infer(e.Expr)
		c.unifyAt(syntax.NodePos(e.Expr), t, actual, "annotated expression")
		c.tyvars = c.tyvars[:len(c.tyvars)-1]
		c.level--
		return c.instantiate(c.generalize(t))
	}
	panic(fmt.Sprintf("types: unexpected expression %T", expr))
}

// inferRecover infers a sub-expression whose failure need not abandon its
// enclosing binding: after reporting, it stands for an unknown type, so the
// check goes on and reports the independent errors around it.
func (c *Checker) inferRecover(e syntax.Expression) Type {
	var t Type
	if !c.guard(func() { t = c.infer(e) }) {
		return c.newVar()
	}
	return t
}

// listOf is the type of a list literal over the given constructors, whose
// elements have type elem: the result type of the Cons constructor applied to
// elem.
func (c *Checker) inferLambda(lam *syntax.Lambda) Type {
	arg, res := c.newVar(), c.newVar()
	for i, lc := range lam.Cases {
		c.guard(func() {
			pt := c.inferPattern(lc.Pattern)
			what := "pattern"
			if i > 0 {
				what = "pattern (the cases before it decide the argument's type)"
			}
			c.unifyAt(syntax.NodePos(lc.Pattern), arg, pt, what)
			bt := c.infer(lc.Expression)
			what = "case result"
			if i > 0 {
				what = "case result (the cases before it decide the result's type)"
			}
			c.unifyAt(syntax.NodePos(lc.Expression), res, bt, what)
		})
	}
	if c.patternsChosen(lam) {
		c.checkExhaustive(lam)
	} else {
		c.deferred = append(c.deferred, lam)
	}
	return &TFun{From: arg, To: res}
}

func (c *Checker) inferPattern(p syntax.Pattern) Type {
	switch x := p.(type) {
	case *syntax.Name:
		v := c.newVar()
		c.env[x] = mono(v)
		return v
	case *syntax.Wildcard:
		return c.newVar()
	case *syntax.NumberLiteral:
		return numberType
	case *syntax.TuplePattern:
		elems := make([]Type, len(x.SubPatterns))
		for i, sub := range x.SubPatterns {
			elems[i] = c.inferPattern(sub)
		}
		return &TTuple{Elems: elems}
	case *syntax.AsPattern:
		t := c.inferPattern(x.Pattern)
		c.env[x.Name] = mono(t)
		return t
	case *syntax.ConPattern:
		if ctors, ok := c.res.ConOverloads[x.Con]; ok {
			if _, chosen := c.res.Cons[x.Con]; !chosen {
				var sameArity []*syntax.Ctor
				for _, ctor := range ctors {
					if len(ctor.Fields) == len(x.Args) {
						sameArity = append(sameArity, ctor)
					}
				}
				switch len(sameArity) {
				case 0:
					c.fail(syntax.NodePos(x), fmt.Sprintf("no constructor %s has %d field%s", x.Con.Value, len(x.Args), plural(len(x.Args))))
				case 1:
					c.res.Cons[x.Con] = sameArity[0]
				default:
					// The constructor is chosen by the type of the whole pattern.
					t := Type(c.newVar())
					result := t
					args := make([]Type, len(x.Args))
					for i, sub := range x.Args {
						args[i] = c.inferPattern(sub)
					}
					for i := len(args) - 1; i >= 0; i-- {
						t = &TFun{From: args[i], To: t}
					}
					c.overloadedAt(x.Con.Value, x.Con.Start, c.ctorCandidates(x.Con, sameArity), t)
					return result
				}
			}
		}
		ctor := c.res.Cons[x.Con]
		if len(x.Args) != len(ctor.Fields) {
			c.fail(syntax.NodePos(x), fmt.Sprintf("constructor %s has %d field%s, the pattern gives %d",
				ctor.Name.Value, len(ctor.Fields), plural(len(ctor.Fields)), len(x.Args)))
		}
		t := c.instantiate(c.ctors[ctor])
		for i, sub := range x.Args {
			fn := prune(t).(*TFun)
			c.unifyAt(syntax.NodePos(sub), fn.From, c.inferPattern(sub),
				fmt.Sprintf("field %d of %s", i+1, ctor.Name.Value))
			t = fn.To
		}
		return t
	}
	panic(fmt.Sprintf("types: unexpected pattern %T", p))
}

// describe names an expression for messages: its source name when it has one.
func describe(e syntax.Expression) string {
	switch x := e.(type) {
	case *syntax.Name:
		return x.Value
	case *syntax.QualifiedName:
		return x.Module + "." + x.Value
	case *syntax.ConRef:
		if x.Module != "" {
			return x.Module + "." + x.Value
		}
		return x.Value
	}
	return "this function"
}

// apply types the application of a function of type fn, described by head,
// to an argument of type arg; index counts the arguments (1-based) for
// messages, argPos locates the argument.
func (c *Checker) apply(fn Type, head syntax.Expression, headType Type, index int, arg Type, argPos source.SourcePos, piped bool) Type {
	f := prune(fn)
	if v, ok := f.(*TVar); ok && !v.Rigid {
		from, to := c.newVar(), c.newVar()
		c.bind(v, &TFun{From: from, To: to})
		f = prune(fn)
	}
	ft, ok := f.(*TFun)
	if !ok {
		p := newPrinter()
		p.reserve(headType)
		if index > 1 {
			c.fail(argPos, fmt.Sprintf("%s is applied to too many arguments\n  its type: %s%s", describe(head), p.typ(headType, 0), p.aliasNotes()))
		}
		c.fail(argPos, fmt.Sprintf("%s is not a function\n  its type: %s%s", describe(head), p.typ(headType, 0), p.aliasNotes()))
	}
	what := fmt.Sprintf("argument %d of %s", index, describe(head))
	if piped {
		what = fmt.Sprintf("the value piped into %s", describe(head))
	}
	c.unifyAt(argPos, ft.From, arg, what)
	return ft.To
}

func (c *Checker) inferOperation(op *syntax.Operation) Type {
	ops := op.Operands
	switch op.Operator {
	case "":
		t := c.infer(ops[0])
		headType := t
		for i, arg := range ops[1:] {
			t = c.apply(t, ops[0], headType, i+1, c.inferRecover(arg), syntax.NodePos(arg), false)
		}
		return t
	case ">":
		// a > f > g = g (f a)
		val := c.infer(ops[0])
		for _, f := range ops[1:] {
			ft := c.infer(f)
			val = c.apply(ft, f, ft, 1, val, syntax.NodePos(f), true)
		}
		return val
	case "<":
		// f < g < a = f (g a)
		val := c.infer(ops[len(ops)-1])
		for i := len(ops) - 2; i >= 0; i-- {
			ft := c.infer(ops[i])
			val = c.apply(ft, ops[i], ft, 1, val, syntax.NodePos(ops[i]), true)
		}
		return val
	case "*>", "<*":
		// f *> g = x -> g (f x); f <* g = x -> f (g x)
		order := make([]syntax.Expression, len(ops))
		copy(order, ops)
		if op.Operator == "<*" {
			for i, j := 0, len(order)-1; i < j; i, j = i+1, j-1 {
				order[i], order[j] = order[j], order[i]
			}
		}
		start := c.newVar()
		var val Type = start
		for _, f := range order {
			ft := c.infer(f)
			val = c.apply(ft, f, ft, 1, val, syntax.NodePos(f), true)
		}
		return &TFun{From: start, To: val}
	}
	panic("types: unexpected operator " + op.Operator)
}

// --- strongly connected components (Tarjan) ---

// sccs returns the components of the graph in dependency order: a component
// comes after every component it references.
func sccs(nodes []*syntax.Binding, edges func(*syntax.Binding) []*syntax.Binding) [][]*syntax.Binding {
	index := make(map[*syntax.Binding]int)
	low := make(map[*syntax.Binding]int)
	onStack := make(map[*syntax.Binding]bool)
	var stack []*syntax.Binding
	var out [][]*syntax.Binding
	counter := 0

	var visit func(v *syntax.Binding)
	visit = func(v *syntax.Binding) {
		index[v] = counter
		low[v] = counter
		counter++
		stack = append(stack, v)
		onStack[v] = true
		for _, w := range edges(v) {
			if _, seen := index[w]; !seen {
				visit(w)
				low[v] = min(low[v], low[w])
			} else if onStack[w] {
				low[v] = min(low[v], index[w])
			}
		}
		if low[v] == index[v] {
			var comp []*syntax.Binding
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				comp = append(comp, w)
				if w == v {
					break
				}
			}
			// Source order within a component, for stable messages.
			sort.Slice(comp, func(i, j int) bool { return before(comp[i], comp[j]) })
			out = append(out, comp)
		}
	}
	for _, n := range nodes {
		if _, seen := index[n]; !seen {
			visit(n)
		}
	}
	return out
}

func before(a, b *syntax.Binding) bool {
	pa, pb := a.Name.Pos, b.Name.Pos
	if pa.File != pb.File {
		return pa.File.Path < pb.File.Path
	}
	return pa.Start < pb.Start
}
