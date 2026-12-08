package lsp

import (
	"strings"

	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
	"github.com/Castux/thunky/v2/internal/types"
)

// codeActions offers the fixes that apply in range r:
//
//   - add the inferred signature of a binding that has none;
//   - qualify an ambiguous use with one of the candidates that fit;
//   - remove an unused import;
//   - add or remove the `!` of a local binding whose mark is wrong, with its
//     uses (a module binding's uses may be in other files, so it is left to
//     the author);
//   - add the cases a match misses (cases.go);
//   - unnest an application chain into a pipe chain (unnest.go);
//   - rewrite the innermost lambda point-free (pointfree.go).
func (s *Server) codeActions(a *analysis, path, uri string, r Range) []CodeAction {
	actions := []CodeAction{}
	u := a.unit
	if u == nil || u.File == nil || u.Checker == nil {
		return actions
	}
	from, to := offset(a.text, r.Start), offset(a.text, r.End)
	touches := func(pos source.SourcePos) bool {
		return pos.File == u.File && pos.Start <= to && from <= pos.Start+pos.Length
	}
	edit := func(edits ...TextEdit) *WorkspaceEdit {
		return &WorkspaceEdit{Changes: map[string][]TextEdit{uri: edits}}
	}
	replace := func(pos source.SourcePos, text string) TextEdit {
		return TextEdit{Range: span(a.text, pos.Start, pos.Length), NewText: text}
	}

	// Qualify an ambiguous use. Only a module the file imports itself, or
	// builtin, can qualify a name.
	imported := map[string]bool{syntax.BuiltinModule: true}
	for _, imp := range u.Imports() {
		imported[imp.Value] = true
	}
	for _, amb := range u.Checker.Ambiguities {
		if !touches(amb.Pos) {
			continue
		}
		for _, label := range amb.Labels {
			if mod, _, _ := strings.Cut(label, "."); imported[mod] {
				actions = append(actions, CodeAction{Title: "Use " + label, Kind: "quickfix",
					Edit: edit(replace(amb.Pos, label))})
			}
		}
	}

	// Remove an unused import.
	imports := u.Imports()
	for i, imp := range imports {
		if !touches(imp.Pos) || !isUnused(u.Checker, imp) {
			continue
		}
		var cut source.SourcePos
		switch {
		case len(imports) == 1:
			cut = importClause(u.File.Text, imp)
		case i < len(imports)-1:
			cut = source.SourcePos{Start: imp.Pos.Start, Length: imports[i+1].Pos.Start - imp.Pos.Start}
		default:
			prev := imports[i-1].Pos
			cut = source.SourcePos{Start: prev.Start + prev.Length, Length: imp.Pos.Start + imp.Pos.Length - (prev.Start + prev.Length)}
		}
		actions = append(actions, CodeAction{Title: "Remove unused import " + imp.Value, Kind: "quickfix",
			IsPreferred: true, Edit: edit(TextEdit{Range: span(a.text, cut.Start, cut.Length)})})
	}

	// Fix a `!` mark, renaming the binding and its uses in this file.
	for _, mark := range u.Checker.Marks {
		b := mark.Binding
		if !touches(b.Name.Pos) || u.Resolution.ModuleOf[b] != nil {
			continue
		}
		name := b.Name.Value
		newName := name + "!"
		if !mark.Partial {
			newName = strings.TrimSuffix(name, "!")
		}
		var edits []TextEdit
		for _, pos := range a.occurrences(b) {
			edits = append(edits, replace(pos, newName))
		}
		actions = append(actions, CodeAction{Title: "Rename " + name + " to " + newName, Kind: "quickfix",
			IsPreferred: true, Edit: edit(edits...)})
	}

	// Add the cases a match misses.
	actions = append(actions, s.missingCasesActions(a, path, uri, from, to)...)

	// Unnest an application chain into a pipe chain.
	actions = append(actions, s.unnestActions(a, path, uri, from, to)...)

	// Rewrite a lambda point-free.
	actions = append(actions, s.pointfreeActions(a, path, uri, from, to)...)

	// Add the inferred signature.
	for _, bt := range u.Checker.Bindings {
		b := bt.Binding
		if !touches(b.Name.Pos) || u.Resolution.Sigs[b] != nil || types.IsError(bt.Scheme) {
			continue
		}
		sig := b.Name.Value + " : " + types.SchemeString(bt.Scheme)
		text := u.File.Text
		lineStart := strings.LastIndex(text[:b.Name.Pos.Start], "\n") + 1
		indent := text[lineStart:b.Name.Pos.Start]
		var insert TextEdit
		if strings.TrimSpace(indent) == "" {
			// The binding starts its line: the signature goes on a line of its own.
			insert = TextEdit{Range: span(a.text, lineStart, 0), NewText: indent + sig + ",\n"}
		} else {
			insert = TextEdit{Range: span(a.text, b.Name.Pos.Start, 0), NewText: sig + ", "}
		}
		actions = append(actions, CodeAction{Title: "Add signature: " + sig, Kind: "refactor",
			Edit: edit(insert)})
	}
	return actions
}

func isUnused(c *types.Checker, imp *syntax.Name) bool {
	for _, n := range c.Unused {
		if n == imp {
			return true
		}
	}
	return false
}

// importClause is the span of a one-module import clause, `import m in`, with
// the whitespace that follows it.
func importClause(text string, imp *syntax.Name) source.SourcePos {
	start := strings.LastIndex(text[:imp.Pos.Start], "import")
	end := imp.Pos.Start + imp.Pos.Length
	if i := strings.Index(text[end:], "in"); i >= 0 {
		end += i + len("in")
	}
	for end < len(text) && strings.ContainsRune(" \t\r\n", rune(text[end])) {
		end++
	}
	return source.SourcePos{Start: start, Length: end - start}
}

// occurrences are the positions of a binding's name in the document: where it
// is defined, its signature, and every use resolved to it.
func (a *analysis) occurrences(b *syntax.Binding) []source.SourcePos {
	u := a.unit
	list := []source.SourcePos{b.Name.Pos}
	if sig := u.Resolution.Sigs[b]; sig != nil {
		list = append(list, sig.Name.Pos)
	}
	syntax.Traverse(u.Root(), func(n syntax.Node) {
		if x, ok := n.(*syntax.Name); ok && x.Pos.File == u.File {
			if fact, ok := u.Resolution.Uses[x]; ok && fact.Def == syntax.Node(b) && x != b.Name {
				list = append(list, x.Pos)
			}
		}
	}, nil)
	return list
}
