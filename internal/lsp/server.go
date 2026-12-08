// Package lsp is Thunky's language server (`thunky --lsp`): it speaks the
// Language Server Protocol on standard input and output, and gives an editor
// the compiler's diagnostics as the code is typed, the type of a name on hover
// and as inlay hints, completion, signature help, semantic tokens, go to
// definition, references and rename, symbols, and a few fixes (code actions).
//
// Every change re-runs the front end (internal/driver) on each open document:
// it is fast enough on files of the size Thunky programs have, and keeps the
// server free of any incremental state.
package lsp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"

	"github.com/Castux/thunky/v2/internal/driver"
	"github.com/Castux/thunky/v2/internal/source"
	"github.com/Castux/thunky/v2/internal/syntax"
)

// A Server holds the open documents and what the front end made of each.
type Server struct {
	library    fs.FS
	libraryDir string // the embedded library, copied to disk for go to definition
	root       string // the workspace folder, searched for modules after a file's own directory

	out  io.Writer
	logw io.Writer

	docs  map[string]string // path → text, for every open document
	units map[string]*analysis
	good  map[string]*analysis // the last analysis of each document that was resolved, for completion
}

// An analysis is one document taken through the front end.
type analysis struct {
	unit *driver.Unit
	text string
	diag []Diagnostic
}

// Run serves one client until it exits or its input ends. library is the
// embedded standard library (core/<name>.þ); version names the cache
// directory it is copied to.
func Run(in io.Reader, out io.Writer, library fs.FS, version string) error {
	return serve(in, out, library, copyLibrary(library, version, func(format string, args ...any) {
		fmt.Fprintf(os.Stderr, "thunky lsp: "+format+"\n", args...)
	}))
}

// serve is Run with the library's directory on disk given.
func serve(in io.Reader, out io.Writer, library fs.FS, libraryDir string) error {
	s := &Server{
		library:    library,
		libraryDir: libraryDir,
		out:        out,
		logw:       os.Stderr,
		docs:       make(map[string]string),
		units:      make(map[string]*analysis),
		good:       make(map[string]*analysis),
	}
	r := bufio.NewReader(in)
	for {
		m, err := readMessage(r)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if m.Method == "exit" {
			return nil
		}
		s.handle(m)
	}
}

func (s *Server) logf(format string, args ...any) {
	fmt.Fprintf(s.logw, "thunky lsp: "+format+"\n", args...)
}

func (s *Server) send(m *message) {
	if err := writeMessage(s.out, m); err != nil {
		s.logf("write: %v", err)
	}
}

func (s *Server) notify(method string, params any) {
	raw, _ := json.Marshal(params)
	s.send(&message{Method: method, Params: raw})
}

// handle answers a request or acts on a notification. A panic in the compiler
// is logged and answered with an error, rather than ending the session.
func (s *Server) handle(m *message) {
	defer func() {
		if r := recover(); r != nil {
			s.logf("internal error in %s: %v\n%s", m.Method, r, debug.Stack())
			if m.ID != nil {
				s.send(&message{ID: m.ID, Error: &responseError{Code: -32603, Message: fmt.Sprint(r)}})
			}
		}
	}()
	result, err := s.dispatch(m)
	if m.ID == nil {
		return
	}
	if err != nil {
		s.send(&message{ID: m.ID, Error: err})
		return
	}
	if result == nil {
		result = json.RawMessage("null")
	}
	s.send(&message{ID: m.ID, Result: result})
}

func (s *Server) dispatch(m *message) (any, *responseError) {
	switch m.Method {
	case "initialize":
		var p struct {
			RootURI          string `json:"rootUri"`
			WorkspaceFolders []struct {
				URI string `json:"uri"`
			} `json:"workspaceFolders"`
		}
		json.Unmarshal(m.Params, &p)
		if len(p.WorkspaceFolders) > 0 {
			s.root = uriToPath(p.WorkspaceFolders[0].URI)
		} else if p.RootURI != "" {
			s.root = uriToPath(p.RootURI)
		}
		return map[string]any{
			"capabilities": map[string]any{
				"textDocumentSync":          map[string]any{"openClose": true, "change": 1, "save": true},
				"hoverProvider":             true,
				"definitionProvider":        true,
				"inlayHintProvider":         true,
				"completionProvider":        map[string]any{"triggerCharacters": []string{"."}},
				"referencesProvider":        true,
				"documentHighlightProvider": true,
				"renameProvider":            map[string]any{"prepareProvider": true},
				"documentSymbolProvider":    true,
				"semanticTokensProvider": map[string]any{
					"legend": map[string]any{"tokenTypes": semanticTokenTypes, "tokenModifiers": semanticTokenModifiers},
					"full":   true,
				},
				"signatureHelpProvider":   map[string]any{"triggerCharacters": []string{" ", "("}, "retriggerCharacters": []string{","}},
				"workspaceSymbolProvider": true,
				"codeActionProvider":      map[string]any{"codeActionKinds": []string{"quickfix", "refactor", "refactor.rewrite"}},
			},
			"serverInfo": map[string]any{"name": "thunky"},
		}, nil
	case "shutdown":
		return nil, nil
	case "textDocument/didOpen":
		var p struct {
			TextDocument struct {
				URI  string `json:"uri"`
				Text string `json:"text"`
			} `json:"textDocument"`
		}
		json.Unmarshal(m.Params, &p)
		if path := uriToPath(p.TextDocument.URI); path != "" {
			s.docs[path] = p.TextDocument.Text
			s.refresh()
		}
	case "textDocument/didChange":
		var p struct {
			TextDocument   TextDocumentIdentifier `json:"textDocument"`
			ContentChanges []struct {
				Text string `json:"text"`
			} `json:"contentChanges"`
		}
		json.Unmarshal(m.Params, &p)
		if path := uriToPath(p.TextDocument.URI); path != "" && len(p.ContentChanges) > 0 {
			s.docs[path] = p.ContentChanges[len(p.ContentChanges)-1].Text
			s.refresh()
		}
	case "textDocument/didSave":
		s.refresh()
	case "textDocument/didClose":
		var p struct {
			TextDocument TextDocumentIdentifier `json:"textDocument"`
		}
		json.Unmarshal(m.Params, &p)
		if path := uriToPath(p.TextDocument.URI); path != "" {
			delete(s.docs, path)
			delete(s.units, path)
			delete(s.good, path)
			s.notify("textDocument/publishDiagnostics", map[string]any{"uri": p.TextDocument.URI, "diagnostics": []Diagnostic{}})
			s.refresh()
		}
	case "textDocument/hover":
		var p TextDocumentPositionParams
		json.Unmarshal(m.Params, &p)
		if a, path := s.lookup(p.TextDocument.URI); a != nil {
			return s.hover(a, path, p.Position), nil
		}
	case "textDocument/definition":
		var p TextDocumentPositionParams
		json.Unmarshal(m.Params, &p)
		if a, path := s.lookup(p.TextDocument.URI); a != nil {
			return s.definition(a, path, p.Position), nil
		}
	case "textDocument/completion":
		var p TextDocumentPositionParams
		json.Unmarshal(m.Params, &p)
		if path := uriToPath(p.TextDocument.URI); path != "" {
			if _, open := s.docs[path]; open {
				return s.completion(path, p.Position), nil
			}
		}
		return []CompletionItem{}, nil
	case "textDocument/references":
		var p struct {
			TextDocumentPositionParams
			Context struct {
				IncludeDeclaration bool `json:"includeDeclaration"`
			} `json:"context"`
		}
		json.Unmarshal(m.Params, &p)
		if a, path := s.lookup(p.TextDocument.URI); a != nil {
			return s.references(a, path, p.Position, p.Context.IncludeDeclaration), nil
		}
		return []Location{}, nil
	case "textDocument/documentHighlight":
		var p TextDocumentPositionParams
		json.Unmarshal(m.Params, &p)
		if a, _ := s.lookup(p.TextDocument.URI); a != nil {
			return s.highlights(a, p.Position), nil
		}
		return []DocumentHighlight{}, nil
	case "textDocument/prepareRename":
		var p TextDocumentPositionParams
		json.Unmarshal(m.Params, &p)
		if a, path := s.lookup(p.TextDocument.URI); a != nil {
			return s.prepareRename(a, path, p.Position)
		}
	case "textDocument/rename":
		var p struct {
			TextDocumentPositionParams
			NewName string `json:"newName"`
		}
		json.Unmarshal(m.Params, &p)
		if a, path := s.lookup(p.TextDocument.URI); a != nil {
			return s.rename(a, path, p.Position, p.NewName)
		}
	case "textDocument/signatureHelp":
		var p TextDocumentPositionParams
		json.Unmarshal(m.Params, &p)
		if path := uriToPath(p.TextDocument.URI); path != "" {
			if _, open := s.docs[path]; open {
				if h := s.signatureHelp(path, p.Position); h != nil {
					return h, nil
				}
			}
		}
	case "textDocument/semanticTokens/full":
		var p struct {
			TextDocument TextDocumentIdentifier `json:"textDocument"`
		}
		json.Unmarshal(m.Params, &p)
		if path := uriToPath(p.TextDocument.URI); path != "" {
			if _, open := s.docs[path]; open {
				return s.semanticTokens(path), nil
			}
		}
		return map[string]any{"data": []int{}}, nil
	case "textDocument/documentSymbol":
		var p struct {
			TextDocument TextDocumentIdentifier `json:"textDocument"`
		}
		json.Unmarshal(m.Params, &p)
		if path := uriToPath(p.TextDocument.URI); path != "" {
			return s.documentSymbols(path), nil
		}
		return []DocumentSymbol{}, nil
	case "workspace/symbol":
		var p struct {
			Query string `json:"query"`
		}
		json.Unmarshal(m.Params, &p)
		return s.workspaceSymbols(p.Query), nil
	case "textDocument/inlayHint":
		var p struct {
			TextDocument TextDocumentIdentifier `json:"textDocument"`
			Range        Range                  `json:"range"`
		}
		json.Unmarshal(m.Params, &p)
		if a, path := s.lookup(p.TextDocument.URI); a != nil {
			return s.inlayHints(a, path, p.Range), nil
		}
		return []InlayHint{}, nil
	case "textDocument/codeAction":
		var p struct {
			TextDocument TextDocumentIdentifier `json:"textDocument"`
			Range        Range                  `json:"range"`
		}
		json.Unmarshal(m.Params, &p)
		if a, path := s.lookup(p.TextDocument.URI); a != nil {
			return s.codeActions(a, path, p.TextDocument.URI, p.Range), nil
		}
		return []CodeAction{}, nil
	default:
		if m.ID != nil && !strings.HasPrefix(m.Method, "$/") {
			return nil, &responseError{Code: -32601, Message: "method not supported: " + m.Method}
		}
	}
	return nil, nil
}

func (s *Server) lookup(uri string) (*analysis, string) {
	path := uriToPath(uri)
	return s.units[path], path
}

// refresh re-analyzes every open document, since a change to one module can
// change what the others report, and publishes the diagnostics of each.
func (s *Server) refresh() {
	paths := make([]string, 0, len(s.docs))
	for p := range s.docs {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, path := range paths {
		a := s.analyze(path)
		s.units[path] = a
		if u := a.unit; u != nil && u.Root() != nil && u.Checker != nil {
			s.good[path] = a
		}
		s.notify("textDocument/publishDiagnostics", map[string]any{"uri": pathToURI(path), "diagnostics": a.diag})
	}
}

// loader searches a file's own directory, then the workspace folder, then the
// library, reading open documents from the editor rather than from disk.
func (s *Server) loader(path string) *driver.Loader {
	dirs := []string{filepath.Dir(path)}
	if s.root != "" && s.root != dirs[0] {
		dirs = append(dirs, s.root)
	}
	return &driver.Loader{
		Dirs:       dirs,
		Library:    s.library,
		LibraryDir: s.libraryDir,
		Overlay: func(p string) (string, bool) {
			text, ok := s.docs[filepath.Clean(p)]
			return text, ok
		},
	}
}

func (s *Server) analyze(path string) (a *analysis) {
	a = &analysis{text: s.docs[path], diag: []Diagnostic{}}
	defer func() {
		if r := recover(); r != nil {
			s.logf("internal error checking %s: %v\n%s", path, r, debug.Stack())
		}
	}()
	var unit *driver.Unit
	found := source.Capture(func() { unit = s.loader(path).Analyze(path) })
	a.unit = unit
	for _, d := range found {
		if diag, ok := a.convert(d, path); ok {
			a.diag = append(a.diag, diag)
		}
	}
	return a
}

// convert turns a compiler diagnostic into one for the document at path. A
// diagnostic in another file (an imported module's) is shown on the import
// that leads to that file; one in the synthetic program that checks a module
// on its own is dropped.
func (a *analysis) convert(d source.Diagnostic, path string) (Diagnostic, bool) {
	out := Diagnostic{Severity: severityError, Source: "thunky",
		Message: strings.TrimPrefix(d.Message, "warning: ")}
	switch d.Severity {
	case source.SeverityWarning:
		out.Severity = severityWarning
	case source.SeverityInfo:
		out.Severity = severityInfo
	}
	for _, n := range d.Notes {
		if n.Pos.File != nil && isPath(n.Pos.File.Path) {
			out.RelatedInformation = append(out.RelatedInformation, DiagnosticRelatedInformation{
				Location: location(n.Pos), Message: n.Message})
		}
	}
	switch {
	case d.Pos.File == nil:
		// Not located: shown at the top of the document.
	case samePath(d.Pos.File.Path, path):
		out.Range = span(a.text, d.Pos.Start, d.Pos.Length)
	case !isPath(d.Pos.File.Path):
		return out, false
	default:
		imp := a.importLeadingTo(d)
		if imp == nil {
			return out, false
		}
		out.Range = span(a.text, imp.Pos.Start, imp.Pos.Length)
		out.Message = "in " + d.Pos.File.Path + ": " + out.Message
		out.RelatedInformation = append([]DiagnosticRelatedInformation{{
			Location: location(d.Pos), Message: out.Message}}, out.RelatedInformation...)
	}
	return out, true
}

// importLeadingTo finds the entry of the document's import clause through
// which the file of d is loaded.
func (a *analysis) importLeadingTo(d source.Diagnostic) *syntax.Name {
	u := a.unit
	if u == nil || u.File == nil {
		return nil
	}
	for _, n := range d.Notes { // "imported here", when the document imports it itself
		if n.Pos.File == u.File {
			for _, imp := range u.Imports() {
				if imp.Pos.Start == n.Pos.Start {
					return imp
				}
			}
		}
	}
	target := ""
	for name, m := range u.Modules {
		if m.Start.File != nil && m.Start.File.Path == d.Pos.File.Path {
			target = name
		}
	}
	for _, imp := range u.Imports() {
		if reaches(u.Modules, imp.Value, target, map[string]bool{}) {
			return imp
		}
	}
	return nil
}

func reaches(modules map[string]*syntax.Module, from, target string, seen map[string]bool) bool {
	if from == target {
		return true
	}
	if seen[from] || modules[from] == nil {
		return false
	}
	seen[from] = true
	for _, imp := range modules[from].Imports {
		if reaches(modules, imp.Value, target, seen) {
			return true
		}
	}
	return false
}

// isPath tells a real file from the synthetic program's "<check …>".
func isPath(p string) bool { return !strings.HasPrefix(p, "<") }

func samePath(a, b string) bool {
	return filepath.Clean(filepath.FromSlash(a)) == filepath.Clean(b)
}

func location(pos source.SourcePos) Location {
	return Location{URI: pathToURI(pos.File.Path), Range: span(pos.File.Text, pos.Start, pos.Length)}
}

// copyLibrary writes the embedded library to the user's cache directory, so
// that go to definition can open a library module, and returns that directory
// (or "" if it cannot be written).
func copyLibrary(library fs.FS, version string, logf func(string, ...any)) string {
	cache, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	dir := filepath.Join(cache, "thunky", strings.ReplaceAll(version, string(filepath.Separator), "_"), "core")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		logf("cannot create %s: %v", dir, err)
		return ""
	}
	entries, err := fs.ReadDir(library, "core")
	if err != nil {
		return ""
	}
	for _, e := range entries {
		text, err := fs.ReadFile(library, "core/"+e.Name())
		if err != nil {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if old, err := os.ReadFile(path); err == nil && string(old) == string(text) {
			continue
		}
		if err := os.WriteFile(path, text, 0o644); err != nil {
			logf("cannot write %s: %v", path, err)
			return ""
		}
	}
	return dir
}
