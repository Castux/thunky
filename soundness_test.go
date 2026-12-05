//go:build !js

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Castux/thunky/internal/backend"
	"github.com/Castux/thunky/internal/core"
	"github.com/Castux/thunky/internal/source"
	"github.com/Castux/thunky/internal/syntax"
	"github.com/Castux/thunky/internal/types"
	"github.com/Castux/thunky/internal/value"
)

// TestWellTypedProgramsDoNotGoWrong is the type checker's soundness property,
// checked on the golden corpus: every program in tests/cases that the checker
// accepts runs without one of the run-time errors typing rules out — a
// non-number given to arithmetic, applying a non-function, a failed match, a
// value that is not a list given to write. What may still stop a well-typed
// program is a crash, a division by zero, a number out of range for write or
// bwrite, or invalid UTF-8 on stdin.
func TestWellTypedProgramsDoNotGoWrong(t *testing.T) {
	forbidden := []string{"is not a number", "cannot apply", "no pattern matched", "non-number element"}

	paths, err := filepath.Glob(filepath.Join("tests", "cases", "*", "*.þ"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no cases found: %v", err)
	}

	checked := 0
	for _, path := range paths {
		prog := loadForTest(path)
		if prog == nil {
			continue // a lexing, parsing, resolution or type error: rejected, so nothing to check
		}
		checked++
		input := []byte{}
		if in, err := os.ReadFile(strings.TrimSuffix(path, ".þ") + ".in"); err == nil {
			input = in
		}
		value.SetStdin(bytes.NewReader(input))

		msg := runQuietly(prog)
		bad := strings.Contains(msg, "expects a") && !strings.Contains(msg, "found invalid") // write/bwrite given a non-list
		for _, f := range forbidden {
			bad = bad || strings.Contains(msg, f)
		}
		if bad {
			t.Errorf("%s: a well-typed program failed at run time with %q", path, msg)
		}
	}
	if checked == 0 {
		t.Fatal("no case type-checked")
	}
	t.Logf("%d well-typed programs ran without a type-shaped run-time error", checked)
}

// loadForTest compiles a program, or returns nil if any stage rejects it.
// Diagnostics are discarded.
func loadForTest(path string) *backend.Program {
	stderr := os.Stderr
	os.Stderr, _ = os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	defer func() { os.Stderr = stderr }()

	setModuleDirs(path)
	text, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	tokens := syntax.LexContent(filepath.ToSlash(path), string(text))
	if tokens == nil {
		return nil
	}
	program := syntax.ParseProgram(tokens)
	if program == nil {
		return nil
	}
	modules := map[string]*syntax.Module{}
	var load func(name string) bool
	load = func(name string) bool {
		if modules[name] != nil {
			return true
		}
		toks := LexModule(name)
		if toks == nil {
			return false
		}
		m := syntax.ParseModule(toks)
		if m == nil {
			return false
		}
		m.Name = name
		modules[name] = m
		for _, imp := range m.Imports {
			if !load(imp.Value) {
				return false
			}
		}
		return true
	}
	for _, name := range syntax.Prelude {
		if !load(name) {
			return nil
		}
	}
	for _, imp := range program.Imports {
		if !load(imp.Value) {
			return nil
		}
	}
	res := syntax.Resolve(program, modules)
	if res.Errors > 0 || types.Check(program, modules, res).Errors > 0 {
		return nil
	}
	mainCore, moduleCores := core.Lower(program, modules, res)
	return backend.Compile(mainCore, moduleCores, program, modules)
}

// runQuietly runs a compiled program with its output discarded, returning the
// message of the run-time error that stopped it, or "".
func runQuietly(prog *backend.Program) (msg string) {
	stdout := os.Stdout
	os.Stdout, _ = os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	defer func() {
		os.Stdout = stdout
		if r := recover(); r != nil {
			rerr, ok := r.(*source.RuntimeError)
			if !ok {
				panic(r)
			}
			msg = rerr.Message
		}
	}()
	backend.NewMachine(prog).Run()
	return ""
}
