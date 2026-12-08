package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Castux/thunky/v2/internal/pointfree"
)

const pointfreeUsage = `Usage:
  thunky pointfree [flags] [expression…]

Rewrites a Thunky expression into point-free form. The expression is the
arguments joined by spaces, or standard input if there are none. An optional
"import … in" clause is accepted and echoed.

Free names are read as "import core, list, maybe" binds them. The output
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
  thunky pointfree "xs -> fdiv (length xs) (sum xs)"     → fork fdiv length sum
  thunky pointfree "x -> y -> lt (second x) (second y)"  → on lt second
  thunky pointfree "x -> mul 2 (add 1 x)"                → add 1 *> mul 2

Documentation: docs/POINTFREE.md
`

// runPointfree implements `thunky pointfree`; args follow the subcommand.
func runPointfree(args []string) int {
	var opts pointfree.Options
	var words []string
	for _, arg := range args {
		switch {
		case arg == "--math":
			opts.Style = pointfree.Math
		case arg == "--raw":
			opts.Raw = true
		case arg == "--help" || arg == "-h":
			fmt.Print(pointfreeUsage)
			return 0
		case strings.HasPrefix(arg, "--"):
			fmt.Fprintf(os.Stderr, "thunky pointfree: unknown flag %s (try --help)\n", arg)
			return exitUsage
		default:
			words = append(words, arg)
		}
	}

	src := strings.Join(words, " ")
	path := "<arguments>"
	if len(words) == 0 {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintf(os.Stderr, "thunky pointfree: cannot read standard input: %v\n", err)
			return exitError
		}
		src, path = string(data), "<stdin>"
	}

	out, err := pointfree.Transform(path, src, opts)
	if errors.Is(err, pointfree.ErrSyntax) {
		return exitError
	}
	fmt.Println(out)
	return 0
}
