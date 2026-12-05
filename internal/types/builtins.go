package types

import "github.com/Castux/thunky/internal/syntax"

// builtinSchemes types the builtins. Bool, List and String here are always
// core.Bool and list.List, whatever those names mean where a builtin is used.
//
// equal, hash, string, show, peek and eval are structural: they inspect the
// erased run-time structure of a value that their type says they cannot know
// (by its type alone, string : a -> String would have to be constant). This is
// sound, since none of them returns a value of type a it was not given; it only
// means the free theorems do not hold for code that calls them.
func builtinSchemes(res *syntax.Resolution) map[string]*Scheme {
	a := &TGen{Index: 0}
	b := &TGen{Index: 1}
	fn := func(ts ...Type) Type {
		t := ts[len(ts)-1]
		for i := len(ts) - 2; i >= 0; i-- {
			t = &TFun{From: ts[i], To: t}
		}
		return t
	}
	n := numberType
	var boolT Type = &TCon{Decl: syntax.NumberType}
	if res.Bool != nil {
		boolT = &TCon{Decl: res.Bool}
	}
	var str Type = &TCon{Decl: syntax.NumberType}
	if res.List != nil {
		str = &TCon{Decl: res.List, Args: []Type{n}}
	}
	poly := func(k int, t Type) *Scheme { return &Scheme{N: k, Body: t} }

	s := map[string]*Scheme{}
	for _, name := range []string{"add", "sub", "mul", "div", "fdiv", "mod", "fmod", "pow"} {
		s[name] = mono(fn(n, n, n))
	}
	s["sqrt"] = mono(fn(n, n))
	for _, name := range []string{"eq", "neq", "lt", "lte", "gte", "gt"} {
		s[name] = mono(fn(n, n, boolT))
	}
	s["equal"] = poly(1, fn(a, a, boolT))
	s["hash"] = poly(1, fn(a, n))
	s["string"] = poly(1, fn(a, str))
	s["seq"] = poly(2, fn(a, b, b))
	for _, name := range []string{"eval", "peek", "show"} {
		s[name] = poly(1, fn(a, a))
	}
	s["write"] = mono(fn(str, str))
	s["bwrite"] = mono(fn(str, str))
	s["stdin"] = mono(str)
	s["bstdin"] = mono(str)
	s["crash"] = poly(1, fn(str, a))
	return s
}
