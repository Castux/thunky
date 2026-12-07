// Package driver runs the front end on a file: it finds and parses the modules
// a unit imports, then resolves and type-checks the whole. The command line
// (main.go) and the language server (internal/lsp) share it; the browser entry
// point has its own loader, since it has no filesystem.
//
// Everything is reported through source.Log, as the stages themselves do: the
// command line prints it, and the language server captures it
// (source.Capture).
package driver

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
	"github.com/Castux/thunky/v2/internal/types"
)

// Extensions are the source file extensions, in the order they are tried.
var Extensions = []string{".th", ".þ"}

// A Loader finds modules: in each of Dirs in order, then in Library, the
// embedded standard library (a file system holding core/<name>.th or .þ).
type Loader struct {
	Dirs    []string
	Library fs.FS

	// Overlay, if set, gives the text of a file that is open in an editor,
	// unsaved changes included, in place of the file on disk.
	Overlay func(path string) (string, bool)

	// LibraryDir, if set, is where the embedded library is also present on
	// disk: library modules are then given paths there, so that an editor can
	// open them. Otherwise their paths are "core/<name>.þ".
	LibraryDir string

	// Embedded records the modules read from the library.
	Embedded map[string]bool
}

// ReadFile reads a source file, from the overlay if it is open there.
func (l *Loader) ReadFile(path string) (string, error) {
	if l.Overlay != nil {
		if text, ok := l.Overlay(path); ok {
			return text, nil
		}
	}
	text, err := os.ReadFile(path)
	return string(text), err
}

// lexModule lexes the module called name, or reports at pos why it cannot and
// returns nil. The builtin module is always the library's.
func (l *Loader) lexModule(name string, pos source.SourcePos) []syntax.Token {
	dirs := l.Dirs
	if name == syntax.BuiltinModule {
		dirs = nil
	}
	for _, dir := range dirs {
		for _, ext := range Extensions {
			path := filepath.Join(dir, name+ext)
			text, err := l.ReadFile(path)
			if err == nil {
				// Forward slashes on every platform, so diagnostics (and the
				// golden tests recording them) do not depend on the OS.
				return syntax.LexContent(filepath.ToSlash(path), text)
			}
			if !errors.Is(err, fs.ErrNotExist) {
				source.Log("could not read "+path+": "+err.Error(), pos, source.SeverityError)
				return nil
			}
		}
	}
	for _, ext := range Extensions {
		text, err := fs.ReadFile(l.Library, "core/"+name+ext)
		if err != nil {
			continue
		}
		if l.Embedded == nil {
			l.Embedded = make(map[string]bool)
		}
		l.Embedded[name] = true
		path := "core/" + name + ext
		if l.LibraryDir != "" {
			path = filepath.ToSlash(filepath.Join(l.LibraryDir, name+ext))
		}
		return syntax.LexContent(path, string(text))
	}
	source.Log("module "+name+" not found (looked for "+name+".th and "+name+".þ in "+
		strings.Join(l.Dirs, ", ")+", and in the standard library)", pos, source.SeverityError)
	return nil
}

// LoadModules loads the builtin module, the given imports and, transitively,
// theirs. Modules already in loaded are not looked for again. It returns false
// after reporting a module it could not load.
func (l *Loader) LoadModules(imports []*syntax.Name, loaded map[string]*syntax.Module) bool {
	ok := true
	var load func(*syntax.Name)
	load = func(name *syntax.Name) {
		if !ok || loaded[name.Value] != nil {
			return
		}
		tokens := l.lexModule(name.Value, name.Pos)
		var module *syntax.Module
		if tokens != nil {
			module = syntax.ParseModule(tokens)
		}
		if module == nil {
			if tokens != nil {
				source.Log("imported here", name.Pos, source.SeverityInfo)
			}
			ok = false
			return
		}
		module.Name = name.Value
		loaded[name.Value] = module
		for _, imp := range module.Imports {
			load(imp)
		}
	}
	load(&syntax.Name{Value: syntax.BuiltinModule})
	for _, imp := range imports {
		load(imp)
	}
	return ok
}

// A Unit is one file taken through the front end, as far as it went.
type Unit struct {
	File *source.Source

	// The file is a program, or a module checked on its own: Program is then
	// a synthetic program that imports it.
	Program *syntax.Program
	Module  *syntax.Module

	Modules    map[string]*syntax.Module
	Resolution *syntax.Resolution
	Checker    *types.Checker
}

// Root is the file's syntax tree: its module, or its program.
func (u *Unit) Root() syntax.Node {
	if u.Module != nil {
		return u.Module
	}
	if u.Program != nil {
		return u.Program
	}
	return nil
}

// Imports is the file's import clause.
func (u *Unit) Imports() []*syntax.Name {
	if u.Module != nil {
		return u.Module.Imports
	}
	if u.Program != nil {
		return u.Program.Imports
	}
	return nil
}

// Checked reports whether the unit was resolved and type-checked without
// error.
func (u *Unit) Checked() bool {
	return u.Checker != nil && u.Checker.Errors == 0
}

// IsModule reports whether tokens are a module's: `module` after the optional
// import clause and the optional `let … in` of its private declarations.
func IsModule(tokens []syntax.Token) bool {
	i := 0
	if len(tokens) > 0 && tokens[0].Kind == "import" {
		for i < len(tokens) && tokens[i].Kind != "in" {
			i++
		}
		i++
	}
	// Skip a let to its own `in`: every `in` past the imports closes a let.
	if i < len(tokens) && tokens[i].Kind == "let" {
		depth := 0
		for ; i < len(tokens); i++ {
			switch tokens[i].Kind {
			case "let":
				depth++
			case "in":
				depth--
			}
			if depth == 0 {
				break
			}
		}
		i++
	}
	return i < len(tokens) && tokens[i].Kind == "module"
}

// Analyze takes the file at path through the front end: a program, or a module
// on its own. It stops after the first stage that reports an error.
func (l *Loader) Analyze(path string) *Unit {
	u := &Unit{}
	text, err := l.ReadFile(path)
	if err != nil {
		source.Log("could not read "+path+": "+err.Error(), source.SourcePos{}, source.SeverityError)
		return u
	}
	tokens := syntax.LexContent(filepath.ToSlash(path), text)
	if tokens == nil {
		return u
	}
	u.File = tokens[0].Pos.File
	u.Modules = make(map[string]*syntax.Module)

	if IsModule(tokens) {
		u.Module = syntax.ParseModule(tokens)
		if u.Module == nil {
			return u
		}
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		u.Module.Name = name
		u.Modules[name] = u.Module
		// A synthetic program that imports the module, so that the stages,
		// which start from a program, check it like any import.
		file := &source.Source{Path: "<check " + name + ">", Text: name + " 0"}
		u.Program = &syntax.Program{
			Imports: []*syntax.Name{{Value: name, Pos: source.SourcePos{File: file, Length: len(name)}}},
			Body:    &syntax.NumberLiteral{Pos: source.SourcePos{File: file, Start: len(name) + 1, Length: 1}},
			Start:   source.SourcePos{File: file},
		}
		if !l.LoadModules(u.Module.Imports, u.Modules) {
			return u
		}
	} else {
		u.Program = syntax.ParseProgram(tokens)
		if u.Program == nil {
			return u
		}
		if !l.LoadModules(u.Program.Imports, u.Modules) {
			return u
		}
	}

	u.Resolution = syntax.Resolve(u.Program, u.Modules)
	if u.Resolution.Errors > 0 {
		return u
	}
	u.Checker = types.Check(u.Program, u.Modules, u.Resolution)
	return u
}
