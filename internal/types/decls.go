package types

import (
	"fmt"

	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
)

// decls.go turns type expressions into types: constructor schemes from type
// declarations, alias expansion, and signatures and annotations.

var numberType = &TCon{Decl: syntax.NumberType}

// varMode says what a lowercase name in a type expression becomes.
type varMode struct {
	// params maps a declaration's parameters to its scheme's quantified
	// variables (type and alias declarations).
	params map[string]Type
	// rigid, when set, makes every name not found elsewhere a rigid variable
	// of the signature or annotation being converted, created once per name.
	rigid map[string]*TVar
	// holes allows `_` (signatures and annotations).
	holes bool
	// what names the construct, for "is not a parameter" errors.
	what string
}

// declareTypes validates every type and alias declaration and builds the
// constructor schemes. It runs before any expression is checked.
func (c *Checker) declareTypes(all []*syntax.TypeDecl, aliases []*syntax.AliasDecl) {
	for _, a := range aliases {
		c.checkParams(a.Params, "alias "+a.Name.Value)
	}
	for _, a := range aliases {
		// Expanding the body once with abstract arguments reports recursive
		// aliases and stray variables at the declaration, used or not.
		c.guard(func() {
			args := make([]Type, len(a.Params))
			for i := range args {
				args[i] = &TGen{Index: i}
			}
			c.expandAlias(a, args, syntax.NodePos(a.Type))
		})
	}
	for _, t := range all {
		c.checkParams(t.Params, "type "+t.Name.Value)
		params := make(map[string]Type)
		for i, p := range t.Params {
			params[p.Value] = &TGen{Index: i}
		}
		args := make([]Type, len(t.Params))
		names := make([]string, len(t.Params))
		for i, p := range t.Params {
			args[i] = &TGen{Index: i}
			names[i] = p.Value
		}
		result := &TCon{Decl: t, Args: args}
		for _, ctor := range t.Ctors {
			c.guard(func() {
				var ty Type = result
				for i := len(ctor.Fields) - 1; i >= 0; i-- {
					f := c.convert(ctor.Fields[i], &varMode{params: params, what: "type " + t.Name.Value})
					ty = &TFun{From: f, To: ty}
				}
				c.ctors[ctor] = &Scheme{N: len(t.Params), Names: names, Body: ty}
			})
			if c.ctors[ctor] == nil {
				c.ctors[ctor] = &Scheme{N: 1, Body: &TGen{Index: 0}}
			}
		}
	}
}

func (c *Checker) checkParams(params []*syntax.Name, what string) {
	seen := make(map[string]bool)
	for _, p := range params {
		if seen[p.Value] {
			c.report(p.Pos, "type variable "+p.Value+" appears twice in the parameters of "+what)
		}
		seen[p.Value] = true
	}
}

// convert turns a type expression into a type.
func (c *Checker) convert(te syntax.TypeExpr, m *varMode) Type {
	switch x := te.(type) {
	case *syntax.TName:
		return c.applyName(x, nil, m)
	case *syntax.TApp:
		args := make([]Type, len(x.Args))
		for i, a := range x.Args {
			args[i] = c.convert(a, m)
		}
		return c.applyName(x.Head, args, m)
	case *syntax.TFun:
		from := c.convert(x.From, m)
		return &TFun{From: from, To: c.convert(x.To, m)}
	case *syntax.TTuple:
		elems := make([]Type, len(x.Elems))
		for i, e := range x.Elems {
			elems[i] = c.convert(e, m)
		}
		return &TTuple{Elems: elems}
	case *syntax.THole:
		if !m.holes {
			c.fail(x.Pos, "_ (a hole) is only allowed in signatures and annotations")
		}
		return c.newVar()
	case *syntax.TVar:
		if t, ok := m.params[x.Name]; ok {
			return t
		}
		if m.rigid != nil {
			if v, ok := m.rigid[x.Name]; ok {
				return v
			}
			if v := c.scopedVar(x.Name); v != nil {
				return v
			}
			v := c.newRigid(x.Name)
			m.rigid[x.Name] = v
			return v
		}
		c.fail(x.Pos, "type variable "+x.Name+" is not a parameter of "+m.what)
	}
	panic(fmt.Sprintf("types: unexpected type expression %T", te))
}

// applyName resolves a named type and applies it to args, checking its arity
// and expanding aliases.
func (c *Checker) applyName(n *syntax.TName, args []Type, m *varMode) Type {
	pos := syntax.NodePos(n)
	switch d := c.res.Types[n].(type) {
	case *syntax.TypeDecl:
		if len(args) != len(d.Params) {
			c.fail(pos, arityMessage(d.Name.Value, len(d.Params), len(args)))
		}
		return &TCon{Decl: d, Args: args}
	case *syntax.AliasDecl:
		if len(args) != len(d.Params) {
			c.fail(pos, arityMessage(d.Name.Value, len(d.Params), len(args)))
		}
		return c.expandAlias(d, args, pos)
	}
	c.fail(pos, "unresolved type "+n.Name)
	return nil
}

func arityMessage(name string, want, got int) string {
	return fmt.Sprintf("type %s takes %d argument%s, given %d", name, want, plural(want), got)
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// expandAlias substitutes args for an alias's parameters in its body.
// Recursive aliases are rejected: an alias is only a name for its expansion.
func (c *Checker) expandAlias(a *syntax.AliasDecl, args []Type, use source.SourcePos) Type {
	for _, open := range c.expanding {
		if open == a {
			c.fail(a.Name.Pos, "alias "+a.Name.Value+" is recursive; declare a type instead")
		}
	}
	c.expanding = append(c.expanding, a)
	defer func() { c.expanding = c.expanding[:len(c.expanding)-1] }()
	params := make(map[string]Type)
	for i, p := range a.Params {
		params[p.Value] = args[i]
	}
	body := c.convert(a.Type, &varMode{params: params, what: "alias " + a.Name.Value})
	return &TAlias{Decl: a, Args: args, Body: body}
}

// scopedVar finds a signature variable in scope (signature variables scope
// over their binding's body), or nil.
func (c *Checker) scopedVar(name string) *TVar {
	for i := len(c.tyvars) - 1; i >= 0; i-- {
		if v, ok := c.tyvars[i][name]; ok {
			return v
		}
	}
	return nil
}

// hasHoles reports whether a type expression contains `_`.
func hasHoles(te syntax.TypeExpr) bool {
	found := false
	syntax.Traverse(te, func(n syntax.Node) {
		if _, ok := n.(*syntax.THole); ok {
			found = true
		}
	}, nil)
	return found
}

// signatureType converts a signature or annotation at the current level: its
// own variables become rigid variables of this level, variables in scope from
// an enclosing signature stay what they are, and holes become flexible
// variables. It returns the type and the signature's own variables.
func (c *Checker) signatureType(te syntax.TypeExpr) (Type, map[string]*TVar) {
	m := &varMode{rigid: make(map[string]*TVar), holes: true}
	t := c.convert(te, m)
	return t, m.rigid
}
