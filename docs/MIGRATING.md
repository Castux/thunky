# Migrating from Thunky 1 to Thunky 2

Thunky 2 adds a static type system: Hindley–Milner inference with
let-polymorphism, declared algebraic types, and total pattern matching. Types
are erased, evaluation is unchanged (lazy, memoized, same G-machine), and
annotations are optional: most v1 code needs only the mechanical changes below.
Where v1 syntax changes meaning, a v1 program fails to type-check rather than
misbehaving, so the compiler finds every place to change.

## Checklist

| v1 | v2 |
| --- | --- |
| `import core, list, maybe in …` | unchanged: every library module is imported explicitly. Only `builtin` is implicit; it declares `Bool`, `List`, `String` and the builtins' types, so `True`, `Empty`, `List` and literals need no import |
| `true`, `false` (the numbers 1 and 0) | `True`, `False`, constructors of `type Bool = False \| True`; a Bool is not a number |
| `{ 1 -> a, 0 -> b }` on a truth value | `{ True -> a, False -> b }` |
| `[]` as a pattern | `Empty` |
| `[h, t]` as a pattern on a list | `List h t` |
| `[h, t]` building a list cell | `List h t` (`[h, t]` is now a pair) |
| `[x;]`, `[a; b]` patterns | unchanged (sugar for `List x Empty`, `List a (List b Empty)`) |
| `[x]` as a 1-tuple / a `maybe` | `Some x`; `[x]` is now a one-element list |
| `[]` as a `maybe` | `None` |
| `maybe.some x`, `maybe.none` | `Some x`, `None` |
| `{ [] -> …, [x] -> … }` on a maybe | `{ None -> …, Some x -> … }` |
| string-literal patterns `"abc" -> …` | unchanged, but the match needs a case for every other string (`_ -> …`) |
| a list of mixed values `[1; "a"]` | a tuple `[1, "a"]` |
| a tagged tuple `["circle", r]` | a declared type: `type Shape = Circle Number \| …` |
| a match with no case for some values | add the case, or make the lambda partial on purpose, `{! … }` |
| a redundant catch-all after complete cases | remove it (an unreachable case is an error) |
| an identifier with an uppercase initial | rename it: uppercase names are types and constructors |
| `as` as an identifier | rename it: `as`, `type`, `alias` are keywords |
| `_` used as a variable | `_` is a wildcard: it binds nothing |
| `head`, `tail`, `last`, `init`, `nth`, `maximum`, `minimum`, `maybe.value`, `heap.top`, `heap.pop` (failing) | `head!`, `tail!`, …, `value!`, `top!`, `pop!`; the plain names now return a `Maybe` |
| `headSafe`, `tailSafe`, `lastSafe`, `initSafe`, `nthSafe`, `topSafe`, `popSafe` | `head`, `tail`, `last`, `init`, `nth`, `top`, `pop` |
| a binding (module or `let`) that can fail on a case it leaves unhandled | handle the case (a total form, `maybe.orAbort` / `abort` for bad input, `unreachable` for an impossible case), or name it with a trailing `!` (the compiler says which ones) |
| a backslash in a `"…"` string (`"C:\dev"`) | `"C:\\dev"`, or the raw `'C:\dev'`: `"…"` has escapes (`\n`, `\t`, `\r`, `\\`, `\"`, `\'`, `\u{…}`), any other is an error |
| `math.negate 3`, `sub 3 0` for a negative constant | `-3` (optional: the sign glued to the digits is part of the literal) |

List literals still build lists: `[]`, `[a]`, `[a; b; c]`, and a trailing `;`
is accepted (`[a;]`). Commas build tuples of two fields or more.

## The type errors you will meet

- **"type mismatch in list element"** on a list of mixed values: make it a tuple.
- **"expected: Maybe a, found: List b"** on `[x]` or `[]`: write `Some x` or
  `None`.
- **"expected: Bool, found: Number"** (or the reverse): a comparison used as a
  number, or `1`/`0` used as a truth value. Write `True`/`False`; to count,
  `if c 1 0`.
- **"[a, b] does not match List a"**: a cons cell written as a pair; write
  `List a b`.
- **"this match does not cover every value"**, with the missing case: add it.
  A match on numbers always needs a catch-all case.
- **"unreachable case"**: the cases before it already match everything it
  matches; remove it.
- **"f is partial (through …): name it f!"**: `f` contains a partial lambda or a `!`
  binding such as `head!`; this applies to `let` bindings too. Use a total
  form (`head`, `headOr`, `drop 1` for `tail!`), `orAbort` to refuse bad input,
  `unreachable` for a case that cannot happen, or rename it `f!`.
- **"a would have to contain itself"**: usually a function applied to itself, or
  a self-referential structure built with a tuple (`ones = [1, ones]` is now
  `ones = List 1 ones`).

## Library changes

- `builtin` (new, imported implicitly): declares `Bool`, `List` and
  `alias String = List Number`.
- `core`: `true`/`false` are gone; `if : Bool -> a -> a -> a`.
- `core`: new `type Ordering = Less | Equal | Greater` and `compare`
  (threshold first: `compare a b` is how `b` compares to `a`). Every ordered
  type has an overloaded `compare`.
- `list`: `isList`, `cons` (use `List`) and `emptyList` (use `[]`) are gone;
  predicates return `Bool`; `head`, `tail`, `last`, `init`, `nth`, `maximum`,
  `minimum` return a `Maybe` (the `!` forms fail). `sortWith` is replaced by
  `sortBy` with an `Ordering` comparator (`sortWith lt` → `sortBy compare`,
  `sortWith gt` → `sortBy (flip compare)`, `sortWith (on lt f)` → `sortOn f`),
  a stable merge sort; new `sortOn`, `maximumBy`, `minimumBy`, `size`.
  `contains` is `has`.
  `splitEqual` is `chunksOf`. `intercalate` is now `join`. The sublist functions moved here from
  `text`: `join`, `split`, `splitOne`, `startsWith`, `endsWith`, `containsSub` (now `hasSub`),
  `replaceSub`, `replaceAllSub`, `splitWith`, `splitOneWith`,
  `replaceOneWith`, `replaceAllWith`, `padLeft`, `padRight` (`text.split` →
  `list.split`). `splitOne` returns `Maybe [before, after]` instead of a
  one- or two-element list. New: `stripPrefix`.
- `maybe`: declares `type Maybe a = None | Some a`; `some`, `none` and
  `isMaybe` are gone; `andThen` requires its function to return a `Maybe`.
  `default` is `withDefault`, `mapDefault` is `fold`, `value` is `value!`; new
  `toList`, `fromList`, `cat`.
- `result` (new): `type Result a e = Ok a | Err e`.
- `heap`: carries its comparator, an `Ordering` one: `heap.empty compare` is a
  min-heap, `heap.empty (flip compare)` a max-heap; `insert x h`, `pop h`,
  `top h` (both `Maybe`), `uncons h`, `union` (was `merge`). `emptyHeap`,
  `singleton`, `sortBy`, `sortAsc` and `sortDesc` are gone (use `list.sortBy`).
- `hashmap`: `type HashMap k v = Tip | Bin Number k v (HashMap k v) (HashMap k v)`;
  `keyValues` is `toList`, `nub` is gone (`set.fromList *> set.toList`); new
  `isEmpty`, `size`, `hasKey`, `mapValues`, `union`.
- `set` (new): hash sets (`has x s` for membership).
- `big` is split into `bigint` (`type BigInt = BigInt Number (List Number)`)
  and `bigfloat` (`type BigFloat = BigFloat BigInt Number Number`), with plain
  names: `big.intAdd` → `bigint.add`, `big.floatSqrt` → `bigfloat.sqrt`;
  `compare` returns an `Ordering`.
- `json`: `type Json = JNull | JBool Bool | JNumber Number | JString String |
  JArray (List Json) | JObject (List [String, Json])`; the lowercase
  constructor functions (`jsonNull`, …) are gone; `path` takes a
  `List Step` with `type Step = Key String | Index Number`. `parse` returns a
  `Result Json String` with the offset and reason of an error; `parse!`
  fails on them. `typeOf` is gone.
- `table`: `type Table k v = Table (List [k, v])`, a type of its own:
  `table.fromList [[k, v]; …]` builds one. `containsKey`/`containsValue` are
  `hasKey`/`hasValue`, `merge` is `union`.
- `text`: `format : String -> List String -> String` (no `%v`: render values
  with `string` first); `render` is gone; `writeList` and `writeTable` take
  strings. `stringToInt` and `stringToFloat` are replaced by `toNumber`
  (a `Maybe`, checking its input) and `toNumber!`; `ltString`, `gtString` and
  `sortStrings` by `compare` and `sort`.
- `bit`: `testBit` returns a `Bool`; `bAnd`, `bOr`, `bXor`, `bNot` are `and`,
  `or`, `xor`, `not` (overloading `core`'s by type).

## What `show` prints

`show` still prints the erased value, so a few outputs change: a tuple prints
with commas, a list with semicolons, and the two are never confused (`[1, []]`
is a pair, `[1]` a one-element list). Constructors print as written: `Some 3`,
`Node Leaf 1 Leaf`, `True`.
