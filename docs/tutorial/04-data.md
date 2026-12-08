# Chapter 4: Data — Tuples, Lists, Strings and Your Own Types

Thunky has one primitive type, `Number`, and two built-in ways to combine
values: tuples and functions. Everything else — booleans, lists, strings,
optional values, trees — is a type declared in Thunky itself. This chapter covers the shapes every later
chapter relies on.

---

## Tuples

A tuple groups a fixed number of values, of any types, in brackets separated by
**commas**:

```
show [1, "one", [2, 3]]       -- [1, [111; 110; 101], [2, 3]]
```

A tuple has at least two fields. Its type lists its fields' types:
`[1, "one"]` has type `[Number, String]`. A tuple pattern takes one apart:

```
([x, y] -> add x y) [3, 4]    -- 7
```

---

## Lists

A list holds any number of values **of one type**. It is an ordinary declared
type, declared in the builtin module that every program imports implicitly:

```thunky-static
type List a = Empty | List a (List a)
```

Read it as: a list of `a` is either `Empty`, or `List h t` — an element `h`
followed by a list `t`. `Empty` and `List` are its **constructors**: `Empty` is a
value, `List` a function of two arguments. A three-element list is therefore:

```
List 1 (List 2 (List 3 Empty))
```

Writing that by hand would be painful, so list literals are sugar for it: the
elements separated by **semicolons**.

```thunky-static
[a; b; c]   ≡   List a (List b (List c Empty))
[a]         ≡   List a Empty                      -- also written [a;]
[]          ≡   Empty
```

The separator decides between a list and a tuple:

| Expression  | What it is                            |
|-------------|---------------------------------------|
| `[a, b]`    | a 2-element **tuple**                 |
| `[a; b]`    | a 2-element **list**                  |
| `[a]`       | a 1-element **list**                  |
| `[]`        | the empty **list**                    |

All elements of a list must have the same type. A list of numbers and strings
is rejected before the program runs:

```thunky-static
show [1; "one"]
```

```text
prog.th:1:10: type mismatch in list element (the elements before it decide the list's type)
  expected: Number
  found:    String
  (String = List Number)
```

For a group of values of different types, use a tuple.

---

## Pattern matching on lists

Lists are taken apart with their constructors: `Empty` matches the empty list,
and `List h t` a non-empty one, binding its first element and the rest.

```
let length = {
  Empty    -> 0,
  List _ t -> length t > add 1
} in
  [1; 2; 3] > length > show    -- 3
```

`_` matches anything and binds nothing. Note that the *pattern* `List h t`
matches only a non-empty list, even though it reads like the name of the type.

A function on lists must say what it does with every list: a match that forgets
the empty case is a compile-time error, which chapter 5 shows in detail.

```
let firstOr = def -> { Empty -> def, List h _ -> h } in
  show [firstOr 0 [7; 8], firstOr 0 []]       -- [7, 0]
```

---

## Strings are lists of code points

`String` is a name for `List Number`: a string literal like `"hello"` is sugar
for the list of its Unicode code points, `[104; 101; 108; 108; 111]`. Every list
function works on strings.

To print text as characters (not as a list of numbers), use `write` instead of
`show`:

```
write "hello"        -- prints: hello
```

```
show "hello"         -- prints: [104; 101; 108; 108; 111]
```

To obtain the code point of a single character, use `text.char` from the `text`
module:

```
import text in
  text.char "A" > show    -- 65
```

---

## Your own types

A `let` (or a module) can declare a type the same way `List` is declared: its
name, then its constructors separated by `|`, each with the types of its fields.

```
import list in
let
  type Shape = Circle Number | Rect Number Number,
  area = {
    Circle r -> mul 3 (mul r r),
    Rect w h -> mul w h
  }
in
  [Circle 1; Rect 2 3] > map area > show       -- [3; 6]
```

A constructor is a function of its fields (`Rect 2` is a function waiting for a
height), or a plain value when it has none. `show` prints a constructed value as
it would be written: `Rect 2 3`.

Two declared types matter everywhere:

- `type Bool = False | True` — what comparisons return and `if` takes. Like
  `List`, it is declared in the builtin module.
- `type Maybe a = None | Some a` — an optional value: `Some x` when there is
  one, `None` when there is not. It is declared in the `maybe` module.
  `list.head [7; 8]` is `Some 7`, and `list.head []` is `None`.

A type may have parameters, like `Maybe a` and `List a`: `Some 7` is a
`Maybe Number`, `Some "x"` a `Maybe String`.

---

## Comparing values: `eq` vs `equal`

`eq` is arithmetic: it compares two **numbers** and returns a `Bool`. `equal` is
the structural comparison: it walks two values of the same type and returns
`True` only if they are built the same way, with the same numbers at every leaf.
Because a string is a list, `equal` is what you compare text with, and because
list literals are only sugar, `equal` sees straight through them.

```
show [
  equal "cat" "cat",
  equal "cat" "cot",
  equal [1; 2; 3] (List 1 (List 2 (List 3 Empty))),
  eq 3 3
]
```

Output: `[True, False, True, True]`.

`eq "ab" "ab"` is a type error (`eq` takes numbers), and so is
`equal 1 "1"`: both arguments of `equal` must have the same type. Use `eq` on
numbers — it is the cheaper primitive — and `equal` on everything else.

---

## Summary

- A tuple `[a, b, …]` groups a fixed number of values of any types.
- `type List a = Empty | List a (List a)`; `[a; b; c]` is sugar for
  `List a (List b (List c Empty))`, `[a]` a one-element list, `[]` the empty one.
- All elements of a list have one type.
- Lists are matched with `Empty` and `List h t`.
- Strings are lists of Unicode code points (`String` = `List Number`); use
  `write` to print them as text.
- `type` declares your own types; `Bool` and `List` are declared in the builtin
  module, `Maybe` in `maybe`.
- `eq` compares numbers; `equal` compares any two values of one type.

---

## Exercises

### Exercise 4.1 — Mixed data

A program wants to show a name, an age and a list of scores together, and is
written `show ["Ada"; 36; [90; 85]]`. Run it, read the error, and fix it.

<details>
<summary>Solution</summary>

The elements of a list must all have the same type, and the first element
decides it:

```text
prog.th:1:14: type mismatch in list element (the elements before it decide the list's type)
  expected: String
  found:    Number
  (String = List Number)
```

`"Ada"` is a `String`, i.e. a `List Number`, so `36` cannot follow it. The three
values have different types, so they belong in a tuple:

```
show ["Ada", 36, [90; 85]]
```

Output: `[[65; 100; 97], 36, [90; 85]]`. Its type is
`[String, Number, List Number]`.

</details>

---

### Exercise 4.2 — Palindrome check

Write `isPalindrome` that returns `True` if a list reads the same forwards and
backwards.

<details>
<summary>Solution</summary>

```
import list in
let isPalindrome = xs -> equal xs (reverse xs) in
  show [
    isPalindrome [1; 2; 3; 2; 1],
    isPalindrome "abc",
    isPalindrome []
  ]
```

Output: `[True, False, True]`. `isPalindrome` works on lists of any type:
`thunky --dump-types` reports, after the binding's location,
`isPalindrome : List a -> Bool`.

</details>

---
