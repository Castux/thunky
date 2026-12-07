package types

// unifyError describes why two types could not be made equal: the innermost
// pair that clashed, or an occurs/escape failure on a variable.
type unifyError struct {
	a, b   Type   // the clashing pair (expected side first)
	reason string // "" for a plain clash; otherwise an explanation
}

func (c *Checker) newVar() *TVar {
	c.nextID++
	return &TVar{ID: c.nextID, Level: c.level}
}

func (c *Checker) newRigid(name string) *TVar {
	c.nextID++
	return &TVar{ID: c.nextID, Level: c.level, Rigid: true, Name: name}
}

// unify makes a and b equal, binding flexible variables. a is the expected
// type and b the actual one; the order only matters for error messages.
func (c *Checker) unify(a, b Type) *unifyError {
	a0, b0 := pruneVars(a), pruneVars(b) // aliases kept for the message
	a, b = prune(a), prune(b)
	if a == b {
		return nil
	}
	if v, ok := a.(*TVar); ok && !v.Rigid {
		return c.bind(v, b0)
	}
	if v, ok := b.(*TVar); ok && !v.Rigid {
		return c.bind(v, a0)
	}
	switch x := a.(type) {
	case *TCon:
		y, ok := b.(*TCon)
		if !ok || x.Decl != y.Decl || len(x.Args) != len(y.Args) {
			return &unifyError{a: a0, b: b0}
		}
		for i := range x.Args {
			if err := c.unify(x.Args[i], y.Args[i]); err != nil {
				return err
			}
		}
		return nil
	case *TFun:
		y, ok := b.(*TFun)
		if !ok {
			return &unifyError{a: a0, b: b0}
		}
		if err := c.unify(x.From, y.From); err != nil {
			return err
		}
		return c.unify(x.To, y.To)
	case *TTuple:
		y, ok := b.(*TTuple)
		if !ok || len(x.Elems) != len(y.Elems) {
			return &unifyError{a: a0, b: b0}
		}
		for i := range x.Elems {
			if err := c.unify(x.Elems[i], y.Elems[i]); err != nil {
				return err
			}
		}
		return nil
	}
	// Two distinct rigid variables, or a rigid variable against a concrete type.
	return &unifyError{a: a0, b: b0}
}

// bind binds flexible variable v to t, after the occurs check, lowering the
// levels of t's variables to v's and refusing to let a rigid variable deeper
// than v escape through it.
func (c *Checker) bind(v *TVar, t Type) *unifyError {
	if err := c.adjust(v, t); err != nil {
		return err
	}
	if c.trail != nil {
		*c.trail = append(*c.trail, func() { v.Link = nil })
	}
	v.Link = t
	return nil
}

func (c *Checker) adjust(v *TVar, t Type) *unifyError {
	switch x := prune(t).(type) {
	case *TVar:
		if x == v {
			return &unifyError{a: v, b: t, reason: "infinite"}
		}
		if x.Rigid {
			if x.Level > v.Level {
				return &unifyError{a: v, b: x, reason: "escape"}
			}
		} else if x.Level > v.Level {
			if c.trail != nil {
				old := x.Level
				*c.trail = append(*c.trail, func() { x.Level = old })
			}
			x.Level = v.Level
		}
	case *TCon:
		for _, a := range x.Args {
			if err := c.adjust(v, a); err != nil {
				return err
			}
		}
	case *TFun:
		if err := c.adjust(v, x.From); err != nil {
			return err
		}
		return c.adjust(v, x.To)
	case *TTuple:
		for _, e := range x.Elems {
			if err := c.adjust(v, e); err != nil {
				return err
			}
		}
	}
	return nil
}

// --- schemes ---

// instantiate replaces a scheme's quantified variables with fresh flexible
// variables at the current level.
func (c *Checker) instantiate(s *Scheme) Type {
	if s.N == 0 {
		return s.Body
	}
	vars := make([]Type, s.N)
	for i := range vars {
		vars[i] = c.newVar()
	}
	return subst(s.Body, vars)
}

// instantiateRigid replaces a scheme's quantified variables with fresh rigid
// variables named after them, returning the type and the name → variable map
// (the scope of the signature's variables over the binding's body).
func (c *Checker) instantiateRigid(s *Scheme) (Type, map[string]*TVar) {
	vars := make([]Type, s.N)
	scope := make(map[string]*TVar)
	for i := range vars {
		name := ""
		if i < len(s.Names) {
			name = s.Names[i]
		}
		r := c.newRigid(name)
		vars[i] = r
		if name != "" {
			scope[name] = r
		}
	}
	return subst(s.Body, vars), scope
}

func subst(t Type, vars []Type) Type {
	switch x := pruneVars(t).(type) {
	case *TAlias:
		args := make([]Type, len(x.Args))
		for i, a := range x.Args {
			args[i] = subst(a, vars)
		}
		return &TAlias{Decl: x.Decl, Args: args, Body: subst(x.Body, vars)}
	case *TGen:
		return vars[x.Index]
	case *TCon:
		if len(x.Args) == 0 {
			return x
		}
		args := make([]Type, len(x.Args))
		for i, a := range x.Args {
			args[i] = subst(a, vars)
		}
		return &TCon{Decl: x.Decl, Args: args}
	case *TFun:
		return &TFun{From: subst(x.From, vars), To: subst(x.To, vars)}
	case *TTuple:
		elems := make([]Type, len(x.Elems))
		for i, e := range x.Elems {
			elems[i] = subst(e, vars)
		}
		return &TTuple{Elems: elems}
	default:
		return x
	}
}

// generalize quantifies the variables of t created deeper than the current
// level: they belong to no enclosing binding.
func (c *Checker) generalize(t Type) *Scheme {
	s := &Scheme{}
	index := make(map[*TVar]int)
	var walk func(Type) Type
	walk = func(t Type) Type {
		switch x := pruneVars(t).(type) {
		case *TAlias:
			args := make([]Type, len(x.Args))
			for i, a := range x.Args {
				args[i] = walk(a)
			}
			return &TAlias{Decl: x.Decl, Args: args, Body: walk(x.Body)}
		case *TVar:
			if x.Level <= c.level {
				return x
			}
			i, ok := index[x]
			if !ok {
				i = s.N
				index[x] = i
				s.N++
				s.Names = append(s.Names, x.Name)
			}
			return &TGen{Index: i}
		case *TCon:
			if len(x.Args) == 0 {
				return x
			}
			args := make([]Type, len(x.Args))
			for i, a := range x.Args {
				args[i] = walk(a)
			}
			return &TCon{Decl: x.Decl, Args: args}
		case *TFun:
			from := walk(x.From)
			return &TFun{From: from, To: walk(x.To)}
		case *TTuple:
			elems := make([]Type, len(x.Elems))
			for i, e := range x.Elems {
				elems[i] = walk(e)
			}
			return &TTuple{Elems: elems}
		default:
			return x
		}
	}
	s.Body = walk(t)
	return s
}
