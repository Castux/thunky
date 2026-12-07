# Thunky 2.0: what stands between rc and release

Working plan from 2.0.0-rc4 plus the unreleased language server. Items are
**decided**, **done**, **declined**, **deferred**, or carry an open
**Decision**.

## Summary

Leaving rc means freezing the public interface — the language, the standard
library and the command line (CHANGELOG.md) — under semantic versioning. The
ordering principle follows from that: **whatever would be a breaking change
must land before 2.0.0**; everything additive can ship in 2.x.

| # | Item | Status |
| --- | --- | --- |
| 1 | Module interfaces: private bindings, abstract types | **Decision**: syntax (5 options below) |
| 2 | String escapes, negative / exponent / hex / binary literals | **done** (b241a8a) |
| 3 | I/O model | **deferred** (out of scope for now) |
| 4 | Standard library freeze audit | audit below; **Decision** per item |
| 5 | Guards in lambda cases | **declined** |
| 6 | Data structures: ordered map/set, deque, `random`, parser combinators | **decided**; indexed sequence: question answered below |
| 7 | Language server completeness | **decided** (no VS Code extension) |
| 8 | `thunky fmt` | **Decision**: the canonical layout (proposal below) |
| 9 | `thunky test` | **declined** |
| 10 | `thunky doc`, doc comments | **declined** |
| 11 | Diagnostics: more warnings, suggestions | **deferred** |
| 12 | REPL / `-e` | **declined** |
| 13 | Multi-directory projects | **deferred** |
| 14 | Performance | **decided** (2.x, not blocking) |
| 15 | Release engineering, stance, versioned docs | **decided** |
| — | Records, type classes, an integer type, FFI, packages | out of scope for 2 |

Order of work: §2 (done) → §1 → §4 (needs §1 for the private names) → §6
(needs §1 for abstract types) → §8 → §7 → §15; §14 alongside.

---

## 1. Module interfaces

Why it blocks: every library module exports its internals (about 73 names,
§4.6), six types export their representation (`HashMap`, `Set`, `Heap`,
`Table`, `BigInt`, `BigFloat`, plus `linsys.System`), and leaked names pollute
overload sets (`json.hexDigits` and `bit.hexDigits` are a real ambiguity
today). Abstract types are also what lets a 2.x replace `bigint` or `hashmap`
by a native implementation (§14).

Two things to express: **which bindings are private**, and **which types are
abstract** (name exported, constructors not). Requirements for "seamless": no
change to a module that wants everything public; the interface readable at a
glance; works with overloading, `--dump-types`, hover and STDLIB.md checks.

### Five syntaxes

**A. Export list in the header.**

```text
module empty, insert, pop, top, Heap
  -- Heap without (..) is abstract; Maybe(..) would export the constructors
type Heap a = Heap (a -> a -> Ordering) (HeapTree a),
…
```

`module` with no list keeps today's meaning. One place to read the interface,
checkable against STDLIB.md. Cost: names written twice; a long list for
`list` (~120 names); the list and the declarations drift apart until the
checker complains (it would: an exported name with no declaration is an
error).

**B. The signature is the export.** A binding with a signature is public, one
without is private. Abstract types: a bodiless type head `type Heap a` in the
module exports the name only, and the full declaration follows privately:

```text
type Heap a,                                   -- exported, abstract
type Heap a = Heap (a -> a -> Ordering) (HeapTree a),
empty : (a -> a -> Ordering) -> Heap a,        -- public
empty = cmp -> Heap cmp Leaf,
merge = …                                      -- private: no signature
```

Public bindings already have signatures. Cost: most internals have one too
and would have to lose it; a signature then means two things, and a private
helper can no longer carry its type as documentation. Breaking for any module
whose unsigned bindings are imported elsewhere.

**C. `let` around the module.** Existing syntax, no keyword:

```text
import core, list in
let
  type HeapTree a = Leaf | Node Number a (HeapTree a) (HeapTree a),
  merge = …,
  rankOf = …
in module
  type Heap a = Heap (a -> a -> Ordering) (HeapTree a),
  empty = …,
  insert = …
```

What the `let` declares is private, by the scoping everyone already knows.
Abstract type: declare the type in the `let`; a private type that appears in
a public signature is exported by name only (`heap.Heap` usable in
signatures, its constructors not). The interface is the `module` part.
Cost: `let` scoping is one-way — a private helper cannot call a public
binding (json's `parseValue` calling a public `parse` would have to move into
the `let`, with a public re-export `parse = parseImpl`). Also a program and a
module start differently than today only when they use it.

**D. A `private` keyword on declarations.**

```text
module
private merge = …,
private type HeapTree a = …,
abstract type Heap a = Heap …,
empty = …
```

Familiar (Swift, Kotlin, Scala). Cost: two keywords (`private`, `abstract`),
both of which break any program using them as names (none in the corpus);
the interface is scattered through the file.

**E. A naming convention the compiler enforces: a leading underscore.**

```text
module
_merge = …,                       -- private: initial _
type Heap a = _Heap (a -> a -> Ordering) (_Tree a),
empty = cmp -> _Heap cmp _Leaf
```

Names starting with `_` are private (Go's capitalisation rule, Dart's `_`).
Constructors would need the lexical rule relaxed to allow `_Upper` as a
constructor name, which then makes `Heap` abstract by construction. Zero
syntax, visible at every use site. Cost: renames every internal (73 names,
plus their uses), and `_Upper` blurs the one global lexical rule (an uppercase
initial is a type or constructor).

**Recommendation: C**, with A as the alternative. C reuses `let` exactly,
puts the interface in one block, and needs no keyword; its one-way scoping is
the only friction and is rare in the library (to be counted per module before
committing). A is the most explicit and the easiest to check mechanically.

Whichever is chosen: `--dump-types` and hover show only the public interface
of an imported module; `etc/check-docs.py` checks STDLIB.md's tables against
it; the unused-binding warning (§11) gets private bindings for free.

---

## 2. Lexical gaps — done

Decided and implemented in b241a8a:

- `"…"` decodes `\n \t \r \\ \"` and `\uX…` (1–6 hex digits, greedy, a Unicode
  scalar value); any other escape is an error. `'…'` is raw (option B).
  Breaking only for a `"…"` literal containing a backslash: none in the
  repository.
- `-` glued to digits is part of a number literal, in expressions and patterns
  (option A); `- 1` stays an error.
- Exponents (`1e9`), hexadecimal (`0xFF`) and binary (`0b1010`); no digit
  separators.
- A name character glued to a literal is a "malformed number literal" (`0x`,
  `1e`, `12ab`): previously a number followed by a name, always a type error.

Updated with it: LANGUAGE.md §2, STDLIB.md (`text` constants), the tutorial,
MIGRATING.md, CHANGELOG, the library and examples (negative constants written
as literals), `pointfree`'s string printing, and the four highlighters
(CodeMirror, micro, nano, tree-sitter-thunky `b5431da`, pinned in
`etc/zed/extension.toml`; that commit is not pushed yet).

---

## 3. The I/O model — deferred

Out of scope for now. Note for later: adding builtins is additive, changing
the model is not; the options (extend the current model / a command list as
the program's value / an `IO` type) are kept in the history of this file.

---

## 4. Standard library freeze audit

Every public name becomes permanent. This is the full audit of STDLIB.md and
`core/*.þ`, with corpus usage counted over `examples/`, `tests/` and the
aoc2026 programs. "N/Ff +Mct" = N uses in F files, plus M in
`examples/core_tests.þ`. Tags: **fix / rename / remove / add / reorder /
doc**; **[choose]** marks an item with several reasonable answers.

### 4.0 Defects (fix before freezing)

| # | Where | Problem | Action |
| --- | --- | --- | --- |
| D1 | `math.odd` | `eq 1 (mod 2 n)`, and `mod` truncates: `odd -3` is `False` (verified) | **fix**: `neq 0 (mod 2 n)` |
| D2 | `bigint.fromString` | drops non-digits silently: `"12x3"` → 123, `""` → 0 (verified) | **fix** with N10 |
| D3 | STDLIB `filter`, `filterIndex` | predicate "returns `1`" | **doc**: `True` |
| D4 | STDLIB `product` | "`True` for `[]`" | **doc**: `1` |
| D5 | STDLIB list accessors | "each comes in three forms" is false for `tail`, `init`, `uncons`, `maximumBy`, `minimumBy` | **doc**, or add (P1, P2) |
| D6 | `list.þ` comment on `nub` | points to `hashmap.nub`, which no longer exists | **doc** |
| D7 | `list.þ` comment on `headOr` | `(head x)` where `head! x` is meant | **doc** |
| D9 | `math.factorial` | diverges on a negative or fractional argument | **doc**, or `abort` |
| D10 | `json.toTable` | a non-object silently becomes an empty table | see N13 |

### 4.1 Naming families

**N1. split/replace: one scheme** **[choose]**. Today `split` leaves "all"
unmarked and marks "first" with `One`; `replace` does the opposite (`All`
marks all), and `replaceOneWith` mixes both.

| name | needle | how many |
| --- | --- | --- |
| `split`, `splitOne` | sublist | all, first |
| `splitWith`, `splitOneWith` | predicate run | all, first |
| `replace old new`, `replaceAll` | element | first, all |
| `replaceSub`, `replaceAllSub` | sublist | first, all |
| `replaceOneWith`, `replaceAllWith` | predicate run | first, all |

- **A** (recommended): rule "sublist needle; `One` = first only; `With` =
  predicate run". `replaceAllSub` → `replace`, `replaceSub` → `replaceOne`,
  `replaceAllWith` → `replaceWith`; element `replace`/`replaceAll` removed
  (`replace [x] [y]` covers them; old uses fail to type-check, never
  silently). `remove`/`removeAll` stay (container name).
- **B**: as A, element forms kept as `substitute old new` (all).
- **C**: status quo, the 2×3 matrix documented.

Cost: about 2 real uses, +20ct.

**N2. `hasSub`** **[choose]**: keep / `contains` / `hasInfix`. 0 +4ct.
(`contains` next to `has` is subtle.)

**N3. Quantifiers** **[choose]**: `anyMatch`/`allMatch`/`noneMatch` →
`any`/`all`/`none`, keep `orList`/`andList`; or keep all. (`none` next to
`None` reads poorly.) allMatch 8/8f +7ct, others ≤1 real use.

**N4. `maybe.withDefault`, `result.withDefault` → `valueOr`** (**rename**):
the `…Or` convention, pairs with `value!`. Alternative: keep the Elm name.
**[choose]** 8/6f +4ct.

**N5. `maybe.fmap`, `result.fmap` → `map`** **[choose]**: overloading
resolves by type; risk of "ambiguous" in unannotated point-free top-level
uses. 5/5f +9ct.

**N6. `math.even`/`odd` → `isEven`/`isOdd`** (**rename**): predicates are
`isX` (`isInteger`); two corpus files define their own `isEven`. 10/9f +4ct.

**N7. `bigint.sign` → `signum`** (**rename**), like `math.signum`. 0 +6ct.

**N8. `bigfloat.fromInt` → `fromBigInt`** (**rename**): "Int" is no type
here. 0 +2ct.

**N9. text** **[choose]**: `stringToLower`/`stringToUpper` → overload
`toLower`/`toUpper` at `String -> String`, or `lowercase`/`uppercase`, or
keep (2/1f +4ct). `digitToInt`/`intToDigit` → keep, or
`digitValue`/`digitChar` (3/3f +3ct each).

**N10. Parsing vs converting** **[choose]**: `text.toNumber` parses,
`bigint.toNumber` converts; `bigint.fromString` parses leniently (D2);
`json.parse` returns a `Result`.
- (a) keep `text.toNumber`; `bigint.fromString : String -> Maybe BigInt` and
  `fromString!`, strict (minimum fix for D2);
- (b) every parser named `parse…`: `text.parseNumber` (+`!`), `bigint.parse`
  (+`!`), with `json.parse`. toNumber 14/10f +29ct.

**N11. `bit.size : Number`** (2³²) clashes with the container `size`.
**rename** **[choose]**: `modulus` / `range` / `count`. 0 +2ct.

**N12. matrix**: `rows m`, `cols m : Matrix -> Number` read as "the rows" →
`rowCount`/`colCount` or `nRows`/`nCols` **[choose]**; `diag m` (extract)
next to `diagonal v` (build) → `mainDiagonal`, or leave. Few uses.

**N13. `json.toTable`** (total, lossy) → `asTable : Json -> Maybe (Table
String Json)`, joining the `as…` family. **rename** 0 +2ct.

**N14. `comb.cross`** (Cartesian product) vs `vec2.cross`/`vec3.cross`
**[choose]**: `cartesian`, or keep. 3/3f +12ct.

**N15. `…With`** means a predicate in `splitWith`, a tolerance in
`matrix.rrefWith`/`rankWith`/`nullSpaceWith` **[choose]**: rename the
matrix ones `…Tol`, or document. 0 uses.

**N16. `foldl` (lazy) vs `foldlStrict`** **[choose]**: keep; or make `foldl`
strict and drop `foldlStrict` (a lazy left fold is almost never wanted);
or document which to use. foldl 31/25f, foldlStrict 8/6f.

**N17. `text.char : List a -> a`** → `String -> Number` (**fix** the type;
narrowing, nothing plausible breaks).

### 4.2 Argument order (subject last, so pipes read right)

- **R1. `set.difference a b`** = a \ b, so `s > difference x` is x \ s,
  backwards. **[choose]**: reorder in place (silent, same type), or rename
  and reorder so old uses fail: `without x s`. 0 +2ct.
- **R2. `set.isSubset a b`** = a ⊆ b, so `a > isSubset b` means b ⊆ a.
  **rename + reorder**: `isSubsetOf b a`. 0 +3ct.
- **R3. `heap.union h1 h2`** keeps h1's comparator, i.e. the argument's,
  not the subject's. **reorder**. 1/1f.
- **R4. `linsys.addEquation : System k -> Equation k -> System k`** →
  `Equation k -> System k -> System k`, like `insert`. 0.
- **R5. Default position** **[choose]**: `getOr def k m`, `headOr def l`,
  `nthOr def n l`, `maybe.fold def f m` put the default first,
  `updateOr k f def m` third. Keep, or `updateOr def k f m`. 5/4f +8ct.
- **R6.** `table.union`/`hashmap.union`: first argument wins, so in
  `m > union new`, `new` wins. **doc** with a pipe example.

Checked and fine: bigint/bigfloat/matrix/vec operand orders, `startsWith`,
`padLeft`, `format`, `json.get`/`at`/`path`, `orElse`, `powMod`, `slice`,
`times`.

### 4.3 Maybe / `!` / `…Or` sets

| # | Current | Proposal |
| --- | --- | --- |
| P1 | `tail`, `init`: Maybe and `!` only | **doc** `drop 1` as the total form; or add `tailOr`/`initOr` |
| P2 | `maximumBy`, `minimumBy` | **add** `maximumOn`/`minimumOn key` (like `sortOn`) |
| P3 | `table`/`hashmap` `get`/`getOr`, no `!` | **[choose]** add `get!`, or document `get k > value!` / `orAbort` |
| P4 | `heap.top`/`pop` | optional `topOr` |
| P5 | `bigint.fromString` | Maybe + `!` pair (N10) |
| P6 | `stripPrefix` | **add** `stripSuffix` |
| P7 | `floorMod` | **add** `floorDiv` (`divMod` truncates) |
| P8 | `zip3` | **add** `unzip3` (low) |
| P9 | `maybe.orAbort msg`, `result.orAbort` (no message) | **doc** the difference |
| P10 | `result` | **add** `allOk : List (Result a e) -> Result (List a) e`; `json` reimplements it |

### 4.4 Container parity

| Operation | list | set | hashmap | table | heap |
| --- | --- | --- | --- | --- | --- |
| filter | `filter` | ✗ | ✗ | `filterByKey`/`filterByValue` | – |
| map | `map` | ✗ | `mapValues` | `mapValues` | – |
| hasValue | – | – | ✗ | ✓ | – |
| intersection / difference | – | ✓ | ✗ | ✗ | – |

- **C1** `filterByKey`/`filterByValue` → `filterKeys`/`filterValues`, and
  add them to `hashmap`.
- **C2** add `set.filter` (`set.map` optional).
- **C3** `hashmap.hasValue` for parity, or drop it from `table` **[choose]**.
- **C4** `fromList` with repeated keys: `table` keeps the first, `hashmap`
  the last **[choose]**: keep (documented), or align.
- The ordered map/set of §6 joins this table.

### 4.5 Duplicates and overlaps

- **O1** `maybe.fromList` is `list.head`: **remove**.
- **O2** `maybe.cat` = `mapFilter id` **[choose]**: keep / `somes` / remove.
- **O3** `list.lookup` = `table.get` on a raw pair list **[choose]**: keep
  with an O(n) note, or remove.
- **O5** `bit.bitAt` (0/1) vs `testBit` (Bool) **[choose]**: keep both, or
  remove `bitAt`.
- **O6** `bit.toBits`/`fromBits` are least significant first,
  `math.digitsBase 2` and `bigint.digits` most significant first: **doc**
  prominently, or rename `toBitsLE`.
- **O7** `trimStart`/`trimEnd`, `dropWhileEnd`: **add** (low).
- **O9** text constants (`lf`, `tab`, …) stay, as code points: **doc** (done
  with §2).

### 4.6 Internals to make private (with §1)

| Module | Names |
| --- | --- |
| `bigint` (30) | `base`, `halfBase`, `limbBits`, `normalize`, `magZero`, `magIsZero`, `magFromNumber`, `magCompare`, `magCompareSameLength`, `magAdd`, `magSub`, `mulLimb`, `magMulSmall`, `magShiftLimbs`, `magMul`, `magDouble`, `magBitLength`, `bitLengthOf`, `magTestBit`, `divTwoByOne`, `magDivMod`, `magDivModLarge`, `lowerUntilFits`, `magDivModSmall`, `chunkDigits`, `chunkBase`, `magToChunks`, `digitValues`, `magnitude`, `order` |
| `bigfloat` | `round` (misnamed against `math.round`), `align`, `order`; `mantissa`, `exponent`, `precision` **[choose]** private or documented accessors |
| `json` (23) | `Parsed`, `failure`, `skipSpace`, `parseValue`, `parseLiteral`, `isNumberChar`, `parseNumber`, `parseStringBody`, `parseEscape`, `escapeChar`, `hexValue`, `parseHex4`, `parseArrayBody`, `parseElements`, `parseObjectBody`, `parseMembers`, `parseMember`, `quote`, `escapeOne`, `hexDigits`, `toHex4`, `toHexGo`, `prettyAt` |
| `bit` | `powerOfTwo`, `combine`, `hexDigits` |
| `heap` | `treeSize`, `rankOf`, `makeNode`, `merge`, `HeapTree` |
| `hashmap` | `minNode`, `removeMin` |
| `linsys` | `cancelTolerance`, `cancel`, `subScaledEquation`, `normalizeEquation`, `reduceEquation` |
| `matrix` | `gaussJordan`, `particular`, `nullBasis`, `bareiss` |
| `mat3` | `divBy` |
| `list` | `initCell` |
| `text` | `numericColumn` |
| abstract | `Heap`, `HashMap`, `Set`, `Table`, `BigInt`, `BigFloat`, `System` |

Live clashes today: `json.hexDigits`/`bit.hexDigits` (same type: a real
ambiguity), `json.quote`/`text.quote`, `bigint.normalize`/`vector.normalize`
(same argument type), `bigfloat.round`/`math.round`.

### 4.7 Complexity notes to add (doc)

- **list**: O(n) `length`, `size`, `last`, `init`, `has`, `remove`,
  `removeAll`, `lookup`, `maximum`, `minimum`, `count`, `reverse`, `endsWith`,
  `padLeft`/`padRight`; O(index) `nth`, `nthOr`, `replaceAt`, `insertAt`,
  `removeAt`, `splitAt`; `prepend p xs` O(|p|), `append s xs` O(|xs|), so
  `acc > append [x]` in a loop is quadratic (16 corpus occurrences); O(n·m)
  `hasSub`, `split`, `splitOne`, `replace…`.
- **set**: `fromList` O(n log n); `union`, `intersection`, `difference`,
  `isSubset` O(|a| log |b|). **hashmap**: `keys`, `values`, `toList`,
  `mapValues` O(n). **heap**: `fromList` O(n log n).
- **bit**: every operation is ~32 arithmetic steps, not O(1).
- **bigint**: `mul`, `divMod` O(n·m); `toString` O(n²) in limbs; `pow`
  O(log e) multiplications.
- **json**: `at` O(index). **matrix**: `col` O(rows). **text**: `trim`,
  `lines`, `words` O(n).

### 4.8 Other

- **X1** `list.times` is filed under "Infinite lists": move it (doc).
- **X2** additions with corpus evidence: `group` (= `groupBy equal`, 5 uses),
  adjacent pairs (`zip l (drop 1 l)`, 4 files) as `pairwise` or `windows n`
  **[choose]**; low: `indexed`, a stepped range.
- **X3** additive gaps, not freeze items: `log`, `exp`, trigonometry; `swap`.
- **X5** `bigint` (`gcd`, `isqrt`, `min`/`max`, `isEven`) and `bigfloat`
  (`fromString`, `toNumber`, `abs`, `pow`): additive.
- **X6** `mat2.adjugate` (mat3 has it): additive.
- **X7** every rename gets a MIGRATING.md line; no aliases (pre-2.0 renames
  are plain breaks).

### 4.9 Proposed order

1. Defects D1, D2 (with N10), docs D3–D9; R1, R2 (pipes read right, old uses
   fail to compile).
2. §4.6 privacy, with §1.
3. Cheap coherence (≈0 real uses): N1 (A), N7, N8, N11, N13, N17, C1, C2,
   R3, R4, O1.
4. Decisions costing real uses: N4, N6, N3, N5, N16, R5, N10, N9, N12, N14,
   N2, O3.
5. Additions: `stripSuffix`, `floorDiv`, `maximumOn`/`minimumOn`, `group`,
   `pairwise`/`windows`, `get!`, `result.allOk`, `unzip3`,
   `trimStart`/`trimEnd`.
6. The complexity doc pass (§4.7), R6, P1, O6, X1.

---

## 5. Guards — declined

---

## 6. Data structures — decided

All of these want §1 first so their representation is abstract.

- **Ordered map and set** (weight-balanced tree): ordered traversal,
  `min`/`max`, range and split queries, `lookupLT`/`GE`; the container names
  of `hashmap`/`set`; a comparator like `heap`.
- **Queue/deque** (banker's deque): BFS is written with two lists by hand
  today.
- **`random`**: a pure PRNG (splitmix64 over a seed; `next`, `range`,
  `shuffle`). **Parser combinators**: from `json`'s private one.

**Indexed sequence vs `hashmap` keyed by index.** For a fixed-size array read
and written by index (a grid, a DP table), `hashmap Number` is already
O(log n) per `get`/`set` and is the right tool; a sequence brings nothing
there. What a sequence (finger tree or RRB) adds:

- **Order for free**: `toList`, `map`, `fold` go in index order; a hashmap's
  `toList` is in hash order and needs a sort (O(n log n)) to read back.
- **Length changes**: push/pop at both ends, insert/remove in the middle,
  with the indexes after shifting. A hashmap must renumber every later key,
  O(n).
- **Split, concatenate, slice** in O(log n) (a hashmap: O(n)).
- **`size` in O(1)** (hashmap's is O(n)), no hashing, no stored keys.

So it pays for sequences that grow and shrink, or are cut and joined
(editors, ropes, simulations on a list), not for arrays. Proposal: ship the
deque now (it covers BFS, the common case), and an indexed sequence only if a
program needs it, as a 2.x addition.

---

## 7. Language server — decided

In order: completion (in-scope names with types, `module.` members,
constructors in patterns, "add missing cases" from the exhaustiveness
witnesses); find references and rename; document and workspace symbols;
signature help; semantic tokens; formatting once §8 exists.

Editors: Zed (full), nano and micro (highlighting). No VS Code extension. The
tree-sitter grammar also serves Neovim and Helix with a query file each.

---

## 8. `thunky fmt`: a proposed canonical layout

Needs comments attached to syntax nodes, and the token spans (done). The
proposal below describes the library's current style, made exact; the
**[choose]** points are where the corpus is inconsistent or where a choice
has real trade-offs.

**Principles.** Deterministic (the output depends only on the syntax tree and
the comments, not on the input's layout, except blank lines between
declarations); idempotent; never aligns columns (alignment makes diffs
noisy); a construct is either on one line, or broken in one fixed way.

**Indentation** **[choose]**: tabs (the library, `etc/zed` config) or 2
spaces (docs and tutorial snippets). One level per nesting.

**Line width** **[choose]**: 100 (the library's longest line is 119) or 80.
Width decides only *whether* a construct breaks, never how.

**Spacing.** One space around `->`, `=`, `:`, `|` and the pipe operators;
after `,` and `;`; none inside brackets: `[a, b]`, `[a; b]`, `{ … }` with one
space inside braces when on one line (`{ None -> 0, Some x -> x }`).

**Imports.** One line, `import core, list, maybe in`, in source order
**[choose]**: or sorted alphabetically.

**Module declarations.** `module` alone on its line; each declaration on its
own line; a signature immediately above its binding; blank lines between
declarations preserved, collapsed to one. Doc comments stay attached above.

**let.** Fits on one line: `let x = 1 in body`. Otherwise:

```text
let
	a = …,
	b = …
in
	body
```

**Lambdas.** A single-case lambda stays inline: `x -> y -> body`. A
multi-case lambda that does not fit breaks one case per line, the closing
brace on its own line, aligned with the line that opened it:

```text
toList = h -> uncons h > {
	None -> [],
	Some [x, rest] -> List x (toList rest)
},
```

A case whose body does not fit breaks after `->` and indents the body.

**Pipes.** A pipe chain that fits stays on one line. Otherwise every stage
goes on its own line, the operator leading, indented one level from the
first operand:

```text
graph = stdin
	> lines
	> map parse
	> foldlStrict link hashmap.empty,
```

**[choose]**: the first operand on the binding's line (above, the current
style) or on its own line too.

**Lists and tuples.** Fit on one line, or one element per line with the
brackets on their own lines and the separator at the end of each line:

```text
show [
	part1,
	part2
]
```

**Applications.** Never broken inside an argument. A long nested application
**[choose]**: stays as written, over the width (fmt only moves whitespace,
the conservative choice), or is rewritten into a pipe by the language
server's unnest action. Recommended: whitespace only.

**Comments.** Line comments keep their line; a trailing comment keeps one
space before `--`. A comment never moves to another construct.

**Strings.** Untouched, including multi-line literals.

Remaining decisions: indentation, width, import order, the first-operand
placement, and whether fmt may rewrite.

---

## 9. `thunky test` — declined

## 10. `thunky doc` and doc comments — declined

## 11. Diagnostics — deferred

## 12. REPL / `-e` — declined

## 13. Projects with more than one directory — deferred

---

## 14. Performance — decided (2.x, not blocking)

From docs/implementation/IMPROVEMENTS.md: not building thunks for strict
builtins' operands; a strictness analysis over Core using types; native
`BigInt` and `HashMap`/sequence primitives behind the abstract types of §1; a
memory limit flag with a clean "out of memory" error. A table of `bench/`
numbers per release.

---

## 15. Release engineering — decided

- **Stance**: README and Contributing reworded for a release that promises
  semver. **Decision**: the wording (drop "not to be depended on", or keep it
  and say semver is the only promise).
- **Merge** `v2` to `master`; versioned docs on the site (1.x at `/v1/`).
- **Compatibility tests**: the golden suite and the docs snippets are the
  conformance suite, labelled as such.
- **Fuzzing**: `go test -fuzz` on the lexer, parser and checker; no input
  yields exit status 70.
- **Docs**: MIGRATING.md for rc→2.0 as well as 1→2; the tutorial rerun
  against the final language; OPEN-QUESTIONS.md empty or deferred to 3.

---

## Out of scope for 2

- **Records / named fields**: additive later.
- **Type classes**: explicit comparators plus overloading by import; 3.0 if
  ever.
- **An integer type**: `Number` is binary64; `bigint` covers the rest.
- **FFI, concurrency, a package registry.**

---

## Decisions needed, in order

1. Module interface syntax (§1): A–E; recommended C.
2. Stdlib audit (§4): the **[choose]** items, and approval of the rest.
3. `fmt` layout (§8): indentation, width, import order, first operand of a
   broken pipe, whitespace-only or rewriting.
4. README stance wording (§15).
