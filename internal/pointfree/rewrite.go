package pointfree

// The rewrite rules turn the raw S/K/B/C/I output of abstraction into the
// combinators a person would write. Each rule preserves meaning under lazy
// evaluation (up to eta, which the abstraction already assumes); none of them
// duplicates a non-atomic argument, so none of them loses sharing.
//
// simplify applies them bottom-up until nothing changes. Every rule either
// shrinks the term or moves compose chains towards a right-nested normal form,
// and there is no rule going back, so this terminates; the step cap is a guard.

const maxSteps = 10000

func simplify(t Term) Term {
	for i := 0; i < maxSteps; i++ {
		next, changed := step(t)
		if !changed {
			return next
		}
		t = next
	}
	return t
}

func step(t Term) (Term, bool) {
	changed := false
	switch u := t.(type) {
	case App:
		f, c1 := step(u.F)
		x, c2 := step(u.X)
		t, changed = App{f, x}, c1 || c2
	case Tuple:
		es, c := stepAll(u.Elems)
		t, changed = Tuple{es}, c
	case List:
		es, c := stepAll(u.Elems)
		t, changed = List{es}, c
	case Lam:
		cases := make([]Case, len(u.Cases))
		for i, cs := range u.Cases {
			b, c := step(cs.Body)
			cases[i] = Case{cs.Pat, b}
			changed = changed || c
		}
		t = Lam{Cases: cases, Partial: u.Partial}
	case Let:
		binds := make([]Bind, len(u.Binds))
		for i, b := range u.Binds {
			e, c := step(b.Expr)
			binds[i] = Bind{b.Name, e}
			changed = changed || c
		}
		body, c := step(u.Body)
		t, changed = Let{binds, body}, changed || c
	}
	if changed {
		return t, true
	}
	head, args := spine(t)
	if r, ok := rule(head, args); ok {
		return r, true
	}
	return t, false
}

func stepAll(ts []Term) ([]Term, bool) {
	out := make([]Term, len(ts))
	changed := false
	for i, e := range ts {
		var c bool
		out[i], c = step(e)
		changed = changed || c
	}
	return out, changed
}

// flipped maps a builtin to the one equal to it with arguments swapped.
// add/mul/eq/neq/equal are commutative; the comparators are threshold-first,
// so flip lt a b = lt b a = (a < b) = gt a b.
var flipped = map[string]string{
	"add": "add", "mul": "mul", "eq": "eq", "neq": "neq", "equal": "equal",
	"lt": "gt", "gt": "lt", "lte": "gte", "gte": "lte",
}

// match returns the arguments of t if it is the combinator name applied to
// exactly n arguments.
func match(t Term, name string, n int) ([]Term, bool) {
	h, args := spine(t)
	if !isComb(h, name) || len(args) != n {
		return nil, false
	}
	return args, true
}

// chain flattens a right-nested composition f1 ∘ (f2 ∘ (… ∘ fn)) into
// [f1 … fn]; a term that is not a composition is a chain of one.
func chain(t Term) []Term {
	var out []Term
	for {
		args, ok := match(t, "compose", 2)
		if !ok {
			return append(out, t)
		}
		out = append(out, args[0])
		t = args[1]
	}
}

func unchain(fs []Term) Term {
	if len(fs) == 0 {
		return comb("id")
	}
	acc := fs[len(fs)-1]
	for i := len(fs) - 2; i >= 0; i-- {
		acc = compose(fs[i], acc)
	}
	return acc
}

func rule(head Term, args []Term) (Term, bool) {
	n := len(args)
	switch combName(head) {
	case "id":
		// id x = x
		if n >= 1 {
			return apps(args[0], args[1:]...), true
		}

	case "const":
		// const a b = a
		if n >= 2 {
			return apps(args[0], args[2:]...), true
		}

	case "flip":
		// flip f a b = f b a
		if n >= 3 {
			return apps(args[0], append([]Term{args[2], args[1]}, args[3:]...)...), true
		}
		if n >= 1 {
			f, rest := args[0], args[1:]
			// flip (flip f) = f
			if g, ok := match(f, "flip", 1); ok {
				return apps(g[0], rest...), true
			}
			// flip add = add, flip lt = gt, …
			if name, ok := flipped[combName(f)]; ok {
				return apps(comb(name), rest...), true
			}
			// flip id a f = f a, so flip id = applyTo; flip applyTo f a = f a
			if isComb(f, "id") {
				return apps(comb("applyTo"), rest...), true
			}
			if isComb(f, "applyTo") {
				return apps(comb("id"), rest...), true
			}
			// flip List Empty x = [x]: the one-element list
			if isComb(f, "List") && len(rest) >= 1 && isComb(rest[0], "Empty") {
				return apps(comb("singleton"), rest[1:]...), true
			}
			// flip const a b = b, so flip const = const id
			if isComb(f, "const") {
				return apps(comb("const"), append([]Term{comb("id")}, rest...)...), true
			}
			// flip (f ∘ g) a = flip f a ∘ g
			// Both are x -> f (g x) a. Pushing flip inwards lets the flipped
			// builtins collapse (flip (add ∘ g) 1 = add 1 ∘ g), and turns
			// flip (compose compose h) g into flip compose g ∘ h, the chain
			// the `on` rule looks for.
			if fg, ok := match(f, "compose", 2); ok && n >= 2 {
				return apps(compose(apps(comb("flip"), fg[0], rest[0]), fg[1]), rest[1:]...), true
			}
		}

	case "compose":
		// compose f g x = f (g x)
		if n >= 3 {
			return apps(args[0], append([]Term{App{args[1], args[2]}}, args[3:]...)...), true
		}
		if n == 2 {
			f, g := args[0], args[1]
			switch {
			case isComb(f, "id"):
				return g, true
			case isComb(g, "id"):
				return f, true
			}
			// const a ∘ g = const a
			if _, ok := match(f, "const", 1); ok {
				return f, true
			}
			// f ∘ const a = const (f a)
			if a, ok := match(g, "const", 1); ok {
				return App{comb("const"), App{f, a[0]}}, true
			}
			// (a ∘ b) ∘ g = a ∘ (b ∘ g)
			if ab, ok := match(f, "compose", 2); ok {
				return compose(ab[0], compose(ab[1], g)), true
			}
			// map a ∘ map b = map (a ∘ b), also at the head of a chain
			if a, ok := match(f, "map", 1); ok {
				gs := chain(g)
				if b, ok := match(gs[0], "map", 1); ok {
					fused := App{comb("map"), compose(a[0], b[0])}
					return unchain(append([]Term{fused}, gs[1:]...)), true
				}
			}
			// flip compose h ∘ f ∘ h = on f h
			// (x -> y -> f (h x) (h y), which abstraction produces in this shape)
			if fh, ok := match(f, "flip", 2); ok && isComb(fh[0], "compose") {
				gs := chain(g)
				if equalTerm(gs[len(gs)-1], fh[1]) {
					return apps(comb("on"), unchain(gs[:len(gs)-1]), fh[1]), true
				}
			}
		}

	case "ap":
		if n >= 2 {
			f, g, rest := args[0], args[1], args[2:]
			// ap (const f) g = f ∘ g
			if c, ok := match(f, "const", 1); ok {
				return apps(compose(c[0], g), rest...), true
			}
			// ap f (const b) = flip f b
			if c, ok := match(g, "const", 1); ok {
				return apps(comb("flip"), append([]Term{f, c[0]}, rest...)...), true
			}
			// ap (h ∘ f) g = fork h f g
			if hf, ok := match(f, "compose", 2); ok {
				return apps(comb("fork"), append([]Term{hf[0], hf[1], g}, rest...)...), true
			}
			// ap f id = dup f (after the fork rule: fork h f id reads better
			// than dup (f *> h))
			if isComb(g, "id") {
				return apps(comb("dup"), append([]Term{f}, rest...)...), true
			}
			// ap f g x = f x (g x), only when x is cheap to duplicate
			if n >= 3 && isAtomic(args[2]) {
				x := args[2]
				return apps(f, append([]Term{x, App{g, x}}, args[3:]...)...), true
			}
		}

	case "fork":
		if n >= 3 {
			h, f, g, rest := args[0], args[1], args[2], args[3:]
			// fork h id g = ap h g
			if isComb(f, "id") {
				return apps(comb("ap"), append([]Term{h, g}, rest...)...), true
			}
			// fork h f g x = h (f x) (g x), when x is cheap to duplicate
			if n >= 4 && isAtomic(args[3]) {
				x := args[3]
				return apps(h, append([]Term{App{f, x}, App{g, x}}, args[4:]...)...), true
			}
		}

	case "dup":
		// dup f x = f x x, when x is cheap to duplicate
		if n >= 2 && isAtomic(args[1]) {
			return apps(args[0], append([]Term{args[1], args[1]}, args[2:]...)...), true
		}

	case "applyTo":
		// applyTo a f = f a
		if n >= 2 {
			return apps(args[1], append([]Term{args[0]}, args[2:]...)...), true
		}

	case "on":
		// on f g x y = f (g x) (g y), when x and y are cheap to duplicate
		if n >= 4 && isAtomic(args[2]) && isAtomic(args[3]) {
			f, g := args[0], args[1]
			return apps(f, append([]Term{App{g, args[2]}, App{g, args[3]}}, args[4:]...)...), true
		}

	case "curry":
		// curry id x y = [x, y], so curry id = pair
		if n >= 1 && isComb(args[0], "id") {
			return apps(comb("pair"), args[1:]...), true
		}
		// curry (uncurry f) = f
		if n >= 1 {
			if f, ok := match(args[0], "uncurry", 1); ok {
				return apps(f[0], args[1:]...), true
			}
		}

	case "uncurry":
		if n >= 1 {
			// uncurry const = first; uncurry (const id) = second
			if isComb(args[0], "const") {
				return apps(comb("first"), args[1:]...), true
			}
			if c, ok := match(args[0], "const", 1); ok && isComb(c[0], "id") {
				return apps(comb("second"), args[1:]...), true
			}
		}
		// uncurry f [a, b] = f a b
		if n >= 2 {
			if tup, ok := args[1].(Tuple); ok && len(tup.Elems) == 2 {
				return apps(args[0], append([]Term{tup.Elems[0], tup.Elems[1]}, args[2:]...)...), true
			}
		}

	case "pair":
		// pair a b = [a, b], back to the literal abstraction took apart
		if n == 2 {
			return Tuple{[]Term{args[0], args[1]}}, true
		}

	case "List":
		// List a Empty = [a], List a [b; …] = [a; b; …]: back to the literal
		if n == 2 {
			if isComb(args[1], "Empty") {
				return List{[]Term{args[0]}}, true
			}
			if l, ok := args[1].(List); ok {
				return List{append([]Term{args[0]}, l.Elems...)}, true
			}
		}

	case "fix":
		// fix (const a) = a
		if n >= 1 {
			if c, ok := match(args[0], "const", 1); ok {
				return apps(c[0], args[1:]...), true
			}
		}
	}
	return nil, false
}
