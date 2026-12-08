# Thunky 2: static type system design

Dec 5, 2026 · @Noé

## Summary

Thunky 2 adds Hindley–Milner inference with let-polymorphism, nominal algebraic types with optional named fields, and structural tuples. Types are erased: the G-machine, laziness, memoization and the v1 surface syntax are kept. Annotations are optional everywhere; a program with none is fully inferred.

Baseline: Thunky 1.5.0 (`Castux/Thunky`, Go compiler, 7.2 k lines in `internal/`, 12 stdlib modules, 2.2 k lines of Thunky).

### What changes from v1

| Area | v1 | v2 |
| --- | --- | --- |
| Checking | dynamic, run-time shape errors | static HM inference; a type error stops compilation; `--dump-types` prints what was inferred |
| Compound data | tuples only; lists are nested pairs | tuples (arity ≥ 2), `List a`, user ADTs |
| `[]` | empty tuple and empty list | empty list (`Empty`) |
| `[x]` | 1-tuple | one-element list (`List x Empty`) |
| List patterns | `[h, t]`, `[]`, `[a; b]`, strings | `List h t` and `Empty` only, nested to any depth |
| Booleans | numbers `0`/`1` | `type Bool = False \| True`, still `0`/`1` at run time |
| Optional values | `[]` / `[x]` | `type Maybe a = None \| Some a` |
| Constructors | none | uppercase, curried, positional, auto-generated |
| Signatures | none | optional `name : Type` entry in a binding list |
| Polymorphism | implicit (dynamic) | every binding generalized ("template by default") |
| `equal`, `string`, `hash`, `show` | accept anything | ordinary polymorphic types, e.g. `equal : a -> a -> Bool` |
| Exhaustiveness | run-time failure only | compile-time error; deliberate failure via the builtin `crash` |
| As-patterns | none | `p as x` |
| Prelude | none; every import explicit | `core`, `list`, `maybe` imported implicitly; list sugar uses the `List`/`Empty` in scope |

### Design rules

- **No new evaluation semantics.** A well-typed v2 program forces exactly what the same v1 program forced. Pattern matching on a tuple or constructor still forces to WHNF, so `seq` emulation and strict folds behave as before.
- **No type classes.** Without dictionaries, generalization never turns a value into a function, so a polymorphic CAF such as `emptyList = []` stays shared and memoized. Haskell's monomorphism restriction has no reason to exist here.
- **No value restriction.** There are no mutable references, so every `let` and module binding is generalized.
- **Inference first.** Annotations are optional everywhere; they pin types the programmer has already seen inferred.
- **No silent change of meaning.** Where v1 syntax changes meaning (`[x]` becomes a list), a v1 program relying on the old meaning fails to type-check.

## Type system

The type language has five forms; everything else is a named type or an alias declared in Thunky.

```
Number              -- the one primitive
[A, B, …]           -- tuple: structural, arity >= 2
A -> B              -- function, right-associative
T A1 … An           -- named type applied: List Number, Maybe a, Heap [k, v]
a, key, elem        -- type variable: any lowercase name
_                   -- hole: filled in by inference (partial annotations)
```

Only `Number` is built in, alongside the two structural type formers, tuples and functions. `Bool` is declared in `core`, `List` and the alias `String` in `list`, `Maybe` in `maybe`; all three modules form an implicit prelude (see Syntax). The compiler still knows `core.Bool` and `list.List` by identity in two places: builtin signatures mention them (`eq : Number -> Number -> Bool`, `stdin : String`), and their run-time representation stays v1's (`0`/`1` for `False`/`True`, the cons cell and empty value for `List`). Literal sugar does not use that identity; it resolves names in scope. Type constructors are checked for arity only; there are no higher kinds, because without type classes nothing would use them.

### Inference

- **Algorithm.** Hindley–Milner with in-place unification on union-find variables and level-based generalization (Rémy, as in OCaml), with an occurs check. Near-linear in practice.
- **Binding groups.** A `let` group and a module are mutually recursive, as now. The checker builds the reference graph of the group, splits it into strongly connected components (Tarjan), infers them in dependency order and generalizes after each. Recursion inside one component is monomorphic.
- **Across modules.** Circular imports stay legal, so components are computed over all module-level bindings of the loaded program at once. The resolver already maps every use to its defining `*Binding`, which is the graph.
- **Annotations cut edges.** An annotated binding enters the environment with its declared scheme before its component is checked. This gives polymorphic recursion for free and lets a module's public signatures be checked independently of their bodies.
- **Annotation meaning.** An annotation on a binding requires the inferred type to be at least as general as the declared one. Its variables are rigid and implicitly quantified over that one annotation. `(e : T)` annotates any expression and is erased.
- **Patterns.** Each case of a lambda types its pattern, binds its variables monomorphically in the body, and unifies its argument and result types with the other cases.

### Generalization is the default ("templates")

Every `let` and module binding is generalized, so all list functions are polymorphic with no annotation. Types are erased and every run-time value is a uniform boxed `Value`, so one compiled body serves every instantiation. C++-style specialization is not needed for correctness; it stays available later as an optimization.

```
let
  map = f -> { Empty -> [], List h t -> List (f h) (map f t) },
  twice = x -> [x, x]
in
  [map twice [1; 2], map twice "ab"]

-- map   : (a -> b) -> List a -> List b
-- twice : a -> [a, a]
-- body  : [List [Number, Number], List [Number, Number]]
```

### Write first, pin types later

Inference already gives the workflow you describe: a program with no annotations is fully typed and fully checked, and annotations are added afterwards to pin what was inferred. Two tools support it:

1. **See what was inferred.** `--dump-types` prints the inferred type of every binding, top-level and local, as signature lines (name : Type) with their source location, ready to copy in as signatures or to correct. Bindings that already have a signature print as declared, so the output also shows what has been pinned.
2. **Partial annotations.** `_` in a type is a hole the checker fills by inference, so a signature can be pinned one part at a time: `parse : String -> Maybe [_, String]`. A hole may be filled with a concrete type; a type variable `a` may not, since it promises polymorphism.

**Annotations never change meaning.** Types are erased and nothing dispatches on them (no type classes, no type-directed defaulting), so an accepted program computes the same result with no, some or all signatures. A signature can only make a binding's type equal to or more specific than the inferred one: it can turn a program that was accepted into one that is rejected, never the reverse, with one exception. Recursion within a binding group is monomorphic, so a function that calls itself at a different type (polymorphic recursion, as on a nested type like `type Nest a = Flat a | Deep (Nest [a, a])`) is accepted only with a signature. What a signature adds is checking against intent: it catches a definition whose inferred type is not the one meant, and reports the mismatch at the definition instead of at a distant use. For every binding to be annotatable, including local helpers that mention their enclosing function's type variables, signature variables must scope over the binding's body; that is the remaining open question, and the recommendation is to scope them.

True gradual typing (a dynamic type `?` that unannotated code defaults to, Siek–Taha style) is not recommended. Under HM, unannotated code is already statically checked, so gradual typing would weaken checking exactly where annotations are missing. It would also need run-time type tags on every value, casts with blame at every boundary, and an inference algorithm that interacts badly with `?`.

### Structural builtins

Plain parametric polymorphism types every builtin; no wildcard or dynamic type is needed, so `*` is not part of the language. `equal : a -> a -> Bool`, `hash : a -> Number`, `string : a -> String`, `seq : a -> b -> b`. Because `equal` shares one variable between its arguments, `equal 1 "1"` is rejected at compile time.

What sets these builtins apart is behaviour, not type. They inspect the erased run-time structure of a value where a parametric function would treat it as opaque, so they break parametricity: by its type alone `string : a -> String` would have to be constant. OCaml's polymorphic comparison makes the same trade. It is sound, because none of them ever returns a value of type `a` it was not given; it only means the "free theorems" do not hold for code that calls them. The checker treats them as ordinary bindings with a scheme, and the documentation marks them as structural.

They work on the erased value exactly as in v1. Constructor values carry a pointer to their constructor's info (name, tag, arity), so they print as `Some 3` or `Rect 2 3`, and `equal` and `hash` take the constructor into account.

### Type equivalence and conversion

Two types of the same shape are interchangeable only when they are literally the same type; otherwise conversion is explicit.

- **Aliases are the same type.** `alias String = List Number` means a `String` is a `List Number`: every list function applies to strings and there is nothing to convert. The same holds for `Table k v`.
- **Tuples are structural.** `[Number, String]` is one type wherever it is written.
- **Declared types are nominal.** After `type UserId = UserId Number` and `type OrderId = OrderId Number`, the two are distinct and neither is a `Number`, although all three have the same shape. Keeping them apart is the reason to declare them.
- **Conversion is an ordinary function.** `{ UserId n -> OrderId n }` re-wraps one value; `map` of it converts a list, at O(n).

Implicit conversion between same-shaped declared types is rejected: it needs structural equivalence or subtyping, which Hindley–Milner inference does not support, and it would undo the separation that declaring the types bought. A Haskell-style `coerce` that re-wraps for free, including inside a list, is not proposed either: it needs a representational-equality check and roles on type parameters, a lot of machinery for a saving the corpus does not need.

### Builtin signatures

| Builtin | Type |
| --- | --- |
| `add` `sub` `mul` `div` `fdiv` `mod` `fmod` `pow` | `Number -> Number -> Number` |
| `sqrt` | `Number -> Number` |
| `eq` `neq` `lt` `lte` `gte` `gt` | `Number -> Number -> Bool` |
| `equal` (structural) | `a -> a -> Bool` |
| `hash` (structural) | `a -> Number` |
| `string` (structural) | `a -> String` |
| `seq` | `a -> b -> b` |
| `eval` `peek` `show` (structural) | `a -> a` |
| `write` | `String -> String` |
| `bwrite` | `List Number -> List Number` |
| `stdin` | `String` |
| `bstdin` | `List Number` |
| `crash` | `String -> a` |

`Bool`, `List` and `String` in these signatures are always `core.Bool` and `list.List`, whatever those names mean where the builtin is called.

### What can still fail at run time

A well-typed program can still stop on: an explicit `crash`, `div`/`mod` by zero, or invalid UTF-8 on `stdin` (since 2.0.0, `div` and `mod` by zero give an infinity or NaN instead). Matches are total, so a failed match is impossible. `equal` and `hash` on functions keep v1's identity semantics.

## Syntax

Declarations are bindings in any `let` or `module` list. List and tuple literals are sugar for building only; patterns take lists apart through the constructors `Empty` and `List` alone. Signatures are covered in the next section; the examples here carry none, which inference allows.

```
import list in
let
  type Shape = Circle Number | Rect Number Number,
  area = {
    Circle r -> mul 3.14159 (mul r r),
    Rect w h -> mul w h
  }
in
  [Circle 1; Rect 2 3; Rect 4 0.5] > map area > sum > show
```

### Prelude

Every program and module implicitly imports `core`, `list` and `maybe`, before its own import clause, so its explicit imports and local declarations shadow prelude names. Each of the three modules skips importing itself. This reverses v1's "no automatic library import" rule: in practice every program imported them anyway, and `Bool`, `List` and `Maybe` are now the vocabulary of every type signature. `math`, `text`, `table` and the rest stay explicit.

### Lexical changes

- **Keywords:** `type`, `alias`, `as` join `let`, `in`, `module`, `import`. `as` is used as an identifier four times today (`zipWith`, `zipWith3`, `unzip` in `list.þ`, and `examples/streams.þ`); those get renamed.
- **Symbols:** `|` between constructors; `_` alone in a type (a hole); `:` for signatures and expression annotations.
- **Identifier classes:** one global lexical rule: an identifier with an initial uppercase letter is a type or a constructor, everywhere; any other identifier is a value, a module or a type variable. The stdlib, examples and tests contain one uppercase identifier in code (`N` in `examples/random-chisquare.þ`).
- **`_`** becomes a true wildcard: it binds nothing and may repeat in one pattern.

### Type declarations

```
type Bool = False | True,                        -- in core
type List a = Empty | List a (List a),           -- in list
alias String = List Number,                      -- in list
type Maybe a = None | Some a,                    -- in maybe
type Tree a = Leaf | Node (Tree a) a (Tree a),
type Json = JNull | JBool Bool | JNumber Number | JString String
          | JArray (List Json) | JObject (List [String, Json]),
alias Table k v = List [k, v],
```

`alias` is a separate keyword because `type Point = Point` would otherwise be ambiguous between a synonym and a one-constructor type. Every variable on the right must be a parameter on the left; recursive aliases are an error.

### Constructors

Each constructor becomes a curried function, or a plain value when it has no fields. Fields stay lazy, exactly like tuple fields today.

```
Circle : Number -> Shape
Rect   : Number -> Number -> Shape
List   : a -> List a -> List a          -- the constructor; List a is also the type
Empty  : List a
Node   : Tree a -> a -> Tree a -> Tree a
Leaf   : Tree a

widths > map (Rect 1)            -- partial application
xs > map (List 0)                -- there is no sugar for prepending
```

A constructor may share its type's name, as `List` does, because types and constructors live in separate namespaces: in a type `List` is the type, in an expression or pattern it is the constructor.

Types and constructors are scoped exactly like value bindings: a module's declarations are importable, available unqualified, and reachable as `module.Name` when two imports clash. Nothing special applies to `List`, `Empty` or `True`: another module may declare its own `Empty`, a later import or a local declaration shadows the prelude's, and `list.Empty` always names the list's. A clash is never silent: using the wrong `Empty` is a type error. The library still avoids reusing prelude names by convention, so `heap` names its empty case `Leaf`.

> **Implementation note.** The implicit prelude was replaced by a single implicit *builtin module*, `core/builtin.þ`, which declares `Bool`, `List` and `String` and holds the builtins' signatures; `core`, `list` and `maybe` are imported explicitly, as in v1. List literals always build `builtin.List`, whatever `List` and `Empty` mean where they are written. See LANGUAGE.md §8.

### Literals

| Expression | Means | Type |
| --- | --- | --- |
| `[]` | `Empty` | `List a` |
| `[a]` | `List a Empty` | `List A` |
| `[a; b; c]` | `List a (List b (List c Empty))` | `List A` |
| `[a, b]`, `[a, b, c]` | a tuple | `[A, B]`, `[A, B, C]` |
| `"ab"` | `[97; 98]` | `String` |

Semicolons build lists, commas build tuples, and tuples have at least two fields, so `[a]` is free to mean the one-element list. A trailing `;` is accepted, so v1's `[a;]` keeps its meaning. `[x]` changes meaning from a 1-tuple to a list, but a v1 program that used it as a 1-tuple (a `maybe`, say) fails to type-check rather than misbehaving.

The sugar is purely textual: `[a; b]` means exactly `List a (List b Empty)` as if written at that spot, with `List` and `Empty` resolved in the scope there, and `"ab"` means `[97; 98]`. Normally that is the prelude's list. A module that declares or imports another `List`/`Empty` pair (two-field and nullary constructors) gets literals of that type instead; one with no such pair in scope cannot use the sugar, and a program that never uses it never needs the names. Builtins are the one fixed point: `stdin`, `write` and `string` always speak `list.List`, so feeding `stdin` to a home-made list type is a type error, not a surprise.

When the names resolve to `list.List`, the run-time representation is v1's: `List` is the existing 2-field cons cell and `Empty` the existing empty value, and string literals stay prebuilt constants, so `write`, `stdin` and the machine's list paths are untouched.

### Patterns

Patterns are still parsed as expressions and then validated, so constructor patterns fall out of the existing parser: `List h t` is an application whose head is a constructor and whose arguments are patterns, its argument count checked against the arity.

| Pattern | Matches | Type |
| --- | --- | --- |
| `x` | anything, binds `x`, forces nothing | `a` |
| `_` | anything, binds nothing | `a` |
| `42` | that number | `Number` |
| `[p1, …, pn]`, n ≥ 2 | a tuple | `[A1, …, An]` |
| `C p1 … pn` | constructor `C`, every field | the declared type |
| `Empty`, `List p q` | the empty list, a non-empty list | `List a` |
| `p as x` | what `p` matches, also binding the whole value to `x` | type of `p` |

List literals (`[]`, `[a; b]`) and string literals are not patterns. The stdlib and examples hold 7 list-literal patterns, which become nested `List` patterns, and no string-literal patterns.

> **Implementation note.** Reversed after 2.0 development: list and string literal patterns are back, as sugar for the builtin `List`/`Empty` with number-literal elements. Since commas always build tuples, `[p; q]` is unambiguous; the parser rewrites them into constructor patterns, so nothing after it changes. Note that the pattern `List h t` matches only a non-empty list, even though it reads like the type's name.

```
last = {
  List x Empty -> x,
  List _ t     -> last t,
  Empty        -> crash "last: empty list"
},

lastSafe = {
  Empty          -> None,
  List _ _ as l  -> Some (last l)       -- no need to rebuild the cell
}
```

`as` binds loosest, so `List h t as l` names the whole list; inside a constructor argument it needs parentheses, `Some (List h t as l)`. Nested constructor patterns need parentheses too: `Some (Some x)`. Booleans match by name, `{ True -> …, False -> … }`, which v1 could not offer because a lowercase name in a pattern binds.

### Nested patterns

Patterns nest to any depth: constructor arguments and tuple fields are themselves patterns, as in v1. Cases that v1 wrote as nested lambdas flatten into one match, usually by matching a tuple of the values involved. `heap.merge` today nests one brace lambda inside another and rebuilds the node it just took apart:

```
merge = cmp -> {
  [] -> h2 -> h2,
  [rank1, value1, left1, right1] -> {
    [] -> [rank1, value1, left1, right1],
    [rank2, value2, left2, right2] ->
      if (cmp value1 value2)
        (makeNode value1 left1 (merge cmp right1 [rank2, value2, left2, right2]))
        (makeNode value2 left2 (merge cmp [rank1, value1, left1, right1] right2))
  }
}
```

In v2 it is one flat match:

```
merge = cmp -> h1 -> h2 -> [h1, h2] > {
  [Leaf, h] -> h,
  [h, Leaf] -> h,
  [Node _ x1 l1 r1 as a, Node _ x2 l2 r2 as b] ->
    if (cmp x1 x2)
      (makeNode x1 l1 (merge cmp r1 b))
      (makeNode x2 l2 (merge cmp a r2))
}
```

Sub-patterns are tried left to right and cases top to bottom, so the flat form forces exactly what the nested form forced, in the same order: `h2` is forced only once `h1` is known not to be `Leaf`. Deeper shapes work the same way, for instance `List x (List y rest)` for the first two elements of a list, or `[Some a, Some b]` for two present values. The exhaustiveness check works on the whole pattern matrix, so it understands flattened matches as well as nested ones.

Matching a tuple built on the spot, as `[h1, h2] > { … }` does, allocates a tuple that is immediately taken apart. Lowering can recognise a tuple literal in scrutinee position and match its components directly; that belongs with the decision-tree work after 2.0.

### Exhaustiveness

Every match must be total. A lambda that does not cover its argument type, or that has an unreachable case, is a compile error, found with Maranget's algorithm over the whole pattern matrix. There are no partial lambdas.

A deliberate failure is written as a case whose body calls the builtin `crash : String -> a`, as in `last` above. Because `crash` returns any type, it fits wherever the missing case's result would go, and like everything else it runs only if that case is reached and forced. It stops the program with the message, the source position and the reduction trace that run-time errors already print.

Each deliberately partial stdlib function (`head`, `tail`, `last`, `init`, `nth`, `maximum`, `minimum`, `heap.top`, `heap.pop`, `maybe.value`, …) gains one `crash` case. A match on numbers always needs a catch-all case, since the number domain is infinite.

> **Implementation note.** Reversed after 2.0-rc3: `crash` is gone, replaced by **partial lambdas**. `{! p1 -> e1, … }` may leave values unhandled (and must leave one); an unhandled value stops the program with `name: unhandled case: value`, naming the innermost binding and locating the lambda's patterns. A binding is partial when it contains a partial lambda or mentions a partial binding. The library has three: `list.head!`, `maybe.value!` and `result.value!`; the other `!` accessors are compositions with them. See LANGUAGE.md §7.

### Grammar delta

```
Module      := Import? 'module' DeclList
DeclList    := Decl ( ',' Decl )*
Decl        := Binding | Signature | TypeDecl | AliasDecl
Binding     := Name '=' Expr
Signature   := Name ':' Type
Let         := 'let' DeclList 'in' Expr

TypeDecl    := 'type' ConName TyVar* '=' Ctor ( '|' Ctor )*
Ctor        := ConName TypeAtom*
AliasDecl   := 'alias' ConName TyVar* '=' Type

Type        := TypeApp ( '->' Type )?
TypeApp     := TypeName TypeAtom* | TypeAtom
TypeAtom    := TypeName | TyVar | '_' | '(' Type ')'
             | '[' Type ( ',' Type )+ ']'
TypeName    := ConName | Name '.' ConName

AtomicExpr  += ConRef | '(' Expr ':' Type ')'
ConRef      := ConName | Name '.' ConName
List        := '[' ']' | '[' Expr ( ';' Expr )* ';'? ']'
Tuple       := '[' Expr ( ',' Expr )+ ']'

-- accepted on the left of '->', after parsing as an expression:
Pattern     := ConRef PatAtom* ( 'as' Name )? | PatAtom ( 'as' Name )?
PatAtom     := Name | '_' | Number | ConRef | '(' Pattern ')'
             | '[' Pattern ( ',' Pattern )+ ']'

-- ConName = identifier with an uppercase initial; Name, TyVar = any other identifier
```

`module.name` is a value and `module.Upper` a constructor or type. Separator alone decides list against tuple: any comma makes a tuple, otherwise it is a list.

## Annotations

A signature is its own entry in a binding list, `name : Type`, placed anywhere in the same `let` or `module` list as the binding it describes. A signature without a binding, or two signatures for one name, is an error.

```
module

  map : (a -> b) -> List a -> List b,
  map = f -> { Empty -> [], List h t -> List (f h) (map f t) },

  length : List a -> Number,
  length = { Empty -> 0, List _ t -> succ (length t) },

  parse : String -> Maybe [_, String],      -- partial: _ is inferred
  parse = …
```

The same form works in `let`, so local helpers can be annotated too. `(e : T)` annotates any expression in place.

Named record fields are dropped for 2.0. Constructors are positional only; a getter is an ordinary one-line function, `age = { Person _ a -> a }`, and `as` patterns cover the cases where the whole value is needed alongside its parts. Field names can be added later without breaking anything, since no syntax is reserved for them.

## Standard library impact

Most of the library types as written once list patterns move from `[h, t]` / `[]` to `List h t` / `Empty`, and each deliberately partial function gains a `crash` case. The real work is in the modules that encode sums as tagged or variable-arity tuples, and in four functions whose behaviour depends on the run-time shape of their argument. Every public binding gets a signature; the interface tables in `LANGUAGE.md` gain a Type column generated from `--dump-types`.

| Module | Lines | Change |
| --- | --- | --- |
| `core` | 63 | declares `Bool`; `true`/`false` removed, code uses `True`/`False`; `if : Bool -> a -> a -> a` matches on them; part of the prelude |
| `maybe` | 65 | `type Maybe a = None \| Some a`. `andThen` loses its "any other value" mode (now `(a -> Maybe b) -> Maybe a -> Maybe b`); `isMaybe` is removed |
| `math` | 85 | predicates return `Bool`; otherwise unchanged |
| `list` | 508 | declares `List` and `alias String`; part of the prelude; list patterns become `Empty`/`List`; `isList` removed; predicates (`isEmpty`, `contains`, `anyMatch`, …) return `Bool` |
| `comb` | 45 | cons patterns only |
| `table` | 52 | `alias Table k v = List [k, v]`; unchanged otherwise |
| `heap` | 83 | `type Heap a = Leaf \| Node Number a (Heap a) (Heap a)` replaces `[rank, value, left, right]` / `[]`; the empty case cannot be `Empty`, which the built-in list owns |
| `hashmap` | 126 | `type HashMap k v = Tip \| Bin Number k v (HashMap k v) (HashMap k v)` replaces 5-tuples |
| `bit` | 89 | predicates return `Bool` |
| `big` | 535 | `type BigInt = BigInt Number (List Number)` (sign, limbs) and `type BigFloat = BigFloat BigInt Number Number` (mantissa, exponent, precision) replace the tuples |
| `json` | 285 | the `Json` ADT above replaces `["tag", payload]`; `path` takes `List Step` with `type Step = Key String \| Index Number` (today it tests `isList step`) |
| `text` | 301 | `format`, `render`, `writeList`, `writeTable` redesigned (below) |

The four shape-dependent functions:

- **`text.format`** takes `["Ada"; 449; 461]`, a heterogeneous list. v2: `format : String -> List String -> String`; `%v` is dropped and the caller writes `string 449`.
- **`text.render`** returns a string unchanged and renders a number, chosen by matching the run-time shape. It splits into `string` for values and identity for text.
- **`text.writeList`** and **`text.writeTable`** inherit `render`. v2: `List String` and `List (List String)`; numeric columns are still right-aligned when every cell parses as a number.

Examples and documentation snippets that build heterogeneous lists, such as `show [table.get "x" t; table.getOr 0 "z" t]` in §14, become tuples. `etc/check-docs.py` and `web/check-examples.mjs` already run every snippet, so they find these mechanically.

## Compiler plan

One new stage, a new package `internal/types`, sits between resolution and lowering. It reads the pure AST plus the resolver's facts and writes nothing back, keeping the existing rule that each pass has one input and one output. Lowering then needs only the constructor table it produces; the backend gains one value kind and two instructions.

&#91;embedded content: v2 pipeline · 6 stages, 1 new\]

Only the type checker is new; every other stage is extended in place, and nothing after it sees a type.

### Changes by package

| Package / file | Change |
| --- | --- |
| `syntax/lexer.go` | keywords `type`, `alias`, `as`; symbols `:`, `\|`, and `_` in types; identifiers with an uppercase initial as their own token class |
| `syntax/ast.go` | `TypeDecl`, `AliasDecl`, `Ctor`, `Signature`; type expressions (`TName`, `TVar`, `TApp`, `TFun`, `TTuple`, `TWild`, `THole`); `ConRef`, `Annot`; patterns `ConPattern`, `Wildcard`, `AsPattern`; list and string literal patterns removed |
| `syntax/parser.go` | the grammar delta; validating constructor applications and `as` as patterns; `[e]` as a one-element list |
| `syntax/resolve.go` | a separate type namespace; types and constructors scoped and qualified like value bindings; the implicit prelude import of `core`, `list`, `maybe`; list and string literals desugared against the `List`/`Empty` in scope; pairing each signature with its binding; type-variable scope per signature; built-in `Number` only, with `core.Bool` and `list.List` known by identity for builtin signatures and representation |
| `types/` (new) | type representation (union-find variables with levels, constructors, functions, tuples); schemes; unification with occurs check; inference over AST + `Resolution`; SCCs across modules; generalization; signature subsumption with rigid variables and holes; pattern typing; exhaustiveness and redundancy as errors (Maranget, *Warnings for pattern matching*, 2007); builtin environment; type printer; diagnostics through `source.Log`. Estimated 1.5–2.5 k lines of Go |
| `core/core.go` | `Con{Info, Fields}` expression and `PatternCon{Info, Fields}`; Core's `Cons` and `Tuple` nodes unchanged; `True`/`False` lower to `Num 1`/`Num 0` and their patterns to `PatternConst`; `Empty`/`List` patterns lower to the existing empty and arity-2 shapes |
| `core/lower.go` | saturated constructor → `Con` with lazy fields, as `Cons` is today; bare or partial constructor → a known-arity constructor function; `as` binds the scrutinee slot; signatures, annotations and declarations erased |
| `value/` | heap kind `Con{Info *ConInfo, Fields []Value}`; `show`/`string` print by constructor name; `equal` compares tag then fields; `hash` mixes in the tag; full normal form walks fields; `crash` builtin |
| `backend/` | `PACK tag n` and `MATCH_CON tag n`; constructor functions reuse the builtins' partial-application path; bytecode dump support |
| `main.go` | the type-check stage; `--dump-types` beside the other stage dumps; exit code `1` on a type error |
| `pointfree/` | parser changes only; its rewrites preserve types, and its engine-checked tests must keep passing |
| `web/`, `etc/` | highlighting for the new keywords and uppercase names in CodeMirror, Zed, micro and nano; the playground already shows stderr diagnostics |

Runtime representation is the least disruptive choice throughout: lists keep the cons cell and empty value, Bool keeps `0`/`1`, so the prims, `stdin`, `write` and the machine's hot paths are untouched. Only user ADTs introduce a new value kind.

### Milestones

Each milestone leaves `tests/run.sh` and `examples/core_tests.þ` green.

1. **Design settled.** Only type-variable scoping in signatures is left, and it can wait until signatures are checked in step 4.
2. **Branch.** Tag 1.5.0 and keep a `v1` maintenance branch; v2 develops on `main`.
3. **Front end, dynamic ADTs.** Lexer, parser, AST and resolver accept all new syntax; types and signatures are parsed and ignored. Constructors, nested constructor patterns and `as` work at run time. Golden tests for ADT behaviour.
4. **Checker.** HM over numbers, functions, tuples, lists and ADTs, with SCCs, generalization, signatures, holes and builtin signatures, plus `--dump-types`. While the stdlib is being ported, its errors are reported without stopping the run behind an internal development switch, removed before release. Running it over the stdlib and examples produces the porting inventory.
5. **The breaking switch.** `[x]` is a list, list patterns only through `Empty`/`List`, `Bool` an ADT. Port modules in dependency order: `core`, `maybe`, `math`, `list`, `comb`, `table`, `bit`, `heap`, `hashmap`, `text`, `big`, `json`, flattening nested lambdas where a tuple match reads better; then examples and documentation snippets. Signatures on every public binding.
6. **Exhaustiveness and redundancy** as compile errors, with `crash` cases added where functions are deliberately partial.
7. **Enforcement and release.** Type errors always stop compilation; the development switch is removed. `LANGUAGE.md` (§1 principles, §5 grammar, §6 rewritten, new sections for type declarations and signatures, §11 lists, §14 type columns), a new implementation chapter "3b. Type checking", tutorial chapters 04–06, `CLAUDE.md`, `CHANGELOG.md`. Release 2.0.0.
8. **After 2.0 (optional).** Decision trees for matches, direct matching of tuple-literal scrutinees, specialized known-arity calls. Removal of the prims' operand checks, which well-typed programs can no longer trigger. Tracked in implementation/IMPROVEMENTS.md §11.

### Tests

- `tests/cases/types/` — inference goldens through `--dump-types`, error goldens with `.exit` = 1, exhaustiveness and redundancy goldens,
- Every existing case ported; cases that tested run-time shape errors become compile-error goldens.
- A property check in Go: every program the checker accepts in `tests/` and `examples/` runs without a prim operand-type error.

### Main risk: error messages

Curried application and pipes make unification errors land far from their cause. Mitigations: tag each constraint with its origin (argument *n* of this application, this pipe stage, this case's result), report expected against actual at the application, and print the binding's type as inferred so far. A golden test per common mistake (wrong argument order, missing argument, tuple for list) keeps them honest.

## Open questions

Settled: lists are matched only through `Empty and List`; `[]`, `[a]`, `;` and `,` are building sugar with tuples of at least two fields; patterns nest freely; as-patterns are `p as x`; signatures are separate `name : Type` entries in a binding list; named record fields are left out of 2.0; every match is total, with the builtin `crash : String -> a` and no partial lambdas; an uppercase initial marks types and constructors everywhere; builtins are typed with ordinary polymorphism and no `*`; `String` is an alias of `List Number`; `Maybe` stays in its module; conversion between declared types is explicit; single-field wrappers such as UserId are boxed like any constructor, so matching them forces; no compatibility aliases, and `true`/`false` leave the library; there is no draft mode, so a type error always stops compilation, and --dump-types prints inferred types to copy or correct. Only type-variable scoping, below, is still open.

Also undecided: whether type variables in a signature scope over the binding's body, needed only to annotate local helpers inside polymorphic functions.

**Changed in the implementation:** `True` and `False` are constructors at run time too (shared values of a `Con` kind), not `0`/`1`, so `show` prints them by name.

**Resolved in the implementation:** they do, as recommended. A signature's type variables scope over its binding's body; within it, a nested signature or annotation that names `a` means the enclosing `a`, and only names not in scope are quantified over the inner signature (see LANGUAGE.md §5 and implementation note 3b).
