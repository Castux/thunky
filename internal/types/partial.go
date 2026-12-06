package types

import (
	"sort"
	"strings"

	"github.com/Castux/thunky/v2/internal/syntax"
)

// partial.go checks the `!` mark. Every match is exhaustive, so in a
// well-typed program `crash` is the one way a function can fail by itself (the
// builtins' own run-time errors aside). A module binding is partial when its
// definition mentions `crash` or a partial module binding, anywhere inside it,
// local lets and lambdas included; the least fixed point over the reference
// graph decides. A partial module binding must be named with a trailing `!`,
// and a binding so named must be partial: the mark never lies. Local names are
// free, and `unreachable` (a crash the author asserts cannot happen) does not
// make its caller partial.
//
// A function passed as an argument is blamed where it is named: `map head! l`
// makes the binding that writes it partial, while `map` stays total. Under
// laziness "partial" means "may crash when its result is forced".

// checkPartial reports every module binding whose `!` mark disagrees with
// what its definition can reach. It runs after inference, so that overloaded
// uses are resolved.
func (c *Checker) checkPartial(modules map[string]*syntax.Module) {
	var all []*syntax.Binding
	names := make([]string, 0, len(modules))
	for n := range modules {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		all = append(all, modules[n].Bindings...)
	}

	// For each binding: whether it mentions crash itself, and the module
	// bindings it mentions, in source order.
	crashes := make(map[*syntax.Binding]bool)
	deps := make(map[*syntax.Binding][]*syntax.Binding)
	for _, b := range all {
		b := b
		syntax.Traverse(b.Expression, func(n syntax.Node) {
			switch x := n.(type) {
			case *syntax.Name:
				fact, ok := c.res.Uses[x]
				if !ok {
					return
				}
				switch fact.Kind {
				case syntax.ResolveBuiltin:
					if x.Value == "crash" {
						crashes[b] = true
					}
				case syntax.ResolveModule:
					if d, isB := fact.Def.(*syntax.Binding); isB {
						deps[b] = append(deps[b], d)
					}
				}
			case *syntax.QualifiedName:
				if n, ok := c.res.BuiltinQuals[x]; ok {
					if n.Value == "crash" {
						crashes[b] = true
					}
				} else if d := c.res.Quals[x]; d != nil {
					deps[b] = append(deps[b], d)
				}
			}
		}, nil)
	}

	// reason[b] is what makes b partial: "crash", or the partial binding it
	// mentions first.
	reason := make(map[*syntax.Binding]string)
	for _, b := range all {
		if crashes[b] {
			reason[b] = "crash"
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
			c.report(b.Name.Pos, name+" can crash (through "+why+"): name it "+name+"!\n"+
				"  (or handle every case; for a case that cannot happen, use unreachable)")
		case !partial && marked:
			c.report(b.Name.Pos, name+" cannot crash: name it "+strings.TrimSuffix(name, "!"))
		}
	}
}

func qualifiedName(m *syntax.Module, b *syntax.Binding) string {
	if m == nil {
		return b.Name.Value
	}
	return m.Name + "." + b.Name.Value
}
