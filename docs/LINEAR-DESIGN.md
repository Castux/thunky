# Linear algebra modules: proposal

Dec 7, 2026 · first version implemented (see "Decisions" at the end); the
interfaces as shipped are in STDLIB.md, which is the reference

## Summary

Add vectors and matrices to the standard library as **six small modules** that
reuse the same operation names, resolved by type (LANGUAGE.md §8):

| Module | Type | Representation |
| --- | --- | --- |
| `vec2`, `vec3` | `Vec2`, `Vec3` | `alias Vec2 = [Number, Number]`, `alias Vec3 = [Number, Number, Number]` |
| `mat2`, `mat3` | `Mat2`, `Mat3` | tuples of rows: `alias Mat2 = [Vec2, Vec2]`, `alias Mat3 = [Vec3, Vec3, Vec3]` |
| `vector` | `Vector` | `alias Vector = List Number` |
| `matrix` | `Matrix` | `alias Matrix = List (List Number)`, a list of rows |

Fixed sizes get closed forms (determinant, inverse, Cramer's rule, the cross
product). The list modules get elimination, decompositions, and solvers. The
sparse keyed-unknowns solver in `aoc2026/linear.þ` becomes a seventh module,
`linsys`, kept separate because it solves a different problem.

Decisions to take are collected at the end.

---

## 1. Starting point: `aoc2026/linear.þ`

It is a sparse, incremental Gauss–Jordan elimination with:

- **Keyed unknowns.** An equation is a `HashMap k Number` of coefficients, so
  unknowns are named (`"SHOVEL"`), not indexed. No matrix is ever built.
- **Several right-hand sides** sharing one coefficient row (`List Number`, one
  per axis). Day 7 solves x and y in one pass.
- **Rank and an inconsistency count**, and `values`, which returns only the
  unknowns the system pins down. Under-determined systems are not an error.
- **Back-substitution memoized by laziness** (`reduced` reads the map it is
  building).

This shape suits AoC input well: equations arrive one per line, between named
entities, with an unknown number of unknowns. A dense `matrix.solve` does not
replace it. It is worth keeping as its own module, with these fixes:

1. **Pivot choice.** The pivot is whichever key `hashmap.toList` lists first,
   which gives no partial pivoting. Small-integer systems are fine. An
   ill-conditioned one, or one with a tiny leading coefficient, loses digits.
   Choosing the coefficient with the largest `abs` in the row costs one
   `maximumBy` per equation.
2. **Absolute tolerance.** `epsilon = 1e-9` is the wrong scale once
   coefficients or right-hand sides reach 1e6–1e12, which they do in AoC. It
   should be relative to the largest magnitude in the row being reduced.
3. **Float results for integer problems.** `values` can return `2.9999999999`.
   Callers round by hand. See §6 for exact alternatives.
4. **Exported helpers.** `epsilon`, `isZero`, `scale`, `reduce` and `subScaled`
   are public, so they join the overload set of every same-named function in an
   importer. `isZero` and `scale` would meet `bigint.isZero` and
   `vector.scale`, at different types, so there is no ambiguity, but they still
   clutter error messages. This is the open question on private bindings.

---

## 2. Constraints from the language

These decide the module layout more than the mathematics does.

- **Overloading only happens across modules.** A unit's own declarations
  shadow imports, and one module cannot define `add` twice. Reusing `add`,
  `scale` and `mul` for each shape therefore needs one module per shape.
  (Verified: with `vec2` and `vec3` imported, `foldlStrict add [0, 0] ps`,
  `[1, 2, 3] > add [1, 1, 1]` and `add 1 2` each resolve to the right `add`.)
- **The cost is ambiguity in generic helpers.** With `vec2, vec3` imported, a
  binding `double = x -> add x x` that nothing pins down is a compile error:
  "3 candidates fit". The fix is a signature or a qualified name. `bigint` has
  the same cost today.
- **Aliases are transparent.** `Vector` is `List Number`, which is also
  `String`. A `vector` function with the same name *and* a compatible type as a
  `list` function makes every use ambiguous. So `vector` must not define
  `length`, `sum`, `size`, `map`, `zipWith`, `reverse`, `replicate`,
  `maximum`/`minimum`, and `matrix` must not define `transpose`, which
  `list.transpose : List (List a) -> …` already covers. Hence `norm`, `dim`,
  `rows`, `cols` below. A harmless side effect is that `add "ab" "cd"`
  type-checks as vector addition.
- **No type classes** means no code generic over sizes or over the scalar
  field without passing a dictionary explicitly (§6).
- **No arrays.** `nth` is O(n). Algorithms have to be expressed as recursion
  over rows and zips over columns, never as indexed loops. Elimination fits
  this well; in-place pivoting tricks do not.
- **No trigonometry.** The builtins have `sqrt` and `pow` but no `sin`/`cos`.
  Rotation by an angle cannot be built in Thunky. Only quarter turns, or a
  rotation given by its cosine and sine, can.
- **Division by zero is silent for floats.** `fdiv 0 1` is `+Inf` (only `div`
  and `mod` stop the program). Singularity therefore has to be detected
  explicitly, with a tolerance, and reported as `None`.
- **Laziness.** Tuple and list fields are lazy. A vector accumulated in a fold,
  or a matrix row after k elimination steps, becomes a chain of k thunks per
  entry. Every operation that returns numbers should return them forced: `eval`
  on small tuples, and `eval` per row in elimination. This is the same issue
  `foldlStrict` solves for scalars.

---

## 3. Representation

### Fixed sizes: tuple aliases (recommended)

`alias Vec2 = [Number, Number]`. The alternative is a nominal
`type Vec2 = V2 Number Number`.

| | alias tuple | nominal type |
| --- | --- | --- |
| Interop | is the coordinate pair programs already parse (`aoc07`'s `Coords`) | needs wrapping and unwrapping at every boundary |
| Patterns | `[x, y]` | `V2 x y` |
| `hashmap`/`set` keys, `show` | work as now, print `[1, 2]` | work, print `V2 1 2` |
| Type safety | a `[Number, Number]` that is not a vector (a range, a `divMod` result) is accepted | distinct from other pairs |
| Overloading | collides with any other module exporting the same name on `[Number, Number]` | no collisions |

The interop argument decides it. Grid coordinates are the main use, and they
are tuples everywhere already.

`Mat2 = [Vec2, Vec2]` is a pair of rows, so `[[a, b], [c, d]]` reads as the
matrix it is. A segment given as a pair of points has the same type, so
`add seg1 seg2` resolves to `mat2.add`, which is also the right answer.

### General sizes: list aliases (recommended)

`alias Vector = List Number`, `alias Matrix = List (List Number)`, row-major.
The alternative is `type Matrix = Matrix Number Number (List (List Number))`
(rows, columns, data).

- **Alias:** parsed input (`lines > map (words > map toNumber!)`) is already a
  matrix. `list` functions (`map`, `transpose`, `nth`, `zipWith`) apply with no
  conversion. Shapes are unchecked: a ragged or mismatched input is not
  detected (see decision 4).
- **Nominal:** O(1) dimensions, a validated constructor
  (`fromRows : List (List Number) -> Maybe Matrix`), and a representation that
  could later change (to a flat list, or a sparse one) once abstract types
  exist. Wrapping costs at every boundary, and none of the `list` functions
  apply directly.

---

## 4. Interfaces

Conventions follow STDLIB.md. Data last, operand first: `sub k v` is `v − k`.
`mul a b` is `a·b`, so `m > mul a` is `a·m`, and
`v > mulVec a > mulVec b` is `b·a·v`, which reads as "apply a, then b". `pow e m`
puts the exponent first, like `bigint.pow`. Failure that depends on the data
(a singular matrix, a zero vector) returns `Maybe`. All results are forced.

### `vec2`, `vec3`

| Name | Type (`V` = `Vec2` or `Vec3`) | Description |
| --- | --- | --- |
| `zero` | `V` | origin |
| `add a b`, `sub k v`, `negate v` | `V -> V -> V`, …, `V -> V` | componentwise |
| `scale k v` | `Number -> V -> V` | `k·v` |
| `dot a b` | `V -> V -> Number` | inner product |
| `cross a b` | `Vec2 -> Vec2 -> Number`; `Vec3 -> Vec3 -> Vec3` | 2D: `a.x·b.y − a.y·b.x` (orientation, shoelace); 3D: cross product |
| `normSq v`, `norm v`, `distance a b` | `V -> Number`, … | Euclidean |
| `manhattan a b`, `chebyshev a b` | `V -> V -> Number` | L1 and L∞ distances, for grids |
| `normalize v` | `V -> Maybe V` | `None` for the zero vector |
| `lerp t a b` | `Number -> V -> V -> V` | `a + t·(b − a)` |
| `perp v` | `Vec2 -> Vec2` | quarter turn counter-clockwise, `[x, y] → [−y, x]` |
| `fromList l` | `List Number -> Maybe V` | from a parsed list of the right length |

### `mat2`, `mat3`

| Name | Type (`M` = `Mat2` or `Mat3`) | Description |
| --- | --- | --- |
| `identity`, `zero` | `M` | |
| `fromCols a b [c]` | `V -> V -> M` | built from column vectors |
| `transpose m` | `M -> M` | tuple type, so no clash with `list.transpose` |
| `add`, `sub`, `negate`, `scale` | as for vectors | |
| `mul a b` | `M -> M -> M` | `a·b` |
| `mulVec m v` | `M -> V -> V` | `m·v` |
| `pow e m` | `Number -> M -> M` | by squaring, `e ≥ 0`: linear recurrences in O(log e) |
| `det m`, `trace m` | `M -> Number` | closed form |
| `inverse m` | `M -> Maybe M` | adjugate over determinant, `None` when singular |
| `solve m v` | `M -> V -> Maybe V` | Cramer's rule |
| `rotations` | `List Mat3` (`mat3` only) | the 24 proper rotations of the cube: integer matrices, for "scanner orientation" puzzles |

### `vector`

| Name | Type | Description |
| --- | --- | --- |
| `zeros n`, `basis n i` | `Number -> Vector`, `Number -> Number -> Vector` | zero vector, `i`-th unit vector |
| `dim v` | `Vector -> Number` | `list.length` under a name that does not clash |
| `add`, `sub`, `negate`, `scale`, `dot` | as above, on `Vector` | |
| `normSq`, `norm`, `distance`, `manhattan`, `normalize` | as above | |
| `outer u v` | `Vector -> Vector -> Matrix` | `u·vᵀ` |

### `matrix`

Shape and arithmetic:

| Name | Type | Description |
| --- | --- | --- |
| `identity n`, `zeros r c`, `diagonal v` | `… -> Matrix` | |
| `rows m`, `cols m`, `isSquare m` | `Matrix -> Number`, … `Bool` | |
| `col j m`, `diag m` | `Number -> Matrix -> Vector`, `Matrix -> Vector` | rows are `list.nth`; columns come from `list.transpose` |
| `add`, `sub`, `negate`, `scale` | on `Matrix` | |
| `mul a b`, `mulVec m v` | `Matrix -> Matrix -> Matrix`, `Matrix -> Vector -> Vector` | `b` transposed once and shared |
| `pow e m`, `trace m` | | |

Elimination and solving (floats, partial pivoting, relative tolerance):

| Name | Type | Description |
| --- | --- | --- |
| `rref m` | `Matrix -> Matrix` | reduced row echelon form |
| `rank m` | `Matrix -> Number` | |
| `det m` | `Matrix -> Number` | from LU: sign × product of the pivots |
| `inverse m` | `Matrix -> Maybe Matrix` | Gauss–Jordan on `[A | I]` |
| `solve a b` | `Matrix -> Vector -> Maybe Vector` | square, non-singular |
| `solveMany a bs` | `Matrix -> List Vector -> Maybe (List Vector)` | one elimination for many right-hand sides (day 7's x and y) |
| `solveGeneral a b` | `Matrix -> Vector -> Maybe [Vector, List Vector]` | any shape: a particular solution and a basis of the null space; `None` if inconsistent |
| `nullSpace m` | `Matrix -> List Vector` | |
| `leastSquares a b` | `Matrix -> Vector -> Maybe Vector` | via QR; `None` if `a` is rank-deficient |
| `rrefWith tol`, `rankWith tol`, `nullSpaceWith tol` | `Number -> …` | explicit tolerance |

Decompositions:

| Name | Type | Description |
| --- | --- | --- |
| `lu m` | `Matrix -> Maybe LU` | `type LU = LU (List Number) Matrix Matrix Number`: permutation, unit-lower L, upper U, sign |
| `luSolve f b`, `luDet f` | `LU -> Vector -> Vector`, `LU -> Number` | factor once, solve many times |
| `qr m` | `Matrix -> [Matrix, Matrix]` | `Q` (orthonormal columns), `R` (upper) |
| `cholesky m` | `Matrix -> Maybe Matrix` | lower `L`, `L·Lᵀ = m`; `None` unless symmetric positive definite |
| `eigenSym m` | `Matrix -> [Vector, Matrix]` | symmetric only: eigenvalues and eigenvectors as columns (Jacobi) |

The `LU` solver is `luSolve`, not `solve`: in the same module it cannot share a
name with `solve : Matrix -> …`.

General (non-symmetric) eigenvalues are out of scope. They need complex numbers,
which have no type, and the shifted QR algorithm, which is a large amount of
code for no identified use.

### `linsys` (from `aoc2026/linear.þ`)

The current interface is kept (`Equation k`, `System k`, `solve`, `rank`,
`inconsistencies`, `reduced`, `values`), with the fixes from §1. Its `solve`
does not clash with `matrix.solve`: the types differ. If wanted, add
`fromMatrix : Matrix -> Vector -> List (Equation Number)` so the two
representations meet.

---

## 5. Implementation notes

- **Elimination on lists.** Recurse on (remaining rows, remaining columns):
  1. Pick the row whose first entry has the largest `abs` (partial pivoting).
  2. If that entry is within tolerance, the column has no pivot: drop the
     column and recurse with the same rows.
  3. Otherwise move the row to the front, scale it, and subtract it from the
     other rows.
  4. Recurse on the tail.

  This does no indexing and O(n³) cell operations, and gives `rref`, `rank`,
  `det`, `inverse` and `solve*` as thin wrappers.
  `inverse` and `solveMany` append the right-hand sides as extra columns that
  are never chosen as pivots.
- **Strictness.** `eval` each row a step produces. Without it, the n² entries
  each become a thunk chain of depth up to n: O(n³) live memory, and deep
  recursion when finally forced.
- **Tolerance.** Use `max(rows, cols) · 2⁻⁵² · max|aᵢⱼ|`, the usual rank
  tolerance, computed once per call. The `…With tol` variants override it.
- **QR.** Use modified Gram–Schmidt over the columns (`list.transpose` once).
  It is list-friendly and accurate enough for least squares on small systems.
  Householder only if a use needs better orthogonality.
- **Jacobi** (for `eigenSym`) needs only `sqrt`, so the missing trigonometry
  does not block it.
- **Fixed sizes** are written out by hand: no lists, no recursion. `mat3.det`
  is a cofactor expansion, and `inverse` is the adjugate over `det` with an
  exact `eq 0` test. Entries are often integers here, so a relative tolerance
  would wrongly reject small but non-singular matrices.
- **Performance** of the list representation is unmeasured. Before committing
  to it, time `rref` on random 50×50 and 200×200 matrices. AoC sizes are
  typically under 20.

---

## 6. Beyond floats

AoC systems usually have integer coefficients and integer answers, and floats
can give `2.9999999999` for them. Three levels:

1. **Integer-exact routines (recommended now).** Bareiss fraction-free
   elimination keeps every intermediate value an integer, a minor of the input.
   It is exact while those values stay below 2⁵³:
   - `matrix.detInt : Matrix -> Number`
   - `matrix.solveInt : Matrix -> Vector -> Maybe [Vector, Number]`, giving
     numerators and one common denominator, so the caller can test
     integrality with `mod`.

   This is about 40 lines, with no new types.
2. **A scalar dictionary.** `type Field a = Field …` would carry zero, one,
   add, sub, mul, div and isZero, with `rrefWith : Field a -> List (List a) -> …`
   written once. Instances would be floats with a tolerance, integers mod p
   (GF(2) for "lights out" toggle puzzles), and rationals or bigints once
   those exist. Without record fields, a seven-field positional constructor is
   unpleasant to build and read. It is worth doing only when a second scalar
   type is actually needed.
3. **A `ratio` module** (normalized `[Number, Number]`, or over `bigint`),
   which level 2 would then cover.

---

## 7. Tests and documentation

- `examples/core_tests.þ`:
  - identities: `mul a (identity n) = a`, `mulVec (inverse a) (mulVec a v) ≈ v`,
    `det (mul a b) ≈ det a · det b`, `rank` of constructed rank-deficient
    matrices
  - edge cases: singular, empty, 1×1, inconsistent and under-determined systems
  - `mat3.rotations`: 24 distinct matrices, each with `det = 1`
  - `linsys` on day 7's input
- STDLIB.md: one section per module, plus a paragraph on the overloading
  pattern and how to fix the ambiguous-helper error.
- A catalogue example: day 7 rewritten on `linsys`, and something dense, such
  as least-squares line fitting.

---

## Decisions

1. **Fixed sizes:** tuple aliases. They work with the standard functions and
   need no conversion.
2. **General sizes:** the `List (List Number)` alias, for the same reason.
3. **Layout:** separate modules (`vec2`, `vec3`, `mat2`, `mat3`, `vector`,
   `matrix`, `linsys`). Allowing one module to define a name at several types
   may come up again later.
4. **Shape mismatches:** `Maybe` where the result is already a `Maybe`, or
   where the failure is a matter of value: `det`, `inverse`, `solve*`,
   `detInt`, `solveInt`, `fromRows`, `col`. Elementwise arithmetic (`add`,
   `dot`, `mul`, `mulVec`…) stays total and follows `zipWith`, so it chains
   and folds. `fromRows` validates input once.
5. **First version:** fixed-size modules, `vector`/`matrix` arithmetic,
   elimination (`rref`, `rank`, `det`, `inverse`, `solve`, `solveMany`,
   `solveGeneral`, `nullSpace`), the integer-exact `detInt` and `solveInt`,
   and `linsys`. Deferred: `lu`, `qr`, `leastSquares`, `cholesky`,
   `eigenSym`, and the scalar dictionary of §6.2.
6. **`linsys`** moved into the library, with the fixes of §1: partial
   pivoting, a relative cancellation test, true division when normalizing, and
   helpers renamed (`subScaledEquation`, `reduceEquation`…). `empty` was added
   for incremental use.

Differences from the interfaces in §4: `matrix.det` returns `Maybe Number`
(`None` unless square), and `mat3.adjugate` and `matrix.tolerance` are public.
Results that divide do so with a true division (`fdiv d x`), never as a product
with `1/d`, so exact quotients stay exact.

Measured: `matrix.solve` on random dense systems takes 0.4 s at 50×50, 3 s at
100×100 and 27 s at 200×200, with residuals around 1e-11.
