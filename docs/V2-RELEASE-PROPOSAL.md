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
| 1 | Module interfaces: private bindings, abstract types | **done**: a `where` section (was `internal`) |
| 2 | String escapes, negative / exponent / hex / binary literals | **done** (b241a8a) |
| 3 | I/O model | **deferred** (out of scope for now) |
| 4 | Standard library freeze audit | **done** (7d8775d, a8c2755) |
| 5 | Guards in lambda cases | **declined** |
| 6 | Data structures: ordered map/set, deque, `random`, parser combinators | **done**; indexed sequence: 2.x if needed |
| 7 | Language server completeness | **done** (no VS Code extension); formatting with §8 |
| 8 | `thunky fmt` | **experimental** (e062d60): layout to be tweaked before final; rollout pending |
| 9 | `thunky test` | **declined** |
| 10 | `thunky doc`, doc comments | **declined** |
| 11 | Diagnostics: more warnings, suggestions | **deferred** |
| 12 | REPL / `-e` | **declined** |
| 13 | Multi-directory projects | **deferred** |
| 14 | Performance | **in progress**: 2.1× on the benchmarks; no native `BigInt` |
| 15 | Release engineering | **done** (rc5; no 1.x site, no fuzzing) |
| — | Records, type classes, an integer type, FFI, packages | out of scope for 2 |

Order of work: §2, §1, §4, §6, §7, §15 (done); §8 last (experimental); §14
alongside.

2.0.0 is the first real release: no migration guide (MIGRATING.md is
removed); the CHANGELOG lists the changes.

---

## 1. Module interfaces — done

Of the five syntaxes considered (an export list, signatures as exports, `let …
in module`, `private`/`abstract` keywords, a leading `_`), `let … in module`
was implemented first. Converting the library showed that its one-way scoping
does not work for types (`json`'s helpers need the public `Json`'s
constructors, and a type cannot be re-exported under another name), so the
module became one scope, with the interface first:

```text
import list in
module

  empty : Stack a,
  empty = wrap [],

  push : a -> Stack a -> Stack a,
  push = x -> { Stack l -> wrap (List x l) }

where

  type Stack a = Stack (List a),       -- named by the interface: exported abstract
  wrap = Stack
```

- `where` is a keyword (it replaced `internal`, which stood out; a `where`
  clause conventionally sees what it is attached to). Module-only: there is no
  expression `where`, which would be a second `let … in`. Both sections are
  one scope, indented one level; a name declared in both is an error. An
  import sees only the declarations before `where`.
- An internal type or alias the interface names is exported abstract (by
  name, without constructors); one it never names is not exported.
- A qualified use of an internal name: "x is internal to module m".
- The library is converted: §4.6's helpers are internal; `Heap`, `HashMap`,
  `Set`, `Table` (since removed, §4.9), `BigInt`, `BigFloat`,
  `linsys.System` are abstract. New public function it required:
  `bigint.bitLength` (`bigfloat` used `bigint`'s `magBitLength`). `examples/pentomino.þ` stopped using
  `bit.powerOfTwo`.
- `bigfloat.mantissa`/`exponent`/`precision` stay public (§4.6, §4.9).

---

## 2. Lexical gaps — done

Decided and implemented in b241a8a and 039290a:

- `"…"` decodes `\n \t \r \\ \"`, and `\u` followed by up to six hex digits
  read greedily (a Unicode scalar value); any other escape is an error. `'…'` is raw (option B).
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
(CodeMirror, micro, nano, tree-sitter-thunky, pinned in
`etc/zed/extension.toml`).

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

**Decided:** A

Cost: about 2 real uses, +20ct.

**N2. `hasSub`** **[choose]**: keep / `contains` / `hasInfix`. 0 +4ct.
(`contains` next to `has` is subtle.)

**Decided:** hasInfix and to be consistent hasPrefix/hasSuffix?

**N3. Quantifiers** **[choose]**: `anyMatch`/`allMatch`/`noneMatch` →
`any`/`all`/`none`, keep `orList`/`andList`; or keep all. (`none` next to
`None` reads poorly.) allMatch 8/8f +7ct, others ≤1 real use.

**Decided:** `any`/`all`/`none` ok. probably remove orList and andList as there will rarely be a list of bools (and even then it's easy to pass id to the other functions)

**N4. `maybe.withDefault`, `result.withDefault` → `valueOr`** (**rename**):
the `…Or` convention, pairs with `value!`. Alternative: keep the Elm name.
**[choose]** 8/6f +4ct.

**Decided:** ok

**N5. `maybe.fmap`, `result.fmap` → `map`** **[choose]**: overloading
resolves by type; risk of "ambiguous" in unannotated point-free top-level
uses. 5/5f +9ct.

**Decided:** ok with map

**N6. `math.even`/`odd` → `isEven`/`isOdd`** (**rename**): predicates are
`isX` (`isInteger`); two corpus files define their own `isEven`. 10/9f +4ct.

**Decided:** ok

**N7. `bigint.sign` → `signum`** (**rename**), like `math.signum`. 0 +6ct.

**Decided:** ok

**N8. `bigfloat.fromInt` → `fromBigInt`** (**rename**): "Int" is no type
here. 0 +2ct.

**Decided:** ok

**N9. text** **[choose]**: `stringToLower`/`stringToUpper` → overload
`toLower`/`toUpper` at `String -> String`, or `lowercase`/`uppercase`, or
keep (2/1f +4ct). `digitToInt`/`intToDigit` → keep, or
`digitValue`/`digitChar` (3/3f +3ct each).

**Decided:** can't overload in same module, so `lowercase`/`uppercase`. ok for `digitValue`/`digitChar`, clearer.

**N10. Parsing vs converting** **[choose]**: `text.toNumber` parses,
`bigint.toNumber` converts; `bigint.fromString` parses leniently (D2);
`json.parse` returns a `Result`.
- (a) keep `text.toNumber`; `bigint.fromString : String -> Maybe BigInt` and
  `fromString!`, strict (minimum fix for D2);
- (b) every parser named `parse…`: `text.parseNumber` (+`!`), `bigint.parse`
  (+`!`), with `json.parse`. toNumber 14/10f +29ct.

**Decided:** parse* is clearer and consistent everywhere (string to something)

**N11. `bit.size : Number`** (2³²) clashes with the container `size`.
**rename** **[choose]**: `modulus` / `range` / `count`. 0 +2ct.

**Decided:** modulus

**N12. matrix**: `rows m`, `cols m : Matrix -> Number` read as "the rows" →
`rowCount`/`colCount` or `nRows`/`nCols` **[choose]**; `diag m` (extract)
next to `diagonal v` (build) → `mainDiagonal`, or leave. Few uses.

**Decided:** *Count better. leave diagonal.

**N13. `json.toTable`** (total, lossy) → `asTable : Json -> Maybe (Table
String Json)`, joining the `as…` family. **rename** 0 +2ct.

**Decided:** ok

**N14. `comb.cross`** (Cartesian product) vs `vec2.cross`/`vec3.cross`
**[choose]**: `cartesian`, or keep. 3/3f +12ct.

**Decided:** cartesian

**N15. `…With`** means a predicate in `splitWith`, a tolerance in
`matrix.rrefWith`/`rankWith`/`nullSpaceWith` **[choose]**: rename the
matrix ones `…Tol`, or document. 0 uses.

**Decided:** document

**N16. `foldl` (lazy) vs `foldlStrict`** **[choose]**: keep; or make `foldl`
strict and drop `foldlStrict` (a lazy left fold is almost never wanted);
or document which to use. foldl 31/25f, foldlStrict 8/6f.

**Decided:** ok, drop and rename, with document

**N17. `text.char : List a -> a`** → `String -> Number` (**fix** the type;
narrowing, nothing plausible breaks).

**Decided:** ok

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

**Decided:** ok to all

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

**Decided:** ok to all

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

**Decided:** ok to all. is the `table` library really useful? it's a thin wrapper over lists, and any long application would use a hashmap.

### 4.5 Duplicates and overlaps

- **O1** `maybe.fromList` is `list.head`: **remove**. **Decided:** Ok
- **O2** `maybe.cat` = `mapFilter id` **[choose]**: keep / `somes` / remove. **Decided:** somes
- **O3** `list.lookup` = `table.get` on a raw pair list **[choose]**: keep
  with an O(n) note, or remove. **Decided:** keep especially if we remove table
- **O5** `bit.bitAt` (0/1) vs `testBit` (Bool) **[choose]**: keep both, or
  remove `bitAt`. **Decided:** remove bitat
- **O6** `bit.toBits`/`fromBits` are least significant first,
  `math.digitsBase 2` and `bigint.digits` most significant first: **doc**
  prominently, or rename `toBitsLE`. **Decided:** make them big endian for consistency. they're anyway not used internally, so they could even wrap digitsBase 2
- **O7** `trimStart`/`trimEnd`, `dropWhileEnd`: **add** (low). **Decided:** ok
- **O9** text constants (`lf`, `tab`, …) stay, as code points: **doc** (done
  with §2). **Decided:** Ok


### 4.6 Internals — done with §1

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

**Decided:** ok

Live clashes today: `json.hexDigits`/`bit.hexDigits` (same type: a real
ambiguity), `json.quote`/`text.quote`, `bigint.normalize`/`vector.normalize`
(same argument type), `bigfloat.round`/`math.round`.

**Decided:** unlikely to be used in the same context, explicit disambiguation is ok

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

**Decided:** yes to all

### 4.8 Other

- **X1** `list.times` is filed under "Infinite lists": move it (doc).
- **X2** additions with corpus evidence: `group` (= `groupBy equal`, 5 uses),
  adjacent pairs (`zip l (drop 1 l)`, 4 files) as `pairwise` or `windows n`
  **[choose]**; low: `indexed`, a stepped range. **Decided:** pairwise and indexed ok
- **X3** additive gaps, not freeze items: `log`, `exp`, trigonometry; `swap`. **Decided:** they would need to be implemented in thunky, that's maybe a bit much? ok if not too heavy
- **X5** `bigint` (`gcd`, `isqrt`, `min`/`max`, `isEven`) and `bigfloat`
  (`fromString`, `toNumber`, `abs`, `pow`): additive. **Decided:** ok
- **X6** `mat2.adjugate` (mat3 has it): additive. **Decided:** ok
- **X7** every rename gets a MIGRATING.md line; no aliases (pre-2.0 renames
  are plain breaks).

**Decided:** no real need for migrating, this has 0 users. once 2.0 is done and released, we'll be more strict with that

### 4.9 Done

Implemented in 7d8775d (renames, removals, reorders) and a8c2755
(additions, builtins, costs), with the decisions recorded above. Where an "ok
to all" covered a **[choose]** item, the first option was taken: R1
`set.difference` reordered in place, R5 `updateOr` kept, P3 `get!` added, C3
`hashmap.hasValue` added, C4 the `fromList` policies kept. N2 extended to
`startsWith`/`endsWith` → `hasPrefix`/`hasSuffix`. X7: no MIGRATING.md
entries; the CHANGELOG lists every change.

The two questions, answered:

- `table` removed, and `json.toTable` with it (`json.asObject` gives the
  pairs; `list.lookup` reads a pair list).
- `exp`, `log`, `sin`, `cos`, `atan2` are builtins; `math` derives `pi`,
  `tan`, `asin`, `acos`, `atan`, `logBase`, `log2`, `log10`.

`bigfloat.mantissa`/`exponent`/`precision` stay public (§4.6).

Beyond the audit, found while doing it:

- `list.initCell` was used by four aoc2025 programs as the total `init`: it
  is public as `list.dropLast`.
- The modules' `fmap` → `map` rename collided with each module's own `map`
  where they used `maybe`'s unqualified (`list`, `result`): those uses are
  qualified.
- The tutorial's strictness lessons (chapters 9–11) contrasted `foldl` with
  `foldlStrict`; they now contrast a hand-written lazy left fold with
  `list.foldl`.

---

## 5. Guards — declined

---

## 6. Data structures — done

All of these want §1 first so their representation is abstract.

- **Ordered map and set** — **done**: `treemap` and `treeset` (weight-balanced
  trees, Adams, delta 3 / ratio 2). The container names of `hashmap`/`set`, a
  comparator carried like `heap`'s, an O(1) `size`, `minimum`/`maximum`
  (with `!`), `uncons`, `lookupLT`/`LE`/`GT`/`GE`, `split`, `range lo hi`
  (half-open, like `list.range`). Binary operations (`union`,
  `intersection`, `difference`) insert or filter element by element under
  the subject's comparator, since two comparators cannot be compared: correct
  whatever the comparators, not the O(m log(n/m + 1)) of split-based merges.
  100,000 number inserts: about 2.7 × `hashmap`'s time.
- **Queue/deque** — **done**: `queue` (banker's deque, Okasaki, balance
  factor 3): `pushFront`/`pushBack`, `uncons`/`unsnoc`,
  `front`/`back`/`popFront`/`popBack` with their `!` and `…Or` forms.
- **`random`** — **done**, with MRG32k3a instead of splitmix64: a Number is a
  float64, which cannot hold splitmix64's 64-bit state, and `bit`'s
  operations are interpreted bit by bit. MRG32k3a keeps every intermediate
  below 2^53, so it is exact on Numbers and gives the reference outputs
  (BigCrush, period 2^191, 32-bit draws). `seed` takes any hashable value
  (through `hash`), `next`, `range lo hi` (half-open), `numbers` (an infinite
  list), `shuffle` (sort by 53-bit keys).
- **Parser combinators** — **done**: `parser`. `json`'s parser, hand-written
  descent, is rewritten on it (a demonstration; about 1.7 × slower to parse,
  for §14), its errors by line and column. Elm-style
  pipelines (`succeed f > keep p > skip q`), PEG choice (full backtracking),
  `many`/`sepBy`/`chainLeft`/`chainRight`, `label`; failures carry offsets,
  and a success carries the furthest failure it recovered from, so errors
  point at the furthest place reached ("line 3, column 1: expected an
  integer"). 50,000 comma-separated integers: about 6 s.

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

## 7. Language server — done

Done: **completion** (internal/lsp/completion.go): the names in scope at the
cursor (lets, lambda variables, the unit's declarations, then the flat layer,
which they hide), with types and documentation; a module's public names after
`module.`; the modules an import clause can name; nothing in comments and
strings. While the text does not type-check, the names come from its last
version that did. **Add missing cases** (internal/lsp/cases.go): a code
action on a match that is not exhaustive, adding one case per missing value
(the witness search repeated, `types.Checker.MissingCases`) with the body
`unreachable "TODO"`, after the last case, one per line or inline as the match
is written; a lambda without braces gets them. Offered only if the file then
has fewer errors. **References, document highlights, rename**
(internal/lsp/references.go): a declaration is identified across analyses by
its file and offset; occurrences are found in the open documents and the
source files of the document's directory and the workspace folder (one
directory, §13), qualified uses included (their last part). Rename refuses
library and builtin names, a name of the wrong case, a keyword, a change of
the `!` mark, and any result with more errors (captures, clashes) — the
renamed files are re-checked together. **Document and workspace symbols**
(internal/lsp/symbols.go): the outline nests constructors in their type and
the lets of a binding in it; a binding whose type is a function is a
function, point-free or not (`types.IsFunction`, also used by completion).
**Signature help** (internal/lsp/signature.go): application is juxtaposition
and unfinished calls do not parse, so the call is found in the tokens before
the cursor (the innermost bracket level whose run of atoms starts with a name
and has an argument begun; an unclosed bracket is an argument of the level
around it), its type from completion's names, one signature per overload
candidate. **Semantic tokens** (internal/lsp/semantic.go): functions and
variables by type, parameters, constructors, types, type variables, modules;
`declaration` and `defaultLibrary` modifiers; while the text does not
resolve, the last good tokens where the text is unchanged.

Editors: Zed (full), nano and micro (highlighting). No VS Code extension. The
tree-sitter grammar also serves Neovim and Helix with a query file each.

Formatting (`textDocument/formatting`, whole document) comes last, with §8,
once the layout is final.

---

## 8. `thunky fmt` — experimental

Implemented in e062d60 (`internal/format`, `thunky fmt [--check]`), following
[FMT-PROPOSAL.md](FMT-PROPOSAL.md): the command line, the architecture
(comments re-attached by position, a parse-equivalence safety check), the
layout of every construct, and the rollout. **Experimental**: the layout will
be tweaked before it is final, and the open choices marked **Default** there
are unconfirmed.

Done: rollout step 1 (golden tests per construct; the whole repository
formats, idempotently). `etc/fmt-preview.sh` formats the repository into
`fmt-preview/` for review.

Remaining:

- Settle the layout from the preview; confirm the **Default** choices.
- `--diff` (in FMT-PROPOSAL.md §2, not implemented).
- Done last, after §6, §7 and §15: it is experimental.
- Reformat `core/`, `examples/`, `bench/`, `tests/cases/` in one commit
  (rollout step 3), with the position-only re-blessing of the error goldens.
- `thunky fmt --check` on the corpus in `etc/check-docs.py` or CI (step 5).
- Language server formatting (step 6, §7).

---

## 9. `thunky test` — declined

## 10. `thunky doc` and doc comments — declined

## 11. Diagnostics — deferred

## 12. REPL / `-e` — declined

## 13. Projects with more than one directory — deferred

---

## 14. Performance — in progress

From docs/implementation/IMPROVEMENTS.md: not building thunks for strict
builtins' operands; a strictness analysis; a memory limit flag with a clean
"out of memory" error. A table of `bench/` numbers per release.

- **Done**: strict operands and arguments evaluated in place (`Eval`), a
  first-order strictness analysis (on the syntax, without types), inline
  matches, recycled suspensions, shared subject buffer, inlining of small
  non-recursive module functions, black-holing on entry, lambdas of several
  parameters applied at once: 3.4× on `bench/`, 2–6× on the larger examples. The table is in bench/README.md; the account in
  IMPROVEMENTS.md, *The 2.0 performance pass*.
- **Declined**: native `BigInt` (against the spirit: the library is Thunky).
- **Done**: pattern variables bound without their named indirection (their
  trace line goes: traces were never reliable enough to constrain this).
- **Open**: the memory limit flag.

---

## 15. Release engineering — decided

- **Stance** (done): the README's Contributing section is removed; nothing
  says "not to be depended on".
- **Merge** (done): `v2` fast-forwarded to `master` at 2.0.0-rc5. No 1.x
  docs or site: the site is 2.x only.
- **Compatibility tests** (done): the golden suite and the docs snippets are
  the conformance suite, labelled in LANGUAGE.md §1 and tests/README.md.
- **Fuzzing**: dropped for 2.0.0.
- **Docs** (done): the tutorial rerun against the final language;
  OPEN-QUESTIONS.md empty. No migration guide: 2.0.0 is the
  first real release.

---

## Out of scope for 2

- **Records / named fields**: additive later.
- **Type classes**: explicit comparators plus overloading by import; 3.0 if
  ever.
- **An integer type**: `Number` is binary64; `bigint` covers the rest.
- **FFI, concurrency, a package registry.**

---

## Decisions needed, in order

1. `fmt`, last: the layout tweaks from the preview, and the **Default**
   choices of FMT-PROPOSAL.md, before the repository is reformatted.
