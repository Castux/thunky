# Chapter 6: Errors and Debugging

You can now write real programs, which means you will start breaking them. This chapter is about reading what Thunky tells you when you do.

Most mistakes are caught before the program runs: the type checker rejects a value of the wrong kind where it is used, and a match that forgets a case where it is written. What is left for run time — a case deliberately left unhandled, such as the head of an empty list, or an `abort` — has one trait worth knowing in advance: it often points into the *standard library* rather than at your code. That is not a bug, and this chapter explains why — along with the handful of mistakes that account for most of the errors beginners meet.

---

## The four kinds of failure

A program passes through four stages, and each can reject it:

| Stage | Catches | Message shape |
|-------|---------|---------------|
| **Lexer / parser** | Malformed syntax | `expected X, found Y instead` |
| **Analyzer** | Names that resolve to nothing | `no definition for x`, then `Analyzer found N errors` |
| **Type checker** | Values of the wrong type, matches that miss a case | `type mismatch in …`, `this match does not cover every value`, then `Type checker found N errors` |
| **Runtime** | A deliberately unhandled case, an `abort` | the message, then `while reducing: …` |

All four print `file:line:column:` followed by the message, then quote the offending line with a caret underline. All four exit with status `1`.

The important difference: the first three happen **before anything runs**, so the program produces no output at all. A runtime error happens *during* evaluation, so whatever was printed before the failure stays printed.

### Lex and parse errors

The parser reports the first thing it could not make sense of. Leave a parenthesis unclosed:

```thunky-static
show (add 1
```

```text
prog.th:2:1: expected ), found eof instead
```

`eof` is end-of-file. The reported position is line 2, column 1 — one past the end of a one-line file — and the caret line is blank, because there is no source text there to underline. That is the signature of an unbalanced opener: the parser kept reading, looking for the closer, and ran out of file. When you see `found eof`, the mistake is somewhere *above* the reported position, not at it.

A closer too many is reported exactly where it sits:

```thunky-static
let x = 1 in
  show (add 1 x))
```

```text
prog.th:2:17: expected eof, found ) instead
  show (add 1 x))
                ^
```

The lexer runs first and rejects characters that cannot start any token — a stray `$`, or an unterminated string literal, where the closing quote is missing and the opening one ends up unmatched:

```thunky-static
show (add 1 "abc)
```

```text
prog.th:1:13: unterminated string literal
show (add 1 "abc)
            ^
```

### Analyzer errors

Once the program parses, the analyzer resolves every name. A name that is not a builtin, not bound by an enclosing `let` or lambda, and not exported by an imported module is an error:

```thunky-static
show (add 1 y)
```

```text
prog.th:1:13: no definition for y
show (add 1 y)
            ^
Analyzer found 1 error
```

The analyzer collects *all* such errors before giving up, so the trailing count tells you how many places to fix. A misspelled member of a module gets a more specific message:

```thunky-static
import list in
show (list.lenght [1; 2])
```

```text
prog.th:2:7: no definition for lenght in module list
show (list.lenght [1; 2])
      ^^^^
```

Note the caret sits under `list`, the start of the qualified name, not under the typo.

### Type errors

Once every name is resolved, the type checker infers the type of every expression and checks that each use agrees with it.

```thunky-static
let
  scaled = mul 3 "12",
  taxed  = add 5 scaled,
  report = sub 1 taxed
in
  show report
```

```text
prog.th:2:18: type mismatch in argument 2 of mul
  expected: Number
  found:    String
  (String = List Number)
  scaled = mul 3 "12",
                 ^^^^
Type checker found 1 error
```

A type error names **what was being checked** (argument 2 of `mul`), **what that position expects** (`Number`), and **what it was given** (`String`, which is `List Number`, as the note line says). It is located at the argument itself, and nothing ran: `taxed` and `report` were never computed.

When the clash is buried inside larger types, a last line in parentheses names the innermost pair that did not match:

```thunky-static
import list in
show (sort ["b"; "a"])
```

```text
prog.th:2:12: type mismatch in argument 1 of sort
  expected: List Number
  found:    List String
  (Number does not match String)
  (String = List Number)
```

`sort` orders numbers; its argument is a list of strings. In the types, `a`, `b`, … stand for "any type": `expected: a -> b` means "some function".

The type checker reports every error it can find independently, so fixing them one by one from the top is rarely necessary — but an error can make a later one disappear or appear, so rerun after a fix.

### Runtime errors

What the type checker cannot rule out is a value that has the right type but the wrong *shape* for an operation that does not accept every value of that type: the head of an empty list, the `Some` of a `None`. (Arithmetic is not among them: a division by zero gives an infinity or `NaN`, as in floating point.) The standard library's partial functions are partial lambdas for exactly these (Chapter 5), and a value they leave unhandled stops the program:

```thunky-static
import list in
let
  prices    = [10; 20; 30; 40],
  expensive = filter (gt 100) prices,
  priciest! = head! expensive
in
  show priciest!
```

```text
core/list.þ:45:13: head!: unhandled case: []
	head! = {! List h _ -> h },
	           ^^^^^^^^
while reducing: priciest!
```

The last line is the **reduction trace**, and it is the closest thing a lazy language has to a stack trace. Read it left to right as "I was asked for `priciest!`, and that is where it broke." (The binding carries a `!` because it uses `head!`, which is partial; the compiler requires it, as explained below.) With more named steps between, it reads `a → b → c`: `a` needed `b`, which needed `c`.

There is no ordinary call stack to report. A thunk is *built* in one place and *forced* in a completely different one, so the machine's own stack does not mirror your program's structure at all. Instead the runtime records the names of the bindings whose evaluation was in progress. Anonymous intermediate values are skipped, which is why the trace is a short skeleton of named steps rather than a hundred frames.

---

## Reading a runtime error: blame lands where the value is *consumed*

This is the one idea in the chapter worth memorising.

Because evaluation is lazy, a value travels. You can build it in your code, pass it through three functions, and have the fourth find it unusable — and the error is reported at the fourth, because that is where somebody finally looked at it.

In the example above, your program is not mentioned in the location at all. The blame is on `core/list.þ`, inside the standard library's `head!`, because that is where the empty list was taken apart. The mistake, of course, is in *your* code: the filter kept nothing.

**When a location points into `core/`, the bug is in the value you passed in, not in the library.** Work backwards:

1. Read the *message*, not the location. `head!: unhandled case: []` names the function and what it was given.
2. Read the trace, if there is one. It names the bindings in your code that led here.
3. Ask which of *your* values the library function was chewing on.

The trace is what makes step 2 possible. Without names there is none:

```thunky-static
import list in
show (head! (filter (gt 100) [10; 20]))
```

```text
core/list.þ:45:13: head!: unhandled case: []
	head! = {! List h _ -> h },
	           ^^^^^^^^
```

Everything here is an anonymous subexpression, so there is nothing to name. An empty trace is itself a hint — the failing value was constructed inline, in the expression you are looking at. Naming your intermediate steps with `let` is therefore not just a readability choice; it is what makes runtime errors legible.

The other way out is not to fail at all. `head` returns a `Maybe`, and `headOr` takes a default: reach for them whenever an empty list is a possibility rather than a mistake. The `!` in `head!` is the warning: every partial binding is named with one, and the compiler checks it — a binding that uses `head!` must be named with a `!` itself. When an empty list means the *input* is wrong, say so and stop: `abort "no prices given"` (or `maybe.orAbort "no prices given"` on a `Maybe`) prints just that message and exits, and marks nothing, because the case is handled.

---

## A catalogue of the common failures

Nearly every error a beginner hits is one of these.

| Symptom | Cause | Fix |
|---------|-------|-----|
| `type mismatch in list element` | values of different types in one list | use a tuple `[a, b]` |
| `expected: Maybe …, found: List …` | `[x]` written for an optional value | `Some x` (and `None` for `[]`) |
| `expected: Number, found: String` in `eq` | `eq` is arithmetic | use `equal` |
| `type mismatch in argument 1 of sort`, `found: List String` | `list.sort` compares numbers | import `text`: `sort` is then overloaded, and picks `text.sort` for strings |
| `… is applied to too many arguments` | two expressions juxtaposed | combine them into one |
| `this match does not cover every value` | a missing case | add it, or mark the lambda partial: `{! … }` |
| `module X was not imported` | imports are not transitive | import `X` yourself |
| an `unhandled case` from `core/` | a `!` function given the value it rejects | use the plain (`Maybe`) or `…Or` variant |
| `f is partial (through …): name it f!` | a binding contains a partial lambda or uses a `!` binding | handle the case (a match, `orAbort`, `unreachable`), or name it `f!` |
| *hangs, no message at all* | a `let` binding defined in terms of itself | rename the binding |

The last one has no diagnostic and gets its own section below. The rest, in order:

### Mixed lists

```thunky-static
import list in
show (map (add 1) [1; "two"; 3])
```

```text
prog.th:2:23: type mismatch in list element (the elements before it decide the list's type)
  expected: Number
  found:    String
  (String = List Number)
show (map (add 1) [1; "two"; 3])
                      ^^^^^
```

Every element of a list has the same type, and the first one decides it. When values of different types belong together, the container is a tuple, `[1, "two", 3]`; when they should all be numbers, the string is the mistake.

### `[x]` versus `Some x`

`[x]` is a one-element list. An optional value is a `Maybe`: `Some x`, or `None`.

```thunky-static
import maybe in
let firstOr = def -> { None -> def, Some x -> x } in
  show (firstOr 0 [5])
```

```text
prog.th:3:19: type mismatch in argument 2 of firstOr
  expected: Maybe Number
  found:    List Number
```

### `eq` on text

```thunky-static
show (eq "ab" "ab")
```

```text
prog.th:1:10: type mismatch in argument 1 of eq
  expected: Number
  found:    String
  (String = List Number)
show (eq "ab" "ab")
         ^^^^
```

`eq` is a numeric primitive. Strings are lists of code points, so use `equal`, the structural comparison, for anything that is not a bare number (Chapter 4).

### Sorting text

`list.sort` orders numbers, so a list of strings is the wrong type for it (see above). Use `text.sort`, which compares code point by code point:

```
import list, text in
  ["b"; "a"] > text.sort > list.join " " > write
```

Output: `a b`

### Applying a non-function

Thunky has no statements. Juxtaposition is function application, so two "statements" one after the other are read as one applying to the other:

```thunky-static
show 1
show 2
```

```text
prog.th:2:1: show is applied to too many arguments
  its type: Number -> Number
show 2
^^^^
```

The whole file is the single expression `show 1 (show 2)`, and `show` takes one argument. If you want two things printed, build one expression that produces both. `eval` forces every element of a list:

```
eval [show 1; show 2]
```

Output:

```text
1
2
```

### A missing case

A match must cover every value of its argument's type (Chapter 5):

```thunky-static
let describe = { 0 -> "none", 1 -> "one" } in
  write (describe 7)
```

```text
prog.th:1:18: this match does not cover every value
  missing: _
  (add a case for it, or leave it unhandled on purpose with a partial lambda: {! … })
let describe = { 0 -> "none", 1 -> "one" } in
                 ^^^^^^^^^^^^^^
```

`missing: _` means "any other number". Add a catch-all case last:

```
let describe = { 0 -> "none", 1 -> "one", _ -> "many" } in
  write (describe 7)
```

Output: `many`

### Imports are not transitive

`text` imports `math` for its own use. That does not make `math` available to you:

```thunky-static
import text in
  show (math.succ 1)
```

```text
prog.th:2:9: module math was not imported
  show (math.succ 1)
        ^^^^
Analyzer found 1 error
```

A module's imports are private to it; nothing is re-exported. Every file states its own dependencies:

```
import math in
  show (math.succ 1)
```

Output: `2`

---

## The silent failure: a `let` binding that refers to itself

One mistake produces no diagnostic whatsoever. The program simply never finishes:

```thunky-static
let x = 1 in
let x = add 1 x in
  show x
```

No output. No error. No exit. You have to interrupt it yourself.

The reason is how `let` scopes its bindings: **inside a `let`, a binding's right-hand side sees the new binding, not the outer one.** All the names in a `let` are mutually visible — that is exactly what makes recursion work (Chapter 7). So the `x` in `add 1 x` refers to the `x` being defined, not to the `1` above. The definition reads `x = x + 1`, which is a demand for `x` that can only be satisfied by computing `x`, forever. It is perfectly well typed — `x` is a `Number` — so nothing before run time can object.

The same shape is fine and idiomatic in an imperative language, and it is the single most common way a Thunky beginner writes an infinite loop.

The symptom to recognise: **the program hangs immediately and prints nothing.** If it hangs after printing part of its output, suspect an unbounded list instead (Chapter 10). If it hangs before printing anything, look for a `let` binding whose right-hand side mentions its own name without a genuine base case.

The fix is to use a different name:

```
let x = 1 in
let y = add 1 x in
  show y
```

Output: `2`

---

## `peek`, the debugging primitive

`peek` prints its argument and returns it unchanged. It is the same idea as `show`, with two differences that matter:

- Its output is **bounded**: at most 100 elements per list and 50 levels of nesting, with the remainder elided as `…`. `show` is unbounded and will happily try to print an infinite list forever. Chapter 10 explains why that distinction becomes essential once you start building infinite structures.
- It is meant to be *temporary*. Because it returns its argument untouched, you can splice it into the middle of any expression without changing what the program computes — or its type: `peek : a -> a`.

That second property is the whole technique. Take a pipeline:

```
import list in
[1; 2; 3; 4; 5]
  > map (mul 3)
  > filter (gt 6)
  > sum
  > show
```

Output: `36`

Drop a `peek` between two stages and you see what flows across that boundary:

```
import list in
[1; 2; 3; 4; 5]
  > map (mul 3)
  > peek
  > filter (gt 6)
  > sum
  > show
```

Output:

```text
[3; 6; 9; 12; 15]
36
```

The result is still `36`. Remove the line and the program is exactly as it was.

`peek` works anywhere a value does, not only in pipelines: `add (peek a) b`, `let t = peek (heavy x) in …`, or wrapped around a single argument you are unsure about. Since values are memoized, threading one value through several output builtins prints each view once — `xs > peek > show` prints two lines, not three.

---

## Asking for a type

When a type error is hard to read, ask what the checker believes. `thunky --dump-types prog.th` prints every binding of the program with its inferred type, one per line, without running it:

```thunky-static
let
  double = x -> mul 2 x,
  pairUp = x -> [x, x]
in
  show [double 3, pairUp 1]
```

```text
prog.th:2:3: double : Number -> Number
prog.th:3:3: pairUp : a -> [a, a]
```

A binding whose type is not what you meant is usually where the mistake is. Writing the intended type as a signature, `double : Number -> Number`, makes the checker report a disagreement at the definition instead of at a distant use (Chapter 14).

---

## A debugging method

When a program is wrong rather than merely broken, work in this order.

1. **Read the message before the location.** For a type error, compare *expected* and *found*; for a runtime error, the location is where the value was consumed and the message what was wrong with it.
2. **Bisect with `peek`.** Put one `peek` in the middle of the pipeline. If what it prints is already wrong, the bug is upstream; if it is right, the bug is downstream. Repeat on the half that is wrong. Three or four `peek`s locate almost anything.
3. **When numbers come out wrong, check argument order first.** Comparators and the non-commutative arithmetic builtins are threshold-first: `lt 4 x` is `x < 4`, `sub 1 n` is `n - 1`, `div 2 n` is `n / 2`. `filter (lt 3)` keeps the elements *below* three. Reversing one of these produces a program that type-checks, runs cleanly and returns nonsense, which is much harder to spot than a crash.
4. **When a list is rejected, check `;` versus `,` first.** `[x, y]` is a pair, `[x; y]` a list, and `[x]` a one-element list.
5. **Name your intermediate values.** A `let` binding costs nothing at runtime, turns a bare `core/list.þ` location into a trace that names your own code, and gives `--dump-types` something to report.

---

## Summary

- Four stages can reject a program — parser, analyzer, type checker, runtime — and all four exit with status `1`. Only a runtime error can happen after output has already been printed.
- `found eof` means an opener was never closed; the real mistake is above the reported position.
- The analyzer reports every unresolved name; the type checker reports every type error and missed case, with what it expected and what it found.
- A runtime error is an unhandled case (often a partial library function given the one value it rejects) an `unreachable` or an `abort`. An unhandled case is located where the value was **consumed**, not where it was created.
- `while reducing: a → b → c` is the reduction trace: the `let` and module bindings that were being forced (pattern variables do not appear). Naming intermediates with `let` makes it informative.
- The usual suspects: a mixed list, `[x]` for `Some x`, `eq` instead of `equal`, `list.sort` on strings, two expressions juxtaposed, a missing case, and a missing `import`.
- A `let` binding whose right-hand side mentions its own name hangs with no diagnostic at all.
- `peek` prints bounded output and returns its argument, so it can be spliced anywhere without changing the result; `--dump-types` shows what the checker inferred.

---

## Exercises

### Exercise 6.1 — Name the stage

For each of these three broken programs, say which stage rejects it — parser, analyzer, type checker or runtime — and predict the message. Then run them.

```thunky-static
show (mul 2 (add 3 4)
```

```thunky-static
import list in
show (list.lenght [1; 2])
```

```thunky-static
import list in
show (sum [1; 2; "3"])
```

<details>
<summary>Solution</summary>

All three corrected, in one program:

```
import list in
show [mul 2 (add 3 4), list.length [1; 2], sum [1; 2; 3]]
```

Output: `[14, 2, 6]`

The first is a **parse** error — the outer `(` is never closed:

```text
prog.th:2:1: expected ), found eof instead
```

The second is an **analyzer** error — `lenght` is not a member of `list`:

```text
prog.th:2:7: no definition for lenght in module list
show (list.lenght [1; 2])
      ^^^^
Analyzer found 1 error
```

The third is a **type** error, located at the string:

```text
prog.th:2:18: type mismatch in list element (the elements before it decide the list's type)
  expected: Number
  found:    String
  (String = List Number)
show (sum [1; 2; "3"])
                 ^^^
```

None of the three reaches the runtime.

</details>

---

### Exercise 6.2 — Blame in the standard library

Predict the error this program produces, then fix it so that it prints `0` when there are no readings above the threshold. Where does the location point, and which line of the program does the trace lead you to?

```thunky-static
import list in
let
  readings = [3; 7; 5],
  high     = filter (gt 10) readings,
  peak!    = maximum! high
in
  show peak!
```

<details>
<summary>Solution</summary>

```text
core/maybe.þ:35:14: value!: unhandled case: None
	value! = {! Some x -> x },
	            ^^^^^^
while reducing: peak!
```

The location is in `core/maybe.þ` — `maximum!` is `maximum` followed by `maybe.value!`, which met the `None` of an empty list — but the trace names `peak!`, and `peak!` is defined in terms of `high` — that is the path back to the real situation: no reading exceeds 10. An empty list is a legitimate case here, not a mistake, so use the total variant with a default, and `peak` loses its `!`:

```
import list in
let
  readings = [3; 7; 5],
  high     = filter (gt 10) readings,
  peak     = maximumOr 0 high
in
  show peak
```

Output: `0`

</details>

---

### Exercise 6.3 — Place a `peek`

This pipeline is meant to sum the elements greater than 3, which would be `9`. It prints `3` instead. Add one `peek` to find which stage is at fault, then fix it.

```thunky-static
import list in
[1; 2; 3; 4; 5] > filter (lt 3) > sum > show
```

<details>
<summary>Solution</summary>

```
import list in
[1; 2; 3; 4; 5] > filter (lt 3) > peek > sum > show
```

Output:

```text
[1; 2]
3
```

The `peek` shows the filter keeping the *small* elements, so the bug is in the predicate rather than in `sum`. Comparators are threshold-first: `lt 3 x` means `x < 3`. The predicate for "greater than 3" is `gt 3`:

```
import list in
[1; 2; 3; 4; 5] > filter (gt 3) > sum > show
```

Output: `9`

The type checker could not help here: `lt 3` and `gt 3` have the same type.

</details>

---

### Exercise 6.4 — Text is not numbers

This program is supposed to report whether the first fruit is `"fig"`, and print the fruits in alphabetical order. Both halves are broken. Predict the errors, then repair it.

```thunky-static
import list in
let fruits = ["pear"; "fig"; "apple"] in
  show [eq "fig" (head fruits), sort fruits]
```

<details>
<summary>Solution</summary>

Both are type errors, and the checker reports both in one run:

```text
prog.th:3:12: type mismatch in argument 1 of eq
  expected: Number
  found:    String
  (String = List Number)
  show [eq "fig" (head fruits), sort fruits]
           ^^^^^
prog.th:3:38: type mismatch in argument 1 of sort
  expected: List Number
  found:    List String
  (Number does not match String)
  (String = List Number)
  show [eq "fig" (head fruits), sort fruits]
                                     ^^^^^^
Type checker found 2 errors
```

`eq` and `list.sort` work on numbers; strings need `equal` and `text.sort`:

```
import list, text in
let fruits = ["pear"; "fig"; "apple"] in
  eval [
    show (equal "fig" (head! fruits)),
    write (fruits > text.sort > list.join ", ")
  ]
```

Output:

```text
False
apple, fig, pear
```

`list.join` turns the sorted list back into one string so `write` can print it as text, and `eval` forces both fields so both lines are printed. They are a tuple, not a list: `show` returns its `Bool` argument and `write` its `String`, two different types. The result is `False`: the first fruit is `"pear"`.

</details>

---

### Exercise 6.5 — The one with no error message

```thunky-static
let n = 10 in
let n = mul 2 n in
  show n
```

What happens when you run this? Explain precisely why, and give two different fixes.

<details>
<summary>Solution</summary>

It hangs, forever, printing nothing at all — not a single diagnostic.

The second `let` introduces a *new* `n`, and inside a `let` a binding's right-hand side sees the new binding, not the outer one. So `n = mul 2 n` is a definition of `n` in terms of itself with no base case: forcing it demands itself. It is well typed — `n : Number` — so the checker accepts it.

Fix one — use a distinct name:

```
let n = 10 in
let doubled = mul 2 n in
  show doubled
```

Output: `20`

Fix two — do not introduce a second binding at all, since the pipeline says it more directly:

```
let n = 10 in
  n > mul 2 > show
```

Output: `20`

The general rule: an inner binding shadows the outer one in its own right-hand side too, so a redefinition that mentions the old name refers to itself, and loops.

</details>
