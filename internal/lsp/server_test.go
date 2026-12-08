package lsp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// client drives a server over pipes, as an editor would.
type client struct {
	t      *testing.T
	in     io.WriteCloser
	out    *bufio.Reader
	nextID int
	// Notifications received while waiting for a response, by method.
	published map[string][]Diagnostic
}

func start(t *testing.T, root string) *client {
	t.Helper()
	// OS pipes, buffered: the server publishes diagnostics while the client
	// is still writing, as with a real editor.
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	library := os.DirFS(filepath.Join("..", ".."))
	go func() {
		serve(inR, outW, library, t.TempDir())
		outW.Close()
	}()
	c := &client{t: t, in: inW, out: bufio.NewReader(outR), published: map[string][]Diagnostic{}}
	c.request("initialize", map[string]any{"rootUri": pathToURI(root)}, nil)
	t.Cleanup(func() {
		c.notify("exit", nil)
		inW.Close()
	})
	return c
}

func (c *client) notify(method string, params any) {
	raw, _ := json.Marshal(params)
	if err := writeMessage(c.in, &message{Method: method, Params: raw}); err != nil {
		c.t.Fatal(err)
	}
}

// request sends a request and decodes its result into result, recording the
// diagnostics published meanwhile.
func (c *client) request(method string, params, result any) {
	c.t.Helper()
	if err := c.try(method, params, result); err != nil {
		c.t.Fatalf("%s: %s", method, err.Message)
	}
}

// try is request, returning an error response instead of failing the test.
func (c *client) try(method string, params, result any) *responseError {
	c.t.Helper()
	c.nextID++
	id := json.RawMessage([]byte(string(rune('0' + c.nextID%10))))
	raw, _ := json.Marshal(params)
	if err := writeMessage(c.in, &message{ID: &id, Method: method, Params: raw}); err != nil {
		c.t.Fatal(err)
	}
	for {
		var m struct {
			ID     *json.RawMessage `json:"id"`
			Method string           `json:"method"`
			Params json.RawMessage  `json:"params"`
			Result json.RawMessage  `json:"result"`
			Error  *responseError   `json:"error"`
		}
		msg, err := readMessage(c.out)
		if err != nil {
			c.t.Fatal(err)
		}
		body, _ := json.Marshal(msg)
		json.Unmarshal(body, &m)
		if m.Method == "textDocument/publishDiagnostics" {
			var p struct {
				URI         string       `json:"uri"`
				Diagnostics []Diagnostic `json:"diagnostics"`
			}
			json.Unmarshal(m.Params, &p)
			c.published[p.URI] = p.Diagnostics
			continue
		}
		if m.Error != nil {
			return m.Error
		}
		if result != nil {
			raw, _ := json.Marshal(msg.Result)
			if err := json.Unmarshal(raw, result); err != nil {
				c.t.Fatalf("%s: %v in %s", method, err, raw)
			}
		}
		return nil
	}
}

// open opens a document and waits until the server has answered something
// after it, so that its diagnostics have been published.
func (c *client) open(path, text string) {
	c.notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": pathToURI(path), "languageId": "thunky", "version": 1, "text": text}})
	c.request("shutdown", nil, nil) // any request: answered after the notification
}

func (c *client) change(path, text string) {
	c.notify("textDocument/didChange", map[string]any{
		"textDocument":   map[string]any{"uri": pathToURI(path), "version": 2},
		"contentChanges": []map[string]any{{"text": text}}})
	c.request("shutdown", nil, nil)
}

func at(path string, line, char int) map[string]any {
	return map[string]any{"textDocument": map[string]any{"uri": pathToURI(path)},
		"position": map[string]any{"line": line, "character": char}}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDiagnostics(t *testing.T) {
	dir := t.TempDir()
	prog := filepath.Join(dir, "prog.þ")
	c := start(t, dir)

	c.open(prog, "import list in\nlet f = x -> add x \"a\" in\n\tshow (f 1)\n")
	d := c.published[pathToURI(prog)]
	if len(d) != 1 || d[0].Severity != severityError || !strings.Contains(d[0].Message, "type mismatch") {
		t.Fatalf("diagnostics: %+v", d)
	}
	if d[0].Range.Start.Line != 1 {
		t.Errorf("located on line %d", d[0].Range.Start.Line)
	}

	// Fixed, unsaved: the editor's text counts, not the file's.
	c.change(prog, "import list in\nshow 1\n")
	d = c.published[pathToURI(prog)]
	if len(d) != 1 || d[0].Severity != severityWarning || !strings.Contains(d[0].Message, "module list is imported but not used") {
		t.Fatalf("diagnostics after the change: %+v", d)
	}

	// A syntax error: one diagnostic.
	c.change(prog, "show (1\n")
	if d = c.published[pathToURI(prog)]; len(d) != 1 {
		t.Fatalf("syntax error: %+v", d)
	}
}

func TestModuleOnItsOwn(t *testing.T) {
	dir := t.TempDir()
	helper := filepath.Join(dir, "helper.þ")
	prog := filepath.Join(dir, "prog.þ")
	write(t, helper, "module\ntwice = x -> add x x\n")
	c := start(t, dir)

	// A module is checked without a program.
	c.open(helper, "module\nbad = x -> add x \"a\"\n")
	d := c.published[pathToURI(helper)]
	if len(d) != 1 || !strings.Contains(d[0].Message, "type mismatch") {
		t.Fatalf("module diagnostics: %+v", d)
	}

	// A program importing the open (unsaved, broken) module shows its error on
	// the import.
	c.open(prog, "import helper in\nshow (helper.bad 1)\n")
	d = c.published[pathToURI(prog)]
	if len(d) != 1 || !strings.Contains(d[0].Message, "helper.þ") || d[0].Range.Start.Line != 0 || d[0].Range.Start.Character != 7 {
		t.Fatalf("program diagnostics: %+v", d)
	}
}

func TestHoverDefinitionHints(t *testing.T) {
	dir := t.TempDir()
	prog := filepath.Join(dir, "prog.þ")
	c := start(t, dir)
	text := "import list in\nlet\n  -- the double of x\n  twice = x -> add x x,\n  xs = map twice [1; 2],\n  s = \"þþ\", n = length s\nin\n  show [xs, n]\n"
	c.open(prog, text)
	if d := c.published[pathToURI(prog)]; len(d) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", d)
	}

	var h Hover
	c.request("textDocument/hover", at(prog, 4, 8), &h) // map
	if !strings.Contains(h.Contents.Value, "map : (a -> b) -> List a -> List b") {
		t.Errorf("hover on map: %q", h.Contents.Value)
	}
	c.request("textDocument/hover", at(prog, 4, 12), &h) // twice, a use
	if !strings.Contains(h.Contents.Value, "twice : Number -> Number") || !strings.Contains(h.Contents.Value, "the double of x") {
		t.Errorf("hover on twice: %q", h.Contents.Value)
	}
	c.request("textDocument/hover", at(prog, 3, 16), &h) // add, a builtin
	if !strings.Contains(h.Contents.Value, "add : Number -> Number -> Number") {
		t.Errorf("hover on add: %q", h.Contents.Value)
	}
	c.request("textDocument/hover", at(prog, 5, 12), &h) // n, past two-byte characters
	if !strings.Contains(h.Contents.Value, "n : Number") {
		t.Errorf("hover on n: %q", h.Contents.Value)
	}

	var locs []Location
	c.request("textDocument/definition", at(prog, 4, 12), &locs)
	if len(locs) != 1 || locs[0].URI != pathToURI(prog) || locs[0].Range.Start.Line != 3 {
		t.Errorf("definition of twice: %+v", locs)
	}
	c.request("textDocument/definition", at(prog, 4, 8), &locs)
	if len(locs) != 1 || !strings.HasSuffix(locs[0].URI, "/list.%C3%BE") {
		t.Errorf("definition of map: %+v", locs)
	}

	var hints []InlayHint
	c.request("textDocument/inlayHint", map[string]any{"textDocument": map[string]any{"uri": pathToURI(prog)},
		"range": map[string]any{"start": map[string]any{"line": 0, "character": 0}, "end": map[string]any{"line": 9, "character": 0}}}, &hints)
	if len(hints) != 4 || hints[0].Label != ": Number -> Number" || hints[0].Position != (Position{Line: 3, Character: 7}) ||
		hints[3].Label != ": Number" || hints[3].Position != (Position{Line: 5, Character: 13}) {
		t.Errorf("inlay hints: %+v", hints)
	}
}

func actionsAt(c *client, path string, line, char int) []CodeAction {
	var actions []CodeAction
	pos := map[string]any{"line": line, "character": char}
	c.request("textDocument/codeAction", map[string]any{"textDocument": map[string]any{"uri": pathToURI(path)},
		"range": map[string]any{"start": pos, "end": pos}, "context": map[string]any{"diagnostics": []any{}}}, &actions)
	return actions
}

func find(actions []CodeAction, title string) *CodeAction {
	for i := range actions {
		if actions[i].Title == title {
			return &actions[i]
		}
	}
	return nil
}

func TestCodeActions(t *testing.T) {
	dir := t.TempDir()
	prog := filepath.Join(dir, "prog.þ")
	c := start(t, dir)

	// Add a signature; remove an unused import.
	c.open(prog, "import list, math in\nlet\n  twice = x -> add x x\nin\n  show (twice 2)\n")
	a := find(actionsAt(c, prog, 2, 3), "Add signature: twice : Number -> Number")
	if a == nil {
		t.Fatalf("no signature action")
	}
	edit := a.Edit.Changes[pathToURI(prog)][0]
	if edit.NewText != "  twice : Number -> Number,\n" || edit.Range.Start != (Position{Line: 2}) {
		t.Errorf("signature edit: %+v", edit)
	}
	for _, imp := range []struct {
		char  int
		title string
		start Position
		end   Position
	}{
		{8, "Remove unused import list", Position{0, 7}, Position{0, 13}},
		{14, "Remove unused import math", Position{0, 11}, Position{0, 17}},
	} {
		a = find(actionsAt(c, prog, 0, imp.char), imp.title)
		if a == nil {
			t.Fatalf("no action %q", imp.title)
		}
		if e := a.Edit.Changes[pathToURI(prog)][0]; e.Range.Start != imp.start || e.Range.End != imp.end || e.NewText != "" {
			t.Errorf("%s: %+v", imp.title, e)
		}
	}

	// Qualify an ambiguous name.
	c.change(prog, "import list, set in\nlet f = x -> remove 0 x in\n  show 1\n")
	actions := actionsAt(c, prog, 1, 14)
	if find(actions, "Use list.remove") == nil || find(actions, "Use set.remove") == nil {
		t.Fatalf("qualify actions: %+v", actions)
	}

	// Fix a `!` mark, with the binding's uses.
	c.change(prog, "import list in\nlet first = l -> head! l, two = first [2] in\n  show two\n")
	a = find(actionsAt(c, prog, 1, 5), "Rename first to first!")
	if a == nil {
		t.Fatalf("no rename action")
	}
	if edits := a.Edit.Changes[pathToURI(prog)]; len(edits) != 2 || edits[0].NewText != "first!" {
		t.Errorf("rename edits: %+v", edits)
	}
}

func TestPositions(t *testing.T) {
	text := "aþ😀b\nþx"
	for off, want := range map[int]Position{0: {0, 0}, 1: {0, 1}, 3: {0, 2}, 7: {0, 4}, 9: {1, 0}, 11: {1, 1}} {
		if got := position(text, off); got != want {
			t.Errorf("position(%d) = %+v, want %+v", off, got, want)
		}
		if got := offset(text, want); got != off {
			t.Errorf("offset(%+v) = %d, want %d", want, got, off)
		}
	}
}

func TestHoverOtherNames(t *testing.T) {
	dir := t.TempDir()
	prog := filepath.Join(dir, "prog.þ")
	c := start(t, dir)
	// 0: import list, maybe in
	// 1: let
	// 2:   f : List Number -> Maybe Number,
	// 3:   f = l -> list.head l > { None -> Some 0, Some x -> Some x }
	// 4: in show (f [1])
	c.open(prog, "import list, maybe in\nlet\n  f : List Number -> Maybe Number,\n  f = l -> list.head l > { None -> Some 0, Some x -> Some x }\nin show (f [1])\n")
	if d := c.published[pathToURI(prog)]; len(d) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", d)
	}
	for _, tc := range []struct {
		line, char int
		want       string
	}{
		{3, 36, "Some : a -> Maybe a"},            // a constructor
		{2, 22, "type Maybe a = None | Some a"},   // a type name
		{3, 14, "head : List a -> Maybe a"},       // a qualified name
		{2, 2, "f : List Number -> Maybe Number"}, // a signature's name
		{3, 6, "l : List Number"},                 // a pattern variable
		{0, 13, "module maybe"},                   // an import
	} {
		var h Hover
		c.request("textDocument/hover", at(prog, tc.line, tc.char), &h)
		if !strings.Contains(h.Contents.Value, tc.want) {
			t.Errorf("hover at %d:%d: %q, want %q", tc.line, tc.char, h.Contents.Value, tc.want)
		}
	}
	var locs []Location
	c.request("textDocument/definition", at(prog, 0, 13), &locs)
	if len(locs) != 1 || !strings.HasSuffix(locs[0].URI, "/maybe.%C3%BE") {
		t.Errorf("definition of an import: %+v", locs)
	}
}

func TestURIs(t *testing.T) {
	for _, path := range []string{"/home/x/prog.þ", "/a b/c.th"} {
		if got := uriToPath(pathToURI(path)); got != filepath.FromSlash(path) {
			t.Errorf("round trip of %s: %s", path, got)
		}
	}
	if got := pathToURI("/x/prog.þ"); got != "file:///x/prog.%C3%BE" {
		t.Errorf("pathToURI: %s", got)
	}
	if got := filepath.ToSlash(uriToPath("file:///C:/dir/prog.th")); got != "C:/dir/prog.th" {
		t.Errorf("drive path: %s", got)
	}
}

func TestPointfreeAction(t *testing.T) {
	dir := t.TempDir()
	prog := filepath.Join(dir, "prog.þ")
	c := start(t, dir)

	// 0: import list in
	// 1: show (map (x -> mul 2 (add 1 x)) [1; 2])
	c.open(prog, "import list in\nshow (map (x -> mul 2 (add 1 x)) [1; 2])\n")
	actions := actionsAt(c, prog, 1, 20)
	a := find(actions, "Rewrite point-free: add 1 *> mul 2")
	if a == nil {
		t.Fatalf("actions: %+v", actions)
	}
	if find(actions, "Rewrite point-free (<*, <): mul 2 <* add 1") == nil {
		t.Errorf("no math-style action: %+v", actions)
	}
	edits := a.Edit.Changes[pathToURI(prog)]
	if len(edits) != 1 || edits[0].NewText != "add 1 *> mul 2" ||
		edits[0].Range != (Range{Position{1, 11}, Position{1, 31}}) {
		t.Errorf("edits: %+v", edits)
	}

	// A braced lambda becomes a parenthesized expression, and core is
	// imported for its combinators.
	// 1: show ([[1, 2]; [3, 4]] > map { [a, b] -> sub b a })
	c.change(prog, "import list in\nshow ([[1, 2]; [3, 4]] > map { [a, b] -> sub b a })\n")
	a = find(actionsAt(c, prog, 1, 35), "Rewrite point-free: uncurry (flip sub)")
	if a == nil {
		t.Fatalf("no action on the braced lambda")
	}
	edits = a.Edit.Changes[pathToURI(prog)]
	if len(edits) != 2 || edits[0].NewText != "(uncurry (flip sub))" || edits[1].NewText != ", core" {
		t.Errorf("edits: %+v", edits)
	}
	got := applyEdits("import list in\nshow ([[1, 2]; [3, 4]] > map { [a, b] -> sub b a })\n", edits)
	if got != "import list, core in\nshow ([[1, 2]; [3, 4]] > map (uncurry (flip sub)))\n" {
		t.Errorf("rewritten: %q", got)
	}

	// Nothing outside a lambda.
	if find(actionsAt(c, prog, 1, 2), "Rewrite point-free: uncurry (flip sub)") != nil {
		t.Errorf("an action outside the lambda")
	}
}

func TestUnnestAction(t *testing.T) {
	dir := t.TempDir()
	prog := filepath.Join(dir, "prog.þ")
	c := start(t, dir)

	apply := func(text string, line, char int, title string) string {
		t.Helper()
		c.change(prog, text)
		actions := actionsAt(c, prog, line, char)
		a := find(actions, title)
		if a == nil {
			var titles []string
			for _, x := range actions {
				titles = append(titles, x.Title)
			}
			t.Fatalf("no %q in %q", title, titles)
		}
		return applyEdits(text, a.Edit.Changes[pathToURI(prog)])
	}
	c.open(prog, "show 1\n")

	src := "import list in\nshow (list.sum (map (mul 2) [1; 2]))\n"
	if got := apply(src, 1, 20, "Unnest with <: show < list.sum < map (mul 2) [1; 2]"); got != "import list in\nshow < list.sum < map (mul 2) [1; 2]\n" {
		t.Errorf("<: %q", got)
	}
	if got := apply(src, 1, 1, "Unnest with >: [1; 2] > map (mul 2) > list.sum > show"); got != "import list in\n[1; 2] > map (mul 2) > list.sum > show\n" {
		t.Errorf(">: %q", got)
	}

	// Inside a chain of the other operator, the result is parenthesized; in
	// a chain of its own, it merges.
	src = "import list in\nlet f = l -> l > map (add 1) > zipWith add (map (mul 2) [1]) in show (f [1])\n"
	if got := apply(src, 1, 35, "Unnest with <: zipWith add < map (mul 2) [1]"); !strings.Contains(got, "> (zipWith add < map (mul 2) [1]) in") {
		t.Errorf("parenthesized: %q", got)
	}
	src = "import list in\nshow < list.sum (map (add 1) [1])\n"
	if got := apply(src, 1, 10, "Unnest with <: list.sum < map (add 1) [1]"); got != "import list in\nshow < list.sum < map (add 1) [1]\n" {
		t.Errorf("merged: %q", got)
	}

	// Lambdas as arguments, and as the innermost last argument.
	src = "import list in\nshow (map (x -> add x 1) (filter (lt 3) [1; 5]))\n"
	if got := apply(src, 1, 2, "Unnest with >: [1; 5] > filter (lt 3) > map (x -> add x 1) > show"); got != "import list in\n[1; 5] > filter (lt 3) > map (x -> add x 1) > show\n" {
		t.Errorf("lambda argument: %q", got)
	}
	src = "import core, list in\nshow (list.sum (applyTo [1] (map (x -> add x 1))))\n"
	if got := apply(src, 1, 2, "Unnest with <: show < list.sum < applyTo [1] < map (x -> add x 1)"); got != "import core, list in\nshow < list.sum < applyTo [1] < map (x -> add x 1)\n" {
		t.Errorf("innermost lambda: %q", got)
	}

	// No > through prepend.
	c.change(prog, "import list in\nshow (prepend [1] (map (add 1) [2]))\n")
	for _, a := range actionsAt(c, prog, 1, 8) {
		if strings.HasPrefix(a.Title, "Unnest with >") {
			t.Errorf("offered %q", a.Title)
		}
	}
}

func TestCompletion(t *testing.T) {
	dir := t.TempDir()
	prog := filepath.Join(dir, "prog.þ")
	write(t, filepath.Join(dir, "helper.þ"), "module\nhelp = 1\n")
	c := start(t, dir)
	complete := func(line, char int) map[string]CompletionItem {
		t.Helper()
		var items []CompletionItem
		c.request("textDocument/completion", at(prog, line, char), &items)
		byLabel := map[string]CompletionItem{}
		for _, it := range items {
			if _, seen := byLabel[it.Label]; !seen {
				byLabel[it.Label] = it
			}
		}
		return byLabel
	}

	// Scope: the let's bindings, the lambda's variables, the imports' names,
	// the builtins and the keywords; and the last good analysis while the
	// document does not parse.
	c.open(prog, "import list, maybe in\nlet\n  -- the double of x\n  twice = x -> add x x\nin\n  show (map (y -> twice y) [1])\n")
	c.change(prog, "import list, maybe in\nlet\n  -- the double of x\n  twice = x -> add x x\nin\n  show (map (y -> tw")
	items := complete(5, 20)
	for label, detail := range map[string]string{
		"twice": "twice : Number -> Number",
		"y":     "y : Number",
		"map":   "list.map : (a -> b) -> List a -> List b",
		"Some":  "maybe.Some : a -> Maybe a",
		"add":   "add : Number -> Number -> Number",
		"let":   "",
		"list":  "module list",
	} {
		if it, ok := items[label]; !ok || it.Detail != detail {
			t.Errorf("%s: %+v", label, it)
		}
	}
	if it := items["twice"]; it.Documentation == nil || !strings.Contains(it.Documentation.Value, "the double of x") {
		t.Errorf("twice's documentation: %+v", it.Documentation)
	}
	if it := items["twice"]; it.TextEdit == nil || it.TextEdit.Range.Start.Character != 18 {
		t.Errorf("twice's edit: %+v", it.TextEdit)
	}
	if _, ok := items["x"]; ok {
		t.Errorf("x is not in scope at the cursor")
	}

	// A local hides an import's name of the same spelling.
	c.change(prog, "import list in\nlet map = 1 in\n  show map\n")
	c.change(prog, "import list in\nlet map = 1 in\n  show ma\n")
	if it := complete(2, 9)["map"]; it.Detail != "map : Number" {
		t.Errorf("shadowed map: %+v", it)
	}

	// After `module.`: the module's public names, unqualified.
	c.change(prog, "import list in\nshow (list.")
	items = complete(1, 11)
	if it, ok := items["map"]; !ok || it.Detail != "list.map : (a -> b) -> List a -> List b" {
		t.Errorf("list.map: %+v", it)
	}
	if _, ok := items["add"]; ok {
		t.Errorf("a builtin among list's members")
	}

	// The import clause: library modules and the files beside the program.
	c.change(prog, "import list, he")
	items = complete(0, 15)
	for _, name := range []string{"maybe", "treemap", "helper"} {
		if _, ok := items[name]; !ok {
			t.Errorf("module %s not offered", name)
		}
	}
	if _, ok := items["builtin"]; ok {
		t.Errorf("builtin offered for import")
	}

	// In a module: its interface and its internal section.
	mod := filepath.Join(dir, "mod.þ")
	c.open(mod, "module\nfoo = bar\ninternal\nbar = 2\n")
	c.change(mod, "module\nfoo = ba\ninternal\nbar = 2\n")
	var modItems []CompletionItem
	c.request("textDocument/completion", at(mod, 1, 8), &modItems)
	found := map[string]string{}
	for _, it := range modItems {
		found[it.Label] = it.Detail
	}
	if found["bar"] != "bar : Number" || found["foo"] != "foo : Number" {
		t.Errorf("module completion: bar %q, foo %q", found["bar"], found["foo"])
	}

	// Nothing in a comment or a string.
	c.change(prog, "show 1 -- ma")
	if items = complete(0, 12); len(items) != 0 {
		t.Errorf("in a comment: %d items", len(items))
	}
}

func TestMissingCasesAction(t *testing.T) {
	dir := t.TempDir()
	prog := filepath.Join(dir, "prog.þ")
	c := start(t, dir)
	c.open(prog, "show 1\n")
	apply := func(text string, line, char int, title string) string {
		t.Helper()
		c.change(prog, text)
		actions := actionsAt(c, prog, line, char)
		a := find(actions, title)
		if a == nil {
			var titles []string
			for _, x := range actions {
				titles = append(titles, x.Title)
			}
			t.Fatalf("no %q in %q", title, titles)
		}
		return applyEdits(text, a.Edit.Changes[pathToURI(prog)])
	}
	for _, tc := range []struct {
		name, src   string
		line, char  int
		title, want string
	}{
		{"multi-line, trailing comment",
			"import maybe in\nlet f = {\n\tSome x -> x -- the value\n} in\nshow (f None)\n", 2, 2,
			"Add missing case: None",
			"import maybe in\nlet f = {\n\tSome x -> x, -- the value\n\tNone -> unreachable \"TODO\"\n} in\nshow (f None)\n"},
		{"multi-line",
			"type T = A | B | C,\nf : T -> Number,\nf = {\n  A -> 1\n}\nin show (f B)\n", 3, 3,
			"Add missing cases: B, C",
			"type T = A | B | C,\nf : T -> Number,\nf = {\n  A -> 1,\n  B -> unreachable \"TODO\",\n  C -> unreachable \"TODO\"\n}\nin show (f B)\n"},
		{"inline",
			"show ([True, False] > { [True, True] -> 1, [False, _] -> 2 })\n", 0, 30,
			"Add missing case: [True, False]",
			"show ([True, False] > { [True, True] -> 1, [False, _] -> 2, [True, False] -> unreachable \"TODO\" })\n"},
		{"no braces",
			"import maybe in\nshow (Some 1 > (Some x -> x))\n", 1, 18,
			"Add missing case: None",
			"import maybe in\nshow (Some 1 > ({ Some x -> x, None -> unreachable \"TODO\" }))\n"},
	} {
		src := strings.Replace(tc.src, "type T", "let type T", 1)
		want := strings.Replace(tc.want, "type T", "let type T", 1)
		if got := apply(src, tc.line, tc.char, tc.title); got != want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, want)
		}
	}
}

func TestReferencesRename(t *testing.T) {
	dir := t.TempDir()
	helper := filepath.Join(dir, "helper.þ")
	prog := filepath.Join(dir, "prog.þ")
	helperText := "module\n-- twice x\ntwice : Number -> Number,\ntwice = x -> add x x,\nquad = x -> twice (twice x)\n"
	write(t, helper, helperText)
	progText := "import helper in\nlet t = helper.twice 3 in\nshow (twice t)\n"
	c := start(t, dir)
	c.open(prog, progText)

	type ref struct {
		file      string
		line, col int
	}
	refs := func(path string, line, char int, decl bool) []ref {
		t.Helper()
		var locs []Location
		params := at(path, line, char)
		params["context"] = map[string]any{"includeDeclaration": decl}
		c.request("textDocument/references", params, &locs)
		var out []ref
		for _, l := range locs {
			out = append(out, ref{filepath.Base(uriToPath(l.URI)), l.Range.Start.Line, l.Range.Start.Character})
		}
		return out
	}
	want := []ref{{"helper.þ", 2, 0}, {"helper.þ", 3, 0}, {"helper.þ", 4, 12}, {"helper.þ", 4, 19},
		{"prog.þ", 1, 15}, {"prog.þ", 2, 6}}
	if got := refs(prog, 2, 7, true); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("references to twice:\n got %v\nwant %v", got, want)
	}
	if got := refs(prog, 1, 17, false); len(got) != 5 {
		t.Errorf("references to twice, without the declaration: %v", got)
	}

	var hl []DocumentHighlight
	c.request("textDocument/documentHighlight", at(prog, 2, 12), &hl)
	if len(hl) != 2 || hl[0].Range.Start != (Position{1, 4}) || hl[1].Range.Start != (Position{2, 12}) {
		t.Errorf("highlights of t: %+v", hl)
	}

	// Rename across files, qualified uses included.
	rename := func(path string, line, char int, name string) (*WorkspaceEdit, *responseError) {
		t.Helper()
		var edit WorkspaceEdit
		params := at(path, line, char)
		params["newName"] = name
		err := c.try("textDocument/rename", params, &edit)
		return &edit, err
	}
	edit, err := rename(prog, 2, 7, "double")
	if err != nil {
		t.Fatalf("rename: %s", err.Message)
	}
	if got := applyEdits(helperText, edit.Changes[pathToURI(helper)]); got != "module\n-- twice x\ndouble : Number -> Number,\ndouble = x -> add x x,\nquad = x -> double (double x)\n" {
		t.Errorf("renamed helper: %q", got)
	}
	if got := applyEdits(progText, edit.Changes[pathToURI(prog)]); got != "import helper in\nlet t = helper.double 3 in\nshow (double t)\n" {
		t.Errorf("renamed prog: %q", got)
	}

	// Refused: a ! the binding does not have, a name that captures, a
	// library name, a keyword.
	for _, tc := range []struct {
		line, char int
		name, why  string
	}{
		{2, 7, "double!", "not partial"},
		{1, 4, "twice", "would make an error"},
		{1, 4, "let", "not a value name"},
		{1, 4, "T", "not a value name"},
	} {
		if _, err := rename(prog, tc.line, tc.char, tc.name); err == nil || !strings.Contains(err.Message, tc.why) {
			t.Errorf("rename to %s: %v", tc.name, err)
		}
	}
	c.change(prog, "import list in\nshow (map (add 1) [1])\n")
	var prep any
	if err := c.try("textDocument/prepareRename", at(prog, 1, 7), &prep); err == nil || !strings.Contains(err.Message, "outside the workspace") {
		t.Errorf("prepareRename on list.map: %v %v", prep, err)
	}

	// Types and constructors.
	src := "let\n  type Shape = Circle Number | Square Number,\n  area : Shape -> Number,\n  area = { Circle r -> r, Square s -> s }\nin show (area (Circle 1))\n"
	c.change(prog, src)
	if edit, err = rename(prog, 4, 15, "Disc"); err != nil {
		t.Fatalf("rename Circle: %s", err.Message)
	}
	if got := applyEdits(src, edit.Changes[pathToURI(prog)]); got != strings.ReplaceAll(src, "Circle", "Disc") {
		t.Errorf("renamed Circle: %q", got)
	}
	if edit, err = rename(prog, 3, 18, "radius"); err != nil {
		t.Fatalf("rename r: %s", err.Message)
	}
	if got := applyEdits(src, edit.Changes[pathToURI(prog)]); got != strings.Replace(src, "Circle r -> r", "Circle radius -> radius", 1) {
		t.Errorf("renamed r: %q", got)
	}
	if edit, err = rename(prog, 2, 10, "Form"); err != nil {
		t.Fatalf("rename Shape: %s", err.Message)
	}
	if got := applyEdits(src, edit.Changes[pathToURI(prog)]); got != strings.ReplaceAll(src, "Shape", "Form") {
		t.Errorf("renamed Shape: %q", got)
	}
}

func TestSymbols(t *testing.T) {
	dir := t.TempDir()
	mod := filepath.Join(dir, "shapes.þ")
	prog := filepath.Join(dir, "prog.þ")
	write(t, prog, "import shapes in\nlet\n  main = shapes.area (shapes.Circle 1),\n  helper = let inner = 2 in inner\nin show main\n")
	c := start(t, dir)
	c.open(mod, "module\ntype Shape = Circle Number | Square Number,\n-- the area\narea : Shape -> Number,\narea = {\n  Circle r -> mul r r,\n  Square s -> let sq = mul s s in sq\n}\ninternal\nhidden = 1\n")

	var syms []DocumentSymbol
	c.request("textDocument/documentSymbol", map[string]any{"textDocument": map[string]any{"uri": pathToURI(mod)}}, &syms)
	describe := func(syms []DocumentSymbol) string {
		var parts []string
		var walk func([]DocumentSymbol, string)
		walk = func(ss []DocumentSymbol, indent string) {
			for _, s := range ss {
				parts = append(parts, fmt.Sprintf("%s%s %d %q @%d:%d-%d", indent, s.Name, s.Kind, s.Detail,
					s.SelectionRange.Start.Line, s.Range.Start.Line, s.Range.End.Line))
				walk(s.Children, indent+"  ")
			}
		}
		walk(syms, "")
		return strings.Join(parts, "\n")
	}
	want := `Shape 10 "" @1:1-1
  Circle 22 "Number -> Shape" @1:1-1
  Square 22 "Number -> Shape" @1:1-1
area 12 "Shape -> Number" @4:3-7
  sq 13 "Number" @6:6-6
hidden 13 "Number" @9:9-9`
	if got := describe(syms); got != want {
		t.Errorf("module symbols:\n%s\nwant\n%s", got, want)
	}

	c.open(prog, "import shapes in\nlet\n  main = shapes.area (shapes.Circle 1),\n  helper = let inner = 2 in inner\nin show main\n")
	syms = nil
	c.request("textDocument/documentSymbol", map[string]any{"textDocument": map[string]any{"uri": pathToURI(prog)}}, &syms)
	want = `main 13 "Number" @2:2-2
helper 13 "Number" @3:3-3
  inner 13 "Number" @3:3-3`
	if got := describe(syms); got != want {
		t.Errorf("program symbols:\n%s\nwant\n%s", got, want)
	}

	var infos []SymbolInformation
	c.request("workspace/symbol", map[string]any{"query": "cir"}, &infos)
	if len(infos) != 1 || infos[0].Name != "Circle" || infos[0].ContainerName != "shapes" {
		t.Errorf("workspace symbols for cir: %+v", infos)
	}
	c.request("workspace/symbol", map[string]any{"query": "ar"}, &infos)
	var names []string
	for _, i := range infos {
		names = append(names, i.ContainerName+"."+i.Name)
	}
	if fmt.Sprint(names) != "[shapes.Square shapes.area]" {
		t.Errorf("workspace symbols for ar: %v", names)
	}
}

func TestSignatureHelp(t *testing.T) {
	dir := t.TempDir()
	prog := filepath.Join(dir, "prog.þ")
	c := start(t, dir)
	good := "import list, maybe in\nlet\n  -- the sum of three\n  add3 = a -> b -> c -> add a (add b c)\nin\n  show (add3 1 2 3)\n"
	c.open(prog, good)
	help := func(text string) (string, int) {
		t.Helper()
		c.change(prog, text)
		lines := strings.Split(text, "\n")
		var h *SignatureHelp
		c.request("textDocument/signatureHelp", at(prog, len(lines)-1, utf16Len(lines[len(lines)-1])), &h)
		if h == nil || len(h.Signatures) == 0 {
			return "", -1
		}
		sig := h.Signatures[0]
		r := sig.Parameters[h.ActiveParameter].Label
		return sig.Label, r[0]*1000 + r[1] - r[0]
	}
	prefix := "import list, maybe in\nlet\n  -- the sum of three\n  add3 = a -> b -> c -> add a (add b c)\nin\n  show "
	for _, tc := range []struct {
		text, label string
		param       string // the active parameter's text
	}{
		{"(add3 ", "add3 : Number -> Number -> Number -> Number", "Number"},
		{"(add3 1 2", "add3 : Number -> Number -> Number -> Number", "Number"},
		{"(map ", "list.map : (a -> b) -> List a -> List b", "(a -> b)"},
		{"(map (add 1) ", "list.map : (a -> b) -> List a -> List b", "List a"},
		{"(map (ad", "list.map : (a -> b) -> List a -> List b", "(a -> b)"},
		{"(map (add ", "add : Number -> Number -> Number", "Number"},
		{"(list.filter ", "list.filter : (a -> Bool) -> List a -> List a", "(a -> Bool)"},
		{"[1, Some ", "maybe.Some : a -> Maybe a", "a"},
	} {
		label, at := help(prefix + tc.text)
		if label != tc.label {
			t.Errorf("%q: signature %q", tc.text, label)
			continue
		}
		if got := label[at/1000 : at/1000+at%1000]; got != tc.param {
			t.Errorf("%q: active parameter %q, want %q", tc.text, got, tc.param)
		}
	}
	for _, text := range []string{prefix + "(add3 1 2 3 ", "import list in\nlet x = [1; ", "import list in\nlet x = ad", "import list in\nlet x = 1 -- map "} {
		if label, _ := help(text); label != "" {
			t.Errorf("%q: unexpected signature %q", text, label)
		}
	}
	// The documentation comes with the signature.
	c.change(prog, prefix+"(add3 ")
	var h SignatureHelp
	c.request("textDocument/signatureHelp", at(prog, 5, 13), &h)
	if len(h.Signatures) != 1 || h.Signatures[0].Documentation == nil || !strings.Contains(h.Signatures[0].Documentation.Value, "the sum of three") {
		t.Errorf("documentation: %+v", h.Signatures)
	}
}

func TestSemanticTokens(t *testing.T) {
	dir := t.TempDir()
	prog := filepath.Join(dir, "prog.þ")
	c := start(t, dir)
	text := "import list, maybe in\nlet\n  type Box a = Box a,\n  unbox : Box a -> a,\n  unbox = { Box x -> x },\n  total = list.sum *> add 1,\n  n = 3\nin show (total [unbox (Box n); maybe.valueOr 0 (Some n)])\n"
	c.open(prog, text)
	var res struct {
		Data []int `json:"data"`
	}
	c.request("textDocument/semanticTokens/full", map[string]any{"textDocument": map[string]any{"uri": pathToURI(prog)}}, &res)
	lines := strings.Split(text, "\n")
	var got []string
	line, char := 0, 0
	for i := 0; i+4 < len(res.Data); i += 5 {
		d := res.Data[i : i+5]
		if d[0] != 0 {
			char = 0
		}
		line += d[0]
		char += d[1]
		word := lines[line][char : char+d[2]]
		mods := ""
		for bit, name := range semanticTokenModifiers {
			if d[4]&(1<<bit) != 0 {
				mods += "+" + name
			}
		}
		got = append(got, word+":"+semanticTokenTypes[d[3]]+mods)
	}
	want := "list:namespace maybe:namespace " +
		"Box:type+declaration a:typeParameter+declaration Box:enumMember+declaration a:typeParameter " +
		"unbox:function+declaration Box:type a:typeParameter a:typeParameter " +
		"unbox:function+declaration Box:enumMember x:parameter+declaration x:parameter " +
		"total:function+declaration list:namespace sum:function+defaultLibrary add:function+defaultLibrary " +
		"n:variable+declaration " +
		"show:function+defaultLibrary total:function unbox:function Box:enumMember n:variable " +
		"maybe:namespace valueOr:function+defaultLibrary Some:enumMember+defaultLibrary n:variable"
	if g := strings.Join(got, " "); g != want {
		t.Errorf("tokens:\n got %s\nwant %s", g, want)
	}

	// While the text does not parse: the last good tokens, where the text is
	// unchanged (here, all but the last line's).
	before := len(res.Data)
	c.change(prog, strings.Replace(text, "in show (total", "in show ((((", 1))
	c.request("textDocument/semanticTokens/full", map[string]any{"textDocument": map[string]any{"uri": pathToURI(prog)}}, &res)
	if len(res.Data)%5 != 0 || len(res.Data) == 0 || len(res.Data) >= before {
		t.Errorf("tokens of a broken text: %d values, %d before", len(res.Data), before)
	}
}
