# Proposal: the standard library under static types

Status: **partly implemented; the rest is a recommendation.** Each section
states what is decided, what is done, and, for what is open, the recommended
choice first with its alternatives.

The v2 port kept the v1 library's shape and only changed what typing forced.
Two later language changes reshape the rest of this review:

- **Overloading by type across imports** (LANGUAGE.md §3). Imports and the
  builtin module no longer shadow one another; a name several of them define is
  resolved by the type of each use, and an undecided use is an "ambiguous"
  error. The prefixes and odd names the library used to avoid shadowing
  (`intAdd`, `ltString`, `bAnd`, `Leaf`, `Tip`, `emptyHeap`) have no reason
  left, and one container interface can use the same names everywhere,
  unqualified.
- **Literal patterns** are back (`"quit" -> …`, `[x; y] -> …`).

What overloading does not do: choose between two candidates of the *same*
type (that is always ambiguous), or decide a use whose types are unknown (a
point-free binding with no signature and nothing else fixing the container).
The library design below avoids the first; the second is the user's
qualification or signature.

## Summary

| Item | Decision | State |
| --- | --- | --- |
| §1 implicit imports | one implicit module, `builtin`: `Bool`, `List`, `String`, the builtins' signatures | done |
| name clashes | overloading by type across imports (constructors included); a unit's own declarations still shadow | done (prototype) |
| literal patterns | list and string literals are patterns again | done |
| totality | short names stay partial; `…Safe` returns `Maybe` / `Result` | decided |
| `set` | hash sets over `hashmap` | done |
| `text` → `list` | every function that works on any list lives in `list` | done |
| `hashmap` | keep the unbalanced hash-keyed tree (measured: random-BST shape) | decided |
| code generation | later; implementation/IMPROVEMENTS.md §11 | TODO |
| §2 privacy | **recommended: an export list** | open |
| §3 one container interface | **recommended** | open |
| §4 `Ordering` and one sort | **recommended** | open |
| §5 heap | **recommended: keep, carrying its comparator** | open |
| §6 big split, bit names | **recommended: `bigint`, `bigfloat`, plain names** | open |
| §7 parsing | **recommended: `toNumber` checks and crashes, `toNumberSafe`** | open |
| §8 smaller changes | **recommended** | open |

---

## 1. Done

- **`builtin`** (`core/builtin.þ`) is the only implicit import. It declares
  `Bool`, `List`, `String`, and holds a bodiless signature per builtin, from
  which the checker takes their types. `core`, `list`, `maybe` are imported
  explicitly, as in v1. Literals always build `builtin.List`.
- **Overloading by type**: the resolver records the candidates of a name
  defined by several imports; the checker chooses at the end of each binding
  group (signatures checked first, so they decide), defers open choices of a
  nested `let` to the enclosing group, and reports an ambiguity at the top
  level. Constructors in expressions and patterns too. Type names defined by
  several imports must be qualified. `builtin.add` names a builtin explicitly.
  No example needed a change; `tests/cases/overloading` covers the behaviour.
- **Literal patterns**: `[]`, `[p]`, `[p; q]`, `"abc"` are sugar for the
  builtin list constructors.
- **`set`**: `empty`, `singleton`, `fromList`, `toList`, `isEmpty`, `size`,
  `member`, `insert`, `remove`, `union`, `intersection`, `difference`,
  `isSubset`. `set.fromList *> set.toList` replaced `hashmap.nub`.
- **Sublist functions moved from `text` to `list`**: `join` (was
  `list.intercalate`), `split`, `splitOne` (now `Maybe`), `startsWith`,
  `endsWith`, `containsSub`, `replaceSub`, `replaceAllSub`, `splitWith`,
  `splitOneWith`, `replaceOneWith`, `replaceAllWith`, `padLeft`, `padRight`;
  new `stripPrefix`.
- **Decided without change**: partial functions keep the short names, `…Safe`
  variants return `Maybe` (the longer name for the less used form); `hashmap`
  stays a hash-keyed BST (average depth 20.5–21.9 and height 38–41 over
  100,000 keys of four kinds, against log₂ n = 16.6: the shape of a random
  BST, as pseudo-random hashes predict).

---

## 2. Privacy (open)

Overloading makes privacy matter more, not less: every exported name of an
imported module is a candidate. Around sixty internal bindings are exported
today (LANGUAGE.md §16), most of them `big`'s (`magAdd`, `normalize`, `base`,
…) and `json`'s parser helpers;
each of them would join the overload set of any same-named function in another
import, and appear in "ambiguous" and "no candidate fits" messages. Abstract
types (`Heap`, `HashMap`, `Set`, `BigInt`) should also hide their
constructors, so that their representation can change.

**Recommended: 2a, an export list in the module header.**

```thunky-static
module (Heap, empty, insert, pop, top, fromList, toList)
```

- A type named alone is exported without its constructors (abstract);
  `Json(..)` exports them too. Everything not listed is private to the module.
- One place to read a module's interface; the reference tables can be checked
  against it.
- A forgotten entry is a "no definition" error in an importer, never a silent
  leak.
- Cost: the list repeats names the signatures already declare. `module` with no
  list keeps today's meaning (everything public), so small modules stay terse.

Alternatives:

- **2b. A `private` keyword** on declarations (`private magAdd = …`) and
  `abstract type Heap a = …`. Local to each declaration, no repetition; two new
  keywords, and the interface is spread over the file.
- **2c. Signatures as the export list** (a binding with a signature is public).
  No syntax, but signatures become load-bearing, and constructors cannot be
  hidden.

---

## 3. One container interface (open)

With overloading, the same names can serve every container, unqualified, as
long as their types differ (they do: the container type appears in each).
Recommended set, data last as now:

| Name | `list` | `set` | `hashmap` | `table` | `heap` |
| --- | --- | --- | --- | --- | --- |
| `empty` | `[]` | ✓ | ✓ | ✓ | ✓ (takes the comparator, §5) |
| `singleton` | ✓ | ✓ | `k v` | `k v` | — |
| `fromList`, `toList` | — | ✓ | pairs | pairs | ✓ |
| `isEmpty`, `size` | ✓ (`size` = `length`) | ✓ | ✓ | ✓ | ✓ |
| `member x c` | (`contains`) | ✓ | — | — | — |
| `hasKey k m` | — | — | ✓ | ✓ | — |
| `insert x c` | — | ✓ | — | — | ✓ |
| `set k v m` | — | — | ✓ | ✓ | — |
| `remove` | element | element | key | key | — |
| `get k m`, `getOr d k m` | — | — | ✓ | ✓ | — |
| `update k f m`, `updateOr k f d m` | — | — | ✓ | ✓ | — |
| `keys`, `values` | — | — | ✓ | ✓ | — |
| `union` | — | ✓ | ✓ | ✓ (renames `merge`) | ✓ (renames `merge`) |
| `map`, `filter`, `foldl` | ✓ | `filter`, `foldl` | `mapValues`, `filter` on pairs | same | — |

Two consequences:

- **`table` becomes a declared type**, `type Table k v = Table (List [k, v])`,
  instead of an alias of a list of pairs. As an alias, `table.remove` and
  `list.remove`, `table.get` and `list.lookup` have overlapping types and some
  uses would be ambiguous; a declared type keeps every overload decidable.
  `table.fromList` / `table.toList` convert, and `list.lookup` stays for plain
  lists of pairs.
- **`hashmap.isEmpty` and `size`** come back: they were withdrawn only because
  they shadowed `list.isEmpty` under the old rule.

The reference would state the rule once: container functions share names, and
a use is resolved by the container's type; qualify (`set.insert`) where a
binding's types leave the container open.

---

## 4. `Ordering` and one sort (open)

**Recommended: adopt `Ordering`, and one stable sort over it.**

```thunky-static
type Ordering = Less | Equal | Greater          -- in core

compare : Number -> Number -> Ordering          -- core; threshold first, like lt:
                                                -- compare a b is how b compares to a
comparing : (a -> Number) -> a -> a -> Ordering -- core; comparing length
```

Overloading is what makes this pay: `compare` gets one meaning per type, and
every ordered type provides it under that name — `text.compare` for strings,
`bigint.compare`, `bigfloat.compare` — so `sortBy compare` sorts numbers,
strings or big integers, chosen by the list's type.

- `list.sortBy : (a -> a -> Ordering) -> List a -> List a`: a stable merge
  sort (the current quicksort is O(n²) on sorted input). `sort` for numbers,
  `text.sort` for strings (overloads, types differ), `sortOn : (a -> Number) ->
  List a -> List a`.
- `maximumBy`, `minimumBy` with an `Ordering` comparator.
- Removed: `sortWith`, `heap.sortBy`, `heap.sortAsc`, `heap.sortDesc`,
  `text.sortStrings`, `text.ltString`, `text.gtString`, `big.intCompare`'s
  `-1`/`0`/`1`.
- Stays: the Bool comparators `lt`, `gt`, … for predicates (`filter (lt 3)`).

The cost is a second convention next to the Bool predicates. Alternative:
keep Bool comparators and make `sortWith lt` the one stable sort; strings and
big integers then keep their own `lt`-style functions.

---

## 5. Heap (open)

**Recommended: keep it, carrying its comparator.** It is the library's only
ordered container, and Dijkstra, Huffman, the priority-queue example and an
AoC solution use it; a set or a hashmap cannot replace it.

```thunky-static
empty : (a -> a -> Ordering) -> Heap a   -- the order lives in the heap
insert : a -> Heap a -> Heap a
top : Heap a -> a                        -- partial; topSafe
pop : Heap a -> Heap a                   -- partial; popSafe
fromList : (a -> a -> Ordering) -> List a -> Heap a
toList : Heap a -> List a                -- in order
```

The smallest element under the comparator comes first: `heap.empty compare`
is a min-heap, `heap.empty (flip compare)` a max-heap. This removes the
`lt`/`gt` puzzle CLAUDE.md documents today, and the possibility of mixing two
comparators on one heap. The constructors become private (§2).

Alternative: remove the module, and keep a leftist heap in the examples that
need one.

---

## 6. `big` and `bit` (open)

**Recommended: split `big` into `bigint` and `bigfloat`, with plain names**,
overloaded with the builtins and with each other:

```thunky-static
import bigint in
bigint.fromNumber 2 > pow 100 > add (bigint.fromNumber 1) > toString
```

- `bigint`: `zero`, `one`, `fromNumber`, `fromString`, `fromDigits`,
  `toNumber`, `toString`, `digits`, `add`, `sub`, `mul`, `div`, `mod`, `divMod`,
  `pow`, `powMod`, `negate`, `abs`, `sign`, `isZero`, `compare`, `lt`, `lte`,
  `gt`, `gte`.
- `bigfloat`: the same arithmetic and comparisons, `fromNumber`, `fromInt`,
  `withPrecision`, `toString`, `sqrt`.
- `sqrt`, `add`, … overload the builtins by type. A number literal is a
  `Number`, so `add 1 b` with `b : BigInt` reports that no `add` fits; write
  `bigint.fromNumber 1` (the message lists the candidates).
- Internals private (§2).

`bit` drops its `b` prefix the same way: `and`, `or`, `xor`, `not` on numbers
overload `core`'s on `Bool`; `shiftLeft`, `popCount`, `toHex` keep their names.

Alternative: keep the prefixes and only move code. Nothing requires plain names
any more, but nothing justifies the prefixes either.

---

## 7. Parsing numbers (open)

`stringToInt "12x"` silently returns a wrong number. **Recommended**, following
the totality decision:

- `text.toNumber : String -> Number` parses a decimal number (sign, fraction,
  exponent) and crashes with the offending text otherwise;
  `text.toNumberSafe : String -> Maybe Number`.
- `stringToInt`, `stringToFloat` and `parsePositive` go: `toNumber` accepts
  integers.

Alternative: `toNumber : String -> Maybe Number` only.

`json.parse` follows the same rule: it crashes with a position and a reason;
`json.parseSafe : String -> Result Json String` returns them. `Result a e = Ok
a | Err e` goes in a new module `result`, for the `…Safe` forms whose failure
has something to say; `Maybe` stays for plain absence.

---

## 8. Smaller changes (open)

Recommended, each independent:

- **list**: remove `cons` (= the constructor `List`) and `emptyList` (= `[]`);
  `splitEqual` → `chunksOf`; add `size` (= `length`, §3).
- **maybe**: add `toList`, `fromList` (the first element), `cat` (=
  `mapFilter id`). Keep `default` and `mapDefault`: renaming them buys little.
- **math**: add `divMod` and `isqrt` (exact integer square root, used by several
  Euler solutions).
- **json**: remove `typeOf` (matching on the constructors replaces it).
- **text**: `char` stays, as the partial character-literal idiom.
- **comb**: unchanged.

---

## 9. Conventions (for LANGUAGE.md §16)

1. Data last, threshold first (unchanged); `compare a b` too.
2. One name per operation across modules (§3); a use is resolved by type.
   Names are reused only with different types, never for the same type.
3. Short names for the common form, partial where it must be; `…Safe` for the
   `Maybe`/`Result` form; `…Or def` for a default.
4. Predicates `isX` return `Bool`; comparators return `Ordering`.
5. Abstract types export no constructors; data types' constructors are their
   interface (§2).

---

## 10. Order of work, if accepted

1. Export lists (§2): parser, resolver; make the library's internals private.
2. `Ordering`, `compare`, the merge sort (§4); `text.compare`.
3. The container interface (§3), `table` as a declared type, the heap redesign
   (§5).
4. `bigint`/`bigfloat`, `bit` names (§6); parsing (§7); the smaller changes (§8).
5. Port examples, tests and docs (compiler-guided); regenerate the reference
   tables with `--dump-types`; write the conventions (§9).
