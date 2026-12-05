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
| a match with no case for some values | add the case; for a deliberate failure, `_ -> crash "message"` |
| a redundant catch-all after complete cases | remove it (an unreachable case is an error) |
| an identifier with an uppercase initial | rename it: uppercase names are types and constructors |
| `as` as an identifier | rename it: `as`, `type`, `alias` are keywords |
| `_` used as a variable | `_` is a wildcard: it binds nothing |
| `head`, `tail`, `last`, `init`, `nth`, `maximum`, `minimum`, `maybe.value`, `heap.top`, `heap.pop` (crashing) | `head!`, `tail!`, …, `value!`, `top!`, `pop!`; the plain names now return a `Maybe` |
| `headSafe`, `tailSafe`, `lastSafe`, `initSafe`, `nthSafe`, `topSafe`, `popSafe` | `head`, `tail`, `last`, `init`, `nth`, `top`, `pop` |
| a module function that can crash | name it with a trailing `!` (the compiler says which ones) |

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
- **"a would have to contain itself"**: usually a function applied to itself, or
  a self-referential structure built with a tuple (`ones = [1, ones]` is now
  `ones = List 1 ones`).

## Library changes

- `builtin` (new, imported implicitly): declares `Bool`, `List` and
  `alias String = List Number`.
- `core`: `true`/`false` are gone; `if : Bool -> a -> a -> a`.
- `list`: `isList` is gone; predicates return `Bool`; `head`, `tail`, `last`,
  `init`, `maximum`, `minimum` and `nth` crash with a message on the empty
  list. `intercalate` is now `join`. The sublist functions moved here from
  `text`: `join`, `split`, `splitOne`, `startsWith`, `endsWith`, `containsSub`,
  `replaceSub`, `replaceAllSub`, `splitWith`, `splitOneWith`,
  `replaceOneWith`, `replaceAllWith`, `padLeft`, `padRight` (`text.split` →
  `list.split`). `splitOne` returns `Maybe [before, after]` instead of a
  one- or two-element list. New: `stripPrefix`.
- `maybe`: declares `type Maybe a = None | Some a`; `some`, `none` and
  `isMaybe` are gone; `andThen` requires its function to return a `Maybe`.
- `heap`: `type Heap a = Leaf | Node Number a (Heap a) (Heap a)`.
- `hashmap`: `type HashMap k v = Tip | Bin Number k v (HashMap k v) (HashMap k v)`.
- `big`: `type BigInt = BigInt Number (List Number)` and
  `type BigFloat = BigFloat BigInt Number Number`.
- `json`: `type Json = JNull | JBool Bool | JNumber Number | JString String |
  JArray (List Json) | JObject (List [String, Json])`; the lowercase
  constructor functions (`jsonNull`, …) are gone; `path` takes a
  `List Step` with `type Step = Key String | Index Number`.
- `table`: `alias Table k v = List [k, v]`.
- `text`: `format : String -> List String -> String` (no `%v`: render values
  with `string` first); `render` is gone; `writeList` and `writeTable` take
  strings.
- `bit`: `testBit` returns a `Bool`.

## What `show` prints

`show` still prints the erased value, so a few outputs change: a tuple prints
with commas, a list with semicolons, and the two are never confused (`[1, []]`
is a pair, `[1]` a one-element list). Constructors print as written: `Some 3`,
`Node Leaf 1 Leaf`, `True`.
