package lsp

import (
	"strings"

	"github.com/Castux/thunky/v2/internal/syntax"
)

// unnestActions offers to turn the application chain around r whose last
// arguments nest, f a (g b (h c)), into a pipe chain: with <, in the same
// reading order (f a < g b < h c), or with >, from the innermost argument
// (c > h > g b > f a). An action is offered only if the file type-checks
// before and after.
func (s *Server) unnestActions(a *analysis, path, uri string, from, to int) []CodeAction {
	u := a.unit
	if !u.Checked() || u.Root() == nil {
		return nil
	}

	// Parents, and the smallest application around the range.
	parent := map[syntax.Node]syntax.Node{}
	var stack []syntax.Node
	var app *syntax.Operation
	syntax.Traverse(u.Root(), func(n syntax.Node) {
		if len(stack) > 0 {
			parent[n] = stack[len(stack)-1]
		}
		stack = append(stack, n)
		if op, ok := n.(*syntax.Operation); ok && op.Operator == "" {
			pos := syntax.NodePos(op)
			if pos.File == u.File && pos.Start <= from && to <= pos.Start+pos.Length &&
				(app == nil || pos.Length < syntax.NodePos(app).Length) {
				app = op
			}
		}
	}, func(syntax.Node) { stack = stack[:len(stack)-1] })
	if app == nil {
		return nil
	}
	// Up to the top of the chain: the application whose last argument we are.
	for {
		p, ok := parent[app].(*syntax.Operation)
		if !ok || p.Operator != "" || p.Operands[len(p.Operands)-1] != syntax.Expression(app) {
			break
		}
		app = p
	}
	// The spine: each application, then its last argument while that is one.
	spine := []*syntax.Operation{app}
	for {
		last, ok := spine[len(spine)-1].Operands[len(spine[len(spine)-1].Operands)-1].(*syntax.Operation)
		if !ok || last.Operator != "" {
			break
		}
		spine = append(spine, last)
	}
	if len(spine) < 2 {
		return nil
	}

	text := a.text
	tokens := syntax.LexContent(u.File.Path, text)
	nodeText := func(n syntax.Node) string {
		start, end := extent(tokens, n)
		return text[start:end]
	}
	// head is an application without its last argument, and that argument's
	// opening parentheses.
	head := func(op *syntax.Operation) string {
		start, _ := extent(tokens, op)
		end := syntax.NodePos(op.Operands[len(op.Operands)-1]).Start
		return strings.TrimRight(text[start:end], " \t\r\n(")
	}
	innermost := spine[len(spine)-1]

	var actions []CodeAction
	offer := func(title, chain, operator string) {
		replacement := chain
		switch p := parent[app].(type) {
		case *syntax.Operation:
			first, last := p.Operands[0] == syntax.Expression(app), p.Operands[len(p.Operands)-1] == syntax.Expression(app)
			if p.Operator != "" && !(p.Operator == operator && ((operator == "<" && last) || (operator == ">" && first))) {
				replacement = "(" + chain + ")"
			}
		}
		start, end := extent(tokens, app)
		edits := []TextEdit{{Range: span(text, start, end-start), NewText: replacement}}
		if s.stillChecks(path, text, edits) {
			actions = append(actions, CodeAction{Title: title + ": " + firstLine(chain), Kind: "refactor.rewrite",
				Edit: &WorkspaceEdit{Changes: map[string][]TextEdit{uri: edits}}})
		}
	}

	// <: the heads in order, then the innermost application whole.
	var parts []string
	for _, op := range spine[:len(spine)-1] {
		parts = append(parts, head(op))
	}
	offer("Unnest with <", strings.Join(append(parts, nodeText(innermost)), " < "), "<")

	// >: from the innermost argument when it is an atom, else from the
	// innermost application; never piping into prepend or append, which
	// reverses the reading order.
	for _, op := range spine {
		if name := calleeName(op); name == "prepend" || name == "append" {
			return actions
		}
	}
	parts = nil
	lastArg := innermost.Operands[len(innermost.Operands)-1]
	if isAtom(lastArg) {
		parts = append(parts, nodeText(lastArg), head(innermost))
	} else {
		parts = append(parts, nodeText(innermost))
	}
	for i := len(spine) - 2; i >= 0; i-- {
		parts = append(parts, head(spine[i]))
	}
	offer("Unnest with >", strings.Join(parts, " > "), ">")
	return actions
}

// calleeName is the name an application applies, without its module.
func calleeName(op *syntax.Operation) string {
	switch f := op.Operands[0].(type) {
	case *syntax.Name:
		return f.Value
	case *syntax.QualifiedName:
		return f.Value
	}
	return ""
}

func isAtom(e syntax.Expression) bool {
	switch e.(type) {
	case *syntax.Name, *syntax.QualifiedName, *syntax.ConRef, *syntax.NumberLiteral,
		*syntax.StringLiteral, *syntax.List, *syntax.TupleExpr:
		return true
	}
	return false
}

// extent is a node's span widened to balance its parentheses: a node's
// position runs from its first to its last token, so it stops inside the
// parentheses around a last operand (`f (g x)` ends at x), and starts inside
// those around a first one.
func extent(tokens []syntax.Token, n syntax.Node) (int, int) {
	pos := syntax.NodePos(n)
	start, end := pos.Start, pos.Start+pos.Length
	first, last := -1, -1
	depth, low := 0, 0
	for i, t := range tokens {
		if t.Pos.Start < start || t.Pos.Start >= end {
			continue
		}
		if first < 0 {
			first = i
		}
		last = i
		switch t.Kind {
		case "(":
			depth++
		case ")":
			depth--
			low = min(low, depth)
		}
	}
	if first < 0 {
		return start, end
	}
	// Unmatched ")" inside: take as many "(" before; unmatched "(": as many ")" after.
	for open := -low; open > 0 && first > 0 && tokens[first-1].Kind == "("; open-- {
		first--
		start = tokens[first].Pos.Start
	}
	for close := depth - low; close > 0 && last+1 < len(tokens) && tokens[last+1].Kind == ")"; close-- {
		last++
		end = tokens[last].Pos.Start + tokens[last].Pos.Length
	}
	return start, end
}
