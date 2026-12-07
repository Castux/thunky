package lsp

import (
	"strings"

	"github.com/Castux/thunky/v2/internal/pointfree"
	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
)

// combinatorModule is the module of each name a point-free rewrite may emit
// that needs an import (the rest are builtins).
var combinatorModule = map[string]string{
	"id": "core", "const": "core", "flip": "core", "compose": "core", "ap": "core",
	"fork": "core", "on": "core", "fix": "core", "curry": "core", "uncurry": "core",
	"first": "core", "second": "core", "pair": "core", "dup": "core", "applyTo": "core",
	"singleton": "list",
}

// pointfreeActions offers to rewrite the innermost lambda around r in
// point-free form (internal/pointfree), in both styles. An action is offered
// only if the file type-checks before and after, with the imports the rewrite
// needs added, so it never breaks a working file.
func (s *Server) pointfreeActions(a *analysis, path, uri string, from, to int) []CodeAction {
	u := a.unit
	if !u.Checked() || u.Root() == nil {
		return nil
	}
	var lam *syntax.Lambda
	syntax.Traverse(u.Root(), func(n syntax.Node) {
		if l, ok := n.(*syntax.Lambda); ok {
			pos := syntax.NodePos(l)
			if pos.File == u.File && pos.Start <= from && to <= pos.Start+pos.Length &&
				(lam == nil || pos.Length < syntax.NodePos(lam).Length) {
				lam = l
			}
		}
	}, nil)
	if lam == nil {
		return nil
	}
	pos := syntax.NodePos(lam)
	original := a.text[pos.Start : pos.Start+pos.Length]

	var actions []CodeAction
	seen := map[string]bool{}
	for _, style := range []struct {
		style pointfree.Style
		title string
	}{{pointfree.Forward, "Rewrite point-free"}, {pointfree.Math, "Rewrite point-free (<*, <)"}} {
		var out string
		var err error
		source.Capture(func() { out, err = pointfree.Transform("<lambda>", original, pointfree.Options{Style: style.style}) })
		if err != nil || out == original || seen[out] {
			continue
		}
		seen[out] = true
		replacement := out
		if lam.Cases != nil && strings.HasPrefix(original, "{") && strings.ContainsAny(out, " \t\n") {
			replacement = "(" + out + ")" // a braced lambda is an atom: so must its replacement be
		}
		edits := []TextEdit{{Range: span(a.text, pos.Start, pos.Length), NewText: replacement}}
		edits = append(edits, a.importsFor(out)...)
		if !s.stillChecks(path, a.text, edits) {
			continue
		}
		actions = append(actions, CodeAction{Title: style.title + ": " + firstLine(out), Kind: "refactor.rewrite",
			Edit: &WorkspaceEdit{Changes: map[string][]TextEdit{uri: edits}}})
	}
	return actions
}

// importsFor adds to the import clause the modules whose combinators out
// uses and the file does not import.
func (a *analysis) importsFor(out string) []TextEdit {
	u := a.unit
	imported := map[string]bool{}
	for _, imp := range u.Imports() {
		imported[imp.Value] = true
	}
	var missing []string
	tokens := syntax.LexContent("<rewrite>", out)
	for _, t := range tokens {
		if m, ok := combinatorModule[t.Value]; ok && t.Kind == "identifier" && !imported[m] {
			imported[m] = true
			missing = append(missing, m)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	if imps := u.Imports(); len(imps) > 0 {
		last := imps[len(imps)-1].Pos
		return []TextEdit{{Range: span(a.text, last.Start+last.Length, 0), NewText: ", " + strings.Join(missing, ", ")}}
	}
	return []TextEdit{{Range: span(a.text, 0, 0), NewText: "import " + strings.Join(missing, ", ") + " in\n"}}
}

// stillChecks applies edits to text and reports whether the result passes the
// front end without error.
func (s *Server) stillChecks(path, text string, edits []TextEdit) bool {
	edited := applyEdits(text, edits)
	saved := s.docs[path]
	s.docs[path] = edited
	defer func() { s.docs[path] = saved }()
	ok := false
	source.Capture(func() { ok = s.loader(path).Analyze(path).Checked() })
	return ok
}

// applyEdits applies non-overlapping edits, in any order.
func applyEdits(text string, edits []TextEdit) string {
	type cut struct {
		start, end int
		text       string
	}
	cuts := make([]cut, len(edits))
	for i, e := range edits {
		cuts[i] = cut{offset(text, e.Range.Start), offset(text, e.Range.End), e.NewText}
	}
	// Last first, so that earlier offsets stay valid.
	for i := 1; i < len(cuts); i++ {
		for j := i; j > 0 && cuts[j].start > cuts[j-1].start; j-- {
			cuts[j], cuts[j-1] = cuts[j-1], cuts[j]
		}
	}
	for _, c := range cuts {
		text = text[:c.start] + c.text + text[c.end:]
	}
	return text
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + " …"
	}
	return s
}
