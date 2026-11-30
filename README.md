# tnyh — T'Nyc Play-by-Mail Game Engine

`tnyh` is a deterministic, turn-based play-by-mail (PBM) game engine for **T'Nyc**, written in Go using only the standard library.

Each turn simulates one **Lune** (28 days) from an immutable JSON snapshot directory (`turn-NNNN/`), resolves player orders on a discrete-event clock, generates per-player UTF-8 turn reports and an engine diagnostic log, and writes the next turn snapshot (`turn-(NNNN+1)/`).

See [rules.md](docs/tnyc/rules.md) for the rules that we started from.

All mistakes, bugs, and random rule changes should be blamed on me.

---

## Features & Status

### Implemented
- **Deterministic Discrete-Event Turn Loop**:
  28-day Lunes, 13-Lune years, zero-day round-robin execution to quiescence, exact-day timed completions, multi-turn order carryover, ascending `EntityID` tie-breaking, and seeded PCG PRNG.
- **Unified Entity Model**:
  `Place`, `Unit`, `Vehicle`, `Thing`, and `Event` entities with separate Control (`Lord`, max 5 direct subordinates) and Stack (`StackParent`) hierarchies.
- **Orders**:
  - Movement & Idle: `HOLD`, `WAIT`, `MOVE` (including multi-direction chaining), `ATTACK` (land & naval battles with terrain, armor, walls, tactics, rout & pursuit, booty, once-per-Lune throttle)
  - Stacking & Inventory: `JOIN`, `DROP`, `TAKE`, non-top movement desertion
  - Control & Diplomacy: `DECLARE`, `GARRISON`, `SWEAR`, `PERSUADE` (with same-day faction batching), `TERRORIZE` (with garrison trigger & population loss)
  - Unit Lifecycle & Economy: `PAY`, `FORM` (with order delegation and `Names:` assignment), `RECRUIT`, `WORK` (skill-based income & risk), `TAX`/`PILLAGE` (with provincial economic damage and collection of peasant-held battle loot)
  - Training: `STUDY` (skill acquisition), `ARMOR` (unit armor rating changes)
  - Exploration & Ingestion: `EXPLORE`, `CANCEL`, new character design loader (`characters/*.json`)
- **Spotting**: Stealth, Illusions, and Intrigue hide stacks and colors from Tracking, Scrying, and other detection; reports, arrival battles, and weekly same-place battles involve only stacks someone spots.
- **End-of-Lune Economy**: Morale recovery, monthly unit upkeep with downward stack silver flow, non-payment penalties, mercenary salaries & contract expiry, and provincial damage recovery.
- **Playtest Tuning**: Every combat, rout, morale-recovery, and booty number lives in `CombatTuning` ([`combat_rules.go`](internal/engine/combat_rules.go), mirrored in [spec/subroutines.md §3.1](spec/subroutines.md#31-combat-tuning-table-locked-names-values-tunable)); every spotting number lives in `SpottingTuning` ([`spotting_rules.go`](internal/engine/spotting_rules.go), mirrored in [§7.1](spec/subroutines.md#71-spotting-tuning-table-locked-names-values-tunable)).
- **Validation & Persistence**: Immutable per-turn JSON snapshots (`meta.json`, `map.json`, `entities.json`) with structural, referential, and cycle invariant checking (`validate`).

### Stubbed / Planned
- Duels, capture/prisoners (`EXECUTE`), wounds, and weekly prisoner escape checks
- Revealing skills/attitudes, market accuracy, and scrying (G7.3)
- Skill actions (`USE`), `FOLLOW`, `TELL`, `ARMOR` on `Place` walls
- Bazaar markets (`BUY`, `SELL`) and magic/decay subsystems

See [spec/README.md](spec/README.md) for the authoritative engine specification and [spec/registries.md](spec/registries.md#8-open-gap-index) for open design gaps.

---

## Quick Start

### Prerequisites
- Go 1.27+ (standard library only; no third-party dependencies)

### Initialize and Run a Sample Game

```sh
# 1. Generate a runnable sample scenario in /tmp/sample-game/turn-0000
go run ./cmd/tnyh init-sample --dir /tmp/sample-game

# 2. Validate the turn snapshot
go run ./cmd/tnyh validate --dir /tmp/sample-game --turn 0

# 3. Process Turn 0 (writes reports to turn-0000/reports and next snapshot to turn-0001)
go run ./cmd/tnyh run --dir /tmp/sample-game --turn 0

# 4. Inspect generated reports
cat /tmp/sample-game/turn-0000/reports/p101.txt
cat /tmp/sample-game/turn-0000/reports/engine.log
```

### Script a Scenario

`play` builds a world from a JSONL script, runs turns in memory, and checks state and reports, printing one JSON result per command. See [cmd/tnyh/README.md](cmd/tnyh/README.md).

```sh
go run ./cmd/tnyh play scripts/battle.jsonl
```

### Build the Binary

```sh
go build -o tnyh ./cmd/tnyh
./tnyh --help
```

### Run Tests

```sh
go test ./...
```

---

## Turn Directory Layout

```text
<game_dir>/
  turn-0000/
    meta.json          # Turn, year, lune, rng_seed, next_entity_id, capital_id
    map.json           # Places, exits, and local markets
    entities.json      # Units, vehicles, things, events, and pending/active orders
    characters/        # Optional *.json new player character designs
    orders/            # Player order sheets (p<player_id>.txt)
    reports/           # Generated player turn reports (p<player_id>.txt) + engine.log
  turn-0001/
    ...
```

### Example Order File (`orders/p101.txt`)

```text
Entity 101, Conan
Orders: 4
drop 102
form 3 0 500 1
move 1
move 1 3

Names:
101 Iron Vanguard
```

---

## Repository Structure

```text
cmd/tnyh/             CLI entry point (init-sample, run, validate, play) and sample scenario builder
scripts/              JSONL play scripts (examples and regression tests)
internal/model/       Core state types, ID registries, derived queries, order & loyalty definitions
internal/orders/      Order file parser (p<id>.txt) and character design validator/loader
internal/engine/      Deterministic turn runner, command handlers, stubs, and report generator
internal/store/       JSON snapshot persistence and state invariant validator
spec/                 Authoritative Engine Reference Manual (state, lifecycle, subroutines, orders, I/O, registries)
docs/tnyc/rules.md    Archival T'Nyc v0.1.11 source rules text
AGENTS.md             Guidelines for coding agents working on this repository
```

---

## Documentation

- **[spec/README.md](spec/README.md)** — Authoritative Engine Reference Manual (state schemas, turn lifecycle, shared mechanics, order transition contracts, I/O formats, and registries).
- **[AGENTS.md](AGENTS.md)** — Engineering invariants, determinism rules, and workflow guidelines for coding agents.
- **[docs/tnyc/rules.md](docs/tnyc/rules.md)** — Historical T'Nyc v0.1.11 rules reference (archival).

---

## License

MIT — see [LICENSE](LICENSE).
