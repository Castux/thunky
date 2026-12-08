package lsp

import (
	"strings"

	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
)

type SignatureHelp struct {
	Signatures      []SignatureInformation `json:"signatures"`
	ActiveSignature int                    `json:"activeSignature"`
	ActiveParameter int                    `json:"activeParameter"`
}

type SignatureInformation struct {
	Label         string                 `json:"label"`
	Documentation *MarkupContent         `json:"documentation,omitempty"`
	Parameters    []ParameterInformation `json:"parameters"`
}

// ParameterInformation's label is a [start, end) range of the signature's
// label, in UTF-16 units.
type ParameterInformation struct {
	Label [2]int `json:"label"`
}

// signatureHelp shows the type of the function applied at p, with the
// argument being written highlighted: in `map (add 1) |`, map's second
// parameter. An application is juxtaposition, so the call is found in the
// tokens before p, which need not parse: the innermost bracket level whose
// current run of atoms (since a separator: `,` `;` `=` `->`, an operator, a
// keyword) starts with a name and has an argument begun. Inside an unclosed
// bracket that has no such run, the bracket is an argument of the level
// around it. The name's type is the one completion gives it, so locals,
// imports, qualified names and overloads (one signature each) all work.
func (s *Server) signatureHelp(path string, p Position) *SignatureHelp {
	text := s.docs[path]
	off := offset(text, p)
	if inCommentOrString(text, off) {
		return nil
	}
	var tokens []syntax.Token
	source.Capture(func() { tokens = syntax.LexContent(path, text[:off]) })
	if tokens == nil {
		return nil
	}
	callee, active, ok := callAt(tokens, text[:off])
	if !ok {
		return nil
	}

	// The callee's candidates, as completion lists them.
	module, name := "", callee
	if i := strings.LastIndexByte(callee, '.'); i >= 0 {
		module, name = callee[:i], callee[i+1:]
	}
	items := s.completionItemsFor(path, off, module)
	help := &SignatureHelp{ActiveParameter: active}
	for _, it := range items {
		if it.Label != name || !strings.Contains(it.Detail, " : ") {
			continue
		}
		sig := signatureOf(it.Detail)
		if it.Documentation != nil {
			sig.Documentation = it.Documentation
		}
		help.Signatures = append(help.Signatures, sig)
	}
	if len(help.Signatures) == 0 {
		return nil
	}
	if active >= len(help.Signatures[0].Parameters) {
		return nil // past the last parameter: the result is being applied
	}
	return help
}

// signatureOf splits "name : A -> B -> C" into its parameters, A and B: the
// arrows at bracket depth 0 of the type.
func signatureOf(detail string) SignatureInformation {
	sig := SignatureInformation{Label: detail, Parameters: []ParameterInformation{}}
	start := strings.Index(detail, " : ") + 3
	depth, from := 0, start
	for i := start; i < len(detail); i++ {
		switch detail[i] {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case '-':
			if depth == 0 && strings.HasPrefix(detail[i:], "-> ") {
				param := strings.TrimSpace(detail[from:i])
				at := from + strings.Index(detail[from:], param)
				sig.Parameters = append(sig.Parameters, ParameterInformation{
					Label: [2]int{utf16Len(detail[:at]), utf16Len(detail[:at+len(param)])}})
				from = i + 2
			}
		}
	}
	return sig
}

// callAt finds, in the tokens of the text before the cursor, the function of
// the call being written and the index of the argument at the cursor.
func callAt(tokens []syntax.Token, before string) (string, int, bool) {
	// A level is an unclosed bracket (or the top): its current run of atoms,
	// each a name or constructor (qualified ones joined), a literal ("·") or
	// a closed bracket ("()").
	type level struct{ atoms []string }
	levels := []*level{{}}
	top := func() *level { return levels[len(levels)-1] }
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		switch t.Kind {
		case "EOF", "eof":
		case "(", "[", "{", "{!":
			levels = append(levels, &level{})
		case ")", "]", "}":
			if len(levels) > 1 {
				levels = levels[:len(levels)-1]
			}
			top().atoms = append(top().atoms, "()")
		case "identifier", "upper":
			name := t.Value
			for i+2 < len(tokens) && tokens[i+1].Kind == "." && (tokens[i+2].Kind == "identifier" || tokens[i+2].Kind == "upper") &&
				tokens[i+1].Pos.Start == t.Pos.Start+len(name) {
				name += "." + tokens[i+2].Value
				i += 2
			}
			top().atoms = append(top().atoms, name)
		case "number", "string", "_":
			top().atoms = append(top().atoms, "·")
		default: // a separator, an operator or a keyword ends the run
			top().atoms = nil
		}
	}
	trailingSpace := len(before) > 0 && strings.ContainsRune(" \t\r\n", rune(before[len(before)-1]))
	for d := len(levels) - 1; d >= 0; d-- {
		atoms := levels[d].atoms
		inner := d < len(levels)-1 // an unclosed bracket of this level is the argument being written
		if len(atoms) == 0 || atoms[0] == "()" || atoms[0] == "·" {
			if inner {
				return "", 0, false // the bracket is not an argument of a call
			}
			continue
		}
		args := len(atoms) - 1
		switch {
		case inner:
			return atoms[0], args, true
		case trailingSpace:
			return atoms[0], args, true
		case args > 0:
			return atoms[0], args - 1, true
		}
		// The callee's own name is being typed: no call yet at this level.
	}
	return "", 0, false
}

// completionItemsFor lists the names completion would offer at off in path,
// with their types: those of module after `module.`, else those in scope.
func (s *Server) completionItemsFor(path string, off int, module string) []CompletionItem {
	a := s.units[path]
	if a == nil || a.unit == nil || a.unit.Checker == nil {
		if g := s.good[path]; g != nil {
			a = g
		}
	}
	if a == nil || a.unit == nil || a.unit.Root() == nil {
		return nil
	}
	c := &completer{a: a, types: s.good[path]}
	if module != "" {
		if m := a.unit.Modules[module]; m != nil {
			c.members(m)
		}
		return c.items
	}
	c.locals(off)
	c.flat()
	return c.items
}
