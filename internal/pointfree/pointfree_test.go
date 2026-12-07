package pointfree

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Castux/thunky/v2/internal/backend"
	"github.com/Castux/thunky/v2/internal/core"
	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
	"github.com/Castux/thunky/v2/internal/types"
	"github.com/Castux/thunky/v2/internal/value"
)

// Each case gives the input, the expected forward-style output, and argument
// lists to apply both to. The check runs `equal (input args) (output args)` on
// the real engine, against the standard library in ../../core.
var cases = []struct {
	in, out string
	args    []string
}{
	{"x -> x", "id", []string{"5"}},
	{"x -> y -> x", "const", []string{"1 2"}},
	{"x -> 5", "const 5", []string{"0"}},
	{"x -> -5", "const -5", []string{"0"}},
	{`x -> 'a\b'`, `const 'a\b'`, []string{"0"}},
	{`x -> "a\\b'\""`, `const "a\\b'\""`, []string{"0"}},
	{"x -> y -> add x y", "add", []string{"1 2"}},
	{"x -> y -> sub x y", "sub", []string{"1 10"}},
	{"x -> y -> sub y x", "flip sub", []string{"1 10"}},
	{"x -> y -> lt y x", "gt", []string{"1 2", "2 1", "1 1"}},
	{"x -> y -> add y x", "add", []string{"1 2"}},
	{"x -> mul 2 (add 1 x)", "add 1 *> mul 2", []string{"5"}},
	{"x -> x > add 1 > mul 2 > show", "add 1 *> mul 2 *> show", nil},
	{"xs -> fdiv (length xs) (sum xs)", "fork fdiv length sum", []string{"[1; 2; 3; 4]"}},
	{"x -> y -> lt (second x) (second y)", "on lt second", []string{"[1, 2] [3, 4]", "[1, 9] [3, 4]"}},
	{"f -> g -> x -> f (g x)", "compose", []string{"(add 1) (mul 2) 5"}},
	{"f -> x -> y -> f y x", "flip", []string{"sub 1 10"}},
	{"f -> x -> f x x", "dup", []string{"add 3"}},
	{"f -> g -> h -> x -> f (g (h x))", "on compose compose", []string{"(add 1) (mul 2) (sub 3) 10"}},
	{"x -> f (g (h x))", "h *> g *> f", nil},
	{"[a, b] -> add a b", "uncurry add", []string{"[3, 4]"}},
	{"[a, b] -> a", "first", []string{"[3, 4]"}},
	{"[a, b] -> b", "second", []string{"[3, 4]"}},
	{"[a, [b, c]] -> mul a (add b c)", "uncurry (mul *> compose *> flip compose add *> uncurry)", []string{"[2, [3, 4]]"}},
	{"x -> [x, 1]", "flip pair 1", []string{"7"}},
	{"x -> y -> [y, x]", "flip pair", []string{"1 2"}},
	{"x -> [x]", "singleton", []string{"7"}},
	{"x -> Some x", "Some", []string{"7"}},
	{"x -> [x; 2; 3]", "flip List [2; 3]", []string{"1"}},
	{"{ Some x -> add 1 x, None -> 0 }", "{ Some x -> add 1 x, None -> 0 }", []string{"(Some 2)", "None"}},
	{"x -> [x, x, x]", "x -> [x, x, x]", []string{"1"}},
	{"x -> {0 -> x, n -> n}", "flip { 0 -> id, n -> const n }", []string{"7 0", "7 3"}},
	{"xs -> map (add 1) (map (mul 2) xs)", "map (mul 2 *> add 1)", []string{"[1; 2; 3]"}},
	{"f -> xs -> filter (x -> not (f x)) xs", "compose not *> filter", []string{"isEven [1; 2; 3; 4]"}},
	{"n -> let y = mul n n in add y y", "dup mul *> dup add", []string{"3"}},
	{"n -> let y = mul n 2 in add y 1", "mul 2 *> add 1", []string{"3"}},
	{"let fact = {1 -> 1, n -> mul n (fact (sub 1 n))} in fact",
		"fix (flip { 1 -> const 1, n -> applyTo (sub 1 n) *> mul n })", []string{"5"}},
	{"f -> x -> f (f x)", "dup compose", []string{"(mul 3) 2"}},
	{"n -> add (mul 2 n) n", "fork add (mul 2) id", []string{"5"}},
	{"x -> fs -> map (f -> f x) fs", "applyTo *> map", []string{"3 [add 1; mul 2]"}},
	{"x -> f -> f x", "applyTo", []string{"3 (add 1)"}},
	{"x -> core.dup add x", "dup add", []string{"4"}},
	{"n -> [n, mul n n]", "ap pair (dup mul)", []string{"4"}},
	{"fork (curry id) id (dup mul)", "ap pair (dup mul)", []string{"4"}},
	{"x -> core.flip sub x", "flip sub", []string{"1 10"}},
	{"flip -> flip 1", "applyTo 1", []string{"(add 2)"}},
	{"id -> x -> id x", "id", []string{"(add 2) 3"}},
	{"import list in xs -> sum (map (mul 2) xs)", "import list in\nmap (mul 2) *> sum", []string{"[1; 2]"}},
	{"x -> y -> let z = add x y in mul z z", "add *> compose (dup mul)", []string{"2 3"}},
	{"x -> let a = [b; x], b = [a; x] in a", "x -> let a = [b; x], b = [a; x] in a", nil},
}

func TestTransform(t *testing.T) {
	for _, c := range cases {
		got, err := Transform("<test>", c.in, Options{})
		if err != nil {
			t.Errorf("%s: %v", c.in, err)
			continue
		}
		if got != c.out {
			t.Errorf("%s\n  got  %s\n  want %s", c.in, got, c.out)
		}
	}
}

// TestRoundTrip checks that every output parses and means what its input meant.
func TestRoundTrip(t *testing.T) {
	for _, c := range cases {
		for _, style := range []Style{Forward, Math} {
			got, err := Transform("<test>", c.in, Options{Style: style})
			if err != nil {
				t.Fatalf("%s: %v", c.in, err)
			}
			if again, err := Transform("<output>", got, Options{Style: style}); err != nil {
				t.Errorf("%s: output %q does not parse", c.in, got)
			} else if again != got {
				t.Errorf("%s: not idempotent: %q then %q", c.in, got, again)
			}
			for _, args := range c.args {
				in, out := body(c.in), body(got)
				prog := fmt.Sprintf("import core, list, maybe, math in equal ((%s) %s) ((%s) %s)", in, args, out, args)
				if res, err := run(prog); err != nil {
					t.Errorf("%s on %s: %v\n  program: %s", c.in, args, err, prog)
				} else if res != "True" {
					t.Errorf("%s on %s: input and output differ\n  program: %s", c.in, args, prog)
				}
			}
		}
	}
}

// body strips an import clause.
func body(src string) string {
	if strings.HasPrefix(src, "import ") {
		return strings.TrimSpace(src[strings.Index(src, " in")+3:])
	}
	return src
}

// run compiles and runs a program against ../../core and returns its value.
func run(src string) (res string, err error) {
	tokens := syntax.LexContent("<check>", src)
	if tokens == nil {
		return "", fmt.Errorf("does not lex")
	}
	prog := syntax.ParseProgram(tokens)
	if prog == nil {
		return "", fmt.Errorf("does not parse")
	}
	modules := map[string]*syntax.Module{}
	var load func(name string) error
	load = func(name string) error {
		if modules[name] != nil {
			return nil
		}
		path := filepath.Join("..", "..", "core", name+".þ")
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		m := syntax.ParseModule(syntax.LexContent(path, string(text)))
		m.Name = name
		modules[name] = m
		for _, imp := range m.Imports {
			if err := load(imp.Value); err != nil {
				return err
			}
		}
		return nil
	}
	for _, name := range append([]string{syntax.BuiltinModule}, importNames(prog)...) {
		if err := load(name); err != nil {
			return "", err
		}
	}
	resolution := syntax.Resolve(prog, modules)
	if resolution.Errors > 0 {
		return "", fmt.Errorf("does not resolve")
	}
	if types.Check(prog, modules, resolution).Errors > 0 {
		return "", fmt.Errorf("does not type-check")
	}
	mainCore, moduleCores := core.Lower(prog, modules, resolution)
	machine := backend.NewMachine(backend.Compile(mainCore, moduleCores, prog, modules))
	defer func() {
		if r := recover(); r != nil {
			if rerr, ok := r.(*source.RuntimeError); ok {
				err = fmt.Errorf("runtime error: %s", rerr.Message)
				return
			}
			panic(r)
		}
	}()
	return value.StringifyValueFull(machine.Run()), nil
}

func importNames(prog *syntax.Program) []string {
	var names []string
	for _, imp := range prog.Imports {
		names = append(names, imp.Value)
	}
	return names
}
