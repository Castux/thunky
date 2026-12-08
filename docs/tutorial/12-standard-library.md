# Chapter 12: The Standard Library

Thunky ships with a standard library embedded in the binary — no installation needed. This chapter walks through each module with enough detail to use it effectively.

Every module is imported explicitly; nearly every program starts with `core`, `list` and `maybe`:

```thunky-static
import core, list, maybe, math, text in
  ...
```

Only the builtin module is imported implicitly: it declares `Bool`, `List` and `String` and the builtins' types.

A module's bindings, types and constructors are available unqualified (`map`, `sort`, `Some`) and also qualified (`list.map`, `maybe.Some`). When two modules export the same name, neither hides the other: the name is overloaded, and each unqualified use is resolved by type. A use the types do not decide is an "ambiguous" error, fixed by qualifying the name or adding a signature (Chapter 14).

Every binding below has a type, listed in the Type column of [the standard library reference](../STDLIB.md); `thunky --dump-types` prints the inferred types of your own program's bindings in the same form.

---

## `core` — combinators, booleans, and control flow

`core` is the foundational module. You will use it in nearly every program of any size.

### Identity and composition

```
import core in
show [
  core.id 42,                -- 42 (identity function)
  (core.compose (mul 2) (add 1)) 5,  -- mul 2 (add 1 5) = 12
  (core.flip sub) 10 3       -- sub 3 10 = 10 - 3 = 7
]
```

- `id x = x` — useful as a no-op placeholder in pipelines.
- `compose f g` — right-to-left composition; same as `<*`.
- `flip f x y = f y x` — reverses the first two arguments.

### `const` and `on`

```
import core, math in
let
  alwaysFive = core.const 5,
  compareByAbs = core.on lt math.abs    -- compare by absolute value
in
  show [alwaysFive 100, alwaysFive "anything", compareByAbs -3 2]
```

- `const c x = c` — ignores its second argument.
- `on f g x y = f (g x) (g y)` — applies `g` to both arguments before comparing with `f`.

### `ap` and `fork`

`on` runs *one* function over *two* arguments. `ap` and `fork` do the opposite: they
run *two* functions over the *same* argument and combine the results.

```
import core, list in
let mean = core.fork fdiv list.length list.sum in
show [
  core.ap add (mul 2) 5,    -- add 5 (mul 2 5) = 15
  mean [1; 2; 3; 4]         -- fdiv (length xs) (sum xs) = 10 / 4 = 2.5
]
```

- `fork h f g x = h (f x) (g x)` — apply `f` and `g` to `x`, combine with `h`.
- `ap f g x = f x (g x)` — the same, except `f x` *is* the combining function.

These two are the reason a pipeline can stay point-free when a value has to be
used twice, which `compose`, `flip` and `const` cannot manage on their own.
[Chapter 13](13-point-free-style.md) is about when that is worth doing — and, at
least as often, when it is not.

### Conditionals

```
import core, maybe in
show [
  core.if True "yes" "no",          -- "yes"
  core.if False "yes" "no",         -- "no"
  -- the first true branch, or the last value
  core.if False 10 < core.if False 20 < core.if True 30 < 99,
  -- Some x when the condition holds, None otherwise
  maybe.when False 10
]
```

`core.if cond t f` — selects `t` if `cond` is `True`, `f` if it is `False`. The condition is a `Bool`: `core.if 1 …` is a type error, and so are branches `t` and `f` of different types.

For more than two branches, chain `if` with the left pipe `<`:

```thunky-static
if cond1 val1
< if cond2 val2
< default
```

`a < b < c` is `a (b c)`, so each `if` receives the rest of the chain as its else branch: this is `if cond1 val1 (if cond2 val2 default)` without the nesting. Each condition is tested in turn and the first true one wins; conditions after it are never evaluated, and neither are the values of branches that lose. Operators do not mix within one chain, so a branch value that contains a `>` pipe needs parentheses.

`maybe.when cond x` is the one-branch conditional that yields a `Maybe`: `Some x` if `cond` holds, `None` otherwise. For several branches with a `Maybe` result, wrap each value and end the `if` chain with `None`: `if c1 (Some x1) < if c2 (Some x2) < None`.

### Boolean logic

```
import core in
show [
  core.and True True,     -- True
  core.and True False,    -- False
  core.or  False True,    -- True
  core.not True           -- False
]
```

The comparison builtins return a `Bool`. `and` and `or` are short-circuiting: if the first argument determines the result, the second is not evaluated. This is pure laziness — not a special instruction.

### Tuple accessors

```
import core in
show [core.first [10, 20], core.second [10, 20]]    -- [10, 20]
```

### `curry` and `uncurry`

```
import core in
let
  sumPair = core.uncurry add,    -- takes a 2-tuple instead of two args
  addCurried = core.curry ([x, y] -> add x y)
in
  show [sumPair [3, 4], addCurried 3 4]    -- [7, 7]
```

- `uncurry f [x, y] = f x y` — adapt a curried function to take a pair.
- `curry f x y = f [x, y]` — adapt a pair-taking function to be curried.

---

## `math` — numeric operations

`math` extends the arithmetic builtins with useful derived functions.

```
import math in
show [
  math.succ 5,        -- 6  (add 1)
  math.pred 5,        -- 4  (sub 1)
  math.abs -7,-- 7
  math.max 3 7,       -- 7
  math.min 3 7,       -- 3
  math.clamp 0 10 15, -- 10 (clamped to upper bound)
  math.isEven 4,        -- True
  math.isOdd 7,         -- True
  math.gcd 18 48,     -- 6
  math.factorial 6    -- 720
]
```

`math.digits n` breaks a non-negative integer into its decimal digits as a list:

```
import math in show (math.digits 12345)    -- [1; 2; 3; 4; 5]
```

Rounding functions: `math.floor`, `math.ceil`, `math.trunc`, `math.round`.

---

## `maybe` — optional values

`maybe` represents "a value that might not be there", avoiding sentinel values like `-1` or `null`. It declares

```thunky-static
type Maybe a = None | Some a
```

so a value of type `Maybe a` is either `None` (absent) or `Some x` (present). The type is distinct from `a`: a `Maybe Number` cannot be passed where a `Number` is expected, so the absent case cannot be forgotten. You take one apart by matching its constructors, and the match must cover both:

```
import maybe in
let
  result = Some 42
in
  show < { None -> 0, Some x -> add x 1 } result    -- 43
```

### Constructors and predicates

```
import maybe in
show [
  None,                   -- None
  Some 99,                -- Some 99
  maybe.isSome (Some 1),  -- True
  maybe.isNone None       -- True
]
```

`Some` is an ordinary function too: `map Some [1; 2]` is `[Some 1; Some 2]`.

### Transforming maybe values

```
import maybe in
show [
  maybe.map (mul 2) (Some 5),   -- Some 10  (applied inside)
  maybe.map (mul 2) None,       -- None     (propagated)
  maybe.valueOr 0 (Some 42),     -- 42       (extract or default)
  maybe.valueOr 0 None           -- 0
]
```

`map f m` — applies `f` to the value inside `Some`, propagates `None`.

`valueOr def m` — extracts the value from `Some`, or returns `def` if `None`. `fold def f m` applies `f` to the value, or returns `def`.

### Chaining: `andThen`

`andThen f m` applies `f` to the value in `Some`, or propagates `None`; `f` itself returns a `Maybe`:

```
import maybe in
let
  safeHead = { Empty -> None, List h _ -> Some h },
  safeDiv = x -> y -> { 0 -> None, n -> Some (fdiv n x) } y
in
  show [
    safeHead [10; 20; 30] > maybe.andThen (safeDiv 100),  -- Some 10
    safeHead []           > maybe.andThen (safeDiv 100)   -- None
  ]
```

`andThen` is the `Maybe` equivalent of "and then, if that succeeded, do this". It chains operations that might fail without nested if-checks.

### Where maybe values come from

Many standard library functions return maybes:

- `list.find p xs` — `Some x` for the first match, or `None`
- `list.head xs`, `list.tail xs`, `list.nth n xs`, etc. (their `!` forms fail instead)
- `list.lookup key assoc` — `Some value` or `None`
- `hashmap.get key m` — `Some value` or `None`; `json.parse s` — `Ok value` or `Err reason`

---

## `list` — comprehensive list processing

You have already seen most of `list` in Chapters 4 and 8. Here are the parts not yet covered.

### `flatMap`

`flatMap f xs` maps `f` over `xs` and concatenates the results:

```
import list in
show (list.flatMap (x -> [x; mul x 10]) [1; 2; 3])
```

Output: `[1; 10; 2; 20; 3; 30]`

Useful when each element produces a variable-length output.

### `mapFilter`

`mapFilter f xs` maps `f` over `xs`; `f` returns a `Maybe`. Elements where `f` returns `None` are dropped; `Some x` contributes `x`:

```
import list, maybe in
let safeRecip = { 0 -> None, x -> Some (fdiv x 1) } in
  show (list.mapFilter safeRecip [1; 0; 2; 0; 4])
```

Output: `[1; 0.5; 0.25]` — zeros are dropped automatically.

### `scanl` and `scanr`

Running totals:

```
import list in
show [
  list.scanl add 0 [1; 2; 3; 4],    -- [0; 1; 3; 6; 10] (running sum)
  list.scanr add 0 [1; 2; 3; 4]     -- [10; 9; 7; 4; 0]
]
```

`scanl f z xs` produces the list of all intermediate `foldl` results. The first element is always `z`.

### `groupBy`

Groups consecutive elements with the same classifier:

```
import list in
show (list.groupBy equal [1; 1; 2; 2; 3; 1; 1])
```

Output: `[[1; 1]; [2; 2]; [3]; [1; 1]]`

`groupBy f xs` groups consecutive runs where `f head element` is `True`.

### `spans`, `tails`, `inits`

```
import list in
show [
  list.tails [1; 2; 3],    -- [[1; 2; 3]; [2; 3]; [3]; []]
  list.inits [1; 2; 3]     -- [[]; [1]; [1; 2]; [1; 2; 3]]
]
```

`tails xs` is all successive suffixes; `inits xs` is all successive prefixes.

### `partition`

`partition p xs` returns `[matching, rest]`:

```
import list in
show (list.partition (gt 3) [1; 2; 3; 4; 5])    -- [[4; 5], [1; 2; 3]]
```

Both halves are lists. This is more efficient than calling `filter` twice.

### Infinite lists

All the lazy list generators:

```
import list in
show [
  list.take 5 (list.upFrom 1),       -- [1; 2; 3; 4; 5]
  list.take 5 (list.downFrom 10),    -- [10; 9; 8; 7; 6]
  list.take 6 (list.cycle [1; 2; 3]),-- [1; 2; 3; 1; 2; 3]
  list.take 4 (list.repeat 0)        -- [0; 0; 0; 0]
]
```

---

## `text` — string operations

Strings are lists of code points. `text` adds higher-level operations.

### Character literals

A character is its code point. A `"…"` string writes special characters with escapes (`"\n"`, `"\t"`, `"\ue9"`); for the code point itself, use `text.char` and the named constants:

```
import text in
show [
  text.char "A",    -- 65
  text.lf,          -- 10 (line feed)
  text.tab,         -- 9
  text.space        -- 32
]
```

`text.char "X"` extracts the code point of the first character — idiomatic for single character values.

### Formatting

```
import list in
write (list.join ", " ["one"; "two"; "three"])    -- one, two, three
```

`join sep strings` concatenates a list of strings with `sep` between them. Like `split`, `hasPrefix` and `padLeft` below, it works on any list, so it lives in `list`; `text` keeps what is specific to characters, lines and words.

```
import list, text in
show [
  list.padLeft 5 (text.char "0") "42",    -- "00042"
  list.padRight 5 (text.char " ") "hi",   -- "hi   "
  text.trim "  hello  "                    -- "hello"
]
```

### Building a message with `format`

Assembling a line out of `flatten` and `string` gets noisy as soon as there is
more than one value in it. `format` takes a template instead, and a list of
strings: each `%s` inserts the next one. A list holds values of one type, so
anything that is not already a string is rendered with `string` first.

```
import text in
text.format "%s scored %s out of %s" ["Ada"; string 449; string 461] > write
```

Output:

```text
Ada scored 449 out of 461
```

Any `%` that does not begin `%s` is an ordinary character, so `"5% of"`
needs nothing special; write `%%s` for those two characters literally.
Since string literals may span lines, one template can hold a whole block:

```
import text in
text.format "sample:  %s
%s characters, %s distinct" ["abracadabra"; string 11; string 5] > write
```

Output:

```text
sample:  abracadabra
11 characters, 5 distinct
```

### Printing lists and tables

A program that ends by printing several lines does not need to write them one at
a time. `writeList` prints one string per line; other values go through `string`:

```
import text in
text.writeList ["first"; "second"; string 42]
```

Output:

```text
first
second
42
```

`writeTable` does the same for rows of cells, sizing each column to its widest
entry. Columns that hold only numbers are right-aligned:

```
import text in
text.writeTable [
  ["word"; "count"];
  ["the"; string 1204];
  ["quick"; string 37];
  ["extraordinarily"; string 5]
]
```

Output:

```text
word             count
the              1204
quick            37
extraordinarily  5
```

Each row is a list of string cells, written with semicolons —
`["the"; string 1204]`. With a comma, `["the", "x"]` would be a pair, not a
row, and the call would not type-check.

A column is right-aligned when every cell in it reads as a number. `"count"` is
text, so that column is left-aligned here; a table without the header row would
line its counts up on the units digit.

Both functions return their argument, so they fit in a pipeline. `text.tableLines`
is the pure counterpart of `writeTable`, returning the lines instead of printing
them, for a report assembled before it is written.

### Character classification

```
import text in
show [
  text.isDigit (text.char "5"),    -- True
  text.isAlpha (text.char "a"),    -- True
  text.isSpace (text.char " "),    -- True
  text.toUpper (text.char "a")     -- 65 (code point for 'A')
]
```

### Parsing

```
import text in
show [
  text.parseNumber "123",                    -- Some 123
  text.parseNumber "-3.14e2",                -- Some (-314)
  text.parseNumber "12x"                     -- None: not a number
]
```

`text.parseNumber` accepts exactly one decimal number — sign, digits, fraction, exponent — and nothing else, not even surrounding spaces. `text.parseNumber!` is the same without the `Maybe`, for input you trust: it fails on anything that is not a number.

```
import list in
show [
  list.split "," "a,b,c" > list.length,   -- 3 (the pieces are strings)
  list.hasPrefix "he" "hello"            -- True
]
```

`split sep s` splits `s` on all occurrences of `sep`. `splitOne sep s` splits on the first occurrence only: `Some [before, after]`, or `None` when `sep` does not occur.

### A practical example: CSV row parser

```
import list, text in
let parseCSV = row -> list.split "," row > list.map text.trim in
  parseCSV "  Alice , 30 , engineer " > list.map write > eval
```

Output:

```text
Alice
30
engineer
```

Note the `list.map write`: the fields are strings, and `show` would render each
as its list of code points. `write` prints them as text.

---

## `hashmap` — hash maps

`hashmap` is the library's key-value store: expected O(log n) lookups and updates, backed by a binary search tree keyed on hash codes.

Under the hood, each key is reduced to a number by the builtin `hash` (which works on any value — numbers, strings, tuples). The BST is ordered by hash code; on a hash collision, `equal` resolves which key actually matches. The tree is never rebalanced and does not need to be: hash codes are scattered, so any insertion order builds a tree shaped like one built in random order, about 1.3 log₂ n deep on average.

```
import hashmap in

let
  h = hashmap.empty
    > hashmap.set "ada" 449
    > hashmap.set "bob" 312
    > hashmap.set "cy"  461
in
  show [
    hashmap.get "ada" h,        -- Some 449
    hashmap.getOr 0 "bob" h,    -- 312
    hashmap.get "dan" h         -- None
  ]
```

Results from `get` are `Maybe` values, like the rest of the library's lookups. The map itself is a `HashMap k v`, an abstract type: only the functions below build and read it.

### API

| Function | Description |
|----------|-------------|
| `empty` | the empty hashmap |
| `singleton k v` | single-entry hashmap |
| `fromList pairs` | build from `[[k, v]; ...]` list |
| `get k m` | `Some v` if `k` is present, `None` otherwise |
| `getOr def k m` | value for `k`, or `def` if absent |
| `set k v m` | insert or replace the entry for `k` (O(log n)) |
| `remove k m` | remove the entry for `k` (O(log n)) |
| `update k f m` | apply `f` to the value at `k`; no-op if absent |
| `updateOr k f def m` | apply `f` if present; insert `def` if absent |
| `keys m` | all keys in hash order |
| `values m` | all values in hash order |
| `toList m` | all `[k, v]` pairs in hash order |
| `isEmpty m`, `size m`, `hasKey k m` | inspection |
| `mapValues f m` | `f` applied to every value |
| `filterKeys p m`, `filterValues p m` | the entries whose key (value) satisfies `p` |
| `union m1 m2` | the entries of both; for a key in both, `m1`'s value |

### Counting with `updateOr`

Tallying occurrences is the canonical hashmap pattern:

```
import list, hashmap in

let
  tally  = list.foldr (w -> m -> hashmap.updateOr w (add 1) 1 m) hashmap.empty,
  words  = list.split " " "the cat sat on the mat the cat sat"
in
  words > tally > hashmap.toList > show
```

`updateOr w (add 1) 1 m` means: if `w` is already in the map, add 1 to its count; otherwise insert it with count 1. `foldr` threads the map through each word from right to left.

### Small association lists

For a handful of pairs read once, a plain list of `[key, value]` pairs and `list.lookup` do without a map: `list.lookup "b" [["a", 1]; ["b", 2]]` is `Some 2`, in O(n).

---

## `set` — hash sets

A `Set a` is a collection of distinct values: the keys of a hashmap, with the values left out. Membership, insertion and removal are each one `hash` and an expected O(log n) walk.

```
import list, set in

let
  a = set.fromList [3; 1; 4; 1; 5; 9; 2; 6],
  b = set.fromList [2; 7; 1; 8]
in
  show [
    set.size a,                                          -- 7
    set.has 4 a,                                      -- True
    set.intersection a b > set.toList > list.sort,       -- [1; 2]
    set.difference b a > set.toList > list.sort          -- [7; 8]
  ]
```

`set.singleton`, `set.isEmpty` and `set.remove` share their names with `list`'s; unqualified uses are resolved by type, but the module often reads best qualified, as here. `toList` gives the elements in hash order, which is no order in particular: sort them when the order matters.

`set.fromList *> set.toList` is the fast way to the distinct elements of a finite list: O(n log n), against `list.nub`'s O(n²). `list.nub` is lazy and keeps the original order, so it still has its uses — an infinite list, or a short one whose order matters.

---

## `treemap` and `treeset` — ordered maps and sets

When the order of the keys matters, `treemap` and `treeset` replace `hashmap` and `set`. They are balanced search trees, and like a heap they carry their comparator: `treemap.empty compare` keeps its keys ascending, `treemap.empty (flip compare)` descending. Traversal is in key order, `size` is O(1), and they answer the questions a hash order cannot: the smallest key, the nearest key on either side of a value, the keys within a range.

```
import core, treemap, treeset in

let
  events = treemap.fromList compare [[1030, 1]; [915, 2]; [1200, 3]; [845, 4]],
  seen = treeset.fromList compare [3; 1; 4; 1; 5; 9; 2; 6]
in
  show [
    treemap.keys events,                                 -- [845; 915; 1030; 1200]
    treemap.lookupGE 1000 events,                        -- Some [1030, 1]: the first at or after 10:00
    treemap.range 900 1100 events > treemap.values,      -- [2; 1]: lo included, hi excluded
    treeset.toList seen,                                 -- [1; 2; 3; 4; 5; 6; 9]
    treeset.lookupLT 5 seen                              -- Some 4
  ]
```

The rest of their interface is `hashmap`'s and `set`'s (`get`, `set`, `remove`, `updateOr`, `union`, …), plus `minimum`, `maximum`, `uncons`, the four lookups `lookupLT`, `lookupLE`, `lookupGT`, `lookupGE`, `split` and `range`. A comparator call per level costs more than one `hash`, so prefer `hashmap` when the order is not needed.

## `queue` — double-ended queues

A `Queue a` adds and removes elements at both ends in O(1) amortized time: `pushBack` and `uncons` make a first-in first-out queue, the frontier of a breadth-first search; `pushFront`, `unsnoc`, `front`, `back`, `popFront` and `popBack` cover the rest.

```
import core, maybe, queue in

let
  -- the labels of a binary tree, level by level: n's children are 2n and 2n + 1
  levels = frontier -> queue.uncons frontier > {
    None -> [],
    Some [n, rest] -> List n (levels (if (gt 7 n) rest (rest > queue.pushBack (mul 2 n) > queue.pushBack (add 1 (mul 2 n)))))
  }
in
  show (levels (queue.singleton 1))   -- [1; 2; 3; 4; 5; 6; 7; 8; 9; 10; 11; 12; 13; 14; 15]
```

---

## `comb` — combinatorics

```
import comb in
show [
  comb.choose 2 [1; 2; 3; 4],         -- all 2-element subsets, as lists [a; b]
  comb.pairs [1; 2; 3; 4],             -- the same selections, as tuples [a, b]
  comb.permutations [1; 2; 3],         -- all orderings
  comb.cartesian [1; 2] [10; 20]           -- Cartesian product, as tuples [x, y]
]
```

`subsets l` — the power set (all subsets, shortest first).

`pairs` and `cartesian` give 2-tuples, ready for a `[a, b] -> …` pattern; `choose` gives lists at every size, so its results are taken apart with `List` patterns, and the match must also cover the shorter lists the type allows (Exercise 12.8).

These operations can produce exponentially many results, so use `take` if you only need a few.

---

## `heap` — priority queues

A leftist heap provides O(log n) insertion and removal of the first element. A heap carries its comparator, in the style of `compare`, and keeps the element that comes first under it at the top:

```
import core, heap in

let
  h = heap.fromList compare [5; 2; 8; 1; 9; 3]       -- smallest first
in
  show [
    heap.top h,                                      -- Some 1
    heap.toList h,                                   -- [1; 2; 3; 5; 8; 9]
    heap.fromList (flip compare) [5; 2; 8] > heap.toList   -- [8; 5; 2]: largest first
  ]
```

`heap.empty (on compare first)` orders pairs by their first field, which is how a priority queue of `[priority, task]` pairs is built. `heap.uncons h` gives `Some [first, rest]` — `top` and `pop` in one step — or `None` for an empty heap. To sort a list, `list.sortBy` is simpler; a heap is for when elements arrive and leave over time.

---

## `bit`, `bigint`/`bigfloat`, `json`, `random`, `parser` — the specialist modules

The remaining modules solve one problem each, and are worth knowing exist
even before you need them. All are written in Thunky, with no builtin
added for any of them — which is the point: `bit`, `bigint` and `bigfloat` in particular are
built entirely out of the ordinary float64 arithmetic of Chapter 2.

**`bit`** — bitwise operations on 32-bit integers, for hashing, checksums, and
anything that thinks in words. Chapter 13 uses it without introduction; this is
that introduction.

```
import bit, text in
[
  string (bit.and 12 10);      -- 8, from 1100 & 1010
  string (bit.xor 12 10);      -- 6
  string (bit.shiftLeft 3 1);   -- 8; threshold-first, so this shifts 1 by 3
  string (bit.popCount 255);    -- 8
  bit.toHex 48879               -- 0000beef
] > text.writeList
```

**`bigint` and `bigfloat`** — arbitrary-precision integers and floats, for when
2⁵³ is not enough. Values have their own types, `BigInt` and `BigFloat`, so they
cannot be mixed up with plain numbers: build them with `bigint.fromNumber` /
`bigint.parse!`, combine them with `add`, `mul` and friends — the same names
as for numbers, chosen by type — and read them back with `toString`.

```
import bigint in
bigint.pow 100 (bigint.fromNumber 2) > bigint.toString > write
```

That is 2¹⁰⁰ exactly, all thirty-one digits of it. `bigfloat` carries floats at
a chosen precision — `bigfloat.sqrt`, `bigfloat.div`, `bigfloat.toString` — which is how the
Project Euler solutions that need a thousand digits of a square root get them.

**`json`** — a parser and printer. A parsed value is a `Json`, a declared type
with one constructor per JSON type — `JNumber n`, `JObject pairs`, and so on —
so a JSON document is ordinary Thunky data you can pattern-match on, and a match
that forgets a case does not compile. `get`, `at` and `path` reach into it
without matching by hand; a `path` is a list of steps, `Key "name"` or
`Index 1`. `parse` returns a `Result`: the document, or the line, the column and
what was expected at the first error; `parse!` is the same for input you trust. Here
`result.orAbort` takes the document out of the `Result`, or stops the program
with the reason, which keeps `doc` free of a `!` (a binding that uses `parse!`
must carry one). The accessors return `Maybe` values, since a key may be
missing, which is why `maybe.value!` appears twice here.

```
import maybe, result, json, text in
let doc = json.parse '{"name": "Ada", "scores": [7, 9, 8]}' > result.orAbort in
[
  json.path [Key "name"] doc > maybe.value! > json.stringify;              -- "Ada"
  json.path [Key "scores"; Index 1] doc > maybe.value! > json.stringify    -- 9
] > text.unlines > write
```

Note the single quotes around the document: a `'…'` string is raw, so double
quotes need no escape inside it (in `"…"`, each would be `\"`).

**`random`** — pseudo-random numbers without mutable state. A generator is a
value: `random.next g` gives a number in (0, 1) *and the next generator*, which
the program threads along, so the same seed always gives the same run.
`random.numbers g` turns the draws into an infinite list, the lazy way to
avoid the threading when the generator is not needed again.

```
import list, math, random in
random.numbers (random.seed 2026) > take 5 > map (x -> floor (mul 6 x) > add 1)   -- five dice
```

**`parser`** — parser combinators, for input more structured than `text.words`
can split. A sequence reads as a pipe: start from `succeed` with a function,
`keep` the parsers that give its arguments, `skip` the ones that do not. A
failure says where and what was expected. `json`'s own parser is written with
it: the grammar in `core/json.þ` is a complete, realistic example.

```
import core, list, result, text, parser in
let
  pair = parser.succeed (k -> v -> [k, v])
    > parser.keep (parser.takeWhile1 isAlpha)
    > parser.skip (parser.literal "=")
    > parser.keep parser.integer,
  pairs = parser.sepBy (parser.literal ";") pair
in
[
  parser.parse pairs "a=1;bc=-2" > result.map (map second) > string;   -- Ok [1; -2]
  parser.parse pairs "a=1;b2" > result.fold id (const "")              -- line 1, column 6: expected "="
] > text.unlines > write
```

The full interface of all of them is in
[the standard library reference](../STDLIB.md).

---

## Summary

| Module | What it provides |
|--------|-----------------|
| `core` | `id`, `flip`, `compose`, `const`, `on`, `ap`, `fork`, `if`, `and`, `or`, `not`, `curry`, `uncurry`, `fix`, `Ordering`, `compare` |
| `math` | `succ`, `pred`, `abs`, `max`, `min`, `clamp`, `isEven`, `isOdd`, `gcd`, `factorial`, `digits`, `divMod`, `isqrt`, rounding |
| `maybe` | Optional values: `None`, `Some`, `map`, `andThen`, `valueOr`, `fold`, `value!`, `orAbort`, `orElse`, `when` |
| `result` | Outcomes with a reason: `Ok`, `Err`, `map`, `andThen`, `valueOr`, `fold`, `toMaybe`, `orAbort` |
| `list` | Complete list library: construction, higher-order, folding, slicing, sorting, infinite lists |
| `text` | Strings: `char`, constants, formatting, classification, `parseNumber`, `compare`, `sort` |
| `hashmap` | Hash maps (O(log n)): `get`, `set`, `remove`, `update`, `updateOr`, `keys`, `values`, `toList` |
| `set` | Hash sets (O(log n)): `fromList`, `toList`, `has`, `insert`, `remove`, `union`, `intersection`, `difference` |
| `treemap`, `treeset` | Ordered maps and sets carrying their comparator: the `hashmap`/`set` operations, `minimum`, `maximum`, `lookupLT`/`LE`/`GT`/`GE`, `split`, `range` |
| `queue` | Double-ended queues, O(1) amortized: `pushFront`, `pushBack`, `uncons`, `unsnoc`, `front`, `back` |
| `random` | A pure generator threaded by hand: `seed`, `next`, `range`, `numbers`, `shuffle` |
| `parser` | Parser combinators: `succeed f > keep p > skip q`, `or`, `oneOf`, `many`, `sepBy`, `chainLeft`, `parse` |
| `comb` | `choose`, `pairs`, `permutations`, `cartesian`, `subsets` |
| `heap` | Priority queues carrying their comparator: `empty`, `insert`, `top`, `pop`, `uncons`, `toList` |
| `bit` | 32-bit bitwise operations: `and`, `or`, `xor`, `shiftLeft`, `popCount`, `toHex` |
| `bigint`, `bigfloat` | Arbitrary precision: `parse`, `add`, `pow`, `compare`, `toString`, `sqrt` |
| `json` | `parse` (a `Result`), `stringify`, `get`, `at`, `path` over the `Json` type |
| `vec2`, `vec3`, `mat2`, `mat3` | Small vectors and matrices as tuples: `add`, `dot`, `cross`, `manhattan`, `det`, `inverse`, `solve`, `rotations` |
| `vector`, `matrix` | Any size, as lists: `dot`, `mul`, `rref`, `rank`, `det`, `inverse`, `solve`, `solveGeneral`, `nullSpace`, exact `detInt`/`solveInt` |
| `linsys` | Sparse linear systems over named unknowns: `solve`, `values`, `rank`, `inconsistencies` |

---

## Exercises

### Exercise 12.1 — Maybe chaining

Write a function `safeSqrt` that returns `Some (sqrt x)` if `x ≥ 0`, `None` otherwise. Then chain it with a function that multiplies by 10, and test on `[4; -1; 9; -4]`.

<details>
<summary>Solution</summary>

```
import core, list, maybe in
let
  safeSqrt = x -> if (gte 0 x) (Some (sqrt x)) None
in
  map (x -> safeSqrt x > maybe.map (mul 10)) [4; -1; 9; -4] > show
```

Output: `[Some 20; None; Some 30; None]`

</details>

---

### Exercise 12.2 — Word frequency

Using `list.split`, `list.sortBy`, and `hashmap`, write a program that counts the frequency of each word in the string `"the cat sat on the mat the cat sat"`. Display the word-count pairs sorted by count (descending).

<details>
<summary>Solution</summary>

```
import core, list, hashmap in

let
  words = list.split " " "the cat sat on the mat the cat sat",
  count = list.foldl (m -> w -> hashmap.updateOr w (add 1) 1 m) hashmap.empty words,
  pairs = hashmap.toList count
in
  show (list.sortBy (core.flip (core.on core.compare core.second)) pairs)
```

Output: something like `[["the", 3]; ["cat", 2]; ["sat", 2]; ["on", 1]; ["mat", 1]]`, with the strings shown as text for readability (`show` prints them as lists of code points)

Note: `on compare second` compares pairs by their second element (the count); `flip` makes the order descending.

</details>

---

### Exercise 12.3 — Parse and filter in one pass

The string `"12,,7,abc,30,4x,0"` is a comma-separated field list in which some fields are not numbers: one is empty, one is letters, one is a number with a letter stuck to it. Split it, and in a single pass keep only the fields that are numbers, converted. Then sum them.

`text.parseNumber` returns a `Maybe` — `Some` for a valid field, `None` otherwise — so `list.mapFilter` can do the filtering. Note that `0` is a perfectly good value, so a sentinel like `-1` or `0` would not work here; the `Maybe` is what makes "no value" distinct from "the value zero".

<details>
<summary>Solution</summary>

```
import list, text in
let
  fields = list.split "," "12,,7,abc,30,4x,0"
in
  show [fields > mapFilter text.parseNumber, fields > mapFilter text.parseNumber > sum]
```

Output: `[[12; 7; 30; 0], 49]`

`mapFilter f` keeps the values of the `Some`s that `f` returns, in one pass. Written by hand, the test would be "non-empty and every character a digit" — `maybe.when (and (gt 0 (length s)) (all text.isDigit s)) …` — but `parseNumber` already refuses everything that is not a number, including the empty field.

</details>

---

### Exercise 12.4 — Top-k without sorting

Write `topK k xs` returning the `k` largest elements of `xs` in descending order, using `heap` rather than `list.sort`. Test it with `topK 3 [5; 17; 2; 99; 4; 42; 8]`.

Remember the comparator convention: the element that comes first under the comparator is at the top, so `flip compare` builds a *max*-heap.

<details>
<summary>Solution</summary>

```
import core, list, heap in
let topK = k -> xs -> xs > heap.fromList (flip compare) > heap.toList > take k in
  show (topK 3 [5; 17; 2; 99; 4; 42; 8])
```

Output: `[99; 42; 17]`

`heap.toList` is lazy — one cons cell per pop — so `take k` performs exactly `k` pops and the remaining `n - k` elements are never ordered at all. With `flip compare` as the comparator the top is the largest element, so the pops come out descending and no reversal is needed.

</details>

---

### Exercise 12.5 — Number formatting

Using `text` and `list`, write a function `commaFormat` that takes a non-negative integer and formats it with commas every three digits: `1234567` → `"1,234,567"`.

Hint: `string n` gives you the digit characters as a list of code points. Use `list.mapIndex` to decide, for each character, whether a comma should follow it.

<details>
<summary>Solution</summary>

A comma follows position `i` when the number of characters remaining after it is non-zero and divisible by 3:

```
import core, list, text in

let
  commaFormat = n ->
    let
      s    = n > string,
      sLen = s > list.length,
      step = i -> c ->
        let after = sub (add i 1) sLen in   -- sLen - i - 1  (digits remaining)
          if (and (gt 0 after) (eq 0 (mod 3 after)))
            [c; text.char ","]
            [c]
    in
      s > mapIndex step > flatten
in
  commaFormat 1234567 > write
```

Output: `1,234,567`

`sub a b = b - a`, so `sub (add i 1) sLen = sLen - (i + 1)` = digits to the right of position `i`. A comma is inserted after digit `i` when that count is positive and divisible by 3.

</details>

---

### Exercise 12.6 — Aligned columns with `string`

`string n` renders a number as a string (a list of code points), which is what lets you feed numbers to the `text` formatting functions. Use it with `list.padRight` and `list.padLeft` to print `[["alice", 42]; ["bob", 7]; ["carolyn", 1234]]` as a two-column table: names left-aligned in a field of 8, scores right-aligned in a field of 5.

<details>
<summary>Solution</summary>

```
import list, text in
let
  row = [name, score] -> flatten [
    list.padRight 8 text.space name;
    list.padLeft 5 text.space (string score)
  ],
  rows = [["alice", 42]; ["bob", 7]; ["carolyn", 1234]]
in
  rows > list.map row > list.map write > eval
```

Output:

```text
alice      42
bob         7
carolyn  1234
```

Since a string *is* a list of code points, concatenating two padded fields is just `flatten` over a list of them. `list.map write` builds a lazy list of write actions and `eval` forces it, which is what actually performs the output.

</details>

---

### Exercise 12.7 — The most frequent words

Extend the word-frequency counter of Exercise 12.2 to a longer sentence, and display only the five most frequent words, sorted by frequency descending.

<details>
<summary>Solution</summary>

```
import core, list, hashmap in

let
  sentence = "the cat sat on the mat the cat sat on the mat and the cat",
  words    = sentence > list.split " ",
  counts   = words > list.foldr (w -> m -> hashmap.updateOr w (add 1) 1 m) hashmap.empty,
  pairs    = counts > hashmap.toList,
  top5     = pairs > list.sortBy (core.flip (core.on core.compare core.second)) > list.take 5
in
  top5 > show
```

Output: `[["the", 5]; ["cat", 3]; ["mat", 2]; ["on", 2]; ["sat", 2]]`, strings shown as text (ties come out in hash order)

`hashmap.updateOr w (add 1) 1 m` increments `w`'s count if present, inserts 1 if not. `core.on core.compare core.second` compares pairs by their second element (the count), and `core.flip` makes the order descending.

</details>

---

### Exercise 12.8 — Combinatorics: Pythagorean triples

Use `comb.choose 3` to enumerate every 3-element subset of `[1 … 20]`, then keep the ones `[a; b; c]` satisfying `a² + b² = c²`. Display the triples and how many there are.

`comb.choose k xs` yields subsets in the order the elements appear in `xs`, so within each subset `a < b < c` already — you do not need to sort or to consider permutations.

<details>
<summary>Solution</summary>

```
import list, comb in
let triples =
  comb.choose 3 (list.rangeIncl 1 20)
    > filter {
        List a (List b (List c _)) -> eq (add (mul a a) (mul b b)) (mul c c),
        _ -> False
      }
in
  show [triples, list.length triples]
```

Output: `[[[3; 4; 5]; [5; 12; 13]; [6; 8; 10]; [8; 15; 17]; [9; 12; 15]; [12; 16; 20]], 6]`

There are `C(20,3) = 1140` subsets, which is small enough to enumerate outright. `comb` counts grow explosively, though — `choose 3` of 200 elements is over a million subsets — so for larger inputs pair it with `list.take`, or narrow the search before you generate.

</details>
