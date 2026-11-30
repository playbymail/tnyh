# T'Nyc (`tnyh`) Engine Reference Manual

> **Authoritative technical specification for coding agents implementing and maintaining the `tnyh` engine.**
> Distilled from `docs/tnyc/rules.md` (Rules v0.1.11) and locked engine decisions.
> Not intended as a player guide.

---

## Document Map

Read only the file(s) needed for your task:

| File | Scope | Primary Code Counterparts |
|---|---|---|
| [state.md](state.md) | Stored state schemas, derived queries, global invariants, constants | `internal/model/`, `internal/store/validate.go` |
| [lifecycle.md](lifecycle.md) | Turn pipeline, discrete-event clock, tie-breaking, system/periodic transitions | `internal/engine/engine.go`, `internal/orders/character.go` |
| [subroutines.md](subroutines.md) | Cross-cutting transition mechanics (travel, desertion, combat, control transfer, garrisons, spotting, magic/economy) | `internal/engine/stack.go`, `movement.go`, `combat.go`, `combat_rules.go`, `spotting.go`, `spotting_rules.go`, `loyalty.go`, `explore.go`, `units.go` |
| [orders.md](orders.md) | Per-order transition contracts (preconditions, reads, mutations, failures, reports) | `internal/engine/`, `internal/model/order.go` |
| [io.md](io.md) | Turn directory persistence, JSON schemas, order file grammar, report projections | `internal/store/store.go`, `internal/orders/parser.go`, `internal/engine/report.go` |
| [registries.md](registries.md) | Static ID tables (calendar, terrains, species, directions, attitudes, loyalty, skills) & Open Gap Index | `internal/model/ids.go`, `internal/model/loyalty.go` |

---

## Specification Conventions

### Status Tags

Every state attribute, subroutine, order, and phase carries an explicit implementation status:

- **`LOCKED`**:
  Concrete mechanics finalized and implemented (or ready for exact implementation).
  Code must match the contract exactly.
- **`STUBBED`**:
  Scheduled/parsed by the engine with deterministic placeholder behavior (emits `"not implemented"` or bypasses complex math) while preserving turn-loop invariants.
- **`GAP`**:
  Unspecified in source rules (`docs/tnyc/rules.md`) and not yet locked.
  Do **not** invent silent behavior; surface as a design decision before implementing.

### Domain Mental Model (Why Key Rules Exist)

- **Unified Entity Model**:
  Characters, troop units, places (provinces/cities/castles), vehicles (ships), things (goods/horses/artifacts), and persistent events are all `Entity` records sharing one ID space.
  Places can have lords, hold subordinates, and receive orders; Things cannot act independently except `0`-day `JOIN`/`DROP`.
- **Indivisible Entities**:
  Entities are never split (a 20-soldier unit cannot divide into two 10-soldier units).
- **Two Independent Trees**:
  1. **Control Tree (`Entity.Lord`)**:
     Telepathy/allegiance hierarchy (max 5 direct subordinates per non-Thing entity).
     Governs order authorization, reporting scope, loyalty, and inherited attitudes.
  2. **Stack Tree (`Entity.StackParent`)**:
     Physical vertical grouping in the same `Place`.
     Governs joint movement, combat participation, downward upkeep flow, and carrying Things.
- **Deterministic Discrete-Event Turn**:
  One turn = 1 Lune = 28 days. Zero-day orders run round-robin to quiescence; timed orders complete on exact event days with ascending `EntityID` tie-breaking.
  Failed orders never abort subsequent queued orders.
- **Limited Information**:
  Original T'Nyc intentionally hides exact formulas and entity attributes behind spotting/skill checks; spotting decides which stacks and colors a report shows (see [subroutines.md](subroutines.md#7-observation--spotting)).

### Notation

- `State.Entities[id]` denotes lookup in the world entity map.
- `e.Field` denotes stored state; `Query(args)` denotes a pure derived query defined in [state.md](state.md).
- Integer division truncates toward zero (standard Go `int` division) unless `floor(...)` / `sqrt(...)` is written explicitly.
- All entity IDs are strictly positive (`> 0`); `0` is the sentinel for "none / unset / free agent / self / local market" depending on field context.
