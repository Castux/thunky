# `thunky fmt`: proposal

Status: **proposal, not decided**. One canonical layout for Thunky source,
applied by `thunky fmt` and the language server's formatting request. Items
marked **[choose]** are open; the recommended option comes first.

Corpus facts used below (core, examples; 104 files, 8368 lines): 97 files
indent with tabs, 1 with two spaces (the docs' snippets use two spaces); 502
lines exceed 80 columns and 90 exceed 100; 145 lines align `=` and 32 align
`->` in columns; 87 carry a trailing comment; 278 lines start with `>` and 108
with `<` (broken pipe chains, and the `if … < if … <` idiom).

---

## 1. Goals

- **Canonical**: the output depends only on the syntax tree, the comments and
  the blank lines between declarations, never on the rest of the input's
  layout. Two programs that differ only in whitespace format identically.
- **Safe**: formatting never changes meaning. `fmt` re-parses its output and
  compares it with the input's tree (ignoring positions) and comment sequence;
  a difference is an internal error and the file is left untouched.
- **Idempotent**: `fmt (fmt x) = fmt x`, tested on the whole corpus.
- **No configuration**. One style; the open choices below are decided once.
- **Diff-friendly**: no column alignment, so editing one line never re-indents
  its neighbours.

Non-goals: rewriting code (reordering imports or declarations, adding or
removing parentheses beyond those the tree requires, turning nested
applications into pipes), and formatting files that do not parse.

## 2. Command line and editors

```text
thunky fmt [files…]          rewrite each file in place; no file: stdin → stdout
thunky fmt --check [files…]  write nothing; list the files that would change, exit 1 if any
thunky fmt --diff [files…]   print a unified diff instead of rewriting
```

Exit status 0 on success, 1 for a file that does not parse (reported like a
compile error) or for `--check` finding changes, 70 for an internal error
(the safety check failed). The language server answers
`textDocument/formatting` with the same function (whole document only; range
formatting is not offered, since a range's layout depends on its context).
Zed's `format_on_save` then works with no extension change beyond declaring
the capability.

## 3. Architecture

1. **Lexer with trivia.** A mode of `LexContent` that keeps comment tokens and
   records, for each token, the number of line breaks before it. The compiler
   keeps its current mode.
2. **Literals by source text.** Number and string literals are printed as
   written (`0xFF` stays `0xFF`, `'…'` stays raw, escapes stay escapes): the
   formatter copies the token's source span, since the tree holds only the
   value.
3. **Comment attachment.** Each comment is attached to a token: a comment on
   its own line(s) *leads* the next token; a comment after code on the same
   line *trails* the previous token. A node's leading comments are those of its
   first token.
4. **Layout engine**: a Wadler–Leijen document (text, line, nest, group). A
   group is printed flat if its flat form fits in the remaining width, else
   broken, with its children deciding independently. A group containing a
   comment, or a string literal spanning lines, cannot be flat.
5. **Width**: measured with a tab counting as 4 columns (`etc/zed`'s
   `tab_size`).

The rules below say, per construct, what its group's flat and broken forms
are.

## 4. Whitespace and lines

- Indentation **[choose]**: (a) **tabs**, one per level (97 of 104 files;
  `etc/zed` sets `hard_tabs`); (b) two spaces (the docs' snippets).
- Width **[choose]**: (a) **100** (90 lines over it today); (b) 80 (502).
- One space around `->`, `=`, `:`, `|`, `as` and the operators `>` `<` `*>`
  `<*`; one after `,` and `;`; none inside `( )` and `[ ]`; one inside `{ }`
  when flat: `{ None -> 0, Some x -> x }`.
- No trailing whitespace; the file ends with exactly one line feed; line
  endings are LF **[choose]**: or keep the file's own (CRLF files exist in the
  grammar repository, none in this one).
- Blank lines: kept, collapsed to one, between declarations, between the
  cases of a broken brace lambda, between the elements of a broken list or
  tuple, and between the stages of a broken pipe; removed everywhere else.
  None after `module`/`let`/`in module` and before the first declaration
  **[choose]**: or exactly one (the library writes one after `module`).

## 5. Files

```text
-- leading comments, as written
import core, list, maybe in

let
<private declarations>

in module

<public declarations>
```

- The import clause is one line in source order **[choose]**: or sorted
  alphabetically (a rewrite, but a harmless one). Past the width it breaks
  after commas, continuation lines indented one level.
- A module's declarations start at column 0, in both parts, as in today's
  library (indenting a whole module one level buys nothing).
- A program's body starts at column 0 on the line after the import clause.

## 6. Declarations

- **Binding** `name = Expr`: the expression starts on the same line; how it
  continues is the expression's rule (§7). A broken expression whose head is
  short (a lambda's patterns, a brace lambda's `{`, a pipe's first operand)
  keeps that head on the binding's line.
- **Signature** `name : Type`, directly above its binding with no blank line
  in between (a blank line there is removed). A type that does not fit breaks
  before each `->`, the continuation lines indented one level:

  ```text
  foldlMaybe : (a -> b -> Maybe a)
  	-> a
  	-> List b
  	-> Maybe a,
  ```

- **Type declaration**: flat if it fits, `type Ordering = Less | Equal | Greater`.
  Broken **[choose]**: (a) the first constructor on the head line, each further
  one on its own line with a leading `|`, indented one level (today's `json`):

  ```text
  type Json = JNull | JBool Bool | JNumber Number | JString String
  	| JArray (List Json) | JObject (List [String, Json]),
  ```

  filled (as many constructors per line as fit); or (b) one constructor per
  line, `=` and `|` leading:

  ```text
  type Json
  	= JNull
  	| JBool Bool
  	…
  ```

- **Alias**: as a signature's type.
- Commas end declarations; a trailing comment goes after the comma.

## 7. Expressions

**Application** `f a b`: flat if it fits. Broken **[choose]**: (a) **the head
and as many arguments as fit on the first line, then one argument per line,
indented one level** (today's `if cond\n\t(then)\n\t(else)` style):

```text
if (gte rankRight rankLeft)
	(Node (succ rankRight) value left right)
	(Node (succ rankLeft) value right left)
```

(b) never broken: a long application stays over the width.

**Parentheses** follow their content; a closing `)` goes at the end of the
content's last line, never on a line of its own.

**Pipe and composition chains** (`>`, `<`, `*>`, `<*`): flat if they fit.
Broken: the first operand stays on the current line, then one stage per line,
the operator leading, indented one level from the line where the chain
starts:

```text
graph = stdin
	> lines
	> map parse
	> foldlStrict link hashmap.empty,
```

The `<` chain of conditionals is the same rule:

```text
order = a -> b -> if (neq sa sb) (if (lt sb sa) -1 1)
	< if (eq sa 0) 0
	< mul sa (magCompare (magnitude a) (magnitude b)),
```

**[choose]**: the first operand on the binding's line (above, today's style)
or on its own line, aligned with the stages.

**Arrow lambdas** `p -> q -> body`: the patterns and arrows always stay on one
line; a body that does not fit goes on the next line, indented one level.

**Brace lambdas** `{ … }` and `{! … }`: flat if every case is flat and the
whole fits. Broken: `{` ends the current line, one case per line indented one
level, each but the last followed by `,`, and `}` on its own line at the
indentation of the line that opened it. `->` is never aligned across cases
(today 32 lines align it).

```text
toList = h -> uncons h > {
	None -> [],
	Some [x, rest] -> List x (toList rest)
},
```

A case whose body does not fit breaks after its `->`, the body indented one
more level.

**let**: flat if it has one declaration and fits:
`let excess = sub p (bitLength m) in body` — the body may then continue on the
next line, indented one level, if it does not fit. Otherwise broken:

```text
let
	rankLeft = rankOf left,
	rankRight = rankOf right
in
	body
```

`let` and `in` alone on their lines, declarations and body indented one level.
The `=` of the declarations is not aligned (today's `rankLeft  =` loses its
extra space). **[choose]**: `in body` on one line when the body is flat.

**Lists and tuples**: flat if they fit. Broken **[choose]**: (a) one element
per line, brackets on their own lines, the separator after each element but
the last:

```text
show [
	part1,
	part2
]
```

(b) as (a), but a list whose elements are all flat is filled (as many per line
as fit), which keeps tables such as `[[1000, "M"]; [900, "CM"]; …]` compact.

**Annotations** `(e : T)` and **patterns**: as their parts; a pattern is
always flat.

**Literals**: as written (§3).

## 8. Comments

- A leading comment keeps its own line, indented like the node it leads.
  Consecutive comment lines stay together; a blank line between a comment
  block and the next declaration is kept (it detaches the block, and the
  language server's hover reads only an attached one).
- A trailing comment stays at the end of its line, after one space
  **[choose]**: or two; columns of trailing comments are not aligned (today 87
  lines have trailing comments, several aligned).
- A comment inside a construct forces that construct broken.
- Comment text is never reflowed.

## 9. Rollout

1. Implement in `internal/format`, with golden tests (input, expected output)
   per construct, and the corpus-wide checks: parse-equivalence and
   idempotence over every `.þ`/`.th` file of the repository.
2. Run on the corpus; review the diff by sample.
3. Reformat `core/`, `examples/`, `bench/` and `tests/cases/` in one commit.
   The error goldens depend on line and column positions and are re-blessed in
   the same commit; their diffs must be position-only.
4. Docs snippets: **[choose]** (a) left as written (two-space indentation
   suits prose); (b) formatted with an internal two-space option used only by
   `etc/check-docs.py`.
5. `etc/check-docs.py` or CI runs `thunky fmt --check` on the corpus.
6. The language server advertises formatting; the Zed extension needs no
   change.

## 10. Decisions

1. Indentation: tabs or two spaces (§4).
2. Width: 100 or 80 (§4).
3. Line endings: LF or preserved (§4).
4. A blank line after `module`/`in module` (§4).
5. Import order: as written or sorted (§5).
6. Broken type declarations: filled `|` lines or one constructor per line (§6).
7. Broken applications: hanging arguments or never broken (§7).
8. A broken chain's first operand: on the binding's line or its own (§7).
9. Short `in body` (§7).
10. Broken lists: one per line or filled (§7).
11. Trailing comments: one or two spaces (§8).
12. Docs snippets (§9).
