package types

import (
	"sort"

	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
)

// unused.go warns about imports a unit never uses. It runs after inference, so
// that an overloaded name counts for the module its use was resolved to, not
// for every module that offered a candidate. A module counts as used by a unit
// when the unit names anything it declares: a binding, a constructor or a type,
// unqualified or qualified.

// warnUnusedImports reports, for the program and every module, each import
// clause entry whose module the unit never uses. Warnings do not stop
// compilation.
func (c *Checker) warnUnusedImports(program *syntax.Program, modules map[string]*syntax.Module) {
	// The module declaring each type and alias, to attribute type names and
	// constructors.
	typeModule := make(map[syntax.Node]string)
	for name, m := range modules {
		for _, t := range m.AllTypes() {
			typeModule[t] = name
		}
		for _, a := range m.AllAliases() {
			typeModule[a] = name
		}
	}

	check := func(root syntax.Node, imports []*syntax.Name) {
		if len(imports) == 0 {
			return
		}
		used := make(map[string]bool)
		syntax.Traverse(root, func(n syntax.Node) {
			switch x := n.(type) {
			case *syntax.Name:
				if fact, ok := c.res.Uses[x]; ok && fact.Kind == syntax.ResolveModule && fact.Module != nil {
					used[fact.Module.Name] = true
				}
			case *syntax.QualifiedName:
				used[x.Module] = true
			case *syntax.ConRef:
				if x.Module != "" {
					used[x.Module] = true
				} else if ctor := c.res.Cons[x]; ctor != nil {
					used[c.ctorModule[ctor]] = true
				}
			case *syntax.TName:
				if x.Module != "" {
					used[x.Module] = true
				} else if def := c.res.Types[x]; def != nil {
					used[typeModule[def]] = true
				}
			}
		}, nil)
		for _, imp := range imports {
			if !used[imp.Value] {
				c.Unused = append(c.Unused, imp)
				source.Log("warning: module "+imp.Value+" is imported but not used", imp.Pos, source.SeverityWarning)
			}
		}
	}

	check(program, program.Imports)
	names := make([]string, 0, len(modules))
	for n := range modules {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		check(modules[n], modules[n].Imports)
	}
}
