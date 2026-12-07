package syntax

import "testing"

// TestSpans checks that a composite node covers the tokens it was parsed
// from, the parentheses around a first or last child included.
func TestSpans(t *testing.T) {
	src := "let\n" +
		"  f : (a -> b) -> List (Maybe a),\n" +
		"  g = (h x) y (k (z)),\n" +
		"  l = { (Some (Some x)) as w -> w, _ -> (n) }\n" +
		"in (f 1)\n"
	prog := ParseProgram(LexContent("<test>", src))
	if prog == nil {
		t.Fatal("does not parse")
	}
	text := func(n Node) string {
		pos := NodePos(n)
		return src[pos.Start : pos.Start+pos.Length]
	}
	let := prog.Body.(*Let)
	sig := let.Signatures[0]
	g, l := let.Bindings[0], let.Bindings[1]
	lam := l.Expression.(*Lambda)
	for _, c := range []struct {
		node Node
		want string
	}{
		{sig, "f : (a -> b) -> List (Maybe a)"},
		{sig.Type, "(a -> b) -> List (Maybe a)"},
		{sig.Type.(*TFun).To, "List (Maybe a)"},
		{g, "g = (h x) y (k (z))"},
		{g.Expression, "(h x) y (k (z))"},
		{lam.Cases[0], "(Some (Some x)) as w -> w"},
		{lam.Cases[0].Pattern, "(Some (Some x)) as w"},
		{lam.Cases[1], "_ -> (n)"},
		{let, src[:len(src)-1]},
		{prog, src[:len(src)-1]},
	} {
		if got := text(c.node); got != c.want {
			t.Errorf("%T: %q, want %q", c.node, got, c.want)
		}
	}
}
