package lsp

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
	"github.com/Castux/thunky/v2/internal/types"
)

// Completion kinds (LSP CompletionItemKind).
const (
	kindFunction    = 3
	kindConstructor = 4
	kindVariable    = 6
	kindClass       = 7
	kindModule      = 9
	kindKeyword     = 14
)

type CompletionItem struct {
	Label         string         `json:"label"`
	Kind          int            `json:"kind,omitempty"`
	Detail        string         `json:"detail,omitempty"`
	Documentation *MarkupContent `json:"documentation,omitempty"`
	SortText      string         `json:"sortText,omitempty"`
	TextEdit      *TextEdit      `json:"textEdit,omitempty"`
}

// completion lists what can be written at p: after `m.`, the public names of
// module m; in the import clause, the modules that can be imported;
// elsewhere, the names in scope there, the import's and the builtin module's,
// and the keywords. The client filters them by what is typed.
//
// While a name is being typed the document often does not parse, or names
// something undefined; the names then come from the last analysis of it that
// was type-checked (s.good), whose positions are those of a slightly older
// text: close enough to find the enclosing lets and lambda cases.
func (s *Server) completion(path string, p Position) []CompletionItem {
	text := s.docs[path]
	off := offset(text, p)
	start := off
	for start > 0 && isNameByte(text[start-1]) {
		start--
	}
	replace := TextEdit{Range: Range{Start: position(text, start), End: p}}
	if inCommentOrString(text, off) {
		return []CompletionItem{}
	}
	if inImportClause(text[:start]) {
		return s.importableModules(path, replace)
	}

	// The current analysis if it was type-checked, else the last one that was
	// (its types are worth more than exact positions), else the current one
	// if it parsed.
	a := s.units[path]
	if a == nil || a.unit == nil || a.unit.Checker == nil {
		if g := s.good[path]; g != nil {
			a = g
		}
	}
	if a == nil || a.unit == nil || a.unit.Root() == nil {
		return keywordItems(replace)
	}
	c := &completer{a: a, types: s.good[path], replace: replace}

	if start > 0 && text[start-1] == '.' {
		q := start - 1
		for q > 0 && isNameByte(text[q-1]) {
			q--
		}
		qualifier := text[q : start-1]
		if m := a.unit.Modules[qualifier]; m != nil && qualifier != "" {
			c.members(m)
		}
		return c.done()
	}

	c.locals(off)
	c.flat()
	c.items = append(c.items, keywordItems(replace)...)
	return c.done()
}

type completer struct {
	a, types *analysis
	replace  TextEdit
	items    []CompletionItem
	shadow   map[string]bool // names of the unit's own scopes, which hide the flat layer's
}

func (c *completer) done() []CompletionItem {
	if c.items == nil {
		return []CompletionItem{}
	}
	return c.items
}

func (c *completer) add(label string, kind int, detail string, doc []string, rank string) {
	edit := c.replace
	edit.NewText = label
	it := CompletionItem{Label: label, Kind: kind, Detail: detail, SortText: rank + label, TextEdit: &edit}
	if len(doc) > 0 {
		it.Documentation = &MarkupContent{Kind: "markdown", Value: strings.Join(doc, "\n\n")}
	}
	c.items = append(c.items, it)
}

// locals adds the names declared by the unit itself and visible at off: the
// module's declarations, and the bindings of every let and the variables of
// every lambda case that encloses off.
func (c *completer) locals(off int) {
	u := c.a.unit
	c.shadow = map[string]bool{}
	local := func(n *syntax.Name, b *syntax.Binding, rank string) {
		if c.shadow[n.Value] {
			return
		}
		c.shadow[n.Value] = true
		var node syntax.Node = n
		if b != nil {
			node = b
		}
		c.add(n.Value, c.kindOf(node, b), c.schemeOf(node, "", n.Value), docOf(c.a, b), rank)
	}
	encloses := func(start, end source.SourcePos) bool {
		return start.File == u.File && start.Start <= off && off <= end.Start+end.Length
	}
	// Innermost scopes first, so that their names are the ones kept.
	var scopes []func()
	syntax.Traverse(u.Root(), func(n syntax.Node) {
		switch x := n.(type) {
		case *syntax.Let:
			if encloses(x.Start, x.End) {
				scopes = append(scopes, func() {
					for _, b := range x.Bindings {
						local(b.Name, b, "0")
					}
					c.declaredTypes(&x.Decls, "0")
				})
			}
		case *syntax.LambdaCase:
			if encloses(x.Start, x.End) {
				scopes = append(scopes, func() {
					for _, v := range patternVariables(x.Pattern) {
						local(v, nil, "0")
					}
				})
			}
		}
	}, nil)
	for i := len(scopes) - 1; i >= 0; i-- {
		scopes[i]()
	}
	if m := u.Module; m != nil {
		for _, b := range m.AllBindings() {
			local(b.Name, b, "1")
		}
		c.declaredTypes(&m.Internal, "1")
		c.declaredTypes(&m.Decls, "1")
	}
}

// declaredTypes adds the types and constructors of a declaration list.
func (c *completer) declaredTypes(d *syntax.Decls, rank string) {
	for _, t := range d.Types {
		c.add(t.Name.Value, kindClass, declText(t), docComment(t.Name.Pos), rank)
		for _, ctor := range t.Ctors {
			if !c.shadow[ctor.Name.Value] {
				c.shadow[ctor.Name.Value] = true
				c.add(ctor.Name.Value, kindConstructor, c.ctorScheme(ctor, ""), nil, rank)
			}
		}
	}
	for _, al := range d.Aliases {
		c.add(al.Name.Value, kindClass, declText(al), docComment(al.Name.Pos), rank)
	}
}

// flat adds the flat layer: the imported modules, their public names, and the
// builtin module's, except those the unit's own declarations hide.
func (c *completer) flat() {
	u := c.a.unit
	for _, imp := range u.Imports() {
		c.add(imp.Value, kindModule, "module "+imp.Value, nil, "2")
		if m := u.Modules[imp.Value]; m != nil {
			c.public(m, "2", true)
		}
	}
	if m := u.Modules[syntax.BuiltinModule]; m != nil {
		c.public(m, "3", true)
	}
}

// members adds the public names of m, for `m.`.
func (c *completer) members(m *syntax.Module) {
	c.shadow = map[string]bool{}
	c.public(m, "0", false)
}

func (c *completer) public(m *syntax.Module, rank string, flat bool) {
	for _, b := range m.Bindings {
		if flat && c.shadow[b.Name.Value] {
			continue
		}
		c.add(b.Name.Value, c.kindOf(b, b), c.schemeOf(b, m.Name, b.Name.Value), docOf(c.a, b), rank)
	}
	if m.Name == syntax.BuiltinModule {
		for _, sig := range m.Signatures {
			if flat && c.shadow[sig.Name.Value] {
				continue
			}
			doc := append(docComment(sig.Name.Pos), trailingComment(sig.Name.Pos)...)
			c.add(sig.Name.Value, kindFunction, c.builtinScheme(sig.Name.Value), doc, rank)
		}
	}
	for _, t := range m.Types {
		if flat {
			c.add(t.Name.Value, kindClass, declText(t), docComment(t.Name.Pos), rank)
		}
		for _, ctor := range t.Ctors {
			if flat && c.shadow[ctor.Name.Value] {
				continue
			}
			c.add(ctor.Name.Value, kindConstructor, c.ctorScheme(ctor, m.Name), nil, rank)
		}
	}
	if flat {
		for _, al := range m.Aliases {
			c.add(al.Name.Value, kindClass, declText(al), docComment(al.Name.Pos), rank)
		}
	}
}

// kindOf is Function for a binding or variable of a function type (or, if
// its type is not known, a binding written as a lambda), else Variable.
func (c *completer) kindOf(n syntax.Node, b *syntax.Binding) int {
	if ch := c.a.unit.Checker; ch != nil {
		if s := ch.SchemeOf(n); !types.IsError(s) {
			if types.IsFunction(s) {
				return kindFunction
			}
			return kindVariable
		}
	}
	if b != nil {
		if _, ok := b.Expression.(*syntax.Lambda); ok {
			return kindFunction
		}
	}
	return kindVariable
}

// schemeOf is "module.name : Type" for a binding or a pattern variable, from
// the analysis the names come from if it was type-checked, else from the last
// one that was, looked up by name (module bindings only).
func (c *completer) schemeOf(n syntax.Node, module, name string) string {
	label := name
	if module != "" {
		label = module + "." + name
	}
	if ch := c.a.unit.Checker; ch != nil {
		if s := ch.SchemeOf(n); !types.IsError(s) {
			return label + " : " + types.SchemeString(s)
		}
		return label
	}
	if module != "" && c.types != nil && c.types.unit != nil && c.types.unit.Checker != nil {
		if m := c.types.unit.Modules[module]; m != nil {
			for _, b := range m.Bindings {
				if b.Name.Value == name {
					if s := c.types.unit.Checker.SchemeOf(b); !types.IsError(s) {
						return label + " : " + types.SchemeString(s)
					}
				}
			}
		}
	}
	return label
}

func (c *completer) ctorScheme(ctor *syntax.Ctor, module string) string {
	label := ctor.Name.Value
	if module != "" {
		label = module + "." + label
	}
	if ch := c.a.unit.Checker; ch != nil {
		if s := ch.CtorScheme(ctor); !types.IsError(s) {
			return label + " : " + types.SchemeString(s)
		}
	}
	return label
}

func (c *completer) builtinScheme(name string) string {
	for _, a := range []*analysis{c.a, c.types} {
		if a != nil && a.unit != nil && a.unit.Checker != nil {
			if s := a.unit.Checker.BuiltinScheme(name); s != nil {
				return name + " : " + types.SchemeString(s)
			}
		}
	}
	return name
}

// docOf is the documentation comment of a binding, above its signature if it
// has one.
func docOf(a *analysis, b *syntax.Binding) []string {
	if b == nil {
		return nil
	}
	first := b.Name.Pos
	if res := a.unit.Resolution; res != nil {
		if sig := res.Sigs[b]; sig != nil && sig.Name.Pos.File == first.File && sig.Name.Pos.Start < first.Start {
			first = sig.Name.Pos
		}
	}
	return docComment(first)
}

// patternVariables are the names a pattern binds.
func patternVariables(p syntax.Pattern) []*syntax.Name {
	var out []*syntax.Name
	syntax.Traverse(p, func(n syntax.Node) {
		switch x := n.(type) {
		case *syntax.Name:
			out = append(out, x)
		}
	}, nil)
	return out
}

func keywordItems(replace TextEdit) []CompletionItem {
	var out []CompletionItem
	for _, k := range []string{"alias", "as", "import", "in", "internal", "let", "module", "type"} {
		edit := replace
		edit.NewText = k
		out = append(out, CompletionItem{Label: k, Kind: kindKeyword, SortText: "4" + k, TextEdit: &edit})
	}
	return out
}

// importableModules lists the modules an import clause can name: those of the
// library, and the source files beside the document and in the workspace.
func (s *Server) importableModules(path string, replace TextEdit) []CompletionItem {
	names := map[string]string{}
	if entries, err := fs.ReadDir(s.library, "core"); err == nil {
		for _, e := range entries {
			if name, ok := moduleName(e.Name()); ok && name != syntax.BuiltinModule {
				names[name] = "library module"
			}
		}
	}
	for _, dir := range []string{filepath.Dir(path), s.root} {
		if dir == "" {
			continue
		}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if name, ok := moduleName(e.Name()); ok && filepath.Join(dir, e.Name()) != path {
				names[name] = filepath.Join(dir, e.Name())
			}
		}
	}
	var out []CompletionItem
	for name, from := range names {
		edit := replace
		edit.NewText = name
		out = append(out, CompletionItem{Label: name, Kind: kindModule, Detail: from, TextEdit: &edit})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	if out == nil {
		return []CompletionItem{}
	}
	return out
}

func moduleName(file string) (string, bool) {
	for _, ext := range []string{".þ", ".th"} {
		if strings.HasSuffix(file, ext) {
			name := strings.TrimSuffix(file, ext)
			return name, name != "" && name[0] >= 'a' && name[0] <= 'z'
		}
	}
	return "", false
}

func isNameByte(b byte) bool {
	return b == '_' || b == '!' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// inImportClause reports whether before, the text up to the name being typed,
// ends inside the file's import clause: after a leading `import` and before
// its `in`.
func inImportClause(before string) bool {
	rest := before
	for {
		rest = strings.TrimLeft(rest, " \t\r\n")
		if !strings.HasPrefix(rest, "--") {
			break
		}
		nl := strings.IndexByte(rest, '\n')
		if nl < 0 {
			return false
		}
		rest = rest[nl+1:]
	}
	if !strings.HasPrefix(rest, "import") || len(rest) > 6 && isNameByte(rest[6]) {
		return false
	}
	for _, f := range strings.FieldsFunc(rest[6:], func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\r' || r == '\n' }) {
		if f == "in" {
			return false
		}
	}
	return true
}

// inCommentOrString reports whether off is inside a `--` comment or a string
// literal on its line (strings do not span lines).
func inCommentOrString(text string, off int) bool {
	lineStart := strings.LastIndexByte(text[:off], '\n') + 1
	line := text[lineStart:off]
	var quote byte
	for i := 0; i < len(line); i++ {
		ch := line[i]
		switch {
		case quote != 0:
			if ch == '\\' && quote == '"' {
				i++
			} else if ch == quote {
				quote = 0
			}
		case ch == '"' || ch == '\'':
			quote = ch
		case ch == '-' && i+1 < len(line) && line[i+1] == '-':
			return true
		}
	}
	return quote != 0
}
