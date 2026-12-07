package types

import (
	"sort"
	"strings"

	"github.com/Castux/thunky/v2/internal/syntax"
)

// partial.go checks the `!` mark. Every match is exhaustive except a partial
// lambda's (`{! … }`), so in a well-typed program a partial lambda is the one
// way a function can fail by itself (the builtins' own run-time errors aside):
// it leaves cases unhandled. A named binding — a module binding or a `let`
// binding anywhere — is partial when its definition contains a partial lambda
// or mentions a partial binding, anywhere inside it; the least fixed point
// over the reference graph decides. A partial binding must be
// named with a trailing `!`, and a binding so named must be partial: the mark
// never lies. `unreachable` (a case the author knows cannot happen) and `abort`
// (a case handled by stopping the program) do not make their caller partial.
//
// A function passed as an argument is blamed where it is named: `map head! l`
// makes the binding that writes it partial, while `map` stays total. Under
// laziness "partial" means "may crash when its result is forced".

// checkPartial reports every module binding whose `!` mark disagrees with
// what its definition can reach. It runs after inference, so that overloaded
// uses are resolved.
func (c *Checker) checkPartial(modules map[string]*syntax.Module, program *syntax.Program) {
	var all []*syntax.Binding
	names := make([]string, 0, len(modules))
	for n := range modules {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		all = append(all, modules[n].AllBindings()...)
	}
	// Every let binding, in the modules and in the program.
	collectLets := func(root syntax.Node) {
		syntax.Traverse(root, func(n syntax.Node) {
			if l, ok := n.(*syntax.Let); ok {
				all = append(all, l.Bindings...)
			}
		}, nil)
	}
	for _, n := range names {
		collectLets(modules[n])
	}
	collectLets(program)

	// For each binding: whether it contains a partial lambda itself, and the
	// bindings (module or let) it mentions, in source order.
	partialHere := make(map[*syntax.Binding]bool)
	deps := make(map[*syntax.Binding][]*syntax.Binding)
	for _, b := range all {
		b := b
		syntax.Traverse(b.Expression, func(n syntax.Node) {
			switch x := n.(type) {
			case *syntax.Lambda:
				if x.Partial {
					partialHere[b] = true
				}
			case *syntax.Name:
				fact, ok := c.res.Uses[x]
				if !ok {
					return
				}
				switch fact.Kind {
				case syntax.ResolveModule, syntax.ResolveLocal:
					if d, isB := fact.Def.(*syntax.Binding); isB {
						deps[b] = append(deps[b], d)
					}
				}
			case *syntax.QualifiedName:
				if d := c.res.Quals[x]; d != nil {
					deps[b] = append(deps[b], d)
				}
			}
		}, nil)
	}

	// reason[b] is what makes b partial: "a partial lambda", or the partial
	// binding it mentions first.
	reason := make(map[*syntax.Binding]string)
	for _, b := range all {
		if partialHere[b] {
			reason[b] = "a partial lambda"
		}
	}
	for changed := true; changed; {
		changed = false
		for _, b := range all {
			if _, done := reason[b]; done {
				continue
			}
			for _, d := range deps[b] {
				if _, p := reason[d]; p {
					reason[b] = qualifiedName(c.res.ModuleOf[d], d)
					changed = true
					break
				}
			}
		}
	}

	for _, b := range all {
		name := b.Name.Value
		why, partial := reason[b]
		marked := strings.HasSuffix(name, "!")
		switch {
		case partial && !marked:
			c.Marks = append(c.Marks, Mark{Binding: b, Partial: true})
			c.report(b.Name.Pos, name+" is partial (through "+why+"): name it "+name+"!\n"+
				"  (or handle every case; for a case that cannot happen, use unreachable)")
		case !partial && marked:
			c.Marks = append(c.Marks, Mark{Binding: b})
			c.report(b.Name.Pos, name+" is not partial: name it "+strings.TrimSuffix(name, "!"))
		}
	}
}

func qualifiedName(m *syntax.Module, b *syntax.Binding) string {
	if m == nil {
		return b.Name.Value
	}
	return m.Name + "." + b.Name.Value
}
