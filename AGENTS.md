# AGENTS.md — T'Nyc (`tnyh`) Engine

Guidance for coding agents working in this repository.

---

## 1. Project Overview

`tnyh` (`github.com/playbymail/tnyh`) is a deterministic, turn-based play-by-mail (PBM) game engine for **T'Nyc**, implemented in Go (`go.mod` specifies Go 1.27, standard library only).
Each turn processes 1 Lune (28 days) from an immutable snapshot directory (`turn-NNNN/`) and outputs player turn reports, `engine.log`, and the next turn snapshot (`turn-(NNNN+1)/`).

---

## 2. Authoritative Specification (`spec/`)

**`spec/` is the single source of truth for engine behavior.** `TNYC.txt` is archival historical source text only; do not treat it as authoritative over `spec/`.

Start at `spec/README.md` and read only the file(s) relevant to your task:

- `spec/state.md` — Stored state schemas, derived queries, global invariants, constants.
- `spec/lifecycle.md` — Turn pipeline, discrete-event clock, tie-breaking, ingestion, weekly/End-of-Lune transitions.
- `spec/subroutines.md` — Cross-cutting mechanics (travel speed, desertion, encounters/combat, control transfer, garrisons, observation/spotting, deferred magic/economy).
- `spec/orders.md` — Per-order transition contracts (`LOCKED` vs `STUBBED`).
- `spec/io.md` — Turn directory layout, JSON schemas, order file grammar, report projections.
- `spec/registries.md` — Static ID tables (calendar, terrains, species, directions, attitudes, loyalty, skills) and Open Gap Index.

### Spec Rules for Agents
1. **Respect Status Tags (`LOCKED`, `STUBBED`, `GAP`)**:
   - Implement `LOCKED` contracts exactly.
   - Preserve `STUBBED` placeholder behavior until explicitly asked to implement a subsystem.
   - **Never silently invent mechanics for `[GAP]` items.**
     Ask the user to lock a design decision first, then update `spec/` and the code together.
2. **Keep `spec/` in Sync**: Whenever you lock a gap, add/modify state fields, change formulas, or alter I/O/report formats, update the corresponding `spec/*.md` file(s) in the same change.

---

## 3. Repository Layout

```text
cmd/tnyh/           CLI entry point (init-sample, run, validate, play) and sample scenario builder
internal/model/     Core state types, ID registries, derived queries, order/loyalty types
internal/orders/    Electronic order file parser (p<id>.txt) and character design loader
internal/engine/    Deterministic discrete-event turn runner, command handlers, stubs, reports
internal/store/     Turn directory JSON persistence and ValidateState invariant checker
spec/               Authoritative Engine Reference Manual (for coding agents)
games/              Local game/scenario turn snapshots (do not modify unless asked)
scripts/            JSONL play scripts; each runs in `go test ./cmd/tnyh`
docs/tnyc/rules.md  Original v0.1.11 source rules text (archival reference only)
```

---

## 4. Common Commands

```sh
# Run all unit & integration tests
go test ./...

# Verbose test run for a single package
go test -v ./internal/engine

# Generate a runnable sample game
go run ./cmd/tnyh init-sample --dir /tmp/sample-game

# Validate a turn snapshot's JSON & invariants
go run ./cmd/tnyh validate --dir /tmp/sample-game --turn 0

# Process a turn (writes reports to turn-0000/reports and next snapshot to turn-0001)
go run ./cmd/tnyh run --dir /tmp/sample-game --turn 0

# Run a JSONL play script (build a world, run turns, assert state and reports)
go run ./cmd/tnyh play scripts/battle.jsonl
```

`cmd/tnyh/README.md` lists every `play` command.

---

## 5. Architecture & Coding Invariants

1. **Strict Determinism**:
   - **Never iterate over Go maps directly** when executing orders, resolving ties, allocating IDs, or writing reports/JSON.
     Always iterate via `state.SortedEntityIDs()`, sorted slices, or `slices.Sort`/`slices.SortFunc`.
   - Use only `Runner.rng` (PCG seeded from `(Meta.RNGSeed, Meta.Turn + 1)`); never use global `math/rand` or wall-clock time in simulation logic.
2. **Stored State vs. Derived Queries**:
   - Keep `Entity.Lord` and `Entity.StackParent` as the single sources of truth. Do **not** store redundant cached lists like `Subordinates` or `StackChildren` on `Entity`; compute them via `model.State` methods.
3. **Preserve Global Invariants**:
   - Every turn state produced by `engine.RunTurn` must pass `store.ValidateState(state)` (unique case-insensitive names, no `Lord`/`StackParent` cycles, `<= 5` direct living subordinates, valid locations, matching stack locations, `Meta.NextEntityID > max(ID)`).
   - If you add a new structural invariant to `spec/state.md`, enforce it in `internal/store/validate.go` with tests in `internal/store/validate_test.go`.
4. **Order Failure Semantics**:
   - Failed orders log a clear entity message and advance the entity's queue without aborting subsequent orders (exception: `FORM` discards `num_orders` delegated orders on failure per `spec/orders.md`).
5. **Dependencies**:
   - Keep the project dependency-free (Go standard library only) unless the user explicitly approves adding a third-party module.
6. **Workspace Hygiene**:
   - Do not modify existing snapshots under `games/` unless explicitly requested.
   - Keep `spec/*.md` files focused and concise so individual files remain easy to load in a single read.

---

## 6. Testing Expectations

- Run `go test ./...` before completing any code change.
- For every new or modified order/transition, add tests covering:
  - Happy-path before/after state mutations and report output.
  - Precondition failures and edge cases (e.g., `KindThing`/`KindPlace` guards, insufficient silver, fan-out limits, cycle prevention, missing/moved targets).
  - Post-turn `store.ValidateState(state)` cleanliness and determinism across repeated runs.
- `play` scripts stay declarative JSONL, like `sjantolin play`. If scripts ever need real logic (loops, helpers, computed expectations), embed Starlark (`go.starlark.net`) rather than growing JSONL into a homemade language; that adds a third-party module, so ask the user to approve it first.
