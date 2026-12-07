# Thunky 2.0: what stands between rc and release

Proposal. Status of 2.0.0-rc4 plus the unreleased language server. Nothing
here is decided; items marked **Decision** need one before work starts.

## Summary

Leaving rc means freezing the public interface — the language, the standard
library and the command line (CHANGELOG.md) — under semantic versioning. The
ordering principle follows from that: **whatever would be a breaking change
must land before 2.0.0**; everything additive can ship in 2.x. Usability work
is ranked after that by how often its absence is hit in the existing corpus
(examples, Euler, Rosetta, AoC).

| # | Item | Breaking? | Tier |
| --- | --- | --- | --- |
| 1 | Module interfaces: private bindings, abstract types | yes | blocker |
| 2 | Lexical gaps: string escapes, negative and other number literals | escapes: yes | blocker |
| 3 | I/O model: arguments, stderr, exit status, files | the model: yes | blocker (decide), builtins can follow |
| 4 | Standard library freeze audit | yes | blocker |
| 5 | Guards in lambda cases | no | 2.0 |
| 6 | Missing data structures: ordered map/set, indexed sequence, queue | no | 2.0 |
| 7 | Language server completeness | no | 2.0 |
| 8 | `thunky fmt` | no (fixes a canonical style) | 2.0 |
| 9 | `thunky test` | no | 2.0 |
| 10 | `thunky doc` and doc comments | no | 2.0 |
| 11 | Diagnostics: more warnings, suggestions | no | 2.0 |
| 12 | REPL / `-e` | no | 2.x |
| 13 | Multi-directory projects, module paths | maybe | 2.0 (decide) |
| 14 | Performance: strict-argument thunks, strictness | no | 2.x |
| 15 | Release engineering, stance, versioned docs | — | 2.0 |
| — | Records, type classes, an integer type, FFI, packages | — | out of scope for 2 |

---

## Blockers (breaking if done later)

### 1. Module interfaces

Already written up in OPEN-QUESTIONS.md. Why it blocks:

- Every library module exports its internals (`bigint.magAdd`,
  `json.parseValue`, ~60 names). Once 2.0 is out, each is public interface;
  removing one is a major version.
- `HashMap`, `Set`, `Heap`, `Table`, `BigInt`, `BigFloat` export their
  constructors, so a program may match on the representation. With abstract
  types, a 2.x could replace `bigint` or `hashmap` by a native implementation
  (§14) behind the same signatures. Without them, never within 2.
- Leaked names pollute overload sets and "ambiguous" / "no candidate fits"
  messages today.

**Decision:** export list in the header (recommended in OPEN-QUESTIONS: one
place to read, checkable against STDLIB.md, `module` with no list keeps
today's meaning) vs `private`/`abstract` keywords vs signatures-as-exports.

Also needed with it: `--dump-types` and hover show only the public interface
of an imported module; STDLIB.md tables become checkable against the export
lists (extend `etc/check-docs.py`).

### 2. Lexical gaps

**String escapes.** A string cannot contain its own quote, and control
characters need `text.lf`, `text.tab`, … and `prepend`/`append` chains, or a
literal newline inside the quotes. Adding `\n`, `\t`, `\\`, `\"`, `\'`,
`\u{…}` changes the meaning of every existing literal containing `\`:
breaking, so now or never (for 2).

- Option A: C-style escapes in both quote forms.
- Option B: escapes in `"…"` only; `'…'` stays raw (useful for regex-like or
  Windows-path text). Recommended: keeps a raw form at no syntax cost.

**Negative literals.** `-` is not a token; `-3` is written `negate 3` or
`sub 3 0`. Additive (no current program contains `-`), but it fixes what `-`
means in the lexer forever.

- Option A: `-` immediately followed by a digit is part of the number literal
  and part of number patterns (`{ -1 -> …}`). `- 1` stays an error.
- Option B: a different prefix (`~1`), leaving `-` free.

**Other number literals**, additive: exponents (`1e9`, today `1` then the name
`e9`, always a type error, so no program changes meaning), hexadecimal and
binary (`0xFF`, `0b1010`, wanted by `bit`), digit separators (`1_000_000`).

### 3. The I/O model

Today: output is a side effect of evaluating `show`/`peek`/`write`/`bwrite`,
input is the lazy `stdin`/`bstdin`. Absent: command-line arguments, standard
error, an exit status other than 0/1, files, environment, time, randomness.
For Euler/AoC this is enough; for any tool it is not.

Adding builtins is additive. Changing the *model* (e.g. to a value describing
effects) is not: it changes what a program is. So the model is decided before
2.0, even if only some builtins ship with it.

- **Option A — extend the current model.** Input as values, like `stdin`:
  `args : List String`, `env : String -> Maybe String`,
  `readFile : String -> Result String String` (read once, memoized: a
  snapshot). Output as evaluation-order effects: `ewrite : String -> String`
  (stderr), `exit : Number -> a` (like `abort`, any status). File writes as
  effects are the weak point: their order is evaluation order, which the
  programmer controls only through `seq`. Smallest change; consistent with
  `show`.
- **Option B — the body describes its effects.** A program's body may have
  type `List Command`, with `type Command = Print String | Err String |
  WriteFile String String | Exit Number`, interpreted in order by the runtime;
  inputs stay values (Option A's `args`, `readFile`, …). Output becomes pure
  data, ordered by the list, testable by comparing lists. Fits laziness (the
  list is consumed as produced, so interactive programs work like
  `interact`). `show`/`peek` remain as debugging taps. A body of any other
  type keeps today's meaning, so existing programs are unaffected.
- **Option C — an `IO a` type** with `andThen`/`pure`. The standard answer,
  but without type classes or `do` notation every effectful program becomes a
  pipe of `andThen` lambdas. Not recommended for 2.

Recommendation: B for the model, with A's input values; ship `args`, stderr,
exit status and `readFile` in 2.0, file writes and the rest when needed.

### 4. Standard library freeze audit

Every public name becomes permanent. A pass over STDLIB.md, before 2.0:

- consistency of names and argument orders across modules (threshold-first,
  container-last for pipes, `…Or`/`!` pairs complete everywhere they apply);
- duplicates and near-duplicates (`split`/`splitWith`/`splitOneWith`,
  `replace`/`replaceSub`/`replaceOneWith`: one family, one naming scheme);
- everything not meant to be public moved behind §1;
- every function's complexity stated where it is not obvious (`nth`, `has`,
  `table.get` are O(n));
- a deprecation mechanism exists for 2.x (see §10: a doc-comment tag the
  checker turns into a warning).

---

## For 2.0 (additive)

### 5. Guards

A case can only match structure. A condition on the matched values needs an
`if` in the body, which falls through to nothing: the remaining cases cannot
be reached from it, so the code duplicates them or nests.

```text
classify = {
  0 -> "zero",
  n | lt 0 n -> "negative",
  _ -> "positive"
}
```

A guarded case does not count toward exhaustiveness (Maranget treats it as
possibly failing), so the last example still needs its `_`. Additive: `|`
is not valid in a pattern today. **Decision:** `|` (already a symbol; patterns
and type declarations never share a context) vs a keyword (`n when lt 0 n ->
…`; `if` is taken by `core.if`, and any new keyword breaks programs using it
as a name).

### 6. Data structures

The library has lists, `table` (association list, O(n)), `hashmap` and `set`
(unordered), `heap`. Missing, and reimplemented in the examples:

- **Ordered map and set** (balanced tree: weight-balanced or red-black):
  ordered traversal, `min`/`max`, range and split queries, `lookupLT`/`GE`.
  Same container names as `hashmap`/`set`; takes a comparator like `heap`.
- **Indexed sequence** with O(log n) `get`/`set`/`push`/`pop` at both ends
  (finger tree or RRB; a size-balanced tree is the cheap version). Grids and
  dynamic programming over lists are O(n) per access today, or go through
  `hashmap` keyed by index.
- **Queue/deque** (banker's queue): BFS is ubiquitous and currently written
  with two lists by hand. Subsumed by the indexed sequence if that is done.
- Smaller: a pure PRNG module (`random`: splitmix64 over a seed, `next`,
  `range`, `shuffle`; `random-chisquare.þ` already has one), a parser
  combinator module (`json` contains a private one).

All of these want §1 first so their representation is abstract.

### 7. Language server

Present: diagnostics, hover with doc comment, inlay hints, go to definition,
code actions. Missing, in order of how much they are used:

1. **Completion**: in-scope names with types, `module.` members, constructors
   in patterns, missing cases of a match (a code action, from the
   exhaustiveness checker's witnesses: "add missing cases").
2. **Find references** and **rename** (local and module bindings; rename
   across the files of a project).
3. **Document symbols** (outline) and **workspace symbols**.
4. **Signature help** while typing an application.
5. **Semantic tokens**: constructor vs type vs value vs module, partial `!`
   names, overloaded uses.
6. **Formatting**, once §8 exists.

Editors: Zed (full), nano and micro (highlighting). A **VS Code extension**
(TextMate grammar + LSP client) reaches the largest audience; the tree-sitter
grammar in `etc/zed/grammars` also serves Neovim and Helix with a query file
each.

### 8. `thunky fmt`

One canonical layout: indentation of `let` lists and multi-case lambdas,
spacing around `->`, `,` and operators, line breaking of long pipes. Needs
comments in the syntax tree (attached to nodes) and the token spans from the
last commit. Fixing the style is a one-time decision that 2.0 is the right
moment for: the library, examples and docs are reformatted once.

### 9. `thunky test`

`examples/core_tests.þ` is a hand-rolled harness. A convention:

```text
thunky test [paths]      -- runs every module binding named test… in the
                         -- given files, or in tests/ and beside them
```

A test is `Bool`, or `List [String, Bool]` for a table of cases; a failure
prints the name, the location and, for `equal`-based helpers
(`test.expect expected actual`), both values. Exit status 1 on failure.
`core_tests.þ` becomes its first user. Later: property tests with the §6
PRNG and shrinking.

### 10. `thunky doc` and doc comments

The language server already reads a documentation comment for hover. Make
its syntax part of LANGUAGE.md, and generate a module's reference (signature,
comment, export list from §1) as Markdown. STDLIB.md's per-module tables can
then be generated or at least checked, ending a class of doc drift. A
`@deprecated message` tag (or similar) gives §4 its deprecation warnings.

### 11. Diagnostics

- **Warnings**: unused `let` and module-private bindings (after §1), unused
  pattern variables (suggest `_`), a `let` that shadows an import, a
  signature-less top-level binding (opt-in).
- **"Did you mean"** for unknown names, constructors, modules, and for a name
  that exists in a module not imported ("`map` is in `list`: add
  `import list`", with a code action). The import rule is the most common
  error for newcomers by construction.
- **Common type mistakes** with golden tests (TYPES-V2-DESIGN.md, "main
  risk"): swapped threshold-first arguments, tuple for list, a missing
  argument in a pipe stage.
- `--werror`, and `--no-warn=<kind>`.

### 13. Projects with more than one directory

A module is found beside the program, in the working directory, or in the
library; there are no subdirectories and no search path. Enough for one-file
programs, short for a project of any size.

- Option A: `--path dir` (repeatable) and `THUNKYPATH`. Additive, no syntax.
- Option B: hierarchical names, `import parse.lexer` for `parse/lexer.þ`.
  Conflicts with qualified access `m.x` in expressions (`parse.lexer.token`):
  needs an alias form (`import parse.lexer as lexer`), i.e. new syntax.
- Option C: a project file (`thunky.toml` or a `project.þ`) naming roots;
  the start of a package story. Out of scope for 2.0 beyond the root.

Recommendation: A for 2.0; B is the one to decide now if it is ever wanted,
since `as` in imports and the meaning of `a.b.c` are syntax.

---

## 2.x

### 12. REPL and one-liners

`thunky -e 'import list in sum (range 1 101)'` and an interactive `thunky
repl` (`:t expr`, `:i name`, `:load file`, bindings accumulated as a `let`).
The checker already infers per binding group; the REPL's state is a growing
declaration list.

### 14. Performance

The worklog (docs/implementation/IMPROVEMENTS.md) has the plan; the type
checker now provides what it lacked:

- the remaining half of item 1, not building thunks for strict builtins'
  operands;
- a strictness analysis over Core, using types to know which arguments are
  numbers;
- native `BigInt` and `HashMap`/indexed-sequence primitives behind the
  abstract types of §1;
- a memory limit flag and a clean "out of memory" error instead of the Go
  runtime's.

Not release blockers, but a published table of `bench/` numbers per release
makes regressions visible.

---

## 15. Release engineering

- **Stance.** README calls Thunky a toy "not to be depended on". A release
  that promises semver says otherwise; reword the introduction and
  Contributing accordingly (or keep the stance and say semver is the
  only promise).
- **Merge** `v2` to `master` (57 commits ahead; `master` is at 1.5.0, and the
  site deploys from it, so it shows 1.x docs until then). Versioned docs on the site (1.x kept at `/v1/`).
- **Compatibility tests**: the golden suite and the docs snippets are the
  conformance suite; tag them as such so a breaking change shows up as a
  golden diff in review.
- **Fuzzing**: `go test -fuzz` on the lexer, parser and checker (the
  soundness test covers only the golden corpus): no input should yield exit
  status 70.
- **Docs**: MIGRATING.md complete for rc→2.0 as well as 1→2; the tutorial
  rerun against the final language; OPEN-QUESTIONS.md empty or explicitly
  deferred to 3.

---

## Out of scope for 2

Recorded so they are not re-litigated per item:

- **Records / named fields.** Left out of 2.0 by TYPES-V2-DESIGN.md. Additive
  later (record declarations, field access, update syntax).
- **Type classes.** The library's answer is explicit comparators plus
  overloading by import; generic code over "any ordered type" passes
  `compare`. A change of the type system's character; 3.0 if ever.
- **An integer type.** `Number` is binary64, integers exact to 2⁵³; `bigint`
  covers the rest. Splitting `Number` breaks every program.
- **FFI, concurrency, a package registry.**

---

## Decisions needed, in order

1. Module interface syntax (§1).
2. Escape syntax and raw form (§2); negative literal form (§2).
3. I/O model: extend, command list, or `IO` (§3).
4. Guard syntax (§5).
5. Hierarchical module names: now, or never in 2 (§13).
6. Stance in README (§15).
