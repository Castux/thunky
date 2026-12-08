package lsp

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
)

// references.go: find references, document highlights and rename.
//
// Each analysis loads its own copy of the modules, so a declaration is known
// across analyses by where it is written: its file and offset (a defKey).
// The occurrences of a declaration are found in every open document and in
// every source file of the workspace folder and of the document's directory
// (a project is one directory), each through its own resolution facts.

type defKey struct {
	path  string
	start int
}

func keyOf(pos source.SourcePos) defKey {
	return defKey{filepath.Clean(filepath.FromSlash(pos.File.Path)), pos.Start}
}

// declarationAt is the declaration of the name at off in a's document, or
// false if there is none (a module name, an unresolved overloaded name, the
// type Number, or no name).
func (a *analysis) declarationAt(off int) (*target, bool) {
	t := a.targetAt(off)
	if t == nil || t.def.File == nil || strings.HasPrefix(t.sig, "module ") {
		return nil, false
	}
	return t, true
}

// refs lists the occurrences in a's document of the declaration key: its
// declaration, a signature, and every use, qualified or not. A qualified
// name's occurrence is its last part only.
func (a *analysis) refs(key defKey) []source.SourcePos {
	u := a.unit
	if u == nil || u.File == nil || u.Root() == nil || u.Resolution == nil {
		return nil
	}
	res := u.Resolution
	seen := map[int]bool{}
	var out []source.SourcePos
	hit := func(def, at source.SourcePos) {
		if def.File != nil && at.File == u.File && keyOf(def) == key && !seen[at.Start] {
			seen[at.Start] = true
			out = append(out, at)
		}
	}
	// last is the part of a possibly qualified name that names value.
	last := func(n syntax.Node, value string) (source.SourcePos, bool) {
		pos := syntax.NodePos(n)
		if pos.File != u.File || !strings.HasSuffix(u.File.Text[pos.Start:pos.Start+pos.Length], value) {
			return pos, false // a list or string pattern's implicit constructors
		}
		return source.SourcePos{File: pos.File, Start: pos.Start + pos.Length - len(value), Length: len(value)}, true
	}
	builtinPos := func(name string) source.SourcePos {
		if sig := res.Builtins[name]; sig != nil {
			return sig.Name.Pos
		}
		return source.SourcePos{}
	}
	sigOwner := map[*syntax.Name]*syntax.Binding{}
	for b, sig := range res.Sigs {
		sigOwner[sig.Name] = b
	}
	syntax.Traverse(u.Root(), func(n syntax.Node) {
		switch x := n.(type) {
		case *syntax.Name:
			if fact, ok := res.Uses[x]; ok {
				switch d := fact.Def.(type) {
				case *syntax.Binding:
					hit(d.Name.Pos, x.Pos)
				case *syntax.Name:
					hit(d.Pos, x.Pos)
				case nil:
					if fact.Kind == syntax.ResolveBuiltin {
						hit(builtinPos(x.Value), x.Pos)
					}
				}
			} else if b := sigOwner[x]; b != nil {
				hit(b.Name.Pos, x.Pos)
			} else {
				hit(x.Pos, x.Pos) // a declaration: a binding's name, a pattern variable
			}
		case *syntax.QualifiedName:
			at, ok := last(x, x.Value)
			if !ok {
				return
			}
			if b := res.Quals[x]; b != nil {
				hit(b.Name.Pos, at)
			} else if _, ok := res.BuiltinQuals[x]; ok {
				hit(builtinPos(x.Value), at)
			}
		case *syntax.ConRef:
			if ctor := res.Cons[x]; ctor != nil {
				if at, ok := last(x, x.Value); ok {
					hit(ctor.Name.Pos, at)
				}
			}
		case *syntax.TName:
			switch d := res.Types[x].(type) {
			case *syntax.TypeDecl:
				if d.Name.Pos.File != nil {
					if at, ok := last(x, d.Name.Value); ok {
						hit(d.Name.Pos, at)
					}
				}
			case *syntax.AliasDecl:
				if at, ok := last(x, d.Name.Value); ok {
					hit(d.Name.Pos, at)
				}
			}
		case *syntax.TypeDecl:
			hit(x.Name.Pos, x.Name.Pos)
			for _, ctor := range x.Ctors {
				hit(ctor.Name.Pos, ctor.Name.Pos)
			}
		case *syntax.AliasDecl:
			hit(x.Name.Pos, x.Name.Pos)
		}
	}, nil)
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

// workspace is the analysis of every open document and of every source file in
// the workspace folder and in path's directory (if path is not ""), by path: an open document's
// current one, a file on disk analyzed now.
func (s *Server) workspace(path string) map[string]*analysis {
	out := map[string]*analysis{}
	for p, a := range s.units {
		out[p] = a
	}
	dirs := []string{s.root}
	if path != "" {
		dirs = append(dirs, filepath.Dir(path))
	}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			ext := filepath.Ext(e.Name())
			p := filepath.Join(dir, e.Name())
			if e.IsDir() || ext != ".þ" && ext != ".th" || out[p] != nil {
				continue
			}
			text, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			s.docs[p] = string(text)
			out[p] = s.analyze(p)
			delete(s.docs, p)
		}
	}
	return out
}

// references lists the occurrences of the declaration at p, in every file of
// the workspace; the declaration itself only if withDecl.
func (s *Server) references(a *analysis, path string, p Position, withDecl bool) []Location {
	out := []Location{}
	t, ok := a.declarationAt(offset(a.text, p))
	if !ok {
		return out
	}
	key := keyOf(t.def)
	files := s.workspace(path)
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		for _, pos := range files[p].refs(key) {
			if !withDecl && keyOf(pos) == key {
				continue
			}
			out = append(out, location(pos))
		}
	}
	return out
}

// highlights are the occurrences of the declaration at p in the document.
func (s *Server) highlights(a *analysis, p Position) []DocumentHighlight {
	out := []DocumentHighlight{}
	t, ok := a.declarationAt(offset(a.text, p))
	if !ok {
		return out
	}
	for _, pos := range a.refs(keyOf(t.def)) {
		out = append(out, DocumentHighlight{Range: span(a.text, pos.Start, pos.Length)})
	}
	return out
}

var (
	valueName = regexp.MustCompile(`^[a-z][A-Za-z0-9_]*!?$`)
	upperName = regexp.MustCompile(`^[A-Z][A-Za-z0-9_]*$`)
)

// renameTarget is the declaration at p if it can be renamed: one written in a
// file of the workspace (not the library's, not a builtin), and the analyses
// of the workspace.
func (s *Server) renameTarget(a *analysis, path string, p Position) (*target, map[string]*analysis, *responseError) {
	t, ok := a.declarationAt(offset(a.text, p))
	if !ok {
		return nil, nil, &responseError{Code: -32602, Message: "nothing to rename here"}
	}
	files := s.workspace(path)
	defPath := keyOf(t.def).path
	if files[defPath] == nil {
		return nil, nil, &responseError{Code: -32602, Message: t.name + " is declared outside the workspace (the library or a builtin): it cannot be renamed"}
	}
	return t, files, nil
}

func (s *Server) prepareRename(a *analysis, path string, p Position) (any, *responseError) {
	t, _, err := s.renameTarget(a, path, p)
	if err != nil {
		return nil, err
	}
	name := lastPart(t.name)
	end := t.pos.Start + t.pos.Length
	return map[string]any{"range": span(a.text, end-len(name), len(name)), "placeholder": name}, nil
}

// rename renames the declaration at p and all its occurrences, in every file
// of the workspace. The new name must be of the same kind (a value, or a type
// or constructor) and keep the old one's `!` mark or its absence; and the
// renamed files must have no more errors than before, which rules out a name
// that captures or is captured by another.
func (s *Server) rename(a *analysis, path string, p Position, newName string) (*WorkspaceEdit, *responseError) {
	t, files, err := s.renameTarget(a, path, p)
	if err != nil {
		return nil, err
	}
	old := lastPart(t.name)
	invalid := func(why string) *responseError {
		return &responseError{Code: -32602, Message: "cannot rename " + old + " to " + newName + ": " + why}
	}
	switch {
	case old[0] >= 'A' && old[0] <= 'Z':
		if !upperName.MatchString(newName) {
			return nil, invalid("a type or constructor name starts with an uppercase letter")
		}
	case !valueName.MatchString(newName) || syntax.IsKeyword(strings.TrimSuffix(newName, "!")):
		return nil, invalid("not a value name")
	case strings.HasSuffix(old, "!") != strings.HasSuffix(newName, "!"):
		if strings.HasSuffix(old, "!") {
			return nil, invalid("it is partial, so its name ends with !")
		}
		return nil, invalid("it is not partial, so its name cannot end with !")
	}

	key := keyOf(t.def)
	edit := &WorkspaceEdit{Changes: map[string][]TextEdit{}}
	edited := map[string]string{}
	for p, fa := range files {
		var edits []TextEdit
		for _, pos := range fa.refs(key) {
			edits = append(edits, TextEdit{Range: span(fa.text, pos.Start, pos.Length), NewText: newName})
		}
		if len(edits) > 0 {
			edit.Changes[pathToURI(p)] = edits
			edited[p] = applyEdits(fa.text, edits)
		}
	}
	if msg := s.newErrors(files, edited); msg != "" {
		return nil, invalid(msg)
	}
	return edit, nil
}

// newErrors analyzes the edited files with their new text, all at once (one
// may import another), and returns the first error message of a file that
// has more errors than before, or "".
func (s *Server) newErrors(files map[string]*analysis, edited map[string]string) string {
	saved := map[string]*string{}
	for p, text := range edited {
		if old, open := s.docs[p]; open {
			o := old
			saved[p] = &o
		} else {
			saved[p] = nil
		}
		s.docs[p] = text
	}
	defer func() {
		for p, old := range saved {
			if old == nil {
				delete(s.docs, p)
			} else {
				s.docs[p] = *old
			}
		}
	}()
	errors := func(diags []Diagnostic) []string {
		var out []string
		for _, d := range diags {
			if d.Severity == severityError {
				out = append(out, d.Message)
			}
		}
		return out
	}
	for p := range edited {
		before := errors(files[p].diag)
		after := errors(s.analyze(p).diag)
		if len(after) > len(before) {
			known := map[string]int{}
			for _, m := range before {
				known[m]++
			}
			for _, m := range after {
				if known[m] == 0 {
					return "it would make an error: " + firstLine(m)
				}
				known[m]--
			}
		}
	}
	return ""
}

func lastPart(name string) string {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		return name[i+1:]
	}
	return name
}
