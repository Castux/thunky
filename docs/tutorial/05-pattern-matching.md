# Chapter 5: Pattern Matching

Pattern matching is the primary control-flow mechanism in Thunky. Where other languages use `if/else`, `switch`, or `instanceof` checks, Thunky uses patterns — structural descriptions of what a value looks like. If the value fits the pattern, the body executes; if not, the next case is tried. Every match must account for every possible value, and the compiler checks that it does.

---

## The single-case lambda revisited

You have been writing lambdas like `x -> add x 1`, where `x` is a **name pattern**. A name pattern matches *any* value and binds it to that name. It imposes no structural constraint.

There are more kinds of patterns.

---

## Number patterns

A number literal in pattern position matches only that specific number:

```
let isZero = { 0 -> True, n -> False } in
  show [isZero 0, isZero 5]    -- [True, False]
```

The `{ ... }` syntax is a **multi-case lambda**. Cases are separated by commas; when the function is applied, the argument is matched against each pattern in order. The first matching case wins.

A number pattern forces the argument to a number and compares. Numbers cannot be listed exhaustively, so a match on numbers always ends with a case that takes the rest — here `n`, which could also be written `_` since its value is not used.

### Piping into a multi-case lambda

A multi-case lambda is a value — you can pipe a value into it:

```
let classify = { 0 -> "zero", 1 -> "one", _ -> "many" } in
  5 > classify > write    -- many
```

Or apply it directly:

```
{ 0 -> "isEven", _ -> "isOdd" } (mod 2 4) > write    -- isEven
```

---

## Constructor patterns

A value of a declared type is matched by its constructor, with a pattern for
each field. `Bool` is the simplest:

```
let myIf = cond -> thenBranch -> elseBranch ->
  cond > { True -> thenBranch, False -> elseBranch }
in
  write (myIf (lt 3 1) "yes" "no")    -- prints: yes
```

The pipe `cond > { ... }` applies the multi-case lambda to `cond`. This is equivalent to `{ ... } cond`. The standard library's `if` is written exactly this way; you do not need your own.

`Maybe` has a constructor with a field:

```
import list, maybe in
let describe = { None -> "nothing", Some _ -> "something" } in
  [describe (Some 3); describe None] > map write > eval
```

And lists are matched with `Empty` and `List h t`:

```
let length = {
  Empty    -> 0,
  List _ t -> length t > add 1
} in
  show (length [1; 2; 3])    -- 3
```

`length t > add 1` pipes the recursive result into `add 1`. Same as `add 1 (length t)`, but reading left-to-right.

Note: `length` refers to itself here. This is **recursion** — a name visible in its own definition because of how `let` works. Chapter 7 covers this in full.

A constructor pattern names exactly the constructor's fields: `Some x y` is an error, since `Some` has one.

---

## List and string patterns

List and string literals are patterns too, as shorthand for the list constructors: `[]` is `Empty`, `[x]` is `List x Empty`, `[a; b]` is `List a (List b Empty)`, and `"go"` is `List 103 (List 111 Empty)`, the list of its code points. They match lists of exactly that length and content, and mix with constructor patterns:

```
import text in
let command = {
  "help"       -> "commands: help, quit, /name",
  "quit"       -> "bye",
  List 47 name -> name,        -- a "/" (code point 47) followed by a name
  []           -> "say something",
  _            -> "unknown command"
} in
  text.writeList [command "quit"; command "/ada"; command ""; command "dance"]
```

Like numbers, strings cannot be listed exhaustively: a match on string literals ends with a case for the rest.

## Tuple patterns

A tuple pattern matches a tuple of the same length and extracts its fields:

```
let addPair = [a, b] -> add a b in
  show (addPair [3, 4])    -- 7
```

Tuple patterns nest:

```
let sumTriple = [[a, b], c] -> add a b > add c in
  show (sumTriple [[1, 2], 3])    -- 6
```

You can mix number patterns and name patterns:

```
let firstIsZero = { [0, _] -> True, _ -> False } in
  show [firstIsZero [0, 99], firstIsZero [5, 0]]    -- [True, False]
```

`[0, _]` matches a 2-tuple whose first field is exactly `0`; `_` accepts the second without naming it.

---

## Patterns nest to arbitrary depth

Every field of a constructor or tuple pattern is itself a pattern:

```
import maybe in
-- the first two elements of a list, if it has two
{ List a (List b _) -> Some [a, b], _ -> None } [7; 8; 9]
```

```
-- a 3-tuple whose middle field is 42
{ [a, 42, c] -> add a c, _ -> 0 } [1, 42, 2]
```

A nested constructor pattern needs parentheses: `Some (Some x)`, `List (List h _) _`.

Describe the shape of the data you care about directly, without a sequence of conditional checks.

### Naming the whole: `as`

`p as x` matches what `p` matches and also binds the whole value to `x`. It saves rebuilding a value you have just taken apart:

```
import list in
let firstAndAll = { List h _ as l -> [h, length l], Empty -> [0, 0] } in
  show (firstAndAll [5; 6; 7])    -- [5, 3]
```

`as` binds loosest, so `List h _ as l` names the whole list; inside a constructor field it needs parentheses: `Some (List h _ as l)`.

---

## The brace syntax

A multi-case lambda is written with braces:

```thunky-static
{ pattern1 -> body1, pattern2 -> body2, … }
```

Cases are tried in order; the first match wins. Every case takes the same type of argument and returns the same type of result.

Single-case lambdas do not need braces:

```
show ((x -> add x 1) 10)      -- no braces needed
```

```
show ({ x -> add x 1 } 10)    -- same thing
```

Braces are necessary when there are multiple cases.

---

## Exhaustiveness

**Every match must be total.** A lambda that does not cover every value of its argument type is a compile-time error, and the message names a case it misses:

```thunky-static
import maybe in
let get = { Some x -> x } in show (get (Some 1))
```

```text
prog.th:2:13: this match does not cover every value
  missing: None
  (add a case for it, or leave it unhandled on purpose with a partial lambda: {! … })
```

So is a case that can never be reached, because the cases before it already match everything it would:

```thunky-static
{ True -> 1, False -> 0, _ -> 2 }
```

```text
prog.th:1:26: unreachable case: the cases before it match every value it matches
```

The check understands nested and tuple patterns too, so it catches a forgotten combination deep inside a pattern.

When a function deliberately refuses some values — the head of an empty list — say so by marking the lambda **partial**, with `{!` instead of `{`:

```thunky-static
let head! = {! List h _ -> h } in …
```

The compiler then accepts the missing case (and insists there is one). If a value no case matches does arrive, the program stops with the value, the function's name, its location and a trace: `head!: unhandled case: []`.

A binding that contains a partial lambda is named with a trailing `!`, like `head!`, and so is any named binding — a module's or a `let`'s — that uses one: the compiler checks the mark both ways, so a `!` always means "has cases nobody handled", and a name without one never does. Most of the time the better fix is the total form: `list.head` returns a `Maybe`, and `headOr 0` takes a default. Two other ways to stop do not count as unhandled. For a case that truly cannot happen, but that the compiler cannot see is impossible — a list you have just checked is non-empty — use `unreachable "message"`. For a case you *handle* by stopping — input your program refuses — use `abort "message"`, which prints just the message: `text.parseNumber s > orAbort "not a number"` validates a number without marking anything.

---

## A realistic example: zip

`zip` pairs up elements from two lists. Matching on a tuple of both lists handles every combination in one flat match:

```
let zip = xs -> ys -> [xs, ys] > {
  [Empty, _]                   -> [],
  [_, Empty]                   -> [],
  [List h1 t1, List h2 t2]     -> List [h1, h2] (zip t1 t2)
} in
  show (zip [1; 2; 3] [10; 20; 30])
```

Output: `[[1, 10]; [2, 20]; [3, 30]]`

The exhaustiveness check reads the three rows together: the first two cover every pair with an empty side, the third every pair with two non-empty ones. Sub-patterns are tried left to right, so `ys` is only forced once `xs` is known not to be empty — exactly what nesting one match inside another would force. The result is a list of tuples: `List [Number, Number]`.

---

## Summary

- **Name pattern** (`x`): matches anything, binds the value. **`_`** matches anything and binds nothing.
- **Number pattern** (`0`, `42`): matches only that number; a match on numbers needs a catch-all.
- **Constructor pattern** (`True`, `Some x`, `List h t`, `Empty`): matches that constructor, each field against its pattern.
- **Tuple pattern** (`[a, b]`): matches a tuple of that length.
- **`p as x`**: matches `p` and names the whole value.
- Multi-case lambdas: `{ p1 -> e1, p2 -> e2, … }`, tried in order.
- A multi-case lambda is a value; pipe into it with `>` just like any function.
- Every match must be total and have no unreachable case, unless the lambda is marked partial with `{!`, deliberately.
- Patterns nest arbitrarily.

---

## Exercises

### Exercise 5.1 — Safe reciprocal

Write a function `safeRecip` that returns `1/x` for non-zero input, `0` for zero. Use number patterns and `fdiv`.

<details>
<summary>Solution</summary>

```
let safeRecip = { 0 -> 0, x -> fdiv x 1 } in
  show [safeRecip 0, safeRecip 4, safeRecip 2]
```

Output: `[0, 0.25, 0.5]`

`fdiv x 1` = `1 / x` (threshold-first: `fdiv a b = b / a`).

</details>

---

### Exercise 5.2 — Tuple destructuring

Write `swap` that takes a 2-tuple `[a, b]` and returns `[b, a]`. Then write `swapBoth` that swaps both elements of a 2-tuple of 2-tuples.

<details>
<summary>Solution</summary>

```
let
  swap     = [a, b] -> [b, a],
  swapBoth = [p, q] -> [swap p, swap q]
in
  show [swap [1, 2], swapBoth [[1, 2], [3, 4]]]
```

Output: `[[2, 1], [[2, 1], [4, 3]]]`

`swap` is polymorphic: its inferred type is `[a, b] -> [b, a]`, which is why it can be used on the pairs inside `swapBoth` too.

</details>

---

### Exercise 5.3 — FizzBuzz (partial)

Write `fizzBuzz` that returns `0` if divisible by both 3 and 5, `1` for 3 only, `2` for 5 only, `3` otherwise. Pattern match on a tuple of two divisibility checks.

<details>
<summary>Solution</summary>

```
let
  divBy = d -> x -> eq 0 (mod d x),
  fizzBuzz = n ->
    [divBy 3 n, divBy 5 n] > {
      [True, True]   -> 0,
      [True, False]  -> 1,
      [False, True]  -> 2,
      [False, False] -> 3
    }
in
  show [fizzBuzz 15, fizzBuzz 9, fizzBuzz 10, fizzBuzz 7]
```

Output: `[0, 1, 2, 3]`

The four rows cover the four combinations of two booleans, so the match is total without a catch-all.

</details>

---

### Exercise 5.4 — Order matters

Consider `let bad = { n -> "any", 0 -> "zero" } in bad 0 > write`. Predict what happens before running it. Then reorder the cases so that `0` reports `zero` and everything else reports `any`.

<details>
<summary>Solution</summary>

The program does not compile:

```text
prog.th:1:25: unreachable case: the cases before it match every value it matches
```

The name pattern `n` matches every value, so the `0` case below it could never be selected. Put the specific case first:

```
let good = { 0 -> "zero", _ -> "any" } in
  good 0 > write
```

Output: `zero`

Rule: order cases from most specific to most general, with the catch-all last.

</details>

---

### Exercise 5.5 — Deep patterns

Write `thirdElement` that returns `Some` of the third element of a list, or `None` if the list is shorter, using nested patterns.

<details>
<summary>Solution</summary>

A list `[a; b; c; …]` is `List a (List b (List c rest))`:

```
import maybe in
let thirdElement = {
  List _ (List _ (List x _)) -> Some x,
  _ -> None
} in
  show [thirdElement [10; 20; 30; 40], thirdElement [1]]
```

Output: `[Some 30, None]`

</details>

---

### Exercise 5.6 — A dispatch table

Build a tiny command interpreter. `step` maps a command name — `"inc"`, `"dec"`, `"double"` — to a function on numbers, with any unrecognised command acting as the identity. Then write `runAll cmds n` that applies every command in `cmds` to the starting value `n`, left to right, with `foldl`. (String literals are patterns, like number literals.)

<details>
<summary>Solution</summary>

```
import core, list in
let
  step = {
    "inc"    -> add 1,
    "dec"    -> sub 1,
    "double" -> mul 2,
    _        -> id
  },
  runAll = cmds -> n -> foldl (acc -> c -> step c acc) n cmds
in
  show (runAll ["inc"; "inc"; "double"; "dec"; "nope"] 5)
```

Output: `13`

Each branch is a *function*, so `step c` is the operation to run and `step c acc` applies it. `5 → 6 → 7 → 14 → 13 → 13`. A match on strings, like one on numbers, cannot list every value, so it needs the catch-all `_`; here it also makes an unknown command harmless.

</details>

---

### Exercise 5.7 — Your own type

Declare a type for a traffic light, `type Light = Red | Amber | Green`, and write `next` that cycles Green → Amber → Red → Green. Then delete one case from `next` and read the error.

<details>
<summary>Solution</summary>

```
let
  type Light = Red | Amber | Green,
  next = { Green -> Amber, Amber -> Red, Red -> Green }
in
  show [next Green, next (next Green), next Red]
```

Output: `[Amber, Red, Green]`

Without the `Red -> Green` case:

```text
prog.th:3:12: this match does not cover every value
  missing: Red
  (add a case for it, or leave it unhandled on purpose with a partial lambda: {! … })
```

The compiler knows every constructor of `Light`, so it can name the one you forgot — which is the main reason to declare a type rather than encode the states as numbers.

</details>
