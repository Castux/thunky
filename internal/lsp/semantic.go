package lsp

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
	"github.com/Castux/thunky/v2/internal/types"
)

// Semantic tokens: what the grammar cannot tell. A name is a function or a
// variable by its type (a point-free binding is a function); a pattern
// variable is a parameter; constructors, types, type variables and modules
// are told apart; a declaration has the declaration modifier, and a name of
// the library or a builtin the defaultLibrary one. Keywords, literals,
// operators and comments are left to the grammar.

var semanticTokenTypes = []string{"namespace", "type", "typeParameter", "parameter", "variable", "function", "enumMember"}
var semanticTokenModifiers = []string{"declaration", "defaultLibrary"}

const (
	semNamespace = iota
	semType
	semTypeParameter
	semParameter
	semVariable
	semFunction
	semEnumMember
)

const (
	modDeclaration = 1 << iota
	modDefaultLibrary
)

type semToken struct {
	start, length int
	kind, mods    int
}

// semanticTokens encodes the tokens of the document as the protocol wants:
// five integers each, relative to the previous one. While the document does
// not resolve, the last analysis that did gives them, for the names still
// written where they were.
func (s *Server) semanticTokens(path string) map[string]any {
	text := s.docs[path]
	a := s.units[path]
	if a == nil || a.unit == nil || a.unit.Resolution == nil || a.unit.Root() == nil {
		a = s.good[path]
	}
	var toks []semToken
	if a != nil && a.unit != nil && a.unit.Resolution != nil && a.unit.Root() != nil {
		toks = s.classify(a)
	}
	data := []int{}
	prevLine, prevChar := 0, 0
	for _, t := range toks {
		if t.start+t.length > len(text) || a.text[t.start:t.start+t.length] != text[t.start:t.start+t.length] {
			continue // the text has changed there since a was made
		}
		p := position(text, t.start)
		if p.Line != prevLine {
			prevChar = 0
		}
		data = append(data, p.Line-prevLine, p.Character-prevChar, utf16Len(text[t.start:t.start+t.length]), t.kind, t.mods)
		prevLine, prevChar = p.Line, p.Character
	}
	return map[string]any{"data": data}
}

func (s *Server) classify(a *analysis) []semToken {
	u := a.unit
	res, c := u.Resolution, u.Checker
	var out []semToken
	seen := map[int]bool{}
	add := func(pos source.SourcePos, kind, mods int) {
		if pos.File != u.File || pos.Length == 0 || seen[pos.Start] {
			return
		}
		seen[pos.Start] = true
		out = append(out, semToken{pos.Start, pos.Length, kind, mods})
	}
	library := func(pos source.SourcePos) int {
		if pos.File != nil && s.isLibrary(pos.File.Path) {
			return modDefaultLibrary
		}
		return 0
	}
	valueKind := func(sch *types.Scheme, b *syntax.Binding) int {
		if !types.IsError(sch) {
			if types.IsFunction(sch) {
				return semFunction
			}
			return semVariable
		}
		if b != nil {
			if _, ok := b.Expression.(*syntax.Lambda); ok {
				return semFunction
			}
		}
		return semVariable
	}
	scheme := func(n syntax.Node) *types.Scheme {
		if c == nil {
			return nil
		}
		return c.SchemeOf(n)
	}
	builtinKind := func(name string) int {
		if c != nil {
			return valueKind(c.BuiltinScheme(name), nil)
		}
		return semFunction
	}
	// split marks a qualified name's module part and returns its last part.
	split := func(n syntax.Node, module, value string) (source.SourcePos, bool) {
		pos := syntax.NodePos(n)
		if pos.File != u.File {
			return pos, false
		}
		written := u.File.Text[pos.Start : pos.Start+pos.Length]
		if !strings.HasSuffix(written, value) {
			return pos, false // a list or string pattern's implicit constructors
		}
		if module != "" && strings.HasPrefix(written, module+".") {
			add(source.SourcePos{File: u.File, Start: pos.Start, Length: len(module)}, semNamespace, 0)
		}
		return source.SourcePos{File: u.File, Start: pos.Start + pos.Length - len(value), Length: len(value)}, true
	}

	imports := map[*syntax.Name]bool{}
	for _, imp := range u.Imports() {
		imports[imp] = true
		add(imp.Pos, semNamespace, 0)
	}
	declared := map[*syntax.Name]*syntax.Binding{}
	syntax.Traverse(u.Root(), func(n syntax.Node) {
		switch d := n.(type) {
		case *syntax.Binding:
			declared[d.Name] = d
		}
	}, nil)
	for b, sig := range res.Sigs {
		declared[sig.Name] = b
	}
	typeParams := map[*syntax.Name]bool{}

	syntax.Traverse(u.Root(), func(n syntax.Node) {
		switch x := n.(type) {
		case *syntax.TypeDecl:
			add(x.Name.Pos, semType, modDeclaration)
			for _, p := range x.Params {
				typeParams[p] = true
				add(p.Pos, semTypeParameter, modDeclaration)
			}
			for _, ctor := range x.Ctors {
				add(ctor.Name.Pos, semEnumMember, modDeclaration)
			}
		case *syntax.AliasDecl:
			add(x.Name.Pos, semType, modDeclaration)
			for _, p := range x.Params {
				typeParams[p] = true
				add(p.Pos, semTypeParameter, modDeclaration)
			}
		case *syntax.TVar:
			add(x.Pos, semTypeParameter, 0)
		case *syntax.TName:
			if d, ok := res.Types[x]; ok {
				var def source.SourcePos
				switch t := d.(type) {
				case *syntax.TypeDecl:
					def = t.Name.Pos
				case *syntax.AliasDecl:
					def = t.Name.Pos
				}
				if at, ok := split(x, x.Module, x.Name); ok {
					mods := library(def)
					if d == syntax.Node(syntax.NumberType) {
						mods = modDefaultLibrary
					}
					add(at, semType, mods)
				}
			}
		case *syntax.ConRef:
			if ctor := res.Cons[x]; ctor != nil {
				if at, ok := split(x, x.Module, x.Value); ok {
					add(at, semEnumMember, library(ctor.Name.Pos))
				}
			} else if _, ok := res.ConOverloads[x]; ok {
				if at, ok := split(x, x.Module, x.Value); ok {
					add(at, semEnumMember, 0)
				}
			}
		case *syntax.QualifiedName:
			at, ok := split(x, x.Module, x.Value)
			if !ok {
				return
			}
			if b := res.Quals[x]; b != nil {
				add(at, valueKind(scheme(b), b), library(b.Name.Pos))
			} else if _, ok := res.BuiltinQuals[x]; ok {
				add(at, builtinKind(x.Value), modDefaultLibrary)
			}
		case *syntax.Name:
			if imports[x] || typeParams[x] {
				return
			}
			if b := declared[x]; b != nil {
				add(x.Pos, valueKind(scheme(b), b), modDeclaration)
				return
			}
			if fact, ok := res.Uses[x]; ok {
				switch d := fact.Def.(type) {
				case *syntax.Binding:
					add(x.Pos, valueKind(scheme(d), d), library(d.Name.Pos))
				case *syntax.Name:
					mods := 0
					if d == x {
						mods = modDeclaration
					}
					add(x.Pos, semParameter, mods)
				case nil:
					if fact.Kind == syntax.ResolveBuiltin {
						add(x.Pos, builtinKind(x.Value), modDefaultLibrary)
					}
				}
				return
			}
			if _, ok := res.Overloads[x]; ok {
				add(x.Pos, semFunction, 0)
				return
			}
			if c != nil && c.SchemeOf(x) != nil { // a pattern variable where it is bound
				add(x.Pos, semParameter, modDeclaration)
			}
		}
	}, nil)
	sort.Slice(out, func(i, j int) bool { return out[i].start < out[j].start })
	return out
}

// isLibrary tells a file of the embedded library.
func (s *Server) isLibrary(path string) bool {
	if strings.HasPrefix(path, "core/") {
		return true
	}
	return s.libraryDir != "" && samePath(filepath.Dir(filepath.FromSlash(path)), s.libraryDir)
}
