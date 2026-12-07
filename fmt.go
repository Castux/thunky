package main

import (
	"fmt"
	"io"
	"os"

	"github.com/Castux/thunky/v2/internal/format"
)

const fmtUsage = `Usage:
  thunky fmt [files…]          rewrite each file in its canonical layout;
                               with no file, read stdin and write stdout
  thunky fmt --check [files…]  write nothing; list the files that would
                               change, and exit 1 if any

The layout is described in docs/FMT-PROPOSAL.md. A file that does not parse
is reported and left alone (exit 1). The result is checked to parse to the
same tree with the same comments; if it does not, the file is left alone and
the exit status is 70.
`

// runFmt implements `thunky fmt`; args follow the subcommand.
func runFmt(args []string) int {
	check := false
	var files []string
	for _, a := range args {
		switch a {
		case "--check":
			check = true
		case "--help", "-h":
			fmt.Print(fmtUsage)
			return 0
		default:
			if len(a) > 0 && a[0] == '-' {
				fmt.Fprintf(os.Stderr, "thunky fmt: unknown flag %s\n", a)
				return exitUsage
			}
			files = append(files, a)
		}
	}
	if len(files) == 0 {
		text, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintf(os.Stderr, "thunky fmt: %v\n", err)
			return exitError
		}
		out, status := formatText("<stdin>", string(text))
		if status != 0 {
			return status
		}
		if check {
			if out != string(text) {
				fmt.Println("<stdin>")
				return exitError
			}
			return 0
		}
		fmt.Print(out)
		return 0
	}
	status := 0
	for _, path := range files {
		text, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "thunky fmt: %v\n", err)
			status = max(status, exitError)
			continue
		}
		out, s := formatText(path, string(text))
		if s != 0 {
			status = max(status, s)
			continue
		}
		if out == string(text) {
			continue
		}
		if check {
			fmt.Println(path)
			status = max(status, exitError)
			continue
		}
		if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "thunky fmt: %v\n", err)
			status = max(status, exitError)
		}
	}
	return status
}

func formatText(path, text string) (string, int) {
	out, err := format.Source(path, text)
	switch {
	case err == format.ErrSyntax:
		return "", exitError
	case err != nil:
		fmt.Fprintf(os.Stderr, "thunky fmt: %s: %v; left unchanged\n", path, err)
		return "", exitInternal
	}
	return out, 0
}
