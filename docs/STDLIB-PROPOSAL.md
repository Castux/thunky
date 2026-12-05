# Proposal: the prelude, constructor naming, and the standard library under static types

Status: **partly decided, partly implemented.** Each numbered decision is
independent unless it says otherwise; the recommended option is listed first.

## Decisions so far

| Item | Decision | State |
| --- | --- | --- |
| §1 prelude | 1a: one implicit module, `builtin`, declaring `Bool`, `List`, `String` and the builtins' signatures | done |
| §2 privacy | no `_` rule; a privacy mechanism is to be discussed (§2.2) | open |
| §3.2 totality | rejected: short names stay partial, `…Safe` returns `Maybe` (the longer name for the less used form) | — |
| §3.1 `set` | accepted | done (`set.fromList *> set.toList` replaces `hashmap.nub`) |
| §3.1 `Ordering` | question: what it would be and do (§3.1.1) | open |
| §3.3 one sort | accepted; its comparator type waits on `Ordering` | open |
| §3.3 heap | being considered for removal | open |
| §3.3 text | accepted; every function that works on any list moves to `list` | moved: `join` (was `list.intercalate`), `split`, `splitOne` (now `Maybe`), `startsWith`, `endsWith`, `containsSub`, `replaceSub`, `replaceAllSub`, `splitWith`, `splitOneWith`, `replaceOneWith`, `replaceAllWith`, `padLeft`, `padRight`; new `stripPrefix`. Parsing open (§3.3.1) |
| §3.3 hashmap | no HAMT: pseudo-random hashes keep the tree balanced on average (measured, see LANGUAGE.md §16 `hashmap`) | — |
| §3.3 big | split accepted; naming open (§2.3) | open |
| code generation | not now; recorded as a TODO in implementation/IMPROVEMENTS.md §11 | — |

Found while implementing: adding `hashmap.isEmpty`/`size` broke five examples,
because an unqualified `import list, hashmap` lets hashmap's names shadow
list's. Overloading across modules is safe (a clash is a type error) but not
free; §2.3 is about that.

The v2 port kept the v1 library's shape and only changed what typing forced.
That left inconsistencies that dynamic typing hid or required, and missed
things that typing makes natural (total functions, `Result`, `Ordering`,
containers that carry their comparator). This document reviews them.

---

## 1. Replacing the implicit prelude

Today every unit imports `core`, `list` and `maybe` implicitly, because builtin
types mention `Bool` and `List`, and list literals need `List`/`Empty`.

**Your idea, a forcibly imported module of builtin signatures, works**, with one
adjustment. A module `builtin.þ` (embedded) would hold a signature for every
builtin and no implementation — the one place where a signature without a
binding is legal, and where it must name a known primitive. The checker would
read the builtins' types from it instead of `internal/types/builtins.go`, so
they would be documented in Thunky source like everything else.

The adjustment is about where `Bool` and `List` live. Thunky has no re-exports:
a module's imports are private. If `builtin.þ` merely imported `core` and
`list`, a program could call `eq` but not write `True`, and could not write a
string literal or `[1; 2]` unless list literals ignored scope. Two options:

**1a (recommended). `builtin.þ` declares the types the language itself depends
on**: `type Bool = False | True`, `type List a = Empty | List a (List a)`,
`alias String = List Number`. They are no more library types than `Number` is:
comparisons return `Bool`, literals build `List`, `stdin`/`write`/`crash` speak
`String`. Every program sees them; `core`, `list`, `maybe` become ordinary
modules imported explicitly (back to v1's "no automatic library import"), and
`Maybe` stays in `maybe`. `True`, `Empty`, `List` and literals work everywhere
without imports; `map`, `if`, `Some` need their module.

```thunky-static
-- builtin.þ
module

type Bool = False | True,
type List a = Empty | List a (List a),
alias String = List Number,

add : Number -> Number -> Number,
eq : Number -> Number -> Bool,
equal : a -> a -> Bool,
crash : String -> a,
…
```

**1b. `builtin.þ` imports `core` and `list` and only holds signatures**, and
list/string literals always mean `list.List` regardless of scope. Programs then
import `core` to write `True` and `list` to match `Empty`. Workable, but a
program can produce a `Bool` it cannot name, which is odd.

**1c. Keep the implicit prelude** as it is.

Either 1a or 1b removes the "literal sugar uses the `List`/`Empty` in scope"
rule (recommended anyway: it was clever, but no program uses it).

---

## 2. Constructor naming

Today: `Empty | List` (list), `None | Some` (maybe), `False | True` (core),
`Leaf | Node` (heap), `Tip | Bin` (hashmap), `BigInt`, `BigFloat`, `Json`'s
`J…`, `Step`'s `Key | Index`. The heap/hashmap names are arbitrary, chosen
only to avoid shadowing the prelude's `Empty`.

The underlying problem is that two kinds of type are treated alike:

- **Data types**, whose constructors *are* the interface: `Bool`, `List`,
  `Maybe`, `Json`, `Step`, a proposed `Result` and `Ordering` (§3.1). Programs
  match on them.
- **Abstract types**, whose constructors are a representation: `Heap`,
  `HashMap`, `BigInt`, `BigFloat`. Programs should never match on them; a
  heap's rank or a map's hash is not the user's business.

**2a (recommended). Hide abstract types' constructors; name data constructors
for meaning.** Add a minimal privacy rule — a top-level name or constructor
starting with `_` is not exported (no new syntax) — or an export list. Then
`heap`'s `_Leaf`/`_Node` and `hashmap`'s `_Tip`/`_Bin` cannot clash with
anything, and consistency moves where it belongs, to the functions (§2.1).
Data constructors keep distinct, descriptive names: `Empty`/`List`,
`None`/`Some`, `Ok`/`Err`, `Less`/`Equal`/`Greater`.

**2b. Overload freely, qualify on clash.** `Empty` for every empty container,
`Node` for every tree. Since a clash is never silent (it is a type error), it is
safe, but a program importing `heap` unqualified would shadow the list's
`Empty`, and matching on a list would then need `list.Empty` — every time, for
the most common pattern in the language. I advise against it for the
builtin/prelude names; for abstract types under 2a the question disappears.

**2c. Status quo.**

### 2.1 One container interface

Every container module (`list`, `table`, `hashmap`, `heap`, a proposed `set`)
provides, under the same names and argument orders (data last, as now):

| Name | Meaning |
| --- | --- |
| `empty` | the empty container |
| `singleton x` / `singleton k v` | one element / entry |
| `fromList`, `toList` | conversion |
| `isEmpty`, `size` | inspection (`list.length` keeps its name; `size` is an alias) |
| `member x c` / `hasKey k m` | membership |
| `insert x c` / `set k v m` | add |
| `remove x c` / `remove k m` | delete |
| `get k m : Maybe v`, `getOr def k m` | lookup |
| `update k f m`, `upsert k f def m` | modify (`upsert` renames `updateOr`) |
| `map`, `foldl`, `foldr`, `filter` | where meaningful |
| `union` | merge (`table.merge` renamed) |

These names collide across modules by design: container modules are meant to
be used qualified (`hashmap.get`, `heap.insert`), which the reference would say
up front. `list` is the exception, being imported unqualified by nearly every
program.

### 2.2 Privacy (open)

Wanted: module-private bindings, and abstract types (type exported,
constructors not). Without a `_` rule, the options are:

- **2.2a Export list in the module header**: `module (Heap, empty, insert, pop)`.
  A type named alone is exported without its constructors (abstract);
  `Heap(..)` exports them too. Everything not listed is private. One place to
  read a module's interface; a forgotten entry is a "no definition" error in the
  importer, never a silent leak. Cost: the list duplicates names that the
  signatures already declare.
- **2.2b A `private` keyword** on declarations: `private magAdd : …`,
  `private magAdd = …`, and `abstract type Heap a = …` to export a type without
  its constructors. Local to each declaration; no duplicated list; two new
  keywords.
- **2.2c Signatures as the export list**: a module binding with a signature is
  public, one without is private. No new syntax, but it makes signatures
  semantically load-bearing, and gives no way to hide constructors.

### 2.3 Name clashes under unqualified import (open)

An import brings every name in unqualified, and a later import shadows an
earlier one. Hence the library's prefixes (`big.intAdd`, `text.ltString`,
`bit.bAnd`): `bigint.add` would shadow the `add` builtin for every program
that imports `bigint`, and `builtin.add` (a qualified builtin *value*) is not
supported today. Splitting `big` with plain names needs one of:

- **2.3a A qualified-only import**: `import bigint as B in … B.add …`, or
  `import qualified bigint` (only `bigint.add`). Container and numeric modules
  get plain names; the rule "use them qualified" becomes enforceable.
- **2.3b Keep distinguishing names**: `bigint.add` stays `big.intAdd`-like
  (the split only moves code).
- **2.3c Plain names, plus qualified builtin values** (`builtin.add`) as the
  escape hatch: a program importing `bigint` unqualified writes `builtin.add`
  for numbers.

---

## 3. Library review

### 3.1 New types that typing makes natural

- **`type Ordering = Less | Equal | Greater`** (in `core`), with
  `compare : Number -> Number -> Ordering` (a builtin, threshold-first like the
  others) and `compareBy`. Replaces `big.intCompare`'s `-1`/`0`/`1` and
  `text.ltString`'s single-purpose predicate; lets one `sortBy` serve numbers,
  strings and big integers.
- **`type Result a e = Ok a | Err e`** (new module `result`), for operations
  whose failure has something to say: `json.parse` (position and reason, the
  gap its own comments admit), `text.toNumber`. `Maybe` stays for plain
  absence.
- **A `set` module** (hash set over `hashmap`): `hashmap.nub` moves there as
  `set.fromList *> set.toList`, with `member`, `union`, `intersection`,
  `difference`.

#### 3.1.1 What `Ordering` would be (open)

`type Ordering = Less | Equal | Greater` and `compare : Number -> Number ->
Ordering`, with `compare a b` read "how does b compare to a" (threshold first,
like `lt`), plus `comparing f = on compare f`. What it buys:

- One comparator convention for everything that orders: `sortBy compare`,
  `sortBy (comparing length)`, `sortBy text.compare` for strings,
  `sortBy bigint.compare`; today each needs its own `lt`-style predicate
  (`ltString`, `intLt`, …) and sorting a heap needs the `lt`/`gt` puzzle
  explained in CLAUDE.md.
- A three-way answer in one call: a merge sort or a binary search learns
  "equal" without a second comparison; `bigint.compare` already computes three
  outcomes and today encodes them as `-1`/`0`/`1`.
- Stability is stated in terms of `Equal`.

What it costs: a second convention next to the Bool predicates (`filter (lt
3)` stays as it is), and one more type to learn. Without it, the single sort
takes a Bool comparator: `sortBy lt xs` (ascending, stable), as `sortWith`
does now.

### 3.2 Totality by default

v1 offered `head` (partial) plus `headSafe` and `headOr`; under types the total
form is the natural one. Proposed: `head`, `tail`, `last`, `init`, `nth`,
`maximum`, `minimum`, `maybe.value`, `heap.top`, `heap.pop` return a `Maybe`; the
crashing versions are kept as `headOrCrash`, … (deliberately loud), and the
`…Or def` family stays. The `…Safe` names disappear. This is the largest
breaking change here, and the one I am least certain you want: it makes
quick scripts (AoC-style) noisier. Alternative: keep partial names, rename
`…Safe` to `…Maybe`.

### 3.3 Module by module

**core.** Sound. Add `Ordering`, `compare`, `comparing` (= `on compare`). `first`/`second` stay.

**list.**
- Remove redundancies: `cons` (= the constructor `List`), `emptyList` (= `[]`),
  `table.get` vs `list.lookup` (keep `lookup` in `list`, `table.get` becomes it).
- `sortWith lt` / `heap.sortBy` / `text.sortStrings`: one `sortBy : (a -> a -> Ordering) -> List a -> List a`
  (stable merge sort: the current quicksort is O(n²) on sorted input and not
  stable), `sortOn key`, and `sort` for numbers.
- `maximum`/`minimum` are numeric only: add `maximumBy`/`minimumBy`.
- `splitEqual` → `chunksOf`; `findIndex` returns `Maybe` already, fine;
  `prepend prefix xs`/`append suffix xs` keep their pipeline order.
- Move the generic sequence predicates out of `text` into `list`:
  `isPrefixOf` (`text.startsWith`), `isSuffixOf`, `isInfixOf`
  (`text.containsSub`), `stripPrefix : List a -> List a -> Maybe (List a)`.
- `nub` stays (lazy, any type); the fast one lives in `set`.

**maybe.** `default` → `withDefault` (reads better in a pipe: `x > withDefault 0`),
`mapDefault` → `maybe` is the Haskell name but collides with the module;
proposed `fold : b -> (a -> b) -> Maybe a -> b`. Add `toList`, `fromList`
(first element), `cat` (= `list.mapFilter id`).

**math.** Sound. `even`/`odd`, `gcd`/`lcm`, rounding are fine. Add `divMod`,
`isqrt` (exact integer square root, needed by several Euler solutions).

**text.** *(Sublist functions moved to `list`; parsing open, §3.3.1.)*
- `stringToInt`/`stringToFloat` do no validation: replace with
  `toNumber : String -> Maybe Number` (decimal, sign, fraction, exponent), keep
  `toInt` likewise.
- `splitOne sep s` returns `[before; after]` or `[s]` — a list encoding an
  option: make it `Maybe [String, String]`. `split` is fine.
- `join sep` duplicates `list.intercalate`: keep `join` (the common name),
  drop the other or alias it.
- `char` (= `head`) is the character-literal idiom; with total `head` it
  would need `headOrCrash`; keep `char` as a dedicated partial function.
- Character predicates are fine; `ltString`/`gtString`/`sortStrings` go away
  once `compare`-style `compareStrings : String -> String -> Ordering` exists.

**table.** With §2.1 it becomes the association-list implementation of the
common interface (`get`, `set`, …). Its first-match-wins semantics differs from
`hashmap`'s; keep, document.

**hashmap.** *(Decided: kept.)* The tree is an unbalanced BST keyed by hash.
Measured over 100,000 keys of four kinds, it has the shape of a random BST
(average depth 20.5–21.9, height 38–41, log₂ n = 16.6), which is what
pseudo-random hashes predict; a HAMT would change constants, not the
asymptotics.

**heap.** The comparator is passed to every operation (`insert cmp x h`), so
nothing stops mixing two comparators on one heap. Under types the heap can
carry it: `heap.empty : (a -> a -> Ordering) -> Heap a`, then `insert x h`,
`pop h`. Also `minHeap`/`maxHeap` shorthands replacing the `lt`/`gt` puzzle
documented at length today.

**big.** The `int`/`float` prefixes exist because unqualified imports would
shadow `add`, `mul`. Under §2.1's qualified-use convention: split into
`bigint` and `bigfloat` with plain names (`bigint.add`, `bigint.compare`), and
`compare` returning `Ordering`. Representation hidden (§2a). Performance is
reasonable; multiplication is schoolbook, fine at the sizes the examples use.

**json.** Good after the port. `parse` → `Result Json String` with a position;
`typeOf` can go (matching on constructors replaces it).

**comb, bit.** Sound; `bit` names could drop the `b` prefix under qualified use
(`bit.and`), same argument as `big`.

#### 3.3.1 Parsing numbers (open)

`stringToInt "12x"` silently returns a wrong number. Under the §3.2 decision
(short name for the common use, `…Safe` for `Maybe`), the consistent form is:

- **a)** `text.toNumber : String -> Number` (and `toInt`), validating and
  crashing with the offending text, plus `toNumberSafe`/`toIntSafe :
  String -> Maybe Number`.
- **b)** `toNumber : String -> Maybe Number` only, as first proposed.

### 3.4 Conventions to write down (in LANGUAGE.md §16)

1. Data last, threshold first (unchanged).
2. Predicates `isX`; conversions `toX`/`fromX` inside the module that owns `X`.
3. Total by default (§3.2); partial functions say so in their name.
4. `…Or def` for a default, `Maybe` for absence, `Result` when failure explains itself.
5. Container modules are used qualified; `list`, `maybe`, `core` unqualified.
6. Comparators return `Ordering`; predicates return `Bool`.

---

## 4. Order of work, if accepted

1. Privacy rule (§2a) and `builtin.þ` (§1a): compiler changes, small.
2. `core.Ordering`, `result`, `set`; then the renames and totality, module by
   module, with `--dump-types` regenerating the reference tables.
3. Port the examples, tests and docs (mechanical, compiler-guided, as for v2).
