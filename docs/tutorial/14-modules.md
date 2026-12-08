# Chapter 14: Modules

So far every program has been a single file. As programs grow, you want to split code into reusable units. Thunky's module system is simple: a module is a file of declarations, and importing it makes those declarations — bindings, types and constructors — available.

> **Running this chapter's examples.** Every example here spans two files — a
> module and the program that imports it — so, unlike the rest of the tutorial,
> these blocks have no Run button: the browser has no filesystem to put
> `vec2.þ` in. Save them next to each other and run them with the `thunky`
> command line. Examples that import only standard-library modules (`math`,
> `text`, …) still run in place, since those are embedded in the binary.

---

## What a module is

A **module** is a `.þ` (or `.th`) file that begins with an optional import clause and then the `module` keyword, followed by a comma-separated list of declarations:

```thunky-static
-- stats.þ
import list in

module

  mean   = xs -> fdiv (length xs) (sum xs),
  median! = xs ->
    let
      sorted = sort xs,
      n      = length sorted,
      mid    = div 2 n
    in nth! mid sorted,
  variance = xs ->
    let
      m  = mean xs,
      ds = map (x -> pow 2 (sub m x)) xs
    in mean ds
```

Every declaration after `module` is **public**: an importer can use it. Helpers that are not part of the interface go in a `where` section ([below](#internal-declarations)).

---

## The builtin module

`length`, `sum`, `sort` and `map` above come from `list`, which the module imports like any other. The one implicit import is the **builtin module**, `builtin`: it declares the types the language itself depends on — `Bool`, `List` and `String` — and the types of the builtins (`add`, `eq`, `show`, …). So `True`, `Empty`, `List`, list and string literals and the builtins need no import, while `map` (from `list`), `if` (from `core`) and `Some` (from `maybe`) do. Its types and constructors can always be reached qualified, as `builtin.Empty`, even where a local declaration shadows them.

---

## Writing your first module

Create a file `vec2.þ` (a 2D vector library):

```thunky-static
-- vec2.þ
module

  zero      = [0, 0],
  add       = [ax, ay] -> [bx, by] -> [add ax bx, add ay by],
  scale     = s -> [x, y] -> [mul s x, mul s y],
  dot       = [ax, ay] -> [bx, by] -> add (mul ax bx) (mul ay by),
  lengthSq  = v -> dot v v,
  length    = v -> sqrt (lengthSq v),
  normalize = v -> let l = length v in scale (fdiv l 1) v
```

This does not compile. The module-level binding `add` shadows the builtin `add` for every other binding in the module, including itself, so `add ax bx` inside `vec2.add` is a recursive call on the fields of a pair — which would have to be pairs themselves, and pairs of pairs, forever:

```text
vec2.þ:5:13: type mismatch in recursive use
  expected: a -> b -> c
  found:    [a, a] -> [b, b] -> [c, c]
  (a would have to contain itself)
```

Use a name that does not clash with any builtin:

```thunky-static
-- vec2.þ
module

  zero      = [0, 0],
  vadd      = [ax, ay] -> [bx, by] -> [add ax bx, add ay by],
  scale     = s -> [x, y] -> [mul s x, mul s y],
  dot       = [ax, ay] -> [bx, by] -> add (mul ax bx) (mul ay by),
  lengthSq  = v -> dot v v,
  length    = v -> sqrt (lengthSq v),
  normalize = v -> let l = length v in scale (fdiv l 1) v
```

Now `vadd` does not shadow anything, and `add` inside `vadd`'s body refers to the builtin.

`length` is not a builtin, but `list` has one. Inside the module, which does not import `list`, there is no question. In a program that imports both, `length` is overloaded and each use is resolved by its argument's type: a pair goes to `vec2.length`, a list to `list.length` ([Qualified vs unqualified access](#qualified-vs-unqualified-access)). Note the difference with the `add` above: a module's own declarations *shadow* what it imports and the builtins, while two imports *overload* each other.

---

## Importing a module

From a program file (or another module), import with `import`:

```thunky-static
import vec2 in

let
  a = [3, 4],
  b = [1, 2]
in
  show [vec2.vadd a b, vec2.length a, vec2.dot a b]
```

Output: `[[4, 6], 5, 11]`

For `import vec2`, the runtime looks for `vec2.þ` (or `vec2.th`) in the **directory of the program being run**, then in the **current working directory**, then in the embedded standard library. So placing your module next to your program is sufficient, wherever you run it from.

---

## Qualified vs unqualified access

After `import vec2`, all names from `vec2` are available both unqualified:

```thunky-static
show (length [3, 4])    -- vec2.length, since vec2 is imported
```

and qualified:

```thunky-static
show (vec2.length [3, 4])
```

When two imports define the same name, neither hides the other: the name is **overloaded**, and each unqualified use is resolved by type. With `import list, vec2 in`, `length [1; 2; 3]` is `list.length` and `length [3, 4]` is `vec2.length`, because only one of them takes that argument. When the types do not decide — `size = length` with nothing else to go on — the compiler says the name is ambiguous and lists the candidates; qualify it, or give the binding a signature. Qualified names are always explicit:

```thunky-static
import list, vec2 in
  show [list.length [1; 2; 3], vec2.length [3, 4]]
```

A clash is never silent at run time: calling `vec2.length` on a list is a type error, not a wrong answer.

---

## Types in modules

A module's declaration list may also hold type declarations, aliases and signatures (`name : Type`):

```thunky-static
-- shape.þ
module

  type Shape = Circle Number | Rect Number Number,
  alias Point = [Number, Number],

  area : Shape -> Number,
  area = { Circle r -> mul 3.14159 (mul r r), Rect w h -> mul w h },

  origin : Point,
  origin = [0, 0]
```

An importer gets the types and constructors exactly as it gets the bindings: unqualified (`Circle 2`, `Shape` in a signature) or qualified (`shape.Circle 2`, `shape.Shape`):

```thunky-static
import list, shape in

let
  describe : Shape -> String,
  describe = { Circle _ -> "circle", Rect _ _ -> "rectangle" }
in
  show [area (Circle 1), shape.area (shape.Rect 2 3), length (describe (Rect 1 1))]
```

Output: `[3.14159, 6, 9]`

Code outside the module can construct and match a `Shape` like any type of its own, and its matches must be exhaustive too. Add a `Triangle` to `Shape`, and every importer's match that does not handle it becomes a compile error naming the missing case — the compiler lists the places to update.

Signatures are optional: `shape.þ` type-checks without them, and `thunky --dump-types main.þ` prints the inferred type of every binding of the program and of the modules it imports explicitly, as lines ready to paste in. In a module, the signatures are its documented interface; every public binding of the standard library has one.

---

## Internal declarations

Helpers that are not part of a module's interface go in a `where` section after the public declarations. Both sections are indented one level:

```thunky-static
-- stack.þ
module

  empty : Stack a,
  empty = wrap [],

  push : a -> Stack a -> Stack a,
  push = x -> { Stack l -> wrap (List x l) },

  toList : Stack a -> List a,
  toList = { Stack l -> l }

where

  type Stack a = Stack (List a),
  wrap = Stack
```

An importer sees `empty`, `push` and `toList`, and nothing of the `internal` section: `stack.wrap` is the error "wrap is internal to module stack". The type `Stack` is internal too, but the public signatures name it, so it is exported **abstract**: an importer can write `stack.Stack Number` in a signature, but cannot build a `Stack` or match on its constructor. Only `empty` and `push` make stacks, so the representation can change without breaking any importer.

Inside the module, the two sections are one scope: public and internal declarations use each other freely.

---

## The import clause in modules

Modules can themselves import other modules. Those imported declarations are available to the module's code but are **not re-exported** — importing `vec2` does not give you `math` just because `vec2` imports `math`.

Transitive dependencies are loaded once and cached, but they are not in scope for the importer unless explicitly listed in their own `import` clause:

```thunky-static
import vec2 in
  show (math.abs -5)    -- ERROR: math is not in scope here
```

```thunky-static
import math, vec2 in
  show (math.abs -5)    -- OK
```

The builtin module is the exception that is not one: it is in scope everywhere because every unit imports it implicitly, not because it is re-exported.

---

## Circular imports

Circular imports between modules are permitted. Each module is loaded exactly once regardless of import order. Because all bindings are created before any is evaluated (laziness), mutually recursive definitions across modules resolve correctly, and the type checker treats the bindings of all modules as one dependency graph for the same reason.

For example, if `a.þ` imports `b` and `b.þ` imports `a`, Thunky handles this without issue. The names from both modules are in scope for both.

---

## Shadowing the standard library

Because the runtime checks the program's directory and the current directory first, you can replace a standard library module by placing a file with the same name next to your program:

```thunky-static
-- comb.þ   (in your project directory)
module

  choose = n -> xs -> ...     -- your custom version
```

This replaces the built-in `comb` module for that run — it does not extend it, so anything your file does not define is simply gone. Useful for experimentation, debugging, or providing an optimized version. Exercise 14.4 walks through what that looks like in practice.

The replacement is global: every module that imports `comb` gets yours. A module the library itself depends on is therefore a poor candidate — a local `math.þ` replaces the `math` that `list` imports, and a local `list.þ` replaces the one `text`, `json` and most other modules import. The builtin module cannot be replaced: it is always the embedded one.

---

## A practical module: statistics

Let us build a complete `stats.þ` module and use it.

```thunky-static
-- stats.þ
import core, list in

module

  mean : List Number -> Number,
  mean = xs ->
    fdiv (length xs) (sum xs),

  variance : List Number -> Number,
  variance = xs ->
    let m = mean xs in
      map (x -> pow 2 (sub m x)) xs > mean,

  stddev : List Number -> Number,
  stddev = xs -> sqrt (variance xs),

  median! : List Number -> Number,
  median! = xs ->
    let
      sorted = sort xs,
      n      = length sorted,
      mid    = div 2 n
    in
      nth! mid sorted,

  mode! : List a -> a,
  mode! = xs ->
    let
      withCounts = nub xs > map (x -> [count (equal x) xs, x]),
      better     = [bc, bx] -> [c, x] -> if (gt bc c) [c, x] [bc, bx]
    in
      foldl better (head! withCounts) (tail! withCounts) > second
```

`mode!` works on any list, since it only compares elements with `equal`; its signature says so with the type variable `a`.

`median!` and `mode!` end in `!` because they are partial: the median or the mode of an empty list does not exist, and `nth!` and `head!` stop the program on one. The compiler insists on the mark — a binding that contains a partial lambda or uses another `!` binding must carry it, so an importer sees the risk in the name. That holds for `let` bindings too, which is why `mode!` calls `head!` and `tail!` in its `let` body rather than in a local binding: a local `best = foldl better (head! withCounts) …` would have to be named `best!`. `mean`, `variance` and `stddev` do not fail on an empty list: `fdiv` by zero gives NaN.

And a program that uses it:

```thunky-static
-- main.þ
import stats in

let data = [4; 7; 2; 9; 4; 1; 4; 8; 3; 6] in

show [
  stats.mean   data,
  stats.median! data,
  stats.stddev data,
  stats.mode! data
]
```

Output: `[4.8, 4, 2.4819347291981715, 4]`

---

## Designing a module

A few guidelines:

**Keep modules focused.** A module that does one thing well is more reusable than a grab-bag of utilities. `vec2.þ` is good; `mathAndVectorAndStringStuff.þ` is not.

**Use qualified names at call sites.** When the module name provides context (`vec2.normalize`, `stats.mean`), qualified access is clearer than importing everything unqualified and losing track of where things come from.

**Reuse names when the types differ.** An exported `length` on vectors overloads `list.length` in a program that imports both, and each use is resolved by type. A name with the *same* type as another module's is ambiguous at every use, so give it a different name.

**Give the public bindings signatures.** They cost nothing at run time, document the interface where a reader looks for it, and turn a change in a binding's type into an error in the module rather than in some importer.

**Import only what you need.** Thunky has no selective imports (`import {take, drop} from list`): an import brings a module's whole interface into scope, unqualified and qualified. Imports overload rather than shadow, so an extra import can make a use ambiguous but never silently change its meaning; an import the unit never uses draws a warning.

---

## A larger example: matrix module

```thunky-static
-- matrix.þ
import core, list in

module

  -- A matrix is a list of rows, where each row is a list of numbers.
  alias Matrix = List (List Number),

  make      : List (List Number) -> Matrix,
  make      = rows -> rows,
  rows      = m -> length m,
  cols      = m -> m > headOr [] > length,
  get!      = r -> c -> m -> nth! c (nth! r m),
  row!      = r -> nth! r,
  col!      = c -> map (nth! c),

  transpose = list.transpose,

  addMat = zipWith (zipWith add),

  mulMat : Matrix -> Matrix -> Matrix,
  mulMat = a -> b ->
    let bt = transpose b in
      map (rowA -> map (rowB -> zipWith mul rowA rowB > sum) bt) a,

  identity : Number -> Matrix,
  identity = n ->
    range 0 n > map (i -> range 0 n > map (j -> if (eq i j) 1 0)),

  scalarMul = s -> map (map (mul s))
```

`transpose = list.transpose` is qualified on purpose: the module's own `transpose` shadows the imported one, so an unqualified `transpose` on the right would be the binding itself.

Using it:

```thunky-static
import matrix in

let
  a = matrix.make [[1; 2]; [3; 4]],
  b = matrix.make [[5; 6]; [7; 8]]
in
  show [matrix.mulMat a b, matrix.transpose a, matrix.identity 2]
```

Output: `[[[19; 22]; [43; 50]], [[1; 3]; [2; 4]], [[1; 0]; [0; 1]]]`

---

## Summary

- A module file is an optional import clause, then `module` and a comma-separated list of declarations: bindings, signatures, `type` and `alias` declarations.
- Declarations after `module` are public; those after `where` are internal: visible only inside the module. An internal type named by the public signatures is exported abstract.
- Import with `import name1, name2, ... in`, standard library modules included. Only the builtin module (`Bool`, `List`, `String`, the builtins) is imported implicitly.
- Names, types and constructors are available unqualified and as `module.name` / `module.Name`.
- The program's directory, then the current directory, are searched before the embedded stdlib.
- Circular imports are fine.
- Transitive imports are not re-exported.

---

## Exercises

### Exercise 14.1 — Write a `geometry` module

Write a module `geometry.þ` that provides:
- `circleArea r` — area of a circle with radius `r`.
- `rectArea w h` — area of a rectangle.
- `triangleArea b h` — area of a triangle with base `b` and height `h`.
- `hypot a b` — hypotenuse of a right triangle.

Then write a program that imports and uses all four.

<details>
<summary>Solution</summary>

`geometry.þ`:

```thunky-static
module

  circleArea   = r -> mul (mul r r) 3.14159265,
  rectArea     = w -> h -> mul w h,
  triangleArea = b -> h -> fdiv 2 (mul b h),
  hypot        = a -> b -> sqrt (add (mul a a) (mul b b))
```

`main.þ`:

```thunky-static
import geometry in
show [
  geometry.circleArea 5,
  geometry.rectArea 4 6,
  geometry.triangleArea 3 8,
  geometry.hypot 3 4
]
```

Output: `[78.53981625, 24, 12, 5]`

</details>

---

### Exercise 14.2 — Module with internal helpers

Write a `roman.þ` module that converts positive integers to Roman numerals. The module should export only `toRoman`; the mapping table and the conversion loop are internal.

<details>
<summary>Solution</summary>

`roman.þ`:

```thunky-static
import list in
module

  toRoman : Number -> String,
  toRoman = n -> convert n table > flatten

where

  table = [
    [1000, "M"]; [900, "CM"]; [500, "D"]; [400, "CD"];
    [100, "C"]; [90, "XC"]; [50, "L"]; [40, "XL"];
    [10, "X"]; [9, "IX"]; [5, "V"]; [4, "IV"]; [1, "I"]
  ],

  convert = remaining -> {
    Empty -> [],
    List [val, sym] rest ->
      prepend
        (replicate (div val remaining) sym)
        (convert (mod val remaining) rest)
  }
```

`main.þ`:

```thunky-static
import roman in
write (roman.toRoman 2024)    -- MMXXIV
```

`table` and `convert` are module-level but internal: `roman.table` is the error "table is internal to module roman". Defining them in a `let` inside `toRoman` would hide them as well, but would rebuild the table at every call.

</details>

---

### Exercise 14.3 — Extend a library module

Write `listx.þ`, a module that imports `math` and adds four functions the standard library does not have:

- `sumSquares xs` — the sum of the squares of `xs`.
- `average xs` — the arithmetic mean.
- `chunk n xs` — split `xs` into consecutive lists of at most `n` elements.
- `evens xs` — the even elements of `xs` (use `math.isEven`).

Then write a program that uses them. Start with this one, which looks reasonable but does not compile — read the diagnostic and fix it:

```thunky-static
-- main.þ
import listx in
  show (listx.sumSquares (math.digits 1234))
```

<details>
<summary>Solution</summary>

`listx.þ`:

```thunky-static
-- listx.þ
import list, math in

module

  sumSquares = xs -> xs > map (x -> mul x x) > sum,
  average    = xs -> fdiv (length xs) (sum xs),
  chunk      = n -> {
    Empty -> [],
    xs -> List (take n xs) (chunk n (drop n xs))
  },
  evens      = filter math.isEven
```

The program above fails, and it is worth seeing exactly how:

```text
main.þ:3:27: module math was not imported
  show (listx.sumSquares (math.digits 1234))
                          ^^^^
Analyzer found 1 error
```

`listx` imports `math`, but that import belongs to `listx` alone — it is not re-exported to whoever imports `listx`. The `listx.sumSquares` call is fine; it is the `math.digits` in *your* file that has nothing to refer to. Import `math` yourself:

```thunky-static
-- main.þ
import list, math, listx in
  show [
    listx.sumSquares (math.digits 1234),
    listx.average [2; 4; 9],
    listx.chunk 3 (rangeIncl 1 8),
    listx.evens (rangeIncl 1 8)
  ]
```

Output: `[30, 5, [[1; 2; 3]; [4; 5; 6]; [7; 8]], [2; 4; 6; 8]]`

`rangeIncl` is `list`'s, so `main.þ` imports `list` too. Note `average`: `fdiv a b` is `b / a`, so `fdiv (length xs) (sum xs)` is sum ÷ length.

</details>

---

### Exercise 14.4 — Shadow the standard library on purpose

The runtime searches the program's directory before the embedded stdlib, so a local `comb.þ` *replaces* the built-in `comb` — it does not extend it. Demonstrate this: write a `comb.þ` that exports a single, deliberately wrong `permutations`, then a program that calls `comb.permutations [1; 2; 3]`. What happens if you then try to call `comb.choose`?

<details>
<summary>Solution</summary>

`comb.þ`:

```thunky-static
-- comb.þ
module

  permutations = l -> [l]
```

`main.þ`:

```thunky-static
-- main.þ
import comb in
  show (comb.permutations [1; 2; 3])
```

Output: `[[1; 2; 3]]` — one ordering instead of six.

Adding a call to `comb.choose` fails before anything runs:

```text
main.þ:3:9: no definition for choose in module comb
  show (comb.choose 2 [1; 2; 3])
        ^^^^
Analyzer found 1 error
```

Shadowing is total: the local file *is* the `comb` module for this run, and everything the real one exported is gone. That makes it a sharp tool — good for swapping in an instrumented or optimized version of a module you control, risky for a module whose full surface you are relying on, and for a module the library itself imports (`math`, `list`) it breaks the library too. Delete `comb.þ` and the built-in comes back with no other change.

</details>

---

### Exercise 14.5 — Final project: mini interpreter

Write a `calc.þ` module that declares a type for simple arithmetic expressions:

- `Num n` — a number literal with value `n`
- `Add left right` — addition of two sub-expressions
- `Mul left right` — multiplication of two sub-expressions

Export a function `evaluate` that takes such an expression and returns the number it represents.

Then write a program that constructs and evaluates a few expressions.

<details>
<summary>Solution</summary>

`calc.þ`:

```thunky-static
module

  type Expr = Num Number | Add Expr Expr | Mul Expr Expr,

  evaluate : Expr -> Number,
  evaluate = {
    Num n            -> n,
    Add left right   -> add (evaluate left) (evaluate right),
    Mul left right   -> mul (evaluate left) (evaluate right)
  }
```

`main.þ`:

```thunky-static
import calc in

let
  -- (3 + 4) * (2 + 5)
  expr = Mul (Add (Num 3) (Num 4)) (Add (Num 2) (Num 5))
in
  show (calc.evaluate expr)    -- 49
```

The constructors are imported with the type, so the program builds expressions directly, and `show expr` would print it as written: `Mul (Add (Num 3) (Num 4)) (Add (Num 2) (Num 5))`. Representing computation as data — a declared type with one constructor per operation — and then interpreting it is the core of interpreter design, DSLs and serialization. Because `evaluate`'s match must be exhaustive, adding a `Sub` constructor to `Expr` makes `evaluate` fail to compile until it handles subtraction.

</details>
