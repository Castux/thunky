# Open questions

Design decisions not yet taken, with the options considered. Each entry says
why it matters now and what has been ruled out.

---

## Private module bindings and abstract types

Every binding, type and constructor of a module is public today. Two things
are wanted:

- **Private bindings.** Around sixty internal bindings are exported, most of
  them `bigint`'s limb arithmetic (`magAdd`, `normalize`, `base`, …) and
  `json`'s parser helpers (`parseValue`, `parseEscape`, …). Under overloading
  by type (LANGUAGE.md §3) this matters more than it did under shadowing: every
  exported name of an imported module joins the overload set of any same-named
  function in another import, and shows up in "ambiguous" and "no candidate
  fits" messages. STDLIB.md lists the public interface and calls everything else
  an implementation detail, but nothing enforces it.
- **Abstract types.** `Heap`, `HashMap`, `Set`, `Table`, `BigInt` and
  `BigFloat` should export their type without its constructors, so that a
  program cannot match on the representation and the representation can change.
  Data types (`Maybe`, `Result`, `Json`, `Ordering`) keep exporting theirs: the
  constructors are their interface.

Ruled out: a naming rule (a name starting with `_` is private).

Options:

- **An export list in the module header.**

  ```thunky-static
  module (Heap, empty, insert, pop, top, fromList, toList)
  ```

  A type named alone is exported without its constructors (abstract); `Json(..)`
  exports them too. Everything not listed is private. One place to read a
  module's interface, which the reference tables could be checked against; a
  forgotten entry is a "no definition" error in an importer, never a silent
  leak. Cost: the list repeats names the signatures already declare. `module`
  with no list could keep today's meaning (everything public), so small modules
  stay terse.

- **A `private` keyword** on declarations (`private magAdd = …`), and
  `abstract type Heap a = …` to export a type without its constructors. Local to
  each declaration, no repetition; two new keywords, and the interface is spread
  over the file.

- **Signatures as the export list**: a module binding with a signature is
  public, one without is private. No new syntax, but signatures become
  load-bearing, and constructors cannot be hidden.

Whatever is chosen, the resolver is where it lands: a module's private names
are visible inside it and absent from its importers' flat layer, and qualified
access (`bigint.magAdd`) is refused for them.
