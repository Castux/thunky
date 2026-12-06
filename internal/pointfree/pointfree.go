package pointfree

import (
	"errors"
	"strings"

	"github.com/Castux/thunky/v2/internal/syntax"
)

// ErrSyntax is returned for input that does not lex or parse. The diagnostic
// itself has already been written to standard error by internal/source.
var ErrSyntax = errors.New("syntax error")

// Options control a transformation.
type Options struct {
	Style Style
	// Raw skips the rewrite rules and prints the bare bracket abstraction.
	Raw bool
}

// Transform rewrites the Thunky expression in src into point-free form. src is
// a program: an optional `import … in` clause, kept as is, then an expression.
// path is only used to locate diagnostics.
//
// Free names are taken to mean what an `import core, list, maybe` would make
// them mean; the output uses core's combinators unqualified, and cons (list)
// and some (maybe) when a list or 1-tuple literal has to be abstracted over.
func Transform(path, src string, opts Options) (string, error) {
	tokens := syntax.LexContent(path, src)
	if tokens == nil {
		return "", ErrSyntax
	}
	prog := syntax.ParseProgram(tokens)
	if prog == nil {
		return "", ErrSyntax
	}

	t := Rewrite(convert(prog.Body), opts)

	var sb strings.Builder
	if len(prog.Imports) > 0 {
		names := make([]string, len(prog.Imports))
		for i, n := range prog.Imports {
			names[i] = n.Value
		}
		sb.WriteString("import " + strings.Join(names, ", ") + " in\n")
	}
	sb.WriteString(Print(t, opts.Style))
	return sb.String(), nil
}

// Rewrite eliminates the lambdas of a converted term and simplifies the result.
func Rewrite(t Term, opts Options) Term {
	if opts.Raw {
		return eliminator{simp: func(t Term) Term { return t }}.eliminate(t)
	}
	return simplify(eliminator{simp: simplify}.eliminate(t))
}
