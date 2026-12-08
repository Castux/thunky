package lsp

import (
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
	"github.com/Castux/thunky/v2/internal/types"
)

// Symbol kinds (LSP SymbolKind).
const (
	symbolClass      = 5
	symbolEnum       = 10
	symbolFunction   = 12
	symbolVariable   = 13
	symbolStruct     = 23
	symbolEnumMember = 22
)

type DocumentSymbol struct {
	Name           string           `json:"name"`
	Detail         string           `json:"detail,omitempty"`
	Kind           int              `json:"kind"`
	Range          Range            `json:"range"`
	SelectionRange Range            `json:"selectionRange"`
	Children       []DocumentSymbol `json:"children,omitempty"`
}

type SymbolInformation struct {
	Name          string   `json:"name"`
	Kind          int      `json:"kind"`
	Location      Location `json:"location"`
	ContainerName string   `json:"containerName,omitempty"`
}

// documentSymbols is the outline of the document: a module's declarations,
// interface then internal section, or the bindings of a program's top-level
// lets; a type with its constructors, a binding with the let bindings written
// inside it. While the text does not parse, the last version that did.
func (s *Server) documentSymbols(path string) []DocumentSymbol {
	a := s.units[path]
	if a == nil || a.unit == nil || a.unit.Root() == nil || a.unit.File == nil {
		a = s.good[path]
	}
	if a == nil || a.unit == nil || a.unit.Root() == nil || a.unit.File == nil {
		return []DocumentSymbol{}
	}
	var out []DocumentSymbol
	if m := a.unit.Module; m != nil {
		out = append(a.declSymbols(&m.Decls), a.declSymbols(&m.Internal)...)
	} else if p := a.unit.Program; p != nil {
		out = a.nestedSymbols(p.Body)
	}
	if out == nil {
		return []DocumentSymbol{}
	}
	return out
}

// declSymbols are the symbols of a declaration list, in source order.
func (a *analysis) declSymbols(d *syntax.Decls) []DocumentSymbol {
	var out []DocumentSymbol
	for _, t := range d.Types {
		kind := symbolEnum
		if len(t.Ctors) == 1 {
			kind = symbolStruct
		}
		sym := a.symbol(t, t.Name.Pos, t.Name.Value, kind, "")
		for _, ctor := range t.Ctors {
			detail := ""
			if c := a.unit.Checker; c != nil {
				if s := c.CtorScheme(ctor); !types.IsError(s) {
					detail = types.SchemeString(s)
				}
			}
			sym.Children = append(sym.Children, a.symbol(ctor, ctor.Name.Pos, ctor.Name.Value, symbolEnumMember, detail))
		}
		out = append(out, sym)
	}
	for _, al := range d.Aliases {
		out = append(out, a.symbol(al, al.Name.Pos, al.Name.Value, symbolClass, ""))
	}
	for _, b := range d.Bindings {
		kind := symbolVariable
		if _, ok := b.Expression.(*syntax.Lambda); ok {
			kind = symbolFunction
		}
		detail := ""
		if c := a.unit.Checker; c != nil {
			if s := c.SchemeOf(b); !types.IsError(s) {
				detail = types.SchemeString(s)
				if types.IsFunction(s) {
					kind = symbolFunction
				}
			}
		}
		sym := a.symbol(b, b.Name.Pos, b.Name.Value, kind, detail)
		if sig := a.unit.Resolution; sig != nil && sig.Sigs[b] != nil {
			// The signature is part of the declaration.
			if sp := syntax.NodePos(sig.Sigs[b]); sp.File == a.unit.File && sp.Start < b.Name.Pos.Start {
				end := syntax.NodePos(b)
				sym.Range = span(a.text, sp.Start, end.Start+end.Length-sp.Start)
			}
		}
		sym.Children = a.nestedSymbols(b.Expression)
		out = append(out, sym)
	}
	sort.SliceStable(out, func(i, j int) bool {
		x, y := out[i].SelectionRange.Start, out[j].SelectionRange.Start
		return x.Line < y.Line || x.Line == y.Line && x.Character < y.Character
	})
	return out
}

// nestedSymbols are the symbols of the lets in e that are not inside a
// binding of another let in e: the next level of the outline.
func (a *analysis) nestedSymbols(e syntax.Node) []DocumentSymbol {
	if e == nil {
		return nil
	}
	var lets []*syntax.Let
	syntax.Traverse(e, func(n syntax.Node) {
		if l, ok := n.(*syntax.Let); ok {
			lets = append(lets, l)
		}
	}, nil)
	inside := func(inner, outer source.SourcePos) bool {
		return outer.Start <= inner.Start && inner.Start+inner.Length <= outer.Start+outer.Length
	}
	var out []DocumentSymbol
	for _, l := range lets {
		pos := syntax.NodePos(l)
		nested := false
		for _, other := range lets {
			for _, b := range other.Bindings {
				if other != l && inside(pos, syntax.NodePos(b)) {
					nested = true
				}
			}
		}
		if !nested {
			out = append(out, a.declSymbols(&l.Decls)...)
		}
	}
	return out
}

func (a *analysis) symbol(n syntax.Node, name source.SourcePos, label string, kind int, detail string) DocumentSymbol {
	full := syntax.NodePos(n)
	if full.File != a.unit.File || full.Start > name.Start {
		full = name
	}
	return DocumentSymbol{Name: label, Detail: detail, Kind: kind,
		Range:          span(a.text, full.Start, full.Length),
		SelectionRange: span(a.text, name.Start, name.Length)}
}

// workspaceSymbols are the top-level declarations (and constructors) of every
// file of the workspace whose name contains the query's letters in order,
// ignoring case.
func (s *Server) workspaceSymbols(query string) []SymbolInformation {
	out := []SymbolInformation{}
	files := s.workspace("")
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		a := files[p]
		if a.unit == nil || a.unit.Root() == nil || a.unit.File == nil {
			continue
		}
		container := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
		uri := pathToURI(p)
		var add func(syms []DocumentSymbol, depth int)
		add = func(syms []DocumentSymbol, depth int) {
			for _, sym := range syms {
				if fuzzy(query, sym.Name) {
					out = append(out, SymbolInformation{Name: sym.Name, Kind: sym.Kind, ContainerName: container,
						Location: Location{URI: uri, Range: sym.SelectionRange}})
				}
				if sym.Kind == symbolEnum || sym.Kind == symbolStruct {
					add(sym.Children, depth+1) // constructors
				}
			}
		}
		if m := a.unit.Module; m != nil {
			add(append(a.declSymbols(&m.Decls), a.declSymbols(&m.Internal)...), 0)
		} else if prog := a.unit.Program; prog != nil {
			add(a.nestedSymbols(prog.Body), 0)
		}
	}
	return out
}

// fuzzy reports whether name contains the letters of query in order,
// ignoring case.
func fuzzy(query, name string) bool {
	q := []rune(strings.ToLower(query))
	i := 0
	for _, r := range strings.ToLower(name) {
		if i < len(q) && unicode.ToLower(r) == q[i] {
			i++
		}
	}
	return i == len(q)
}
