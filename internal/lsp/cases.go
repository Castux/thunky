package lsp

import (
	"strings"

	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
)

// missingCasesBody is the body given to an added case: it type-checks
// whatever the lambda returns, and fails at run time if reached, until the
// author writes the case.
const missingCasesBody = `unreachable "TODO"`

// maxMissingCases bounds the cases added at once (a match on a large type
// may miss many).
const maxMissingCases = 30

// missingCasesActions offers, for the innermost lambda around the range whose
// match is not exhaustive (and not partial), to add a case for each value it
// misses, after its last case. A lambda without braces (`p -> e`) gets them.
// A multi-line lambda gets one case per line, at the last case's indentation;
// a lambda on one line, inline. The action is offered only if the file has
// fewer errors with the cases added: a constructor the file cannot name
// unqualified would not.
func (s *Server) missingCasesActions(a *analysis, path, uri string, from, to int) []CodeAction {
	u := a.unit
	var lam *syntax.Lambda
	var lamPos source.SourcePos
	syntax.Traverse(u.Root(), func(n syntax.Node) {
		l, ok := n.(*syntax.Lambda)
		if !ok || l.Partial {
			return
		}
		pos := syntax.NodePos(l)
		if pos.File != u.File || pos.Start > from || to > pos.Start+pos.Length {
			return
		}
		if lam == nil || pos.Length <= lamPos.Length {
			lam, lamPos = l, pos
		}
	}, nil)
	if lam == nil || len(lam.Cases) == 0 {
		return nil
	}
	missing := u.Checker.MissingCases(lam, maxMissingCases)
	if len(missing) == 0 {
		return nil
	}

	text := a.text
	last := syntax.NodePos(lam.Cases[len(lam.Cases)-1])
	lastEnd := last.Start + last.Length
	braced := strings.HasPrefix(text[lamPos.Start:], "{")
	lamEnd := lamPos.Start + lamPos.Length
	multiLine := braced && strings.Contains(text[lastEnd:lamEnd], "\n")

	var edits []TextEdit
	insert := func(at int, s string) {
		edits = append(edits, TextEdit{Range: span(text, at, 0), NewText: s})
	}
	cases := make([]string, len(missing))
	for i, p := range missing {
		cases[i] = p + " -> " + missingCasesBody
	}
	switch {
	case multiLine:
		// After the last case: its comma; at the end of its line (past a
		// trailing comment): the new cases, each on a line.
		lineStart := strings.LastIndexByte(text[:last.Start], '\n') + 1
		indent := text[lineStart:last.Start]
		if strings.TrimSpace(indent) != "" { // the last case shares its line
			indent = leadingSpace(text[lineStart:])
		}
		lineEnd := lastEnd + strings.IndexByte(text[lastEnd:], '\n')
		added := "\n" + indent + strings.Join(cases, ",\n"+indent)
		if strings.TrimSpace(text[lastEnd:lineEnd]) == "" {
			insert(lastEnd, ","+added)
		} else {
			insert(lastEnd, ",")
			insert(lineEnd, added)
		}
	case braced:
		insert(lastEnd, ", "+strings.Join(cases, ", "))
	default:
		insert(lamPos.Start, "{ ")
		insert(lastEnd, ", "+strings.Join(cases, ", ")+" }")
	}

	if !s.fewerErrors(path, text, edits, a) {
		return nil
	}
	title := "Add missing cases: " + strings.Join(missing, ", ")
	if len(missing) == 1 {
		title = "Add missing case: " + missing[0]
	}
	return []CodeAction{{Title: title, Kind: "quickfix", IsPreferred: true,
		Edit: &WorkspaceEdit{Changes: map[string][]TextEdit{uri: edits}}}}
}

func leadingSpace(line string) string {
	return line[:len(line)-len(strings.TrimLeft(line, " \t"))]
}

// fewerErrors applies edits to text and reports whether the result has fewer
// errors than the analysis a of text.
func (s *Server) fewerErrors(path, text string, edits []TextEdit, a *analysis) bool {
	count := func(diags []Diagnostic) int {
		n := 0
		for _, d := range diags {
			if d.Severity == severityError {
				n++
			}
		}
		return n
	}
	saved := s.docs[path]
	s.docs[path] = applyEdits(text, edits)
	defer func() { s.docs[path] = saved }()
	return count(s.analyze(path).diag) < count(a.diag)
}
