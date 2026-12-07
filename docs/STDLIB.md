# Thunky — Standard Library

The modules embedded in the Thunky binary, written in Thunky itself. The
language they are written in is described in the
[language reference](LANGUAGE.md).

The standard library is a collection of Thunky modules **embedded in the
Thunky binary** — no separate installation is needed. Modules are written in
Thunky itself and are split by concern across twenty-two files in `core/`, plus
`builtin.þ`, which declares `Bool`, `List`, `String` and the builtins' types
([§8](LANGUAGE.md#8-modules-and-programs), [§10](LANGUAGE.md#10-built-in-functions)).

**Module search order.** For every `import name`, the runtime checks the
directory of the program being run, then the working directory, then the
embedded library ([§8](LANGUAGE.md#module-search)). Placing your own `list.þ` (or any
other core module name) beside your program **shadows** the built-in one for
that run. The builtin module is the exception: it is always the embedded one.

Every module is imported explicitly, including `core`, `list` and `maybe`,
which nearly every program uses. Only the builtin module is imported
implicitly ([§8](LANGUAGE.md#8-modules-and-programs)).

The tables below list each module's **public interface**: the bindings that are
supported and will not change shape without notice. Each binding's type is its
signature in the module's source, where every public binding has one.

Thunky has no privacy mechanism — every binding in a module is importable — so
each module's internals are reachable too. Around sixty bindings are in that
position, most of them in `bigint` (its limb arithmetic: `magAdd`, `magDivMod`,
`normalize`, …) and `json` (its recursive-descent parser: `parseValue`,
`parseEscape`, …), where the interesting code is naturally written as a stack of
small helpers. **Anything not in a table below is an implementation detail**:
usable if you are reading the source anyway, but undocumented, unstable, and
not something to build on.

## Contents

- [Conventions](#conventions)
- [`core` — combinators, tuple accessors, and boolean logic](#core--combinators-tuple-accessors-and-boolean-logic)
- [`maybe` — optional values](#maybe--optional-values)
- [`result` — outcomes with a reason](#result--outcomes-with-a-reason)
- [`math` — numeric operations](#math--numeric-operations)
- [`list` — list operations and infinite lists](#list--list-operations-and-infinite-lists)
- [`comb` — combinatorics](#comb--combinatorics)
- [`heap` — priority queues (leftist heaps)](#heap--priority-queues-leftist-heaps)
- [`table` — association lists](#table--association-lists)
- [`hashmap` — hash maps](#hashmap--hash-maps)
- [`set` — hash sets](#set--hash-sets)
- [`bit` — bitwise operations on 32-bit integers](#bit--bitwise-operations-on-32-bit-integers)
- [`bigint` and `bigfloat` — arbitrary-precision integers and floats](#bigint-and-bigfloat--arbitrary-precision-integers-and-floats)
- [`vec2` and `vec3` — small vectors](#vec2-and-vec3--small-vectors)
- [`mat2` and `mat3` — small matrices](#mat2-and-mat3--small-matrices)
- [`vector` — vectors of any dimension](#vector--vectors-of-any-dimension)
- [`matrix` — matrices of any size](#matrix--matrices-of-any-size)
- [`linsys` — sparse systems over named unknowns](#linsys--sparse-systems-over-named-unknowns)
- [`json` — JSON parsing and printing](#json--json-parsing-and-printing)
- [`text` — string formatting and parsing](#text--string-formatting-and-parsing)

## Conventions

The library follows these throughout:

1. Data last, threshold first: `sub 1 x` is `x - 1`, `lt 4 x` is `x < 4`,
   `compare a b` is how `b` compares to `a`, `bigint.mod d n` is `n mod d`.
2. One name per operation across modules: containers share `empty`,
   `singleton`, `fromList`, `toList`, `isEmpty`, `size`, `has`, `get`, `getOr`,
   `hasKey`, `set`, `insert`, `remove`, `update`, `updateOr`, `keys`, `values`,
   `mapValues`, `union`; ordered types share `compare`. A use is resolved by type
   ([§8](LANGUAGE.md#8-modules-and-programs)); names are reused only with different types.
3. The plain name is total; a partial form carries a `!` (`head!`,
   `toNumber!`), and a default form ends in `Or` (`headOr`).
4. Predicates are `isX` and return `Bool`; comparators return `Ordering`.
5. `Maybe` for absence, `Result` when the failure has a reason to give.

---

## `core` — combinators, tuple accessors, and boolean logic

Boolean logic over `Bool`, which the builtin module declares ([§4](LANGUAGE.md#builtin-types)).

**Combinators**

| Name | Type | Description |
|------|------|-------------|
| `id` | `a -> a` | identity: `id x = x` |
| `compose f g` | `(a -> b) -> (c -> a) -> c -> b` | right-to-left composition: `(compose f g) x = f (g x)` |
| `flip f` | `(a -> b -> c) -> b -> a -> c` | flip first two arguments: `flip f x y = f y x` |
| `curry f` | `([a, b] -> c) -> a -> b -> c` | `curry f x y = f [x, y]` |
| `uncurry f` | `(a -> b -> c) -> [a, b] -> c` | `uncurry f [x, y] = f x y` |
| `const c` | `a -> b -> a` | constant function: `const c x = c` |
| `on f g` | `(a -> a -> b) -> (c -> a) -> c -> c -> b` | apply `g` to two arguments then `f`: `(on f g) x y = f (g x) (g y)` |
| `ap f g` | `(a -> b -> c) -> (a -> b) -> a -> c` | apply both to one argument, `f x` consuming `g x`: `(ap f g) x = f x (g x)` |
| `fork h f g` | `(a -> b -> c) -> (d -> a) -> (d -> b) -> d -> c` | apply `f` and `g` to one argument, combine with `h`: `(fork h f g) x = h (f x) (g x)` |
| `dup f` | `(a -> a -> b) -> a -> b` | pass one argument to `f` twice: `dup f x = f x x` (`dup mul` squares) |
| `applyTo a f` | `a -> (a -> b) -> b` | apply `f` to `a`, the pipe as a function: `applyTo a f = a > f` |
| `fix f` | `(a -> a) -> a` | fixed-point combinator: `fix f = f (fix f)` |
| `pair a b` | `a -> b -> [a, b]` | the 2-tuple `[a, b]`; `first` and `second` take it apart |
| `first [a, b]` | `[a, b] -> a` | first element of a 2-tuple |
| `second [a, b]` | `[a, b] -> b` | second element of a 2-tuple |

`on`, `ap`, and `fork` are the three ways to run a value through inner functions
before combining the results, and they are what make a pipeline point-free where
`compose` alone cannot. `on` applies the *same* `g` to *two* arguments — the
comparator idiom, `sortBy (on compare second)`. `ap` and `fork` apply *two different*
functions to the *same* argument: `ap` lets `f x` be the combining function, while
`fork` names the combiner up front, which is usually what you want. They are
interdefinable — `fork h f g` is `ap (f *> h) g`. `dup f` is the special case
`ap f id`, where the second function is the identity.

`applyTo` is `flip id`: it turns a value into "apply to this value", for when
the value is fixed and the function varies — `map (applyTo 3) fs` applies each
function in `fs` to `3`.

```
import core, list in
let mean = fork fdiv length sum in    -- fdiv a b = b / a, so this is sum / length
show [ap add (mul 2) 5, mean [1; 2; 3; 4]]    -- [15, 2.5]
```

**Booleans / control flow**

| Name | Type | Description |
|------|------|-------------|
| `Bool` | type | `False \| True` |
| `if cond t f` | `Bool -> a -> a -> a` | `t` when `cond` is `True`, `f` when it is `False` |
| `and a b` | `Bool -> Bool -> Bool` | logical and (short-circuits: if `a` is `False`, `b` is not evaluated) |
| `or a b` | `Bool -> Bool -> Bool` | logical or (short-circuits: if `a` is `True`, `b` is not evaluated) |
| `not b` | `Bool -> Bool` | logical not |

**Ordering**

| Name | Type | Description |
|------|------|-------------|
| `Ordering` | type | `Less \| Equal \| Greater`, the result of a three-way comparison |
| `compare a b` | `Number -> Number -> Ordering` | how `b` compares to `a`: `Less` if `b < a`, `Greater` if `b > a`, else `Equal` (threshold first, like `lt`) |

`compare` is overloaded by the ordered types of other modules (`text.compare`,
`bigint.compare`, `bigfloat.compare`). Every function that takes a comparator
(`list.sortBy`, `maximumBy`, `heap.empty`, …) takes one of `compare`'s shape:
`sortBy compare` sorts ascending, `sortBy (flip compare)` descending, and
`sortBy (on compare f)` by the key `f`, of any ordered type.

For more than two branches, chain `if` with the left pipe: each `if` takes the
rest of the chain as its else branch, so

```thunky-static
if c1 x1
< if c2 x2
< x3
```

is `if c1 x1 (if c2 x2 x3)` without the nesting. Conditions after the first true
one are not evaluated. Branch values that contain a `>` pipe must be
parenthesized, since operators do not mix in one chain. When the result should
be a `Maybe`, wrap the branches and end with `None`:
`if c1 (Some x1) < if c2 (Some x2) < None`.

`core` used to carry a variadic `case cond1 val1 … else defval` for this. It was
removed: the shape of each argument depended on the *value* of the one before
it — `else` was the number `2` — so nothing about a call said how many branches
it had, and a mis-stepped chain failed somewhere else entirely. `maybe.elseWhen`,
which chained after `maybe.when` and was closed by `maybe.default` (now `withDefault`), was removed
in 1.2 for the `if` chain: it built and unwrapped a `Maybe` at every step, for
no gain in clarity.

---

## `maybe` — optional values

`type Maybe a = None | Some a`: a value of type `Maybe a` is either `None`
(absent) or `Some x` (present). Match on the constructors
directly — `{ None -> …, Some x -> … }` — or use the functions below.

**Construction and tests**

| Name | Type | Description |
|------|------|-------------|
| `isSome m` | `Maybe a -> Bool` | `True` if `m` is `Some x` |
| `isNone m` | `Maybe a -> Bool` | `True` if `m` is `None` |

**Transformation and extraction**

| Name | Type | Description |
|------|------|-------------|
| `fmap f m` | `(a -> b) -> Maybe a -> Maybe b` | apply `f` to the wrapped value; propagate `None` |
| `andThen f m` | `(a -> Maybe b) -> Maybe a -> Maybe b` | apply `f` to the wrapped value and return its result; propagate `None`: chains steps that may each fail |
| `orElse other m` | `Maybe a -> Maybe a -> Maybe a` | `m` if it is `Some`, otherwise `other` |
| `when cond x` | `Bool -> a -> Maybe a` | `Some x` if `cond` holds, `None` otherwise |
| `value! m` | `Maybe a -> a` | the wrapped value; crashes on `None` |
| `orAbort msg m` | `String -> Maybe a -> a` | the wrapped value; for `None`, stops the program with `msg` (`abort`: a handled case, so the caller is not partial) |
| `withDefault def m` | `a -> Maybe a -> a` | the wrapped value, or `def` if `None` |
| `fold def f m` | `b -> (a -> b) -> Maybe a -> b` | `f` applied to the wrapped value, or `def` if `None` |
| `toList m` | `Maybe a -> List a` | `[x]` for `Some x`, `[]` for `None` |
| `fromList l` | `List a -> Maybe a` | `Some` first element of `l`, or `None` if it is empty |
| `cat ms` | `List (Maybe a) -> List a` | the values of the `Some`s, in order |

```
import core, maybe in

let safeDivide = x -> y ->
  if (eq y 0)
    None
    (Some (fdiv y x))             -- fdiv is threshold-first: fdiv y x is x / y
in
show [
  maybe.fmap (mul 2) (safeDivide 10 5),   -- Some 4
  maybe.fmap (mul 2) (safeDivide 10 0),   -- None
  maybe.withDefault 0 (safeDivide 10 0)       -- 0
]
```

---

## `result` — outcomes with a reason

`type Result a e = Ok a | Err e`: `Ok x` holds a value, `Err e` the reason the
operation failed. `Maybe` is for plain absence; a `Result` says why
(`json.parse` returns the offset and the reason). The names follow `maybe`'s and
overload them by type.

| Name | Type | Description |
|------|------|-------------|
| `isOk r`, `isErr r` | `Result a e -> Bool` | which one it is |
| `fmap f r` | `(a -> b) -> Result a e -> Result b e` | `f` applied to the value; `Err` passes through |
| `mapErr f r` | `(e -> f) -> Result a e -> Result a f` | `f` applied to the reason; `Ok` passes through |
| `andThen f r` | `(a -> Result b e) -> Result a e -> Result b e` | chains steps that may each fail; the first `Err` passes through |
| `withDefault def r` | `a -> Result a e -> a` | the value, or `def` for `Err` |
| `fold onErr onOk r` | `(e -> b) -> (a -> b) -> Result a e -> b` | one function for each case |
| `toMaybe r` | `Result a e -> Maybe a` | `Some` value, or `None` (the reason is dropped) |
| `fromMaybe e m` | `e -> Maybe a -> Result a e` | `Ok` of the value, or `Err e` for `None` |
| `value! r` | `Result a String -> a` | the value; crashes with the reason for `Err` |
| `orAbort r` | `Result a String -> a` | the value; for `Err`, stops the program with the reason (`abort`) |

---

## `math` — numeric operations

The arithmetic and comparison primitives (`add`, `mul`, `sub`, `div`, `fdiv`,
`mod`, `fmod`, `pow`, `sqrt`, `eq`, `lt`, `lte`, `gte`, `gt`, `neq`) are
builtins, always in scope without an import — see [§10](LANGUAGE.md#10-built-in-functions).
This module adds the derived operations.

| Name | Type | Description |
|------|------|-------------|
| `maxInt` | `Number` | `2^53` = `9007199254740992`: every integer from `-maxInt` to `maxInt` is a `Number` exactly, and `add 1 maxInt` is `maxInt` again; also the bound of the builtin `hash`, which is in `[0, maxInt)` |
| `succ` | `Number -> Number` | `add 1` |
| `pred` | `Number -> Number` | `sub 1` |
| `negate n` | `Number -> Number` | arithmetic negation |
| `signum n` | `Number -> Number` | sign of `n`: `-1`, `0`, or `1` |
| `abs n` | `Number -> Number` | absolute value |
| `max a b` | `Number -> Number -> Number` | larger of `a`, `b` |
| `min a b` | `Number -> Number -> Number` | smaller of `a`, `b` |
| `clamp lo hi n` | `Number -> Number -> Number -> Number` | clamp `n` to `[lo, hi]` |
| `trunc n` | `Number -> Number` | round towards zero |
| `floor n` | `Number -> Number` | round towards −∞ |
| `ceil n` | `Number -> Number` | round towards +∞ |
| `round n` | `Number -> Number` | round half-up |
| `isInteger n` | `Number -> Bool` | `True` if `n` has no fractional part |
| `floorMod a n` | `Number -> Number -> Number` | `n mod a`, always in `[0, a)` for positive `a` — unlike `mod`, which truncates toward zero |
| `even n` | `Number -> Bool` | `True` if `n mod 2 = 0` |
| `odd n` | `Number -> Bool` | `True` if `n mod 2 ≠ 0` |
| `gcd a b` | `Number -> Number -> Number` | greatest common divisor |
| `lcm a b` | `Number -> Number -> Number` | least common multiple |
| `factorial n` | `Number -> Number` | `n!` for non-negative integer `n` |
| `digitsBase b n` | `Number -> Number -> List Number` | digits of non-negative integer `n` in base `b`, most significant first (`digitsBase 2 6 = [1; 1; 0]`, `digitsBase 16 255 = [15; 15]`) |
| `digits n` | `Number -> List Number` | decimal digits of non-negative integer `n` as a list, `digitsBase 10` (`digits 123 = [1; 2; 3]`, `digits 0 = [0]`) |
| `fromDigitsBase b ds` | `Number -> List Number -> Number` | the number whose base-`b` digits are `ds`, most significant first; the inverse of `digitsBase b` (`fromDigitsBase 2 [1; 1; 0] = 6`) |
| `fromDigits ds` | `List Number -> Number` | `fromDigitsBase 10`, the inverse of `digits` (`fromDigits [1; 2; 3] = 123`) |
| `divMod d n` | `Number -> Number -> [Number, Number]` | `[div d n, mod d n]`, threshold first like `div` |
| `isqrt n` | `Number -> Number` | the largest integer whose square is at most `n` (exact, where `floor (sqrt n)` can be off by one for large `n`); `0` for `n < 0` |

---

## `list` — list operations and infinite lists

Functions over `type List a = Empty | List a (List a)` and `alias String =
List Number`, which the builtin module declares
([§6](LANGUAGE.md#lists-and-strings)).

**Construction**

| Name | Type | Description |
|------|------|-------------|
| `singleton x` | `a -> List a` | the one-element list `[x]` |
| `replicate n x` | `Number -> a -> List a` | a list of `n` copies of `x` |
| `range a b` | `Number -> Number -> List Number` | `[a; a+1; …; b-1]` — half-open, `b` excluded |
| `rangeIncl a b` | `Number -> Number -> List Number` | `[a; a+1; …; b]` — both endpoints inclusive; `range a (succ b)` |

**Inspection**

| Name | Type | Description |
|------|------|-------------|
| `isEmpty l` | `List a -> Bool` | `True` if `l` is the empty list |
| `length l` | `List a -> Number` | number of elements |
| `size l` | `List a -> Number` | `length`, under the name every container shares |
| `has e l` | `a -> List a -> Bool` | `True` if `e` occurs in `l` (structural equality) |
| `lookup key l` | `a -> List [a, b] -> Maybe b` | search an association list `[[k1, v1]; …]`; `Some v` for the first matching key, or `None` |

**Accessors.** Each comes in three forms: the plain name returns a `Maybe`, the
`!` form crashes on the empty list or an index past the end
([§7](LANGUAGE.md#7-partial-functions)), and the `…Or` form takes a default.

| Name | Type | Description |
|------|------|-------------|
| `head l` | `List a -> Maybe a` | `Some` first element, or `None` if `l` is empty |
| `tail l` | `List a -> Maybe (List a)` | `Some` of everything but the first element, or `None` |
| `last l` | `List a -> Maybe a` | `Some` last element, or `None` |
| `init l` | `List a -> Maybe (List a)` | `Some` of everything but the last element, or `None` |
| `nth n l` | `Number -> List a -> Maybe a` | `Some` element at zero-based index `n`, or `None` if `l` has `n` elements or fewer |
| `maximum l` | `List Number -> Maybe Number` | `Some` largest element, or `None` |
| `minimum l` | `List Number -> Maybe Number` | `Some` smallest element, or `None` |
| `uncons l` | `List a -> Maybe [a, List a]` | `Some [h, t]`, or `None` if `l` is empty |
| `head! l`, `tail! l`, `last! l`, `init! l` | `List a -> a`, `List a -> List a`, … | the same without the `Maybe`; crash on `[]` |
| `nth! n l` | `Number -> List a -> a` | element at index `n`; crashes if `l` is too short |
| `maximum! l`, `minimum! l` | `List Number -> Number` | largest / smallest element; crash on `[]` |
| `headOr def l` | `a -> List a -> a` | first element, or `def` if `l` is empty |
| `lastOr def l` | `a -> List a -> a` | last element, or `def` if `l` is empty |
| `nthOr def n l` | `a -> Number -> List a -> a` | element at index `n`, or `def` if `l` is too short |
| `maximumOr def l` | `Number -> List Number -> Number` | largest element, or `def` if `l` is empty |
| `minimumOr def l` | `Number -> List Number -> Number` | smallest element, or `def` if `l` is empty |

`maximumOr def` is not `foldlStrict max def`: the default stands in for the
answer, it does not take part in the comparison, so `maximumOr 0 [-5; -3]` is
`-3` rather than `0`.

Prefer `headOr 0 x` to `if (isEmpty x) 0 (head! x)`: it states the
requirement once, in the accessor, rather than twice — and the latter is marked
partial ([§7](LANGUAGE.md#7-partial-functions)).

**Modification**

| Name | Type | Description |
|------|------|-------------|
| `prepend prefix xs` | `List a -> List a -> List a` | `prefix` followed by `xs`; `prepend prefix` is a partial that prepends a fixed prefix |
| `append suffix xs` | `List a -> List a -> List a` | `xs` followed by `suffix`; natural in a pipe: `xs > append suffix` |
| `reverse l` | `List a -> List a` | reverse the order of elements |
| `intersperse sep l` | `a -> List a -> List a` | insert `sep` between every pair of elements |
| `join sep ls` | `List a -> List (List a) -> List a` | flatten a list of lists with `sep` between each |
| `remove e l` | `a -> List a -> List a` | remove the first occurrence of `e` |
| `removeAll val l` | `a -> List a -> List a` | remove every occurrence of `val` |
| `replace old new l` | `a -> a -> List a -> List a` | replace the first occurrence of `old` with `new` |
| `replaceAll old new l` | `a -> a -> List a -> List a` | replace every occurrence of `old` with `new` |
| `replaceAt idx val l` | `Number -> a -> List a -> List a` | overwrite the element at zero-based index `idx` |
| `insertAt idx val l` | `Number -> a -> List a -> List a` | insert `val` before index `idx`, shifting the rest right |
| `removeAt idx l` | `Number -> List a -> List a` | remove the element at zero-based index `idx` |
| `nub l` | `List a -> List a` | remove duplicates, keeping the first occurrence of each value; O(n²) comparisons, but lazy: works on infinite lists. For large finite lists, `set.fromList *> set.toList` is O(n log n) |

**Higher-order**

| Name | Type | Description |
|------|------|-------------|
| `map f l` | `(a -> b) -> List a -> List b` | apply `f` to every element |
| `mapIndex f l` | `(Number -> a -> b) -> List a -> List b` | apply `f index element`, with zero-based indices |
| `filter p l` | `(a -> Bool) -> List a -> List a` | keep the elements for which `p` returns `1` |
| `filterIndex p l` | `(Number -> a -> Bool) -> List a -> List a` | keep the elements for which `p index element` returns `1` |
| `mapFilter f l` | `(a -> Maybe b) -> List a -> List b` | apply `f` (returning a `Maybe`) to each element, dropping `None` and unwrapping `Some` — a transformation and a filter in one pass |
| `allOrNone l` | `List (Maybe a) -> Maybe (List a)` | `Some` list of every value, or `None` if any element is `None` — the all-or-nothing counterpart to `mapFilter` |
| `flatMap f l` | `(a -> List b) -> List a -> List b` | map `f` over `l`, then flatten the resulting list of lists |
| `find p l` | `(a -> Bool) -> List a -> Maybe a` | `Some x` for the first element satisfying `p`, or `None` |
| `findIndex p l` | `(a -> Bool) -> List a -> Maybe Number` | `Some i` for the zero-based index of the first element satisfying `p`, or `None` |
| `foldr f acc l` | `(a -> b -> b) -> b -> List a -> b` | right-associative reduction: `f l1 (f l2 (… (f ln acc)))` |
| `foldl f acc l` | `(a -> b -> a) -> a -> List b -> a` | left-associative reduction: `f (… (f (f acc l1) l2) …) ln` |
| `foldlStrict f acc l` | `(a -> b -> a) -> a -> List b -> a` | `foldl` that forces the accumulator at each step (via `seq`), so a long list runs in constant depth and live space — see [§10](LANGUAGE.md#10-built-in-functions) |
| `foldlMaybe f acc l` | `(a -> b -> Maybe a) -> a -> List b -> Maybe a` | left fold with early exit: `f acc x` returns a `Maybe`; `Some acc'` continues, `None` aborts the whole fold as `None` without forcing the rest of `l` (which may be infinite). Result is `Some` of the final accumulator. Strict like `foldlStrict`: each new accumulator is forced to WHNF, so a long list runs in constant depth |
| `scanl f acc l` | `(a -> b -> a) -> a -> List b -> List a` | successive left-fold results, starting with `acc`: `[z; f z a; f (f z a) b; …]` |
| `scanr f acc l` | `(a -> b -> b) -> b -> List a -> List b` | successive right-fold results, ending with `acc` |

**Aggregation**

| Name | Type | Description |
|------|------|-------------|
| `sum l` | `List Number -> Number` | sum of a list of numbers (`0` for `[]`) |
| `product l` | `List Number -> Number` | product of a list of numbers (`True` for `[]`) |
| `orList l` | `List Bool -> Bool` | logical OR over a list of booleans |
| `andList l` | `List Bool -> Bool` | logical AND over a list of booleans |
| `anyMatch p l` | `(a -> Bool) -> List a -> Bool` | `True` if `p` holds for at least one element |
| `allMatch p l` | `(a -> Bool) -> List a -> Bool` | `True` if `p` holds for every element (`True` for `[]`) |
| `noneMatch p l` | `(a -> Bool) -> List a -> Bool` | `True` if `p` holds for no element (`True` for `[]`) |
| `count p l` | `(a -> Bool) -> List a -> Number` | number of elements satisfying `p` |

**Slicing and splitting**

| Name | Type | Description |
|------|------|-------------|
| `take n l` | `Number -> List a -> List a` | the first `n` elements |
| `drop n l` | `Number -> List a -> List a` | everything after the first `n` elements |
| `slice a b l` | `Number -> Number -> List a -> List a` | the elements between indices `a` and `b`, `b` excluded |
| `takeWhile p l` | `(a -> Bool) -> List a -> List a` | the longest prefix for which `p` holds |
| `dropWhile p l` | `(a -> Bool) -> List a -> List a` | what remains after that prefix |
| `span p l` | `(a -> Bool) -> List a -> [List a, List a]` | `[prefix for which p holds, rest]` |
| `splitAt n l` | `Number -> List a -> [List a, List a]` | `[first n elements, rest]` — `span` by index |
| `chunksOf n l` | `Number -> List a -> List (List a)` | split `l` into consecutive sublists of length `n` (the last may be shorter) |
| `tails l` | `List a -> List (List a)` | all successive suffixes: `[l; tail l; …; []]` |
| `inits l` | `List a -> List (List a)` | all successive prefixes: `[[]; …; init l; l]` |
| `spans l` | `List a -> List [List a, List a]` | `inits` zipped with `tails` — `[prefix, suffix]` at every split point; used to search for substrings |
| `groupBy f l` | `(a -> a -> Bool) -> List a -> List (List a)` | split into runs of consecutive elements where `f head elem` is `True`; `groupBy equal` groups equal neighbours |
| `partition p l` | `(a -> Bool) -> List a -> [List a, List a]` | `[matching, rest]` |
| `flatten l` | `List (List a) -> List a` | concatenate a list of lists into one list |

`tails`, `inits` and `spans` are built so that walking the outer list is *O(n)*
and a prefix costs its own length only if something forces it. The search idiom
`spans s > find (…)`, which inspects the suffix at each split point and keeps the
prefix of the one that matches, is therefore linear; the sublist functions
below are built on it. Forcing *every* prefix is *O(n²)* — that is the size of
the answer.

**Sublists: prefixes, separators, padding**

These work on any list; on strings they are the usual text operations.

| Name | Type | Description |
|------|------|-------------|
| `startsWith pref l` | `List a -> List a -> Bool` | `True` if `l` begins with `pref` |
| `endsWith suff l` | `List a -> List a -> Bool` | `True` if `l` ends with `suff` |
| `hasSub sub l` | `List a -> List a -> Bool` | `True` if `sub` occurs in `l` as a contiguous run |
| `stripPrefix pref l` | `List a -> List a -> Maybe (List a)` | `Some` of what follows `pref` in `l`, or `None` if `l` does not begin with it |
| `splitOne sep l` | `List a -> List a -> Maybe [List a, List a]` | `Some [before, after]` around the first occurrence of `sep`, or `None` |
| `split sep l` | `List a -> List a -> List (List a)` | the parts of `l` between occurrences of `sep`; `[l]` if there are none; `split [] l` cuts `l` into one-element lists |
| `replaceSub old new l` | `List a -> List a -> List a -> List a` | replace the first occurrence of `old` with `new` |
| `replaceAllSub old new l` | `List a -> List a -> List a -> List a` | replace every occurrence of `old` with `new` |
| `splitOneWith f l` | `(a -> Bool) -> List a -> Maybe [List a, List a, List a]` | split at the first run of elements satisfying `f`: `Some [before, matched, after]`, or `None` |
| `splitWith f l` | `(a -> Bool) -> List a -> List (List a)` | split on all runs satisfying `f`; the sections between them (empty ones included at the boundaries) |
| `replaceOneWith f repl l` | `(a -> Bool) -> (List a -> List a) -> List a -> List a` | replace the first run satisfying `f` with `repl run`; `l` unchanged if there is none |
| `replaceAllWith f repl l` | `(a -> Bool) -> (List a -> List a) -> List a -> List a` | replace every run satisfying `f` with `repl run` |
| `padLeft n fill l` | `Number -> a -> List a -> List a` | `l` preceded by enough `fill` to make it at least `n` long |
| `padRight n fill l` | `Number -> a -> List a -> List a` | `l` followed by enough `fill` to make it at least `n` long |

`join sep ls` (under **Modification**) is the inverse of `split sep`.

**Zipping and reshaping**

| Name | Type | Description |
|------|------|-------------|
| `zip a b` | `List a -> List b -> List [a, b]` | pair up elements: `[[a1, b1]; [a2, b2]; …]`, stopping at the shorter |
| `zipWith f a b` | `(a -> b -> c) -> List a -> List b -> List c` | combine two lists element-wise with `f` |
| `zip3 a b c` | `List a -> List b -> List c -> List [a, b, c]` | as `zip`, for three lists |
| `zipWith3 f a b c` | `(a -> b -> c -> d) -> List a -> List b -> List c -> List d` | as `zipWith`, for three lists |
| `unzip l` | `List [a, b] -> [List a, List b]` | turn `[[a1, b1]; …]` into `[[a1; …], [b1; …]]` |
| `transpose rows` | `List (List a) -> List (List a)` | turn a list of rows into a list of columns; stops at the shortest row |

**Sorting**

| Name | Type | Description |
|------|------|-------------|
| `sortBy cmp l` | `(a -> a -> Ordering) -> List a -> List a` | ascending under `cmp`, a comparator in the style of `compare`; stable (elements that compare `Equal` keep their order); a bottom-up merge sort, O(n log n) in every case, and lazy: `sortBy cmp l > head` costs O(n) |
| `sort l` | `List Number -> List Number` | `sortBy compare` on numbers (`text.sort` on strings) |
| `sortOn key l` | `(a -> Number) -> List a -> List a` | ascending by a numeric key, computed once per element; stable. For a key of another ordered type, `sortBy (on compare key)` |
| `maximumBy cmp l`, `minimumBy cmp l` | `(a -> a -> Ordering) -> List a -> Maybe a` | the largest / smallest element under `cmp` (the first of equals), or `None` |
| `maximumBy! cmp l`, `minimumBy! cmp l` | `(a -> a -> Ordering) -> List a -> a` | the same, crashing on `[]` |

```
import core, list, text in
show [
  sortBy (flip compare) [3; 1; 2],                     -- [3; 2; 1]
  sortOn length ["ccc"; "a"; "bb"] > map length,       -- [1; 2; 3]
  text.sort ["pear"; "fig"] > map length               -- [3; 4]: "fig" first
]
```

**Infinite lists**

Each of these produces a lazy, unbounded list; consume it with `take`,
`takeWhile`, or a pattern match.

| Name | Type | Description |
|------|------|-------------|
| `iterate f x` | `(a -> a) -> a -> List a` | `[x; f x; f (f x); …]` |
| `upFrom n` | `Number -> List Number` | `[n; n+1; n+2; …]` |
| `downFrom n` | `Number -> List Number` | `[n; n-1; n-2; …]` |
| `repeat x` | `a -> List a` | `[x; x; x; …]` |
| `cycle l` | `List a -> List a` | `l` repeated end to end, forever |
| `times n f x` | `Number -> (a -> a) -> a -> a` | *not* a list: apply `f` to `x` exactly `n` times; `x` itself for `n <= 0` |

```
import list in
show [
  list.take 8 (list.upFrom 1),         -- [1; 2; 3; 4; 5; 6; 7; 8]
  list.sort [3; 1; 4; 1; 5],           -- [1; 1; 3; 4; 5]
  list.take 6 (list.cycle [1; 2; 3])   -- [1; 2; 3; 1; 2; 3]
]
```

---

## `comb` — combinatorics

| Name | Type | Description |
|------|------|-------------|
| `subsets l` | `List a -> List (List a)` | power set — all subsets of `l` (including `[]`, shortest first) |
| `subsetsWithRest n l` | `Number -> List a -> List [List a, List a]` | all ways to pick `n` elements; each result is `[chosen, rest]` |
| `choose n l` | `Number -> List a -> List (List a)` | all `n`-element subsets of `l` (= `map first (subsetsWithRest n l)`) |
| `pairs l` | `List a -> List [a, a]` | all 2-tuples `[a, b]` where `a` appears before `b` in `l` |
| `cross a b` | `List a -> List b -> List [a, b]` | Cartesian product — all 2-tuples `[x, y]` with `x` from `a`, `y` from `b` |
| `sequences k l` | `Number -> List a -> List (List a)` | all lists of length `k` drawn from `l`, with repetition: `n^k` of them for `n` elements, in lexicographic order |
| `permutations l` | `List a -> List (List a)` | all permutations of `l` |

`pairs` and `cross` yield 2-tuples, so a `[a, b]` pattern destructures
them. `choose` yields lists at every `n`, so `choose 2` gives the same
selections as `pairs` but as two-element lists `[a; b]`.

```
import comb in
show [
  comb.choose 2 [1; 2; 3],              -- [[1; 2]; [1; 3]; [2; 3]]
  comb.pairs [1; 2; 3],                 -- [[1, 2]; [1, 3]; [2, 3]]
  comb.permutations [1; 2; 3],          -- [[1; 2; 3]; [1; 3; 2]; [2; 1; 3]; …]
  comb.cross [1;2] [3;4],               -- [[1, 3]; [1, 4]; [2, 3]; [2, 4]]
  comb.sequences 2 [0; 1],              -- [[0; 0]; [0; 1]; [1; 0]; [1; 1]]
  comb.subsets [1; 2]                   -- [[]; [2]; [1]; [1; 2]]
]
```

---

## `heap` — priority queues (leftist heaps)

A heap carries its comparator, in the style of `compare`, and keeps the element
that comes first under it at the top: `heap.empty compare` is a min-heap of
numbers, `heap.empty (flip compare)` a max-heap, `heap.empty (on compare
first)` orders pairs by their first field. Equal elements are not kept in any
particular order. `insert`, `pop` and `union` are O(log n); `top` is O(1).

`type Heap a = Heap (a -> a -> Ordering) (HeapTree a)`, over a leftist tree
`type HeapTree a = Leaf | Node Number a (HeapTree a) (HeapTree a)`. Go through
the functions below rather than the constructors.

| Name | Type | Description |
|------|------|-------------|
| `empty cmp` | `(a -> a -> Ordering) -> Heap a` | the empty heap ordered by `cmp` |
| `fromList cmp l` | `(a -> a -> Ordering) -> List a -> Heap a` | the elements of a finite list |
| `toList h` | `Heap a -> List a` | the elements, first first (O(n log n)) |
| `isEmpty h`, `size h` | `Heap a -> Bool`, `Heap a -> Number` | inspection (`size` is O(n)) |
| `insert x h` | `a -> Heap a -> Heap a` | `h` with `x` added |
| `top h` | `Heap a -> Maybe a` | `Some` first element, or `None` if empty |
| `pop h` | `Heap a -> Maybe (Heap a)` | `Some` heap without its first element, or `None` |
| `uncons h` | `Heap a -> Maybe [a, Heap a]` | `top` and `pop` in one step |
| `top! h`, `pop! h` | `Heap a -> a`, `Heap a -> Heap a` | the same, crashing on an empty heap |
| `union h1 h2` | `Heap a -> Heap a -> Heap a` | the elements of both, ordered by `h1`'s comparator |

```
import core, list, heap in
let tasks = heap.fromList (on compare first) [[3, "write"]; [1, "plan"]; [2, "test"]] in
show (heap.toList tasks > map first)                  -- [1; 2; 3]
```

---

## `table` — association lists

A *table* is a list of `[key, value]` pairs in a type of its own,
`type Table k v = Table (List [k, v])`; `fromList` and `toList` convert. Keys
are compared with `equal` (structural equality); lookups use the first entry for
a key, and `set` replaces every entry for its key. Every operation is O(n):
`hashmap` shares these names, for many keys.

| Name | Type | Description |
|------|------|-------------|
| `empty` | `Table k v` | the empty table |
| `singleton k v` | `k -> v -> Table k v` | single-entry table |
| `fromList pairs`, `toList t` | `List [k, v] -> Table k v`, `Table k v -> List [k, v]` | conversion; the first pair for a key is the one `get` finds |
| `isEmpty t`, `size t` | `Table k v -> Bool`, `Table k v -> Number` | inspection |
| `get k t` | `k -> Table k v -> Maybe v` | `Some v` for the first entry with key `k`, or `None` |
| `getOr def k t` | `v -> k -> Table k v -> v` | value for key `k`, or `def` if absent |
| `hasKey k t`, `hasValue v t` | `k -> Table k v -> Bool`, `v -> Table k v -> Bool` | membership |
| `set k v t` | `k -> v -> Table k v -> Table k v` | `k` bound to `v`, in front, and no other entry for `k` |
| `remove k t` | `k -> Table k v -> Table k v` | without the entries for `k` |
| `update k f t` | `k -> (v -> v) -> Table k v -> Table k v` | `f` applied to the value for `k`; no-op if absent |
| `updateOr k f def t` | `k -> (v -> v) -> v -> Table k v -> Table k v` | `f` applied if `k` is present; `k` set to `def` if absent |
| `keys t`, `values t` | `Table k v -> List k`, `Table k v -> List v` | in order |
| `mapValues f t` | `(v -> w) -> Table k v -> Table k w` | `f` applied to every value |
| `filterByKey p t`, `filterByValue p t` | `(k -> Bool) -> Table k v -> Table k v`, … | the entries whose key (value) satisfies `p` |
| `union t1 t2` | `Table k v -> Table k v -> Table k v` | the entries of both, `t1`'s first; for a key in both, `t1`'s value |

```
import table in
let t = table.fromList [["x", 10]; ["y", 20]] > table.set "z" 30 in
show [table.get "x" t, table.getOr 0 "w" t, table.size t]   -- [Some 10, 0, 3]
```

---

## `hashmap` — hash maps

A *hashmap* (`type HashMap k v = Tip | Bin Number k v (HashMap k v) (HashMap k v)`) is a binary search tree keyed by hash codes, providing expected O(log n) insertion, lookup, and removal. Keys are hashed with the builtin `hash` and compared for equality with `equal`. Key enumeration order is hash order (neither insertion order nor sort order).

The tree is never rebalanced. It does not need to be: `hash` scatters keys, so whatever the insertion order, the tree has the shape of a binary search tree built in random order — average depth about 2 ln n, height about 2.4 log₂ n. Measured over 100,000 keys (consecutive integers, multiples of 1000, pairs, strings): average depth 20.5–21.9, height 38–41, against log₂ n = 16.6. Keys with equal hashes (distinct values that collide) go right and are told apart by `equal`.

Use `hashmap` instead of `table` when the number of entries is large enough that O(n) traversal matters. For small maps and readable literals, `table` is simpler.

| Name | Type | Description |
|------|------|-------------|
| `empty` | `HashMap k v` | the empty hashmap |
| `singleton k v` | `k -> v -> HashMap k v` | single-entry hashmap |
| `fromList pairs` | `List [k, v] -> HashMap k v` | build a hashmap from a finite list of `[k, v]` pairs; for a repeated key the last pair wins (unlike `table`, where the first does) |
| `toList m` | `HashMap k v -> List [k, v]` | all `[k, v]` pairs, in hash order |
| `isEmpty m`, `size m` | `HashMap k v -> Bool`, `HashMap k v -> Number` | inspection (`size` is O(n)) |
| `hasKey k m` | `k -> HashMap k v -> Bool` | `True` if `k` is present; O(log n) |
| `get k m` | `k -> HashMap k v -> Maybe v` | `Some v` if `k` is present, `None` otherwise; O(log n) |
| `getOr def k m` | `v -> k -> HashMap k v -> v` | value for `k`, or `def` if absent; O(log n) |
| `set k v m` | `k -> v -> HashMap k v -> HashMap k v` | insert or replace the entry for `k`; O(log n) |
| `remove k m` | `k -> HashMap k v -> HashMap k v` | remove the entry for `k`; O(log n) |
| `update k f m` | `k -> (v -> v) -> HashMap k v -> HashMap k v` | apply `f` to the value at `k`; no-op if absent; O(log n) |
| `updateOr k f def m` | `k -> (v -> v) -> v -> HashMap k v -> HashMap k v` | apply `f` if `k` is present; insert `def` if absent; O(log n) |
| `keys m` | `HashMap k v -> List k` | all keys in hash order |
| `values m` | `HashMap k v -> List v` | all values in hash order |
| `mapValues f m` | `(v -> w) -> HashMap k v -> HashMap k w` | `f` applied to every value |
| `union m1 m2` | `HashMap k v -> HashMap k v -> HashMap k v` | the entries of both; for a key in both, `m1`'s value |

```
import hashmap in
let m = hashmap.empty
      > hashmap.set "x" 10
      > hashmap.set "y" 20
in
show [hashmap.get "x" m, hashmap.getOr 0 "z" m]   -- [Some 10, 0]
```

**`hashmap` and `table` share their interface** (`empty`, `singleton`,
`fromList`, `toList`, `isEmpty`, `size`, `get`, `getOr`, `hasKey`, `set`,
`remove`, `update`, `updateOr`, `keys`, `values`, `mapValues`, `union`), so
switching one for the other is a change of import. Two differences remain: a
table keeps its entries in order and finds the *first* pair for a repeated key
in `fromList`, a hashmap uses hash order and keeps the *last*; and
`hasValue`, `filterByKey` and `filterByValue` are `table`'s only.

---

## `set` — hash sets

A *set* (`type Set a = Set (HashMap a Bool)`) is an unordered collection of
distinct values: the key set of a hashmap, so membership, insertion and removal
cost one `hash` and an expected O(log n) walk. Elements are compared with
`equal`; any value without a function in it can be an element. `toList` gives
them in hash order.

`set.fromList *> set.toList` is the O(n log n) way to the
distinct elements of a finite list; `list.nub` is lazy and keeps the order, but
is O(n²).

| Name | Type | Description |
|------|------|-------------|
| `empty` | `Set a` | the empty set |
| `singleton x` | `a -> Set a` | the set holding `x` alone |
| `fromList l` | `List a -> Set a` | the distinct elements of the finite list `l` |
| `toList s` | `Set a -> List a` | the elements, in hash order |
| `isEmpty s` | `Set a -> Bool` | `True` if `s` has no elements |
| `size s` | `Set a -> Number` | the number of elements; O(n) |
| `has x s` | `a -> Set a -> Bool` | `True` if `x` is in `s` |
| `insert x s` | `a -> Set a -> Set a` | `s` with `x` added |
| `remove x s` | `a -> Set a -> Set a` | `s` without `x` |
| `union a b` | `Set a -> Set a -> Set a` | the elements of `a` or `b` |
| `intersection a b` | `Set a -> Set a -> Set a` | the elements of both |
| `difference a b` | `Set a -> Set a -> Set a` | the elements of `a` not in `b` |
| `isSubset a b` | `Set a -> Set a -> Bool` | `True` if every element of `a` is in `b` |

```
import list, set in
let seen = set.fromList "mississippi" in
show [set.size seen, set.has (head! "s") seen]   -- [4, True]
```

---

## `bit` — bitwise operations on 32-bit integers

Built from the existing arithmetic; there are no bitwise builtins. A 32-bit
value and the sum of two of them are exactly representable in the float64 a
Thunky number is, so the results are exact. Every operation takes and returns a
value in `[0, 2^32)`; use `wrap` to bring anything else into range.

`and`, `or` and `not` overload `core`'s logical operations by type: on
numbers they are bitwise, on `Bool`s logical.

| Name | Type | Description |
|------|------|-------------|
| `width`, `size`, `maxValue` | `Number` | `32`, `2^32`, `2^32 - 1` |
| `wrap n` | `Number -> Number` | bring any integer into `[0, 2^32)` by two's-complement wrapping |
| `and a b`, `or a b`, `xor a b` | `Number -> Number -> Number` | the bitwise logical operations |
| `not n` | `Number -> Number` | one's complement within 32 bits |
| `shiftLeft k n`, `shiftRight k n` | `Number -> Number -> Number` | shift by `k`; left shifts drop bits past bit 31 |
| `rotateLeft k n`, `rotateRight k n` | `Number -> Number -> Number` | rotate by `k` |
| `bitAt k n` | `Number -> Number -> Number` | bit `k` (0 is least significant) as `0` or `1` |
| `testBit k n` | `Number -> Number -> Bool` | `True` when bit `k` is set |
| `setBit k n`, `clearBit k n`, `flipBit k n` | `Number -> Number -> Number` | single-bit edits |
| `popCount n` | `Number -> Number` | how many bits are set |
| `toBits n`, `fromBits bits` | `Number -> List Number`, `List Number -> Number` | to and from a list of 32 bits, least significant first |
| `toHex n` | `Number -> String` | eight lowercase hex digits |

```
import bit in
show [bit.xor 12 10, bit.popCount 255, bit.toHex 3735928559]
```

---

## `bigint` and `bigfloat` — arbitrary-precision integers and floats

A Thunky number is a float64: exact for integers to 2^53, and 53 bits of
significand. `bigint` lifts the first limit, `bigfloat` (built on it) the
second.

The operations have the plain names (`add`, `mul`, `compare`, `toString`, …),
overloading the builtins and each other by type: `add a b` on two `BigInt`s is
`bigint.add`. A number literal is a `Number`, so mixing needs a conversion:
`n > add (bigint.fromNumber 1)`. They read well qualified too, as below.

An **integer** is `type BigInt = BigInt Number (List Number)`: a sign (1 or
-1) and a magnitude, a little-endian list of 32-bit limbs; zero is
`BigInt 1 []`. A **float** is `type BigFloat = BigFloat BigInt Number Number`:
mantissa, exponent and precision, meaning `mantissa * 2^exponent` held to
`precision` significand bits — precision travels with the value, so a computation inherits it instead of
consulting a global setting. Results are truncated toward zero.

The non-commutative operations put the operand first and the value last —
`bigint.sub k n` is `n - k`, `bigint.mod d n` is `n mod d`, `bigint.pow e b` is `b^e` — for
the same reason the `sub`, `div`, `mod` and `pow` builtins do: it is the order
that makes partial application and piping work. `n > bigint.mod m` reduces n; had
the library used mathematical order it would silently have reduced m by n.

Base 2^32 is the largest that keeps a limb, and the sum of two limbs, exactly
representable. Multiplication splits limbs into 16-bit halves, whose products
stay under 2^32, because a full limb product would reach 2^64.

Division is Knuth's Algorithm D: the dividend is consumed a limb at a time into
a running remainder, and each quotient limb is estimated from the top two limbs
of the remainder over the top limb of the divisor, then corrected downward.
Normalising both operands so the divisor's top limb has its high bit set — which
cannot change the quotient — bounds that correction at two steps, which is what
makes the estimate safe rather than hopeful.

| Name | Type | Description |
|------|------|-------------|
| `bigint.zero`, `bigint.one` | `BigInt` | constants |
| `bigint.fromNumber n`, `bigint.fromString s`, `bigint.fromDigits ds` | `Number -> BigInt`, `String -> BigInt`, `List Number -> BigInt` | conversion in; exact below 2^53 for a number; `fromDigits` takes decimal digit values, the inverse of `digits` |
| `bigint.toString n`, `bigint.toNumber n`, `bigint.digits n` | `BigInt -> String`, `BigInt -> Number`, `BigInt -> List Number` | conversion out (`bigint.digits` is decimal, most significant first) |
| `bigint.add a b`, `bigint.mul a b` | `BigInt -> BigInt -> BigInt` | arithmetic |
| `bigint.sub k n` | `BigInt -> BigInt -> BigInt` | `n - k` |
| `bigint.mulSmall k n` | `Number -> BigInt -> BigInt` | multiply by a plain number, cheaper than a full multiply |
| `bigint.divMod d n`, `bigint.div d n`, `bigint.mod d n` | `BigInt -> BigInt -> [BigInt, BigInt]`, `BigInt -> BigInt -> BigInt` | truncating division of `n` by `d` (schoolbook, one pass per limb); the remainder takes the sign of `n` |
| `bigint.pow e b` | `Number -> BigInt -> BigInt` | `b^e` by squaring, non-negative `e` |
| `bigint.powMod m e b` | `BigInt -> Number -> BigInt -> BigInt` | `b^e mod m` for a plain-number `e`, reducing at every step so the operands stay the size of `m` |
| `bigint.powModBig m e b` | `BigInt -> BigInt -> BigInt -> BigInt` | the same with `e` an arbitrary-precision integer — a plain `e` cannot exceed 2^53 |
| `bigint.negate n`, `bigint.abs n`, `bigint.sign n`, `bigint.isZero n` | `BigInt -> BigInt`, `BigInt -> Number`, `BigInt -> Bool` | sign handling |
| `bigint.compare a b` | `BigInt -> BigInt -> Ordering` | how `b` compares to `a`, like `core.compare` |
| `bigint.lt t n`, `bigint.lte t n`, `bigint.gt t n`, `bigint.gte t n` | `BigInt -> BigInt -> Bool` | threshold-first predicates, like the builtins |
| `bigfloat.fromNumber p n`, `bigfloat.fromInt p n` | `Number -> Number -> BigFloat`, `Number -> BigInt -> BigFloat` | build at precision `p` (bits) |
| `bigfloat.withPrecision p x` | `Number -> BigFloat -> BigFloat` | the same value carried at another precision |
| `bigfloat.add a b`, `bigfloat.mul a b` | `BigFloat -> BigFloat -> BigFloat` | arithmetic; the result takes the larger precision |
| `bigfloat.sub k x`, `bigfloat.div d x` | `BigFloat -> BigFloat -> BigFloat` | `x - k` and `x / d` |
| `bigfloat.negate x`, `bigfloat.isZero x`, `bigfloat.compare a b` | `BigFloat -> BigFloat`, `BigFloat -> Bool`, `BigFloat -> BigFloat -> Ordering` | as for integers |
| `bigfloat.lt t x`, `bigfloat.lte t x`, `bigfloat.gt t x`, `bigfloat.gte t x` | `BigFloat -> BigFloat -> Bool` | threshold-first predicates |
| `bigfloat.sqrt x` | `BigFloat -> BigFloat` | Newton's method to the working precision |
| `bigfloat.toString digits x` | `Number -> BigFloat -> String` | decimal rendering with that many places, truncated |

```
import bigint, bigfloat, text in
[
  bigint.toString (bigint.pow 100 (bigint.fromNumber 2));
  bigfloat.toString 20 (bigfloat.sqrt (bigfloat.fromNumber 200 2))
] > text.writeList
```

---

## `vec2` and `vec3` — small vectors

A `Vec2` is a pair and a `Vec3` a triple of numbers:
`alias Vec2 = [Number, Number]`, `alias Vec3 = [Number, Number, Number]`. They
are aliases, so a coordinate parsed from input is a vector already, matches as
`[x, y]`, and works as a `hashmap` or `set` key.

The operations reuse the arithmetic names (`add`, `sub`, `negate`, `scale`), and
`vec2`, `vec3`, `mat2`, `mat3`, `vector`, `matrix` and the builtins overload one
another: `add a b` on two pairs is `vec2.add` ([§8](LANGUAGE.md#8-modules-and-programs)).
`foldlStrict add [0, 0] points` sums points, `p > add [0, 1]` steps one. The
price is that a binding nothing pins to a type, such as `double = x -> add x x`
with two of these modules imported, is ambiguous until it gets a signature or a
qualified name. As with the builtins, `sub k v` is `v − k`. Results are forced,
so a vector accumulated in a fold does not build a chain of thunks.

| Name | Type (`V` is `Vec2` or `Vec3`) | Description |
|------|------|-------------|
| `zero` | `V` | the origin |
| `fromList l`, `toList v` | `List Number -> Maybe V`, `V -> List Number` | conversion; `None` unless `l` has the right length |
| `add a b`, `sub k v`, `negate v` | `V -> V -> V`, `V -> V -> V`, `V -> V` | componentwise; `sub k v` is `v − k` |
| `scale k v` | `Number -> V -> V` | `k·v` |
| `dot a b` | `V -> V -> Number` | inner product |
| `cross a b` | `Vec2 -> Vec2 -> Number`; `Vec3 -> Vec3 -> Vec3` | 2D: `a.x·b.y − a.y·b.x`, positive when `b` turns counter-clockwise from `a` (orientation tests, the shoelace formula); 3D: the cross product |
| `normSq v`, `norm v`, `distance a b` | `V -> Number`, `V -> Number`, `V -> V -> Number` | Euclidean length (squared), distance |
| `manhattan a b`, `chebyshev a b` | `V -> V -> Number` | L1 and L∞ distances, for grids (rook and king moves) |
| `normalize v` | `V -> Maybe V` | `v` scaled to length 1; `None` for the zero vector |
| `lerp t a b` | `Number -> V -> V -> V` | `a + t·(b − a)` |
| `perp v` | `Vec2 -> Vec2` | a quarter turn counter-clockwise: `[x, y]` → `[−y, x]` |

```
import list, vec2 in
let path = [[0, 0]; [3, 0]; [3, 4]] in
[foldlStrict add vec2.zero path, vec2.distance [0, 0] [3, 4], vec2.manhattan [0, 0] [3, 4]]
-- [[6, 4], 5, 7]
```

---

## `mat2` and `mat3` — small matrices

A `Mat2` is a pair of `Vec2` rows and a `Mat3` a triple of `Vec3` rows, so
`[[a, b], [c, d]]` is the matrix it looks like. Everything is in closed form.
`mul a b` is the product `a·b`, so `m > mul a` is `a·m`, and
`v > mulVec a > mulVec b` is `b·a·v`: apply `a`, then `b`.

`inverse` and `solve` test the determinant against exact zero, not a tolerance:
entries are often integers here, where a tolerance would reject small
non-singular matrices. They divide once, at the end (Cramer's rule, or the
adjugate over the determinant), so an integer system with an integer solution
gets it exactly.

| Name | Type (`M` is `Mat2` or `Mat3`, `V` its vector) | Description |
|------|------|-------------|
| `identity`, `zero` | `M` | |
| `fromCols a b [c]` | `V -> V -> M`; `V -> V -> V -> M` | the matrix with those columns |
| `transpose m` | `M -> M` | |
| `add`, `sub`, `negate`, `scale` | as for vectors | componentwise |
| `mul a b` | `M -> M -> M` | `a·b` |
| `mulVec m v` | `M -> V -> V` | `m·v` |
| `pow e m` | `Number -> M -> M` | `m^e` for an integer `e ≥ 0`, by repeated squaring: the n-th term of a linear recurrence in O(log n) |
| `det m`, `trace m` | `M -> Number` | |
| `inverse m` | `M -> Maybe M` | `None` when `det m` is 0 |
| `solve m v` | `M -> V -> Maybe V` | the `x` with `m·x = v`; `None` when `det m` is 0 |
| `adjugate m` | `Mat3 -> Mat3` | the transposed cofactor matrix: `m·adjugate m = det m · identity` |
| `rotations` | `List Mat3` | the 24 rotations of the cube (signed permutation matrices of determinant 1), identity first; integer entries, so they can be compared and hashed |

```
import mat2 in
[mat2.pow 10 [[1, 1], [1, 0]], mat2.solve [[2, 1], [1, 3]] [3, 5]]
-- [[[89, 55], [55, 34]], Some [0.8, 1.4]]
```

---

## `vector` — vectors of any dimension

`alias Vector = List Number`: every list function applies. `vector` has the
same arithmetic as `vec2` (`add`, `sub`, `negate`, `scale`, `dot`, `normSq`,
`norm`, `distance`, `manhattan`, `chebyshev`, `normalize`, `lerp`), at type
`Vector`. Componentwise operations follow `zipWith`: on vectors of different
dimensions they stop at the shorter one.

Names that `list` already defines at a compatible type are not redefined, since
both would fit every use and each use would be ambiguous. The dimension is
therefore `dim`, not `length`, and the Euclidean length is `norm`. A side
effect of the alias: `add "ab" "cd"` type-checks, as vector addition.

| Name | Type | Description |
|------|------|-------------|
| `zeros n` | `Number -> Vector` | the zero vector of dimension `n` |
| `basis n i` | `Number -> Number -> Vector` | the `i`-th unit vector of dimension `n`, from 0 |
| `dim v` | `Vector -> Number` | the number of components |
| `outer u v` | `Vector -> Vector -> List (List Number)` | the matrix `u·vᵀ` |

---

## `matrix` — matrices of any size

`alias Matrix = List (List Number)`, a list of rows: parsed input is a matrix
already, and `list.transpose`, `list.nth` and the rest apply. The arithmetic
reuses the names, as above, and `mul a b` is `a·b`. It follows `zipWith` on
mismatched shapes. Everything that can fail for a reason of shape or of value
returns a `Maybe`; `fromRows` validates a matrix once, up front.

Elimination is Gauss–Jordan with partial pivoting. Thunky has no arrays and
`nth` is O(n), so it is written as a recursion over the rows: each step takes
the row with the largest entry in the current column, scales it to 1 there and
subtracts it from the others. An entry counts as zero when it is within
`tolerance m` = max(rows, cols) · 2⁻⁵² · the largest magnitude in `m` (the
usual rank tolerance); the `…With` forms take a tolerance of their own. Each
step forces the rows it produces. Left lazy, every entry would become a chain
of one thunk per step. A 100×100 system solves in about 3 s, a 200×200 one in
about 30 s, so the module is meant for the small systems puzzles produce.

`detInt` and `solveInt` are exact on integer matrices instead. Bareiss's
fraction-free elimination keeps every intermediate value an integer, a minor of
the input, so they are exact while those stay below 2⁵³. Floating-point
elimination can give `2.9999999999999996` for an integer answer; `solveInt`
gives it as numerators over a common denominator, with no rounding.

| Name | Type | Description |
|------|------|-------------|
| `identity n`, `zeros r c`, `diagonal v` | `Number -> Matrix`, `Number -> Number -> Matrix`, `Vector -> Matrix` | construction |
| `fromRows l` | `List (List Number) -> Maybe Matrix` | `Some l` when every row has the same length |
| `rows m`, `cols m` | `Matrix -> Number` | dimensions (`cols` reads the first row) |
| `isRect m`, `isSquare m` | `Matrix -> Bool` | shape tests |
| `col j m` | `Number -> Matrix -> Maybe Vector` | column `j`, from 0; `None` if a row is too short |
| `diag m`, `trace m` | `Matrix -> Vector`, `Matrix -> Number` | main diagonal, and its sum |
| `add a b`, `sub k m`, `negate m`, `scale k m` | | componentwise |
| `mul a b`, `mulVec m v` | `Matrix -> Matrix -> Matrix`, `Matrix -> Vector -> Vector` | `a·b`, `m·v` |
| `pow e m` | `Number -> Matrix -> Matrix` | `m^e`, square `m`, integer `e ≥ 0`, by repeated squaring |
| `rref m`, `rrefWith tol m` | `Matrix -> Matrix` | reduced row echelon form |
| `rank m`, `rankWith tol m` | `Matrix -> Number` | |
| `det m` | `Matrix -> Maybe Number` | `None` unless square; 0 when singular within the tolerance |
| `inverse m` | `Matrix -> Maybe Matrix` | `None` unless square and non-singular |
| `solve a b` | `Matrix -> Vector -> Maybe Vector` | the `x` with `a·x = b`; `None` unless `a` is square and non-singular and `b` has one entry per row |
| `solveMany a bs` | `Matrix -> List Vector -> Maybe (List Vector)` | one solution per `b`, sharing one elimination |
| `solveGeneral a b` | `Matrix -> Vector -> Maybe [Vector, List Vector]` | any shape: `Some [x, basis]`, one solution (free unknowns at 0) and a basis of the null space, so the solutions are `x` plus combinations of `basis`; `None` when inconsistent |
| `nullSpace m`, `nullSpaceWith tol m` | `Matrix -> List Vector` | a basis of the `x` with `m·x = 0`, one vector per free column |
| `detInt m` | `Matrix -> Maybe Number` | exact determinant; `None` unless square with integer entries |
| `solveInt a b` | `Matrix -> Vector -> Maybe [Vector, Number]` | exact solution of an integer system as `Some [nums, den]`: `x = nums / den`, in lowest terms, `den > 0`, so the solution is integral exactly when `den` is 1. `None` when `det a` is 0 or the shapes or entries do not fit. Cramer's rule, O(n⁴) |
| `tolerance m` | `Matrix -> Number` | the default tolerance |

```
import matrix in
[
  matrix.rank [[1; 2; 3]; [2; 4; 6]; [1; 0; 1]],
  matrix.solveInt [[2; 1]; [1; 3]] [3; 5],
  matrix.solveGeneral [[1; 1]] [2]
]
-- [2, Some [[4; 7], 5], Some [[2; 0], [[-1; 1]]]]
```

---

## `linsys` — sparse systems over named unknowns

For equations that arrive one at a time, between named things, in a number not
known in advance: no matrix is built. An equation is
`alias Equation k = [HashMap k Number, List Number]`: coefficients by unknown,
and one or more right-hand sides sharing them (one per axis, say), so `x` and
`y` positions are solved in one pass. Unknowns can be of any hashable type.

Elimination is incremental Gauss–Jordan. Each equation is reduced by the pivots
found so far, and then pivots on its largest remaining coefficient. An equation
with nothing left is redundant if its right-hand sides cancelled too, and is
counted as inconsistent otherwise. A difference counts as cancelled when it is
below 10⁻⁹ of its operands, a relative test that holds at any scale.
Back-substitution is lazy and memoized: `reduced` builds each row from the map
it is building.

| Name | Type | Description |
|------|------|-------------|
| `solve eqs` | `List (Equation k) -> System k` | eliminate a list of equations |
| `empty`, `addEquation s e` | `System k`, `System k -> Equation k -> System k` | the same, one equation at a time |
| `values s` | `System k -> HashMap k (List Number)` | the unknowns the system determines, one value per right-hand side; the others are left out |
| `reduced s` | `System k -> HashMap k (Equation k)` | each pivot's row with the other pivots substituted away: the pivot in terms of the free unknowns |
| `rank s`, `inconsistencies s` | `System k -> Number` | independent equations kept; contradictory ones dropped |

```
import math, hashmap, linsys in
linsys.solve [
  [hashmap.fromList [["a", 1]; ["b", 1]], [3; 10]];               -- a + b = 3 (or 10)
  [hashmap.fromList [["a", 1]; ["b", math.negate 1]], [1; 2]]     -- a - b = 1 (or 2)
] > linsys.values > hashmap.get "a"                                -- Some [2; 6]
```

---

## `json` — JSON parsing and printing

A JSON document is a value of type `Json`, one constructor per JSON type, and a
path step is a `Step`:

```thunky-static
type Json = JNull | JBool Bool | JNumber Number | JString String
          | JArray (List Json) | JObject (List [String, Json]),
type Step = Key String | Index Number
```

A consumer matches the constructors directly:

```thunky-static
total = {
  JNumber n     -> n,
  JArray items  -> items > map total > sum,
  JObject pairs -> pairs > map (second *> total) > sum,
  _             -> 0
}
```

Objects keep their pairs in document order, so printing a parsed document gives
it back unchanged; `get` is therefore O(n) in the number of keys, and `toTable`
hands the pairs to the `table` module.

| Name | Type | Description |
|------|------|-------------|
| `parse text` | `String -> Result Json String` | `Ok value`, or `Err` with the offset and reason of the first error |
| `parse! text` | `String -> Json` | the document; crashes with `parse`'s reason if it is not valid JSON |
| `stringify value` | `Json -> String` | compact text |
| `stringifyPretty indent value` | `Number -> Json -> String` | one member or element per line, indented |
| `isNull value` | `Json -> Bool` | |
| `get key value` | `String -> Json -> Maybe Json` | an object member, or `None` |
| `at index value` | `Number -> Json -> Maybe Json` | an array element, or `None` |
| `path steps value` | `List Step -> Json -> Maybe Json` | follow a chain of `Key k` and `Index i` steps |
| `asNumber`, `asString`, `asBool`, `asArray`, `asObject` | `Json -> Maybe Number`, … | extract, or `None` on a type mismatch |
| `toTable value` | `Json -> Table String Json` | an object's pairs as a `table` |

```
import core, list, json, result in
[json.parse '{"a":[1, 2]}' > result.fmap (json.stringifyPretty 2);
 json.parse '{"a":[1, 2}' > result.fmap json.stringify]
> map (result.fold id id) > map write > eval
```

---

## `text` — string formatting and parsing

Strings are lists of Unicode code points, so all `list` functions work on them,
including the sublist ones that are the usual string operations (`split`,
`join`, `startsWith`, `replaceAllSub`, `padLeft`, …); this module adds what is
specific to text: characters, lines and words, formatting, and parsing.

**Characters**

Thunky string literals have no escape sequences, so characters that would
normally be written as `\t`, `\n`, etc. must be expressed as integers.

| Name | Type | Description |
|------|------|-------------|
| `char s` | `List a -> a` | the code point of the first character of `s`: the idiomatic character literal, `char 'A'` = `65`, `char '0'` = `48`. Its argument is a non-empty literal, so its empty case is `unreachable` rather than a crash, and `char` is not partial |

The named constants cover the characters that cannot be written literally:

| Constant | Value | Usual escape |
|----------|-------|--------------|
| `nul` | 0 | `\0` |
| `tab` | 9 | `\t` |
| `lf` | 10 | `\n` |
| `cr` | 13 | `\r` |
| `esc` | 27 | `\e` |
| `space` | 32 | |
| `dquote` | 34 | `\"` |
| `quote` | 39 | `\'` (string delimiter — cannot appear in a literal) |
| `backslash` | 92 | `\\` |

**Formatting**

| Name | Type | Description |
|------|------|-------------|
| `lines s` | `String -> List String` | split on line feeds, treating a preceding carriage return as part of the same break (so `"\n"` and `"\r\n"` both end a line, a lone `"\r"` is left alone); a single trailing newline does not add an empty last line, so `lines ""` is `[]` |
| `unlines ls` | `List String -> String` | join with line feeds, without a trailing one — `unlines (lines s)` returns `s` when `s` does not end in a newline |
| `words s` | `String -> List String` | split on runs of whitespace, discarding the empty pieces around them |
| `unwords ws` | `List String -> String` | join with single spaces |
| `trim s` | `String -> String` | remove leading/trailing whitespace |
| `format template values` | `String -> List String -> String` | fill `template` from `values`, left to right: each `%s` takes the next string |

Render other values with `string` first. In a `format` template, `%%s` is
those two characters literally and any other `%` is itself, so `"5% of"` needs no escaping. A placeholder with no value
left is copied through unchanged and surplus values are ignored. String literals
may span lines, so a template can be a whole block of text.

```
import text in
text.format "%s scored %s out of %s" ["Ada"; string 449; string 461] > write
```

**Character classification and conversion**

All functions below take a Unicode code point (an integer, as found in a Thunky string).

| Name | Type | Description |
|------|------|-------------|
| `isDigit c` | `Number -> Bool` | `True` if `c` is `'0'`–`'9'` |
| `isLower c` | `Number -> Bool` | `True` if `c` is `'a'`–`'z'` |
| `isUpper c` | `Number -> Bool` | `True` if `c` is `'A'`–`'Z'` |
| `isAlpha c` | `Number -> Bool` | `True` if `c` is a letter |
| `isAlphaNum c` | `Number -> Bool` | `True` if `c` is a letter or digit |
| `isSpace c` | `Number -> Bool` | `True` if `c` is `space`, `tab`, `lf`, or `cr` |
| `toLower c` | `Number -> Number` | lowercase the character; non-uppercase returned unchanged |
| `toUpper c` | `Number -> Number` | uppercase the character; non-lowercase returned unchanged |
| `stringToLower s` | `String -> String` | lowercase a whole string |
| `stringToUpper s` | `String -> String` | uppercase a whole string |
| `digitToInt c` | `Number -> Number` | digit character → integer (`char '5'` → `5`) |
| `intToDigit n` | `Number -> Number` | integer → digit character (`5` → `char '5'`) |

**Numbers**

| Name | Type | Description |
|------|------|-------------|
| `toNumber s` | `String -> Maybe Number` | `Some` number written in `s`, or `None` if `s` is not exactly one decimal number: an optional sign, digits, optionally a fraction (`.` and digits) and an exponent (`e`/`E`, optional sign, digits). Nothing else is accepted, not even surrounding spaces |
| `toNumber! s` | `String -> Number` | the same, crashing (and quoting `s`) if it is not a number |

The digits are read as one integer and scaled by a power of ten once, so
`toNumber "2.0025"` is the same number as the literal `2.0025`.

**Ordering**

| Name | Type | Description |
|------|------|-------------|
| `compare a b` | `String -> String -> Ordering` | how string `b` compares to `a`, code point by code point; overloads `core.compare` |
| `sort l` | `List String -> List String` | ascending; overloads `list.sort` |

Comparison is code point by code point, so uppercase sorts before lowercase,
and a string sorts before any string that extends it (`"ab"` before `"abc"`).

```
import text, list in
eval < map write [
  list.join ", " ["a"; "b"; "c"];     -- a, b, c
  map text.toUpper "hello"            -- HELLO
]
```

```
import list, text in
show [text.toNumber "123", text.toNumber "12x", list.split "," "one,two,three" > length]
```

**Output**

| Name | Type | Description |
|------|------|-------------|
| `writeList l` | `List String -> List String` | print one string of `l` per line; returns `l` |
| `tableLines rows` | `List (List String) -> List String` | rows of cells as a list of aligned lines, columns separated by two spaces |
| `writeTable rows` | `List (List String) -> List (List String)` | print `rows` as an aligned table; returns `rows` |

`writeList` and `writeTable` return their argument, so they sit in a pipeline the
way `write` and `show` do. `tableLines` is the pure counterpart of `writeTable`,
for a report assembled before it is printed.

Each row is a list of string cells. Columns are padded to the widest cell,
right-aligned when every cell in the column reads as a number and left-aligned
otherwise; short rows are padded with empty cells. Render other values with
`string` first: `xs > map string > writeList`.

```
import text in
text.writeTable [
  ["word"; "count"];
  ["the"; string 1204];
  ["extraordinarily"; string 5]
]
```
