# Changelog

Notable changes to Thunky. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow
[semantic versioning](https://semver.org/spec/v2.0.0.html), where the public
interface is the language, the standard library, and the command line.

## [Unreleased]

### Removed

- The transitional design documents V2-RELEASE-PROPOSAL.md,
  TYPES-V2-DESIGN.md and LINEAR-DESIGN.md: what is still open moved to
  docs/OPEN-QUESTIONS.md, the rest is in LANGUAGE.md, STDLIB.md and this file.
- `examples/interpreter`, the Thunky interpreter written in Thunky, deprecated
  since 2.0.0-rc1 (it no longer parsed the library's modules).

### Changed

- **Breaking:** `div` and `mod` are total, like `fdiv` and `fmod`: a divisor
  that truncates to zero gives an infinity or `NaN` (`div 0 10` is `+Inf`,
  `mod 0 10` is `NaN`), and so does an infinite operand, instead of a run-time
  error. Operands beyond ±2⁶³ are no longer an error either. Arithmetic has no
  run-time errors left.
- **Breaking:** a module's internal declarations follow `where` instead of
  `internal`: `module <interface> where <internal declarations>`. `where` is a
  keyword, `internal` no longer is. By convention, and in `thunky fmt`, the
  declarations of both sections are indented one level; the library and the
  examples are reindented.
- Faster evaluation: about 3.4× on the benchmarks and 2–6× on the larger
  examples, from a strictness analysis, evaluating demanded arguments and
  operands in place, matching `x > { … }` without a closure, inlining small
  library functions (`if` becomes a match), applying `a -> b -> …` to all its
  arguments at once, and fewer allocations per call
  (bench/README.md has the table).
- A value that depends on itself (`let x = add 1 x in x`) is reported as a
  run-time error instead of looping.
- Run-time traces (`while reducing: …`) list `let` and module bindings only,
  no longer pattern variables: binding those without a named wrapper was a
  large part of the speed-up.

## [2.0.0-rc5] — 2026-12-08

### Added

- A language server, `thunky --lsp`: diagnostics as you type (unsaved text
  included; a module is checked on its own, and an error in an imported module
  shows on the import), the type of a name on hover with its documentation
  comment, completion (the names in scope at the cursor with their types and
  documentation, a module's public names after `module.`, the modules an
  import clause can name; while the text does not parse or check, from its
  last version that did), find references and document highlights, rename
  (across the open documents and the source files of the document's
  directory and the workspace folder; refused for library and builtin names,
  for a name of the wrong case or `!` mark, and when the renamed files would
  have more errors), document symbols (a module's declarations, or a
  program's top-level let bindings, with the lets nested in each binding and
  the constructors in each type, and their types), workspace symbols (the
  declarations of every file, matched by subsequence), signature help (the
  type of the function being applied, the argument being written
  highlighted, found in the text before the cursor so that it works while
  the call is unfinished), semantic tokens (functions and variables told
  apart by type, parameters, constructors, types, type variables, modules;
  declaration and defaultLibrary modifiers), inlay hints for
  bindings without a signature, go to
  definition (the
  standard library is copied to the user cache directory so it can be opened),
  and code actions: add the cases a match misses (one per missing value, from
  the exhaustiveness check, with the body `unreachable "TODO"`), add the
  inferred signature, qualify an ambiguous name,
  remove an unused import, fix the `!` of a local binding, unnest
  `f a (g b (h c))` into `f a < g b < h c` or `c > h > g b > f a` (never
  piping into `prepend`/`append`), and rewrite the
  lambda at the cursor point-free (the `pointfree` command's transformation,
  offered only if the file still type-checks afterwards, with `core` imported
  if its combinators are used).
- The Zed extension starts it (a Rust part, `etc/zed/src/lib.rs`, that runs the
  `thunky` on the PATH).
- Negative number literals: a minus sign glued to the digits is part of the
  literal (`-3`, `-0.5`), in expressions and patterns (`{ -1 -> … }`). There is
  still no minus operator; `f x-1` is `f x (-1)`.
- Number literals with an exponent (`1e9`, `2.5e-3`), hexadecimal (`0xFF`) and
  binary (`0b1010`).
- Internal module declarations: a module may end with `internal` and
  declarations visible only inside it. The module is one scope; an import sees
  only the declarations before `internal`. An internal type the interface
  names is exported abstract, by name without its constructors. A qualified
  use of an internal name is the error "x is internal to module m".
  `internal` is a keyword.
- `bigint.bitLength`: the number of bits of an integer's magnitude.
- Builtins `exp`, `log`, `sin`, `cos`, `atan2`; in `math`, `pi`, `tan`,
  `asin`, `acos`, `atan`, `logBase`, `log2`, `log10` (exact on exact
  powers), `floorDiv`.
- `list`: `pairwise`, `indexed`, `group`, `dropWhileEnd`, `stripSuffix`,
  `unzip3`, `maximumOn`, `minimumOn`; `hashmap.get!`; `heap.topOr`;
  `result.allOk`; `text.trimStart`, `trimEnd`; `mat2.adjugate`;
  `bigint.gcd`, `isqrt`, `min`, `max`, `isEven`, `isOdd`; `bigfloat.parse`,
  `toNumber`, `abs`, `pow`.
- STDLIB.md states the cost of the operations where it is not obvious.
- Modules `treemap` and `treeset`: ordered maps and sets, as weight-balanced
  trees carrying their comparator like `heap` (`treemap.empty compare`). The
  `hashmap`/`set` operations, an O(1) `size`, and `minimum`, `maximum`,
  `uncons`, `lookupLT`/`LE`/`GT`/`GE`, `split`, `range`, all O(log n).
- Module `queue`: double-ended queues (banker's deques), O(1) amortized at both
  ends: `pushFront`, `pushBack`, `uncons`, `unsnoc`, `front`, `back`,
  `popFront`, `popBack`, with their `!` and `…Or` forms.
- Module `random`: L'Ecuyer's MRG32k3a, exact on float64, as a pure generator
  threaded by hand: `seed` (from any hashable value), `next`, `range`,
  `numbers` (the infinite list of draws), `shuffle`.
- Module `parser`: parser combinators over strings, sequenced in pipes
  (`succeed f > keep p > skip q`), backtracking choice, repetition, `chainLeft`
  and `chainRight`; `parse` reports the furthest failure as "line L, column C:
  expected …".
- `thunky fmt [--check] [files…]`: the canonical layout of
  docs/FMT-PROPOSAL.md (tabs, 100 columns, sorted imports, flat when it fits,
  hugging and hanging otherwise). Comments are kept in place; the result is
  checked to parse to the same tree with the same comments, or the file is
  left alone. `etc/fmt-preview.sh` formats the whole repository into
  `fmt-preview/` for review, without touching the sources.
- Escapes in `"…"` strings: `\n`, `\t`, `\r`, `\\`, `\"` and `\u` followed by
  one to six hexadecimal digits, read greedily (`\ue9`, `\u1F600`; `\u0000e9f`
  is `é` then `f`). `'…'` strings stay raw.

### Changed

- **Breaking:** `pointfree` is a subcommand, `thunky pointfree`, like
  `thunky fmt`; the separate `cmd/pointfree` command is removed.
- `json.parse` is written with `parser`, and its errors say where by line and
  column: "invalid JSON at line 3, column 2: expected a value" (was an offset
  and a reason).
- **Breaking:** the library's helpers are internal, and its container and
  number types are abstract: `Heap`, `HashMap`, `Set`, `Table`, `BigInt`,
  `BigFloat`, `linsys.System` export no constructors; `bigint`'s limb
  arithmetic (`magAdd`, `normalize`, `order`, …), `json`'s parser and printer
  helpers, `bit.powerOfTwo` (use `pow k 2`), `bigfloat.round`, `align` and
  `order`, and a few others are no longer importable.
- **Breaking:** the standard library's names and argument orders, frozen for
  2.0 (V2-RELEASE-PROPOSAL.md §4):
  - renamed: `maybe`/`result` `withDefault` → `valueOr`, `fmap` → `map`;
    `maybe.cat` → `somes`; `math.even`/`odd` → `isEven`/`isOdd`;
    `bigint.sign` → `signum`; `bigfloat.fromInt` → `fromBigInt`;
    `text.stringToLower`/`stringToUpper` → `lowercase`/`uppercase`,
    `digitToInt`/`intToDigit` → `digitValue`/`digitChar`, `toNumber(!)` →
    `parseNumber(!)`; `bit.size` → `modulus`; `matrix.rows`/`cols` →
    `rowCount`/`colCount`; `comb.cross` → `cartesian`; `list.hasSub`,
    `startsWith`, `endsWith` → `hasInfix`, `hasPrefix`, `hasSuffix`;
    `anyMatch`/`allMatch`/`noneMatch` → `any`/`all`/`none`;
  - one replace family: `replace old new` replaces every occurrence of a
    sublist, `replaceOne` the first, `replaceWith`/`replaceOneWith` runs
    satisfying a predicate (were `replaceAllSub`, `replaceSub`,
    `replaceAllWith`); the element `replace`/`replaceAll` are gone
    (`replace [x] [y]`);
  - `list.foldl` is strict (the former `foldlStrict`, which is gone);
  - `bigint.fromString` → `bigint.parse : String -> Maybe BigInt`, strict
    (an optional `-` and digits, nothing else), and `parse!`;
  - reordered so the subject comes last: `set.difference x s` is s \ x,
    `set.isSubset` → `isSubsetOf b a` (a ⊆ b), `heap.union other h` keeps
    `h`'s comparator, `linsys.addEquation e s`;
  - `bit.toBits`/`fromBits` are most significant first;
  - removed: the `table` module (use `hashmap`, or `list.lookup` on pairs),
    `json.toTable`, `maybe.fromList` (`list.head`), `list.orList`/`andList`
    (`any id`, `all id`), `bit.bitAt` (`testBit`).
  - added: `list.dropLast` (the total `init`), `set.filter`,
    `hashmap.filterKeys`, `filterValues`, `hasValue`.
- Fixed: `math.isOdd` (was `odd`) returned `False` for negative odd numbers.

- **Breaking:** a backslash in a `"…"` string starts an escape. A literal that
  contained one is now an error ("unknown escape sequence") or, for `\n`, `\t`,
  `\r`, `\\`, `\"`, `\u…`, means something else; write the backslash as
  `\\`, or quote the string with `'…'`. (No program of the repository had one.)
- A letter, digit or `_` glued to a number literal is an error ("malformed
  number literal": `0x`, `1e`, `12ab`) rather than a number followed by a name,
  which could only ever be a type error.

- A module that cannot be found is reported at its import, as a located error.
- A diagnostic's underline covers the closing parenthesis of an expression
  whose last part is parenthesized (`f = add 1 (mul 2 3)`), and the opening
  one of a pattern or type that starts with one: every syntax node spans the
  tokens it was parsed from.
- "x was already defined" and "second signature for x" are the errors, at the
  second occurrence; "here" and "first one here" are the notes.

## [2.0.0-rc4] — 2026-12-07

### Added

- Linear algebra, in seven modules that overload the arithmetic names by type:
  `vec2`/`vec3` and `mat2`/`mat3` (tuples, closed forms: `cross`,
  `manhattan`, `det`, `inverse`, `solve`, the 24 cube `rotations`),
  `vector`/`matrix` (lists: `mul`, `pow`, `rref`, `rank`, `det`, `inverse`,
  `solve`, `solveMany`, `solveGeneral`, `nullSpace`, and the exact integer
  `detInt` and `solveInt`), and `linsys`, sparse systems over named unknowns.
  Design in docs/LINEAR-DESIGN.md.
- `math.fromDigits` and `fromDigitsBase`, the inverses of `digits` and
  `digitsBase`.
- A warning for an import the program or module never uses. Unused imports are
  removed from the library, the examples, the tests and the docs, and
  `etc/check-docs.py` fails a snippet that draws a warning.
- Type messages and `--dump-types` name aliases as written (`Vector`,
  `String`, `Matrix`) instead of their expansions, and an error message ends
  with the definition of each alias it shows: `(Vector = List Number)`.

### Changed

- **Breaking:** `crash` is removed, replaced by **partial lambdas**:
  `{! p1 -> e1, … }` may leave values unhandled, and must leave at least one.
  A value it does not handle stops the program with
  `head!: unhandled case: []`: the innermost named binding, the value, the
  location of the lambda's patterns and the trace. A binding is partial (and
  named with `!`) when it contains a partial lambda or mentions a partial
  binding. The library's `!` accessors are now compositions with `list.head!`
  and `maybe.value!` (`last! = last *> value!`), so their failures name those
  two; `text.toNumber!` and `result.value!` no longer print a custom message.
  The partiality messages read "f is partial (through …)" and "f! is not
  partial".
- LANGUAGE.md restructured as a reference: lexical elements, grammar, types,
  declarations and scope, expressions, partial functions, modules, evaluation,
  builtins, the command. The grammar is now complete (list and string
  patterns, `!` names, lambdas only at expression level), and number
  semantics, value printing, program execution and run-time errors are
  specified. The comparator material moved to STDLIB.md.
- **Breaking:** `bigint.fromDigits` takes digit values (`[1; 2; 3]`), as
  `bigint.digits` returns them, instead of digit characters; it is now the
  inverse of `bigint.digits`. `bigint.fromString` reads text.

### Fixed

- `div` and `mod` with a divisor that truncates to zero (`div 0.5 3`) crashed
  the compiler instead of reporting a division by zero; a non-finite operand,
  or one beyond ±2⁶³, is now a run-time error too.

## [2.0.0-rc3] — 2026-12-06

### Added

- `abort : String -> a`, a handled stop: it prints only its message and exits
  with status 1, and does not make its caller partial. `maybe.orAbort` and
  `result.orAbort` unwrap with it, for validating input.

### Changed

- **Breaking:** the `!` check covers every named binding, `let` bindings
  included, not only module bindings: a value or helper that can reach `crash`
  is named with `!` too. `!` now means "contains cases left unhandled". The
  examples, the tutorial and the reference validate their input with
  `orAbort` and match every case, so `!` remains only where a case is left
  unhandled on purpose.

## [2.0.0-rc2] — 2026-12-06

### Changed

- **Breaking:** the Go module path is `github.com/Castux/thunky/v2`, as Go
  requires of a major version 2: install with
  `go install github.com/Castux/thunky/v2@latest` (and
  `.../v2/cmd/pointfree@latest`). The plain path keeps resolving to 1.5.0.
  2.0.0-rc1 cannot be installed with `go install` by its tag.

## [2.0.0-rc1] — 2026-12-06

Thunky 2: static types. A major version: most v1 programs need mechanical
changes. Where v1 syntax
changes meaning, a v1 program fails to type-check rather than misbehaving.
The type system's design was recorded in docs/TYPES-V2-DESIGN.md (removed
before 2.0.0: LANGUAGE.md is the reference); questions still open are in
[docs/OPEN-QUESTIONS.md](docs/OPEN-QUESTIONS.md).

### Added

- **Static type checking** with Hindley–Milner inference and let-polymorphism.
  Every program is type-checked before it runs; a type error stops compilation
  with a located message naming what was checked, the expected type and the
  found one. Annotations are optional everywhere: a program with none is fully
  inferred. Types are erased; evaluation, laziness and memoization are
  unchanged.
- **Type declarations**: `type Shape = Circle Number | Rect Number Number`
  declares a nominal algebraic type with curried, positional, lazy constructors;
  `alias String = List Number` declares a synonym. Both may appear in any `let`
  or module, and a module's types and constructors are importable.
- **Signatures** `name : Type` in any binding list, checked with rigid type
  variables; holes `_` for partial signatures; polymorphic recursion through a
  signature; a signature's variables scope over its binding's body. Annotations
  `(e : T)` on any expression.
- **Exhaustiveness and redundancy checking** (Maranget's algorithm): a match
  that misses a case, naming it, or that has an unreachable case, is a
  compile-time error. Deliberate failures use the new builtin
  `crash : String -> a`.
- **The `!` mark for partial functions**: a module binding that can reach
  `crash` must be named with a trailing `!`, and a `!` name must be able to;
  the compiler checks both. The builtin `unreachable` crashes without marking
  its caller, for cases a coverage check cannot rule out.
- **Overloading by type across imports**: imports and the builtin module do not
  shadow one another; a name, or a constructor, defined by several is resolved
  by the type of each use, at the end of its binding group (so signatures
  decide), and an undecided use at the top level is an "ambiguous" error that
  lists the candidates. A unit's own declarations still shadow imports.
  `builtin.add` names a builtin explicitly.
- **Patterns**: constructor patterns nested to any depth, `p as x`, `_` as a
  true wildcard that binds nothing, and list and string literal patterns
  (`[]`, `[x]`, `[a; b]`, `"abc"`), sugar for the list constructors.
- **The builtin module**, `core/builtin.þ`, the one implicit import: it declares
  `Bool`, `List` and `String`, and the builtins' types as bodiless signatures.
- **Library**: `core`'s `type Ordering = Less | Equal | Greater` and
  `compare`, overloaded by every ordered type (`text`, `bigint`, `bigfloat`);
  new modules `result` (`type Result a e = Ok a | Err e`) and `set` (hash
  sets); `list.sortBy` (a stable merge sort), `sortOn`, `maximumBy`,
  `minimumBy`, `stripPrefix`; `text.toNumber` and `toNumber!`, which check their
  input; `maybe.toList`, `fromList`, `cat`; `math.divMod`, `isqrt`, `maxInt`.
- [docs/STDLIB.md](docs/STDLIB.md), the standard library reference, out of the
  language reference; on the site, a page per module and a sidebar whose groups
  fold.
- `--dump-types` prints every binding's type as signature lines; the
  playground's "Show types" does the same.
- `tests/cases` goldens for inference, type errors, exhaustiveness, algebraic
  types, overloading and the `!` mark; the harnesses read an optional
  `<name>.flags`.

### Changed

- **Breaking:** `Bool` is a type, `type Bool = False | True`; comparisons return
  it and `if` takes it. `true` and `false` are gone; `True` and `False` print as
  such.
- **Breaking:** `List` is a type, `type List a = Empty | List a (List a)`, with
  `alias String = List Number`. Lists are taken apart through `Empty` and
  `List h t` or literal patterns; `[h, t]` is a pair, not a list cell.
- **Breaking:** `[x]` is a one-element list; tuples have at least two fields.
  `[]` is the empty list.
- **Breaking:** `type Maybe a = None | Some a`, in `maybe`; `maybe.some`,
  `maybe.none` and `maybe.isMaybe` are gone, and `andThen` needs a function
  returning a `Maybe`.
- **Breaking:** `type`, `alias` and `as` are keywords; an identifier with an
  uppercase initial names a type or a constructor.
- **Breaking:** the standard library is reorganised around types, overloading
  and the `!` mark. Every public binding has a signature.
  - Accessors are total under their plain names and partial under `!` names:
    `head`, `tail`, `last`, `init`, `nth`, `maximum`, `minimum`, `heap.top`,
    `heap.pop` return a `Maybe` (`head!`, … crash with a message); `maybe.value`
    is `value!`. The `…Safe` names are gone; the `…Or` forms stay.
  - Containers share one interface (`empty`, `singleton`, `fromList`, `toList`,
    `isEmpty`, `size`, `has`, `get`, `getOr`, `hasKey`, `set`, `insert`,
    `remove`, `update`, `updateOr`, `keys`, `values`, `mapValues`, `union`):
    `table` is a declared type (`table.fromList`), `hashmap.keyValues` is
    `toList`, `list.contains` is `has`.
  - One sort: `list.sortBy` over an `Ordering` comparator replaces `sortWith`
    (whose quicksort was O(n²) on sorted input), `heap.sortBy`/`sortAsc`/
    `sortDesc` and `text.sortStrings`/`ltString`/`gtString` (now `text.sort`
    and `text.compare`).
  - `heap` carries its comparator: `heap.empty compare` is a min-heap,
    `heap.empty (flip compare)` a max-heap; `insert x h`, `uncons h`, `union`.
  - `big` is split into `bigint` and `bigfloat` with plain names
    (`bigint.add`, `bigfloat.sqrt`); `compare` returns an `Ordering`. `bit`
    drops its `b` prefixes (`bit.and`).
  - `text.stringToInt` and `stringToFloat`, which silently misread bad input,
    are replaced by `toNumber` and `toNumber!`. `json.parse` returns a
    `Result` with the offset and reason of an error (`parse!` crashes with
    them); `json.typeOf` is gone.
  - The sublist functions that work on any list moved from `text` to `list`:
    `join` (was `list.intercalate`), `split`, `splitOne` (now returning
    `Maybe [before, after]`), `startsWith`, `endsWith`, `hasSub` (was
    `containsSub`), `replaceSub`, `replaceAllSub`, `splitWith`, `splitOneWith`,
    `replaceOneWith`, `replaceAllWith`, `padLeft`, `padRight`.
  - `maybe.default` is `withDefault`, `mapDefault` is `fold`; `list.splitEqual`
    is `chunksOf`; `hashmap.nub` is gone (`set.fromList *> set.toList`).
  - `text.format` takes a list of strings (`%v` is gone; render values with
    `string`); `text.render`, `list.isList`, `list.cons` and `list.emptyList`
    are gone; `bit.testBit` returns a `Bool`.
- `show` tells a tuple from a list: a 2-tuple is no longer a list cell at run
  time, so `[1, []]` prints as a pair and a one-element list as `[1]`.
  Constructor values print as written: `Some (Rect 2 3)`.
- `hashmap.fromList` is a strict left fold, so a long list no longer nests one
  call deep per pair. For a repeated key the last pair now wins.
- The language reference gains chapters on types, type declarations, and
  signatures and annotations; the implementation notes gain "3b. Type
  checking". Diagnostics print module paths with forward slashes on every
  platform.

### Deprecated

- `examples/interpreter` (Thunky in Thunky): no longer kept in step with the
  language; it does not implement overloading by type.

### Removed

- The run-time errors that typing makes impossible: a non-number passed to
  arithmetic, applying a non-function, a match with no matching case, `write`
  of something that is not a string. They remain in the machine as guards.

## [1.5.0] — 2026-12-05

A breaking rename in the standard library, released as a minor version, as
1.2.0 was.

### Added

- `comb.sequences k l`: all lists of length `k` drawn from `l`, with
  repetition, in lexicographic order.
- `math.digitsBase b n`: the digits of `n` in base `b`. `math.digits` is now
  `digitsBase 10`.

### Changed

- **Breaking:** `comb.crossPairs` is renamed `comb.cross`. Same function, same
  2-tuples in the same order.
- The documentation site shows the language reference as its own sidebar
  section, one page per numbered chapter, like the tutorial. `LANGUAGE.md`
  stays a single file. Links into it, including old `?page=language#…` links,
  land on the chapter that holds their anchor.

## [1.4.1] — 2026-12-04

### Fixed

- Loops no longer leak memory. A loop that reaches its next iteration through
  `if`, through a parameter passed on unchanged (as in `foldr`), or through a
  composition such as `list.find`'s `filter p *> headSafe` used to keep every
  iteration, or every list cell it had scanned, alive until it ended. `find`,
  `filter`, `anyMatch` and similar loops over a million elements dropped from
  0.5–1.9 GB to about 12 MB and run 1.4 to 3 times faster; Project Euler 30 and
  52 went from 40–47 s and over 300 MB to under 10 s and 14 MB.

### Changed

- A run-time error inside a branch reached through `if` no longer lists `if`'s
  pattern variables in the reduction trace (`r → f → f → f → t` is now `r`).

## [1.4.0] — 2026-12-04

### Added

- `list.foldlMaybe f acc l`, a strict left fold with early exit: `f acc x`
  returns a `maybe`, and the first `none` makes the whole fold `none` without
  forcing the rest of `l`, which may be infinite. Each new accumulator is forced
  to WHNF like `foldlStrict`, so a long list runs in constant depth.
- `core.pair` (`pair a b = [a, b]`), the constructor matching `first` and
  `second`. `list.zip` is `zipWith pair`, and `pointfree` emits `pair` rather
  than `list.cons` for a 2-tuple that is not a list (and rewrites `curry id`
  to `pair`).

### Changed

- The standard library and the examples write truth values as `true` and
  `false` instead of `1` and `0`, except in patterns, where a name binds
  instead of comparing. No values change: `true` is `1`. `maybe` now imports
  `core` for them. LANGUAGE.md §6 states the convention.
- Tutorial chapter 13 builds its pair with `pair` instead of `curry id`.

## [1.3.0] — 2026-12-03

### Added

- `core.dup` (`dup f x = f x x`, the W combinator) and `core.applyTo`
  (`applyTo a f = f a`, the pipe as a function). `pointfree` uses them for
  what it used to print as `ap f id` and `flip id a`.
- `pointfree`, a separate command (`go install github.com/Castux/thunky/cmd/pointfree@latest`)
  that rewrites a lambda expression into point-free form built from the `core`
  combinators, printed with `*>`/`>` (or `<*`/`<` with `--math`). See
  [docs/POINTFREE.md](docs/POINTFREE.md).

## [1.2.0] — 2026-12-03

Breaking changes to the standard library, released as a minor version.

### Changed

- **Breaking:** `comb.pairs` yields 2-tuples `[a, b]` rather than two-element
  lists `[a; b]`, so a `[a, b] -> …` pattern destructures its output directly.
  Same pairs, same order. `comb.choose 2` still yields lists. It is also a direct
  recursion now rather than `choose 2`, and no longer builds `[chosen, rest]`
  intermediates.
- `hashmap` and the rest of the standard library write multiway conditionals as
  `if c1 x1 < if c2 x2 < x3` instead of `when` / `elseWhen` / `default`. No
  results change, but hashmap operations get much faster: a lookup-heavy
  program went from 32 s to 23 s. The docs now recommend this form.

### Removed

- **Breaking:** `maybe.elseWhen`. Use an `if` chain with the left pipe; for a
  `maybe` result, wrap the branches: `if c1 (some x1) < if c2 (some x2) < none`.
  `maybe.when` stays.

### Fixed

- The `comb` example in the language reference showed `crossPairs` output as
  lists; it yields tuples.

## [1.1.0] — 2026-12-02

### Added

- `thunky <path> [input]`: an optional input file that `stdin` and `bstdin` read
  from instead of standard input.

## [1.0.1] — 2026-12-02

### Fixed

- `thunky --version` reports the module version (e.g. `v1.0.0`) when installed with
  `go install github.com/Castux/thunky@v1.0.0`; it used to print `dev`.

## [1.0.0] — 2026-08-17

First public release.

### Added

- `--version` and `--help`. Both used to be rejected as unknown flags.
- Prebuilt binaries for Linux, macOS and Windows on amd64 and arm64, published
  from a tag, and `go install github.com/Castux/thunky@latest`. The module path
  changed from `thunky` to `github.com/Castux/thunky` to make that possible.
- A documented exit-code contract: `0` success, `1` an error in the program,
  `2` a bad command line, `70` a failed assertion inside the compiler.
- The site gains link-preview metadata, a 404 page, a sitemap, and icons; the
  playground's share links now carry standard input, the dump stage and any
  local modules, not just the program text.
- CI runs the golden suite, the standard-library suite and the documentation
  snippet checker on Linux and Windows, and the Pages deploy is gated on them.
- A headless-browser test of the site (`web/page-smoke.mjs`), covering the
  documentation shell, a runnable snippet, the playground, and share-link
  round-trips. No dependencies: it speaks the DevTools protocol directly.
- The standard-library suite grew from 471 to 575 assertions and now covers
  every binding documented in the language reference. An API audit found 73
  documented bindings with no assertion; all of them worked, and all of them
  are now pinned.

### Changed

- Diagnostics now go to **standard error** rather than standard output, so
  `thunky prog.þ > out.txt` captures only what the program printed. Colour
  detection already looked at stderr, so redirecting used to write ANSI escapes
  into the file.
- Columns and caret widths in diagnostics are counted in characters rather than
  bytes, which was wrong on any line containing non-ASCII.
- CodeMirror and marked are served from the site itself rather than from two
  CDNs, so the site is genuinely self-contained and makes no third-party
  request.
- Advent of Code puzzle inputs are no longer in the repository, as Advent of
  Code asks. The solutions remain; bring your own input.

### Fixed

- `div` and `mod` by zero crashed with a Go panic and a goroutine dump instead
  of a located runtime error.
- A numeric literal too large for a 64-bit float panicked out of the lexer,
  past the parser's recovery, as a Go stack trace. It is now a diagnostic.
- Any remaining assertion failure inside the compiler is reported as an
  internal-compiler-error bug report rather than a bare crash. (A stack
  overflow on pathologically deep input remains fatal: Go cannot recover one.)
- An unterminated string literal was reported as `unexpected character '''`,
  and a stray non-ASCII character was sliced one byte wide into mojibake.
- The README's flagship example used the half-open `range` where it meant
  `rangeIncl`, so it printed non-primes, and its insertion sort had its
  branches swapped, so it sorted descending.
- Every CodeMirror editor on the site was a keyboard trap: Tab indented and
  nothing moved focus out. Escape now blurs.
- `tests/run.ps1` silently reported success while running no tests at all under
  Windows PowerShell 5.1, and once that was fixed, fed every program a spurious
  BOM on standard input.
- Every share link in the older `#code=` format, and the uncompressed `#u=`
  fallback, failed to load: restoring one touched a `let` binding declared
  below the bootstrap, and the resulting error was reported to the user as a
  corrupt link.
- `stdin` and `bstdin` compiled to an identical `PushConst` of a live stream
  object, so the two were indistinguishable in a bytecode dump. They now have
  their own opcodes, which had been implemented but never emitted.

## [v0] — earlier

The pre-1.0 history: the language, the standard library, the G-machine
backend, the documentation and the playground, developed together over 450-odd
commits. See the git log.
