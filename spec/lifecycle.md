# Turn Lifecycle, Clock & System Transitions

This document defines **when** transitions execute during a 28-day Lune turn, deterministic tie-breaking, and all **non-order (system/periodic) state transitions**.

---

## 1. Calendar & Determinism (`LOCKED`)

- **Turn Unit**: 1 Turn = 1 Lune = `28` days (`Days 1..28`; Day `0` is pre-tick scheduling).
- **Year Rollover**: 13 Lunes per year (`364` days). After Lune `13`, `AdvanceCalendar()` sets `Lune = 1`, `Year = Year + 1`, `Turn = Turn + 1`. `YearTurn` is a 0-day boundary (`G1.1` locked).
- **Day-of-Year**: `(Lune - 1) * 28 + Day` (`1..364`).
- **PRNG**: Deterministic PCG seeded once per turn with `(uint64(Meta.RNGSeed), uint64(Meta.Turn + 1))`.
- **Tie-Breaking**: All entity iterations, order completions, character loads, and file loads run in strict ascending order (`EntityID` ascending; `characters/*.json` sorted by filename; `orders/p<id>.txt` sorted by `PlayerID`).
- **Seasonal & Named-Week Modifiers**: `[GAP G1.2, G1.3]` Spring rains, hurricane season (Lunes 7–8 ship foundering), fall harvest (Lunes 10–11 militia availability), winter travel/upkeep, and the 7 named weeks have no mechanical hooks yet.

---

## 2. Full Turn Execution Pipeline (`LOCKED`)

```text
RunTurn(state, newChars, orderFiles):
  Phase 0a: Ingest Characters (sorted by filename)
  Phase 0b: Ingest Order Files (sorted by PlayerID)
  Day 0:    RunQuiescentScheduling()

  While clock < 28:
    nextDay = NextEventDay()             # min(next weekly tick, earliest active completion)
    AdvanceActiveTimers(nextDay - clock)
    clock = nextDay
    Step 1: CompleteReadyTimedOrders()   # ascending EntityID + flush Persuade batch
    Step 2: If clock % 7 == 0 -> RunWeeklyHooks()
    Step 3: If clock < 28     -> RunQuiescentScheduling()

  Day 28 (End-of-Lune):
    Phase 1: Market Clearing & Price Updates           [STUBBED]
    Phase 2: Morale, Upkeep, Mercenaries & Recovery    [LOCKED]
    Phase 3: Magic/Undead Decay, Healing & Drowning    [STUBBED]
    Phase 3b: ReleaseDeadLordSubordinates()            [LOCKED]
    Phase 4: End-of-Lune Observations & Report Build   [LOCKED]
    Phase 5: Meta = Meta.AdvanceCalendar()             [LOCKED]
```

> **Important Ordering Invariant**: Reports are built in Phase 4 *before* `Meta.AdvanceCalendar()` in Phase 5, so report headers display the Turn/Year/Lune that was just processed.

---

## 3. Discrete-Event Clock Semantics (`LOCKED`)

### `RunQuiescentScheduling()`
Repeats up to `MaxZeroDayPasses` (`1000`):
1. **`RunZeroDayRoundRobin()`**:
   - Repeats passes (up to `MaxZeroDayPasses`) until a pass executes 0 orders.
   - In each pass, iterates `SortedEntityIDs()`.
   - Re-reading `SortedEntityIDs()` each pass ensures units newly created by `FORM` with delegated 0-day orders execute on the same day.
   - For each living idle entity (`!IsDead() && ActiveOrder == nil && len(PendingOrders) > 0`) whose head order has `IsZeroDayCommand(cmd) == true`: pop head and execute it (at most 1 zero-day order per entity per pass).
2. **`StartIdleTimedOrders()`**:
   - Iterates `SortedEntityIDs()`.
   - For each living idle entity whose head order has `IsZeroDayCommand(cmd) == false`: pop head and call `startTimed(e, head)`.
   - If `startTimed` returns `(dur > 0, ok = true)`: set `e.ActiveOrder = {Order: head, RemainingDays: dur, TotalDays: dur, StartedTurn: Meta.Turn, StartedDay: clock}`.
   - If `startTimed` fails (`ok = false`): the order is discarded and the outer quiescent loop runs again so the entity immediately advances to its next queued order on the same day (zero-day or timed).
3. Stops when a full iteration executes no zero-day orders and starts/fails no timed orders.

### `NextEventDay()`
- `nextWeek = min(28, ((clock / 7) + 1) * 7)` (ticks at days `7, 14, 21, 28`).
- `best = min(nextWeek, min over all living entities with ActiveOrder of (clock + ActiveOrder.RemainingDays))`.
- Clamped to `>= min(clock + 1, 28)` to guarantee forward progress.

### `AdvanceActiveTimers(days)`
- Decrements `e.ActiveOrder.RemainingDays -= days` for every living entity with `ActiveOrder != nil`.

### `CompleteReadyTimedOrders()`
- Iterates `SortedEntityIDs()`.
- For every living entity with `ActiveOrder != nil && ActiveOrder.RemainingDays <= 0`:
  - Detaches `ao := e.ActiveOrder; e.ActiveOrder = nil`.
  - Calls `completeTimed(e, ao.Order, persuadeBatch)`.
- After all completions on day `clock`, flushes `persuadeBatch` (combining same-day, same-`UltimateLord` `PERSUADE` orders against the same target; see [orders.md](orders.md#15-persuade)).
- **Multi-turn Carryover**: Any order still active at `clock == 28` (`RemainingDays > 0`) remains in `Entity.ActiveOrder` and persists into `turn-(N+1)/entities.json`.

---

## 4. System & Periodic Transitions

### 4.1 Phase 0a: Character Ingestion (`LOCKED`)

**Trigger**: Before Day 0, for each `CharacterDesign` JSON in `characters/*.json` (sorted by filename).

**Preconditions** (returns error and aborts turn if violated):
- `strings.TrimSpace(Name) != ""` and case-insensitively unique across `State.Entities`.
- `1 <= Armor <= 9`.
- `Attitude == 0` (unset -> defaults to `Neutral (2)`) or valid `1..3`.
- `len(Skills) <= 7`; every skill ID valid (`IsValid()`); every level in `1..10`; `sum(Skills) == 25`.
- If explicit `ID > 0`: `State.Entities[ID]` must not exist.
- Start location resolves to an existing `Place`:
  - If `LocationID > 0`: must be a valid `Place`.
  - Else if `StartLocation == ""` or `"capital"`: `Meta.CapitalID` must be a valid `Place`.
  - Else if `StartLocation == "random"`: picks uniformly via turn PRNG from sorted `TerrainCity` places (fallback: sorted non-`Ocean` places).

**State Mutations**:
- Allocates `ID` (explicit `d.ID` or next free `>= Meta.NextEntityID`), advancing `Meta.NextEntityID = max(Meta.NextEntityID, ID + 1)`.
- Starting silver: `8000` if `max(Skills) <= 8`, else `4000` (`BaseStartingSilver`).
- Inserts `Entity`:
  - `Kind = "unit"`, `Location = locID`, `Lord = 0`, `DefaultAttitude = att`, `VisitedPlaces = {locID: true}`.
  - `Unit = { Species: Human(0), Count: 1, Armor: d.Armor, Silver: silver, Skills: copy(d.Skills), Morale: 75, IsPlayer: true }`.
  - Note: Starting with `Cavalry >= 1` implies mounted status without requiring a separate Horse `Thing`.
- Logs setup line and runs `ObservePlace(ent, showExits=true)`.
- `[GAP]` Replacement ("second generation") characters with reduced starting resources and lore sheet generation are not yet modeled.

### 4.2 Phase 0b: Order Ingestion (`LOCKED`)

**Trigger**: Before Day 0, for each parsed `orders/p<player_id>.txt` (sorted ascending by `PlayerID`).

**Behavior & State Mutations**:
1. Parser warnings are logged to `engine.log` and `player_id`'s report.
2. For each `OrderBlock`:
   - **Authorization**: `Entities[block.EntityID]` must exist and `UltimateLord(block.EntityID) == PlayerID`; otherwise reject & log to engine + player.
   - If `block.Cancel == true`: set `ent.PendingOrders = nil` and `ent.ActiveOrder = nil`; log cancellation.
   - Append `block.Orders` to `ent.PendingOrders`.
3. For each `Names:` entry `(CreatorID, Name)`:
   - **Authorization**: `Entities[CreatorID]` must exist and `UltimateLord(CreatorID) == PlayerID`; `strings.TrimSpace(Name) != ""`.
   - Append trimmed name to in-turn FIFO queue `runner.pendingNames[CreatorID]` (consumed by `FORM`).

### 4.3 Weekly Hooks — Days 7, 14, 21, 28

Run in Step 2 of the day loop when `clock % 7 == 0`:
1. **Weekly Spotting & Combat Check** (`LOCKED`):
   - For each `KindPlace` in `SortedEntityIDs()` order, collect the unique `StackRoot` of its `Occupants`, sorted ascending; for each pair `(a, b)` with `a < b`:
     - Skip unless both are still living, unstacked roots in that place with living units (earlier battles may change this), they do not share a non-zero `UltimateLord`, and `Throttled(a, b, place)` is `false` (two stacks fight at most once per Lune per place, including arrival battles).
     - Attacker = `a` if `EffectiveAttitude(a, b) == Hostile && Spots(a, b)`; else `b` if `EffectiveAttitude(b, a) == Hostile && Spots(b, a)`; else no battle. Neutral stacks never start weekly battles.
     - `Reveal(defender, attacker)`, then `ResolveCombat(attacker, defender, place, arrival=false)` (see [subroutines.md](subroutines.md#32-resolvecombatmover-blocker-dest-arrival---entered-locked)); nobody moves.
2. **Weekly Prisoner Escape Check** (`STUBBED` / `[GAP G4.5]`): Logs `"weekly prisoner escape check: not implemented"`. Intended to roll automatic weekly escape attempts for entities with `CaptiveOf != 0`.
3. **Weekly Armor Retraining** (`LOCKED` via `ARMOR` 7-day steps): Unit armor upgrades execute as sequential `7`-day retraining steps directly in the timed-order loop (see [orders.md](orders.md#27-armor)); `Place.Walls` adjustment remains deferred (`[GAP G3.7]`).

### 4.4 End-of-Lune Pipeline — Day 28

Executed in strict phase order after the day loop reaches `clock == 28`:

1. **Phase 1 — Economic / Market Clearing** (`STUBBED` / `[GAP G6.5]`):
   - Currently logs `"market clearing & price updates: not implemented"`.
   - Intended: clear all pending `BUY` bids and `SELL` offers, execute bazaar trades, update market prices and provincial production/consumption based on supply, demand, and provincial economic health.
2. **Phase 2 — Morale Recovery, Monthly Upkeep, Mercenary Salaries, Provincial Recovery & Peasant Spending** (`LOCKED`):
   - **Morale Recovery** (first, so unpaid-upkeep penalties stand; iterates `SortedEntityIDs()` ascending):
     - For each living `KindUnit` with `Morale < DefaultMorale (75)`: `Morale = min(DefaultMorale, Morale + MoraleRecovery + MoraleRecoveryPerLevel × StackRoot(e).SkillLevel(Military Leadership))` (tuning in [subroutines.md](subroutines.md#31-combat-tuning-table-locked-names-values-tunable)).
   - **Unit Upkeep Payment** (iterates `SortedEntityIDs()` ascending):
     - Applies to every living `KindUnit` with `!IsIllusion` (including `IsPlayer` characters).
     - `due = UnitMonthlyUpkeep(e)` (see [subroutines.md](subroutines.md#81-skill-study--maintenance-costs-locked)): `MercenarySalary` (if `> 0`) or `2 * MonthlyMaintenanceCost(e)` for `IsMercenary`, else `MonthlyMaintenanceCost(e)`.
     - Pays from `e.Silver()` first. If `shortfall > 0` and `UltimateLord(e.ID) != 0`, walks upward along `e.StackParent` (with cycle guard) drawing silver from living ancestors sharing the same non-zero `UltimateLord` until `shortfall == 0`.
     - If `shortfall > 0` remains after downward stack flow:
       - `IsPlayer`: `Morale = ClampMorale(Morale - 10)` (no loyalty/lord mutation).
       - `SpeciesDemon`: rebels immediately — splices `StackChildren(e.ID)` up to `e.StackParent`, sets `StackParent = 0`, `Lord = 0`, `Loyalty = 0`, `DefaultAttitude = Hostile`, `Attitudes[oldLord] = Hostile` (if `oldLord != 0`), `Morale = ClampMorale(Morale - 20)`.
       - `IsMercenary`: `Loyalty = ClampLoyalty(Loyalty - 30)`, `Morale = ClampMorale(Morale - 20)`; if `Loyalty <= 0`, sets `Lord = 0`, `Loyalty = 0`, `DefaultAttitude = Hostile`, `Attitudes[oldLord] = Hostile` (if `oldLord != 0`).
       - Standard NPC: `Loyalty = ClampLoyalty(Loyalty - max(5, (20 * shortfall) / due))`, `Morale = ClampMorale(Morale - 10)`. If `Count > 1`, deserts `min(Count - 1, max(1, (Count * shortfall) / (4 * due)))` figures (always retaining at least `1` figure). If `Loyalty <= 0`, sets `Lord = 0`, `Loyalty = 0`.
   - **Mercenary Contract Expiry** (iterates `SortedEntityIDs()` ascending):
     - For each living `KindUnit` with `IsMercenary && ContractLunes > 0`: decrements `ContractLunes -= 1`.
     - When `ContractLunes` reaches `0`: `Loyalty = ClampLoyalty(Loyalty - 30)`; if `Loyalty <= 0`, sets `Lord = 0`, `Loyalty = 0`.
   - **Provincial Economic Recovery** (iterates `SortedEntityIDs()` ascending):
     - For each `KindPlace` with `Place.Damage > 0`: `Place.Damage = max(0, Place.Damage - PlaceDamageRecovery (5))`.
   - **Peasant Spending** (iterates `SortedEntityIDs()` ascending):
     - For each `KindPlace` with `PeasantSilver > 0`: `PeasantSilver -= ceil(PeasantSilver × PeasantSpendRate)` (see [subroutines.md](subroutines.md#31-combat-tuning-table-locked-names-values-tunable)).
3. **Phase 3 — Status, Magic Decay, Healing & Drowning** (`STUBBED` / `[GAP G4.6, G7.2]`):
   - Currently logs `"magic decay, undead decay, healing & drowning: not implemented"`.
   - Intended: spell/binding decay (demon rebellion if expired), undead decay, natural & `Medicine` wound healing, drowning checks (`Swimming`).
4. **Phase 3b — Dead-Lord Subordinate Release** (`LOCKED`):
   - Iterates `SortedEntityIDs()`.
   - For every living entity with `e.Lord != 0` where `Entities[e.Lord]` is missing or `IsDead()`:
     - `e.Lord = 0`
     - `e.Loyalty = 0`
     - Logs release to entity report and engine log.
5. **Phase 4 — End-of-Lune Observations & Report Build** (`LOCKED`):
   - For each `playerID` in `Players()`, for each `id` in `ControlSubtree(playerID)`:
     - Skip if `Kind == KindPlace`, `Kind == KindThing`, or `IsDead()`.
     - `firstVisit := ent.MarkVisited(ent.Location)`
     - `ObservePlace(ent, showExits=firstVisit)`
   - Renders `PlayerReports[playerID]` and `EngineLog`.
6. **Phase 5 — Calendar Advance** (`LOCKED`):
   - `State.Meta = State.Meta.AdvanceCalendar()`.
