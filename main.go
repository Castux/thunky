//go:build !js

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Castux/thunky/v2/internal/backend"
	"github.com/Castux/thunky/v2/internal/core"
	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
	"github.com/Castux/thunky/v2/internal/types"
	"github.com/Castux/thunky/v2/internal/value"
)

func LoadProgram(path string) *syntax.Program {
	tokens := syntax.Lex(path)
	if tokens == nil {
		os.Exit(exitError)
	}

	prog := syntax.ParseProgram(tokens)
	if prog == nil {
		os.Exit(exitError)
	}

	return prog
}

// moduleDirs are the directories searched for a local module, in order: the
// directory holding the program being run, then the working directory. A
// program can therefore be shipped with its helper modules beside it and run by
// path from anywhere, which is what `thunky some/where/prog.þ` has to do for
// `import helper` to mean `some/where/helper.th`.
var moduleDirs []string

// setModuleDirs records where local modules are searched for, given the path of
// the program being run. The working directory stays in the list, second, so
// that running from inside a directory keeps working as before.
func setModuleDirs(programPath string) {
	dir := filepath.Dir(programPath)
	moduleDirs = []string{dir}
	if dir != "." {
		moduleDirs = append(moduleDirs, ".")
	}
}

// LexModule tries to load a module by name: from each of moduleDirs in order
// (trying .th then .þ), then from the embedded core/ library. Returns nil if
// not found in any location. The builtin module is always the embedded one.
func LexModule(name string) []syntax.Token {
	dirs := moduleDirs
	if name == syntax.BuiltinModule {
		dirs = nil
	}
	for _, dir := range dirs {
		for _, ext := range []string{".th", ".þ"} {
			path := filepath.Join(dir, name+ext)
			text, err := os.ReadFile(path)
			if err == nil {
				// Forward slashes on every platform, so diagnostics (and the
				// golden tests recording them) do not depend on the OS.
				return syntax.LexContent(filepath.ToSlash(path), string(text))
			}
			if !errors.Is(err, fs.ErrNotExist) {
				fmt.Fprintf(os.Stderr, "Could not read %s: %v\n", path, err)
				return nil
			}
		}
	}

	for _, ext := range []string{".th", ".þ"} {
		corePath := "core/" + name + ext
		text, err := coreFS.ReadFile(corePath)
		if err == nil {
			embeddedModules[name] = true
			return syntax.LexContent(corePath, string(text))
		}
	}

	fmt.Fprintf(os.Stderr, "Module not found: %s (looked for %s.th/%s.þ in %s, and in the embedded library)\n",
		name, name, name, strings.Join(moduleDirs, ", "))
	return nil
}

func LoadModules(imports []*syntax.Name) map[string]*syntax.Module {
	loaded := make(map[string]*syntax.Module)

	var load func(*syntax.Name)
	load = func(name *syntax.Name) {
		if loaded[name.Value] != nil {
			return
		}

		tokens := LexModule(name.Value)
		if tokens == nil {
			source.Log("imported here", name.Pos, source.SeverityInfo)
			os.Exit(exitError)
		}

		module := syntax.ParseModule(tokens)
		if module == nil {
			source.Log("imported here", name.Pos, source.SeverityInfo)
			os.Exit(exitError)
		}
		module.Name = name.Value

		loaded[name.Value] = module
		for _, name := range module.Imports {
			load(name)
		}
	}

	// The builtin module is imported by every program and module.
	load(&syntax.Name{Value: syntax.BuiltinModule})
	for _, name := range imports {
		load(name)
	}
	return loaded
}

// dumpFlags selects which intermediate representations to emit. Any selection
// switches the compiler into inspection mode: the requested stages are emitted and
// the program is not run (see main).
type dumpFlags struct {
	ast      bool
	types    bool
	core     bool
	bytecode bool
	toFile   bool
}

func (d dumpFlags) any() bool { return d.ast || d.types || d.core || d.bytecode }

const usage = `thunky — the Thunky (Þunky) compiler and runtime

Usage:
  thunky [flags] <path> [input]

Runs the program at <path> on the G-machine. If [input] is given, stdin and
bstdin read from that file instead of standard input. Modules are searched for beside
the program, then in the working directory (name.th or name.þ), then in the
standard library embedded in this binary.

Flags:
  --dump-ast         print the parsed AST and do not run
  --dump-types       print the type of every binding of the program and of the
                     modules it imports explicitly, and do not run
  --dump-core        print the lowered Core IR and do not run
  --dump-bytecode    print the compiled bytecode and do not run
  --to-file          write each dump to a sibling file (.ast, .types, .ir, .bc)
                     instead of to stdout; only meaningful with a dump flag
  --version          print the version and exit
  --help, -h         print this and exit

The program's own output goes to stdout; diagnostics go to stderr. Exit codes:
0 success, 1 an error in the program, 2 a bad command line, 70 a bug in the
compiler.

Documentation: %s#readme
`

func main() {
	defer catchInternalError()

	var paths []string
	var dump dumpFlags
	for _, arg := range os.Args[1:] {
		switch {
		case arg == "--dump-ast":
			dump.ast = true
		case arg == "--dump-types":
			dump.types = true
		case arg == "--dump-core":
			dump.core = true
		case arg == "--dump-bytecode":
			dump.bytecode = true
		case arg == "--to-file":
			dump.toFile = true
		case arg == "--version" || arg == "-v":
			fmt.Println(versionString())
			return
		case arg == "--help" || arg == "-h":
			fmt.Printf(usage, repoURL)
			return
		case len(arg) > 0 && arg[0] == '-':
			fmt.Fprintf(os.Stderr, "thunky: unknown flag %s (try --help)\n", arg)
			os.Exit(exitUsage)
		default:
			paths = append(paths, arg)
		}
	}

	if len(paths) == 0 {
		fmt.Fprintf(os.Stderr, usage, repoURL)
		os.Exit(exitUsage)
	}
	// Silently running the last of several paths is a good way to run the
	// wrong program.
	if len(paths) > 2 {
		fmt.Fprintln(os.Stderr, "thunky: expected a program and at most one input file (try --help)")
		os.Exit(exitUsage)
	}
	path := paths[0]
	if dump.toFile && !dump.any() {
		fmt.Fprintln(os.Stderr, "thunky: --to-file needs a dump flag to write (try --help)")
		os.Exit(exitUsage)
	}

	if len(paths) == 2 {
		input, err := os.Open(paths[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "thunky: cannot open input file: %v\n", err)
			os.Exit(exitError)
		}
		defer input.Close()
		value.SetStdin(input)
	}

	setModuleDirs(path)
	program := LoadProgram(path)
	modules := LoadModules(program.Imports)

	// The AST is available right after parsing, so it can be dumped even for a
	// program that would fail to resolve.
	if dump.ast {
		emitDump(path, "ast", syntax.DumpAST(program, modules), dump.toFile)
	}

	if dump.types || dump.core || dump.bytecode || !dump.any() {
		resolution := syntax.Resolve(program, modules)
		if resolution.Errors > 0 {
			reportErrorCount("Analyzer", resolution.Errors)
			os.Exit(exitError)
		}

		checker := types.Check(program, modules, resolution)
		if checker.Errors > 0 {
			reportErrorCount("Type checker", checker.Errors)
			os.Exit(exitError)
		}
		if dump.types {
			emitDump(path, "types", checker.DumpTypes(dumpedFiles(program, modules)), dump.toFile)
		}
		if !dump.core && !dump.bytecode && dump.any() {
			return
		}

		mainCore, moduleCores := core.Lower(program, modules, resolution)
		if dump.core {
			emitDump(path, "ir", core.DumpCore(mainCore, moduleCores), dump.toFile)
		}

		prog := backend.Compile(mainCore, moduleCores, program, modules)
		if dump.bytecode {
			emitDump(path, "bc", backend.DumpBytecode(prog), dump.toFile)
		}

		if !dump.any() {
			machine := backend.NewMachine(prog)
			backend.RunSafe(machine)
		}
	}
}

// emitDump writes one stage's textual representation. With --to-file it goes to a
// sibling file named after the input with the stage's extension (.ast/.ir/.bc);
// otherwise it is printed to stdout.
func emitDump(inputPath, ext, content string, toFile bool) {
	if !toFile {
		fmt.Print(content)
		return
	}
	outPath := strings.TrimSuffix(inputPath, filepath.Ext(inputPath)) + "." + ext
	if err := os.WriteFile(outPath, []byte(content), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Could not write %s: %v\n", outPath, err)
		os.Exit(exitError)
	}
	fmt.Printf("wrote %s\n", outPath)
}

// embeddedModules records the modules LexModule read from the embedded library.
var embeddedModules = map[string]bool{}

// dumpedFiles are the files --dump-types reports on: the program's, and those
// of the local modules it imports explicitly (not the standard library's).
func dumpedFiles(program *syntax.Program, modules map[string]*syntax.Module) map[string]bool {
	files := map[string]bool{program.Start.File.Path: true}
	for _, imp := range program.Imports {
		if m := modules[imp.Value]; m != nil && m.Start.File != nil && !embeddedModules[imp.Value] {
			files[m.Start.File.Path] = true
		}
	}
	return files
}
