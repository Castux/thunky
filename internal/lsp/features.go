package lsp

import (
	"sort"
	"strings"

	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
	"github.com/Castux/thunky/v2/internal/types"
)

// A target is what the cursor is on: a name, with what it denotes.
type target struct {
	pos   source.SourcePos // the name in the document
	name  string           // as written
	def   source.SourcePos // its declaration, if known
	sig   string           // "name : Type", or a type's declaration
	notes []string         // markdown paragraphs: documentation, candidates
}

// targetAt finds what the name at byte offset off in the document denotes.
func (a *analysis) targetAt(off int) *target {
	u := a.unit
	if u == nil || u.File == nil || u.Resolution == nil || u.Root() == nil {
		return nil
	}
	res := u.Resolution
	within := func(pos source.SourcePos) bool {
		return pos.File == u.File && off >= pos.Start && off <= pos.Start+pos.Length
	}

	// Declared names that the tree walk does not visit on their own: types,
	// aliases and constructors.
	var best *target
	consider := func(t *target) {
		if best == nil || t.pos.Length < best.pos.Length {
			best = t
		}
	}
	syntax.Traverse(u.Root(), func(n syntax.Node) {
		switch d := n.(type) {
		case *syntax.TypeDecl:
			if within(d.Name.Pos) {
				consider(&target{pos: d.Name.Pos, name: d.Name.Value, def: d.Name.Pos, sig: declText(d)})
			}
			for _, ctor := range d.Ctors {
				if within(ctor.Name.Pos) {
					consider(a.ctorTarget(ctor, ctor.Name.Pos))
				}
			}
		case *syntax.AliasDecl:
			if within(d.Name.Pos) {
				consider(&target{pos: d.Name.Pos, name: d.Name.Value, def: d.Name.Pos, sig: declText(d)})
			}
		}
	}, nil)

	imports := map[*syntax.Name]bool{}
	for _, imp := range u.Imports() {
		imports[imp] = true
	}
	bindingOf := map[*syntax.Name]*syntax.Binding{}
	syntax.Traverse(u.Root(), func(n syntax.Node) {
		switch d := n.(type) {
		case *syntax.Binding:
			bindingOf[d.Name] = d
		case *syntax.Let:
			for _, b := range d.Bindings {
				bindingOf[b.Name] = b
			}
		}
	}, nil)
	for b, sig := range res.Sigs {
		bindingOf[sig.Name] = b
	}

	syntax.Traverse(u.Root(), func(n syntax.Node) {
		switch x := n.(type) {
		case *syntax.Name:
			if !within(x.Pos) {
				return
			}
			switch {
			case imports[x]:
				if m := u.Modules[x.Value]; m != nil && m.Start.File != nil {
					consider(&target{pos: x.Pos, name: x.Value, def: source.SourcePos{File: m.Start.File},
						sig: "module " + x.Value})
				}
			case bindingOf[x] != nil:
				consider(a.bindingTarget(bindingOf[x], x.Pos))
			default:
				if t := a.useTarget(x, x.Pos); t != nil {
					consider(t)
				}
			}
		case *syntax.QualifiedName:
			pos := syntax.NodePos(x)
			if !within(pos) {
				return
			}
			if n, ok := res.BuiltinQuals[x]; ok {
				consider(a.builtinTarget(n.Value, pos))
			} else if b := res.Quals[x]; b != nil {
				consider(a.bindingTarget(b, pos))
			}
		case *syntax.ConRef:
			pos := syntax.NodePos(x)
			if !within(pos) || !strings.HasSuffix(u.File.Text[pos.Start:pos.Start+pos.Length], x.Value) {
				return // a list or string pattern's implicit constructors
			}
			if ctor := res.Cons[x]; ctor != nil {
				consider(a.ctorTarget(ctor, pos))
			}
		case *syntax.TName:
			pos := syntax.NodePos(x)
			if !within(pos) {
				return
			}
			switch d := res.Types[x].(type) {
			case *syntax.TypeDecl:
				if d == syntax.NumberType {
					consider(&target{pos: pos, name: "Number", sig: "Number", notes: []string{"The primitive type: IEEE 754 binary64."}})
				} else {
					consider(&target{pos: pos, name: d.Name.Value, def: d.Name.Pos, sig: declText(d), notes: docComment(d.Name.Pos)})
				}
			case *syntax.AliasDecl:
				consider(&target{pos: pos, name: d.Name.Value, def: d.Name.Pos, sig: declText(d), notes: docComment(d.Name.Pos)})
			}
		}
	}, nil)
	return best
}

// useTarget is what a use of a name denotes: a binding, a pattern variable,
// a builtin, or (unresolved) several candidates.
func (a *analysis) useTarget(x *syntax.Name, pos source.SourcePos) *target {
	res, c := a.unit.Resolution, a.unit.Checker
	if fact, ok := res.Uses[x]; ok {
		switch {
		case fact.Kind == syntax.ResolveBuiltin:
			return a.builtinTarget(x.Value, pos)
		case fact.Def == syntax.Node(x): // a pattern variable, where it is bound
			return a.schemeTarget(x.Value, pos, x.Pos, c.SchemeOf(x))
		}
		switch d := fact.Def.(type) {
		case *syntax.Binding:
			return a.bindingTarget(d, pos)
		case *syntax.Name:
			return a.schemeTarget(x.Value, pos, d.Pos, c.SchemeOf(d))
		}
		return nil
	}
	if c != nil && c.SchemeOf(x) != nil { // a pattern variable, where it is bound
		return a.schemeTarget(x.Value, pos, x.Pos, c.SchemeOf(x))
	}
	if facts, ok := res.Overloads[x]; ok {
		t := &target{pos: pos, name: x.Value}
		var lines []string
		for _, f := range facts {
			label := syntax.BuiltinModule + "." + x.Value
			var s *types.Scheme
			if f.Kind == syntax.ResolveBuiltin {
				if c != nil {
					s = c.BuiltinScheme(x.Value)
				}
			} else if b, ok := f.Def.(*syntax.Binding); ok {
				label = f.Module.Name + "." + x.Value
				if c != nil {
					s = c.SchemeOf(b)
				}
			}
			if !types.IsError(s) {
				label += " : " + types.SchemeString(s)
			}
			lines = append(lines, label)
		}
		t.sig = strings.Join(lines, "\n")
		t.notes = []string{"Overloaded: resolved by type."}
		return t
	}
	return nil
}

func (a *analysis) bindingTarget(b *syntax.Binding, pos source.SourcePos) *target {
	t := &target{pos: pos, name: b.Name.Value, def: b.Name.Pos}
	if c := a.unit.Checker; c != nil {
		if s := c.SchemeOf(b); !types.IsError(s) {
			t.sig = b.Name.Value + " : " + types.SchemeString(s)
		}
	}
	first := b.Name.Pos
	if sig := a.unit.Resolution.Sigs[b]; sig != nil && sig.Name.Pos.File == first.File && sig.Name.Pos.Start < first.Start {
		first = sig.Name.Pos
	}
	t.notes = docComment(first)
	if m := a.unit.Resolution.ModuleOf[b]; m != nil && m != a.unit.Module {
		t.notes = append([]string{"Module `" + m.Name + "`."}, t.notes...)
	}
	return t
}

func (a *analysis) schemeTarget(name string, pos, def source.SourcePos, s *types.Scheme) *target {
	t := &target{pos: pos, name: name, def: def}
	if !types.IsError(s) {
		t.sig = name + " : " + types.SchemeString(s)
	}
	return t
}

func (a *analysis) builtinTarget(name string, pos source.SourcePos) *target {
	t := &target{pos: pos, name: name, notes: []string{"Builtin."}}
	if sig := a.unit.Resolution.Builtins[name]; sig != nil {
		t.def = sig.Name.Pos
		t.notes = append(t.notes, docComment(sig.Name.Pos)...)
		t.notes = append(t.notes, trailingComment(sig.Name.Pos)...)
	}
	if c := a.unit.Checker; c != nil {
		if s := c.BuiltinScheme(name); s != nil {
			t.sig = name + " : " + types.SchemeString(s)
		}
	}
	return t
}

func (a *analysis) ctorTarget(ctor *syntax.Ctor, pos source.SourcePos) *target {
	t := &target{pos: pos, name: ctor.Name.Value, def: ctor.Name.Pos,
		notes: []string{"Constructor of `" + ctor.Type.Name.Value + "`."}}
	if c := a.unit.Checker; c != nil {
		if s := c.CtorScheme(ctor); !types.IsError(s) {
			t.sig = ctor.Name.Value + " : " + types.SchemeString(s)
		}
	}
	return t
}

// declText is a type or alias declaration as written.
func declText(n syntax.Node) string {
	pos := syntax.NodePos(n)
	return pos.File.Text[pos.Start : pos.Start+pos.Length]
}

// docComment is the block of `--` comment lines right above the line of pos.
func docComment(pos source.SourcePos) []string {
	if pos.File == nil {
		return nil
	}
	text := pos.File.Text
	lineStart := strings.LastIndex(text[:pos.Start], "\n") + 1
	var lines []string
	end := lineStart
	for end > 0 {
		start := strings.LastIndex(text[:end-1], "\n") + 1
		line := strings.TrimSpace(text[start : end-1])
		if !strings.HasPrefix(line, "--") {
			break
		}
		lines = append([]string{strings.TrimSpace(strings.TrimPrefix(line, "--"))}, lines...)
		end = start
	}
	if len(lines) == 0 {
		return nil
	}
	return []string{strings.Join(lines, "\n")}
}

// trailingComment is the `--` comment at the end of pos's line, and those on
// the lines below that hold nothing else (the builtin module's style).
func trailingComment(pos source.SourcePos) []string {
	text := pos.File.Text
	var parts []string
	rest := text[pos.Start:]
	for first := true; ; first = false {
		nl := strings.IndexByte(rest, '\n')
		line := rest
		if nl >= 0 {
			line = rest[:nl]
		}
		i := strings.Index(line, "--")
		if i < 0 || (!first && strings.TrimSpace(line[:i]) != "") {
			break
		}
		parts = append(parts, strings.TrimSpace(line[i+2:]))
		if nl < 0 {
			break
		}
		rest = rest[nl+1:]
	}
	if len(parts) == 0 {
		return nil
	}
	return []string{strings.Join(parts, " ")}
}

// --- hover and definition ---

func (s *Server) hover(a *analysis, path string, p Position) *Hover {
	t := a.targetAt(offset(a.text, p))
	if t == nil || (t.sig == "" && len(t.notes) == 0) {
		return nil
	}
	var parts []string
	if t.sig != "" {
		parts = append(parts, "```thunky\n"+t.sig+"\n```")
	}
	parts = append(parts, t.notes...)
	r := span(a.text, t.pos.Start, t.pos.Length)
	return &Hover{Contents: MarkupContent{Kind: "markdown", Value: strings.Join(parts, "\n\n")}, Range: &r}
}

func (s *Server) definition(a *analysis, path string, p Position) []Location {
	t := a.targetAt(offset(a.text, p))
	if t == nil || t.def.File == nil || !isPath(t.def.File.Path) {
		return []Location{}
	}
	return []Location{location(t.def)}
}

// --- inlay hints ---

// inlayHints shows the type of every binding without a signature, after its
// name.
func (s *Server) inlayHints(a *analysis, path string, r Range) []InlayHint {
	hints := []InlayHint{}
	u := a.unit
	if u == nil || u.Checker == nil || u.File == nil {
		return hints
	}
	from, to := offset(a.text, r.Start), offset(a.text, r.End)
	for _, bt := range u.Checker.Bindings {
		b := bt.Binding
		if b.Name.Pos.File != u.File || u.Resolution.Sigs[b] != nil || types.IsError(bt.Scheme) {
			continue
		}
		end := b.Name.Pos.Start + b.Name.Pos.Length
		if end < from || end > to {
			continue
		}
		hints = append(hints, InlayHint{Position: position(a.text, end),
			Label: ": " + types.SchemeString(bt.Scheme), Kind: 1, PaddingLeft: true})
	}
	sort.Slice(hints, func(i, j int) bool {
		x, y := hints[i].Position, hints[j].Position
		return x.Line < y.Line || (x.Line == y.Line && x.Character < y.Character)
	})
	return hints
}
