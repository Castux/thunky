// Command pointfree rewrites a Thunky expression into point-free form.
//
//	pointfree [--math] [--raw] [expression…]
//
// The expression is the arguments joined by spaces, or standard input when
// there are none. See internal/pointfree for what is and is not eliminated.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Castux/thunky/internal/pointfree"
)

const usage = `pointfree — rewrite a Thunky expression into point-free form

Usage:
  pointfree [flags] [expression…]

The expression is the arguments joined by spaces, or standard input if there
are none. An optional "import … in" clause is accepted and echoed.

Free names are read as the prelude (core, list, maybe) binds them. The output
uses core's combinators (id, const, flip, compose, ap, fork, on, dup, applyTo,
fix, uncurry, pair, first, second) unqualified, and the list constructors List
and Empty, or singleton, when a list literal has to be abstracted over.

A lambda that cannot be eliminated (literal or constructor patterns, several cases,
tuples of three or more elements, a mutually recursive let) is kept, with its
variables named and everything around it still made point-free.

Flags:
  --math       compose with <* and pipe with < (default: *> and >)
  --raw        print the bare bracket abstraction, without rewrite rules
  --help, -h   print this and exit

Exit codes: 0 success, 1 a syntax error in the input, 2 a bad command line.

Examples:
  pointfree "xs -> fdiv (length xs) (sum xs)"     → fork fdiv length sum
  pointfree "x -> y -> lt (second x) (second y)"  → on lt second
  pointfree "x -> mul 2 (add 1 x)"                → add 1 *> mul 2
`

func main() {
	var opts pointfree.Options
	var words []string
	for _, arg := range os.Args[1:] {
		switch {
		case arg == "--math":
			opts.Style = pointfree.Math
		case arg == "--raw":
			opts.Raw = true
		case arg == "--help" || arg == "-h":
			fmt.Print(usage)
			return
		case strings.HasPrefix(arg, "--"):
			fmt.Fprintf(os.Stderr, "pointfree: unknown flag %s (try --help)\n", arg)
			os.Exit(2)
		default:
			words = append(words, arg)
		}
	}

	src := strings.Join(words, " ")
	path := "<arguments>"
	if len(words) == 0 {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintf(os.Stderr, "pointfree: cannot read standard input: %v\n", err)
			os.Exit(1)
		}
		src, path = string(data), "<stdin>"
	}

	out, err := pointfree.Transform(path, src, opts)
	if errors.Is(err, pointfree.ErrSyntax) {
		os.Exit(1)
	}
	fmt.Println(out)
}
