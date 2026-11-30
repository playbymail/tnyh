# State Model, Derived Queries & Global Invariants

This document defines the canonical in-memory and persisted world state, distinguishes **stored state** from **derived queries**, and lists all **global invariants** enforced across turn boundaries.

---

## 1. Engine Constants (`LOCKED`)

| Constant | Value | Meaning |
|---|---:|---|
| `DaysPerWeek` | `7` | Weekly tick interval |
| `DaysPerLune` | `28` | Days per turn (`4 * DaysPerWeek`) |
| `LunesPerYear` | `13` | Lunes per calendar year (`364` days) |
| `MaxSubordinates` | `5` | Max direct living subordinates per non-Thing entity |
| `MaxSkillLevel` | `10` | Maximum skill proficiency level (`0..10`) |
| `CommodityHorse` | `1` | Canonical `ThingData.CommodityID` for Horses (`Cavalry` L1 study) |
| `MaxPlaceDamage` | `90` | Maximum provincial economic damage percentage (`0..90`; min health `10%`) |
| `PlaceDamageRecovery` | `5` | Natural End-of-Lune reduction in `PlaceData.Damage` |
| `DefaultNPCLoyalty` | `45` | Initial loyalty for newly formed NPC units (`Indifferent`) |
| `DefaultMorale` | `75` | Default morale (`0..100`) |
| `DesertionMorale` | `20` | Morale penalty applied to remaining stack on non-top movement |
| `MaxTerrorLoyalty` | `79` | Loyalty ceiling (`Very Loyal`) for friendly `TERRORIZE` |
| `PersuadeFlipScore` | `15` | Post-conversion loyalty (`Limited`) after hostile `PERSUADE` |
| `TerrorFlipScore` | `10` | Post-conversion loyalty (`Minuscule`) after hostile `TERRORIZE` |
| `MaxZeroDayPasses` | `1000` | Safety cap on zero-day round-robin / quiescent scheduling loops |

---

## 2. Stored State

The world snapshot is `State { Meta, Entities map[EntityID]*Entity }`.

### 2.1 World Metadata (`Meta` -> `meta.json`)

| Field | JSON Key | Type | Domain / Default | Status | Notes |
|---|---|---|---|---|---|
| `Turn` | `turn` | `int` | `>= 0` | `LOCKED` | Monotonic turn index (`0` = initial snapshot) |
| `Year` | `year` | `int` | `>= 1` | `LOCKED` | Calendar year |
| `Lune` | `lune` | `int` | `1..13` | `LOCKED` | Calendar month within `Year` |
| `RNGSeed` | `rng_seed` | `int64` | any | `LOCKED` | Base seed for deterministic per-turn PRNG |
| `NextEntityID` | `next_entity_id` | `EntityID` | `> max(Entities keys)` | `LOCKED` | Next free ID for new characters / `FORM`ed units |
| `CapitalID` | `capital_id` | `EntityID` | `0` or valid `Place` ID | `LOCKED` | Default starting city for new characters |

### 2.2 Entity Base (`Entity`)

Every game object (`Place`, `Unit`, `Vehicle`, `Thing`, `Event`) is an `Entity`. Places serialize into `map.json`; all other kinds serialize into `entities.json`.

| Field | JSON Key | Type | Domain / Default | Status | Notes |
|---|---|---|---|---|---|
| `ID` | `id` | `EntityID` (`int`) | `> 0`, unique | `LOCKED` | Globally unique across all kinds |
| `Name` | `name` | `string` | non-empty, unique (case-insensitive) | `LOCKED` | Trimmed non-empty string |
| `Kind` | `kind` | `EntityKind` | `"place" \| "unit" \| "vehicle" \| "thing" \| "event"` | `LOCKED` | Discriminates exactly one typed payload |
| `Location` | `location` | `EntityID` | `0` for `Place`; valid `Place` ID for living non-Places | `LOCKED` | Current containing `Place` |
| `Lord` | `lord` | `EntityID` | `0` (free agent) or valid non-Thing `EntityID` | `LOCKED` | Direct controller in Control Tree (`!= ID`) |
| `Loyalty` | `loyalty` | `int` | `0..100` (default `45` for NPCs) | `LOCKED` | Toward `Lord`; ignored for `IsPlayer` entities |
| `DefaultAttitude` | `default_attitude` | `Attitude` | `0` Unset, `1` Friendly, `2` Neutral, `3` Hostile | `LOCKED` | Fallback stance toward unspecified entities |
| `Attitudes` | `attitudes` | `map[EntityID]Attitude` | values in `1..3` | `LOCKED` | Explicit per-entity stances |
| `Garrison` | `garrison` | `bool` | `false` | `LOCKED` | If `true`, flips `Hostile` toward pillagers/terrorizers in same `Place` |
| `StackParent` | `stack_parent_id` | `EntityID` | `0` (top/unstacked) or non-Place `EntityID` | `LOCKED` | Direct parent in Stack Tree (same `Location`) |
| `PendingOrders` | `pending_orders` | `[]Order` | FIFO queue | `LOCKED` | Persisted unstarted orders |
| `ActiveOrder` | `active_order` | `*ActiveOrder` | `nil` when idle | `LOCKED` | Persisted in-progress timed order (supports multi-turn carryover) |
| `VisitedPlaces` | `visited_places` | `map[EntityID]bool` | set of `Place` IDs | `LOCKED` | Controls first-visit exit listing in reports |
| `Place` / `Unit` / `Vehicle` / `Thing` / `Event` | `place` / `unit` / `vehicle` / `thing` / `event` | `*<Kind>Data` | non-nil for matching `Kind` | `LOCKED` | Kind-specific payload |

### 2.3 Kind Payloads

#### `PlaceData` (`Kind == "place"`, stored in `map.json`)

| Field | JSON Key | Type | Domain / Default | Status | Notes |
|---|---|---|---|---|---|
| `Terrain` | `terrain` | `TerrainID` | `0..11` (see [registries.md](registries.md)) | `LOCKED` | Determines sub-location, ocean rules, etc. |
| `Population` | `population` | `int` | `>= 0` | `LOCKED` | Measured in families; reduced by `RECRUIT`, `TERRORIZE`, `TAX`, `PILLAGE` |
| `Walls` | `walls` | `int` | `>= 0` | `LOCKED` | Defender armor bonus inside place (mostly cities) |
| `Damage` | `damage` | `int` | `0..90` (default `0`) | `LOCKED` | Economic devastation `%` from over-`TAX`/`PILLAGE`; effective health = `100 - Damage`; recovers by `5` at End-of-Lune Phase 2 |
| `PeasantSilver` | `peasant_silver` | `int` | `>= 0` (default `0`) | `LOCKED` | Battle loot held by local peasants (see [subroutines.md](subroutines.md#35-booty-locked)); collected by `TAX`/`PILLAGE`, spent at End-of-Lune Phase 2; not shown in reports |
| `Exits` | `exits` | `[]Exit` | unique `Direction > 0` | `LOCKED` | Directed graph edges to other `Place`s |
| `Market` | `market` | `[]MarketEntry` | list | `LOCKED` (schema) / `GAP` (clearing) | Commodities produced/consumed |

- **`Exit`**: `{ Direction DirectionID ("direction"), Name string ("name"), Terrain TerrainID ("terrain"), DestID EntityID ("dest_id"), IsSublocation bool ("is_sublocation"), BaseDays int ("base_days") }`.
- **`MarketEntry`**: `{ CommodityID int ("commodity_id"), Name string ("name"), Side "produces"|"consumes" ("side"), Price int ("price"), StartDay int ("start_day"), EndDay int ("end_day") }`.
  - `[GAP G6.5]` Recent market volume, price drift state, and pending `BUY`/`SELL` order books are not yet modeled on `PlaceData`.

#### `UnitData` (`Kind == "unit"`)

| Field | JSON Key | Type | Domain / Default | Status | Notes |
|---|---|---|---|---|---|
| `Species` | `species` | `SpeciesID` | `0..3` (default `0` Human) | `LOCKED` | Non-humans, Undead, Demons have special rules |
| `Count` | `count` | `int` | `>= 1` while `!Dead` | `LOCKED` | Number of figures; initial PC always has `Count = 1` |
| `Armor` | `armor` | `int` | `1..9` standard; bosses may exceed `9` (e.g. `11`) | `LOCKED` | `1..3` Light, `4..6` Medium, `7..9` Heavy |
| `Silver` | `silver` | `int` | `>= 0` | `LOCKED` | Silver pennies held |
| `Skills` | `skills` | `map[SkillID]int` | `0..10` (missing = `0`) | `LOCKED` | Skill proficiency levels |
| `Morale` | `morale` | `int` | `0..100` (default `75`) | `LOCKED` | Lowered by desertion, combat losses, rout, and unpaid upkeep; scales combat value; recovers at End of Lune (see [subroutines.md](subroutines.md#33-morale--rout-locked)) |
| `Wounds` | `wounds` | `int` | `>= 0` | `GAP G4.6` | Wound tracking & healing rules deferred |
| `CaptiveOf` | `captive_of` | `EntityID` | `0` or captor `EntityID` | `GAP G4.5` | Prisoner state; weekly escape & `EXECUTE` deferred |
| `IsPlayer` | `is_player` | `bool` | `false` | `LOCKED` | Primary PC flag; immune to `PERSUADE`/`TERRORIZE` coercion; cannot `RECRUIT` |
| `IsMercenary` | `is_mercenary` | `bool` | `false` | `LOCKED` | Mercenary rules for `SWEAR`, `PAY`, and End-of-Lune Phase 2 salary/contracts |
| `MercenarySalary` | `mercenary_salary` | `int` | `>= 0` (`0` = `2x` upkeep) | `LOCKED` | Explicit monthly mercenary salary override when `IsMercenary == true` |
| `ContractLunes` | `contract_lunes` | `int` | `>= 0` (`0` = no countdown) | `LOCKED` | Remaining Lunes on mercenary contract; decremented in End-of-Lune Phase 2 |
| `IsIllusion` | `is_illusion` | `bool` | `false` | `LOCKED` (`RECRUIT`/`STUDY`/`ARMOR`/`TAX`/`WORK`/upkeep guards) / `GAP G7.2` (evaporation) | Illusory unit created by `Illusions` magic |
| `Dead` | `dead` | `bool` | `false` | `LOCKED` | Dead entities skip scheduling; subordinates released at End-of-Lune |

- **Undeclared / Deferred Unit State**:
  - `[GAP G7.2]` `Decay / BindingState` for summoned Demons and Necromancy Undead (mentioned in original rules; not yet a struct field).

#### `VehicleData` (`Kind == "vehicle"`)

| Field | JSON Key | Type | Domain / Default | Status | Notes |
|---|---|---|---|---|---|
| `TravelDays` | `travel_days` | `int` | `> 0` (e.g., `7` for small ship) | `LOCKED` | Overrides stack speed when aboard |
| `Capacity` | `capacity` | `int` | `>= 0` | `GAP G2.3` | Cargo/passenger capacity enforcement deferred |
| `Silver` | `silver` | `int` | `>= 0` | `LOCKED` | Currency held by vehicle |

- **Captain Rule**: The entity stacked directly above/at top of the vehicle's stack controls navigation; its `Sailing` skill mitigates storm foundering `[GAP G2.3]`.

#### `ThingData` (`Kind == "thing"`)

| Field | JSON Key | Type | Domain / Default | Status | Notes |
|---|---|---|---|---|---|
| `CommodityID` | `commodity_id` | `int` | `>= 0` | `LOCKED` | Links trade goods to `MarketEntry.CommodityID` (`1` = `CommodityHorse`) |
| `Count` | `count` | `int` | `>= 0` (omitted/`0` treated as `1` via `Quantity()`) | `LOCKED` | Stackable quantity of items (e.g., herd size for Horse Things) |
| `TravelDays` | `travel_days` | `int` | `>= 0` (`28` trade goods, `0` portable gear) | `LOCKED` | Hauling speed contribution when stacked |
| `Portable` | `portable` | `bool` | `false` | `LOCKED` | If `true`, contributes `0` travel days |
| `Silver` | `silver` | `int` | `>= 0` | `LOCKED` | Silver carried/contained |

#### `EventData` (`Kind == "event"`)

| Field | JSON Key | Type | Domain / Default | Status | Notes |
|---|---|---|---|---|---|
| `EventType` | `event_type` | `string` | non-empty | `GAP G2.5` | Persistent curses, quests |
| `RemainingLunes` | `remaining_lunes` | `int` | `>= 0` | `GAP G2.5` | Lifecycle countdown |
| `TargetID` | `target_id` | `EntityID` | `0` or valid `EntityID` | `GAP G2.5` | Attached entity |

### 2.4 Order Queue State (`Order`, `ActiveOrder`)

- **`Order`**: `{ Command CommandID ("command"), Verb string ("verb"), Params [4]int ("params"), Raw string ("raw") }`.
  - Trailing unspecified params default to `0`.
  - `Verb` preserves `"TAX"` vs `"PILLAGE"` when entered by name; empty on numeric `23` for engine-time ownership disambiguation.
- **`ActiveOrder`**: `{ Order Order ("order"), RemainingDays int ("remaining_days"), TotalDays int ("total_days"), StartedTurn int ("started_turn"), StartedDay int ("started_day") }`.
  - Persisted across turns so multi-Lune orders (e.g., `STUDY 13 42`) resume cleanly on Turn `T+1`.

---

## 3. Derived Queries (Never Stored Directly)

Compute these from stored state to guarantee single-source-of-truth consistency:

| Query | Signature | Definition (`LOCKED`) |
|---|---|---|
| `SortedEntityIDs` | `(State) -> []EntityID` | All keys of `State.Entities` sorted ascending. Used everywhere for determinism. |
| `Players` | `(State) -> []EntityID` | Sorted IDs where `e.Unit != nil && e.Unit.IsPlayer`. |
| `Subordinates` | `(State, lord) -> []EntityID` | Sorted living entity IDs where `e.Lord == lord && e.ID != lord`. Returns `nil` if `lord == 0`. |
| `ControlSubtree` | `(State, root) -> []EntityID` | BFS closure of `root` and all recursive `Subordinates`, sorted ascending, with cycle guard. |
| `UltimateLord` | `(State, id) -> EntityID` | Walks `e.Lord` upward (with cycle guard) until `e.Lord == 0`, `e.Lord == curr`, or lord missing; returns root `EntityID`. |
| `StackRoot` | `(State, id) -> EntityID` | Walks `e.StackParent` upward (with cycle guard) to top-most entity of stack. |
| `StackChildren` | `(State, parentID) -> []EntityID` | Sorted living entity IDs where `e.StackParent == parentID && e.ID != parentID`. |
| `StackSubtree` | `(State, root) -> []EntityID` | Pre-order DFS of `root` and all recursive `StackChildren`, deterministic ascending ID order. |
| `StackMembers` | `(State, id) -> []EntityID` | `StackSubtree(StackRoot(id))`. |
| `IsInSubstack` | `(State, root, cand) -> bool` | `cand` is in `StackSubtree(root)`. |
| `Occupants` | `(State, placeID) -> []EntityID` | Sorted living non-`Place` entity IDs with `e.Location == placeID`. |
| `PlaceExit` | `(State, placeID, dir) -> (*Exit, bool)` | Finds exit with `Direction == dir` on `Place.Exits`. |
| `CanHaveSubordinates` | `(Entity) -> bool` | `e != nil && e.Kind != KindThing && !e.IsDead()`. |
| `Silver` / `AddSilver` | `(Entity) -> int` | Reads/mutates `Silver` on `Unit`, `Vehicle`, or `Thing`; `0` / no-op on `Place` or `Event`. |
| `SkillLevel` | `(Entity, SkillID) -> int` | `e.Unit.Skills[s]` if `Unit`, else `0`. |
| `IsArmed` | `(Entity) -> bool` | `SkillLevel(Archery) >= 1 \|\| SkillLevel(Cavalry) >= 1 \|\| SkillLevel(Melee) >= 1`. |
| `LoyaltyGrade` | `(score, isPlayer) -> string` | `"Player"` if `isPlayer`; else maps `0..100` to 9 grades (see [registries.md](registries.md)). |
| `SameLocation` | `(actor, target) -> bool` | If `target.Kind == KindPlace`: `actor.Location == target.ID`; else `actor.Location == target.Location`. |
| `EffectiveAttitude` | `(State, obsID, tgtID) -> Attitude` | Precedence chain below. |

### `EffectiveAttitude(observerID, targetID)` Resolution Order (`LOCKED`)

Let `obsRoot = StackRoot(observerID)` and `tgtRoot = StackRoot(targetID)`:
1. If `obsRoot` does not exist -> `Neutral (2)`.
2. If `obsRoot == tgtRoot` (same stack) -> `Friendly (1)`.
3. Explicit attitude on `obsRoot.Attitudes`: check `targetID`, then `tgtRoot`. If valid (`1..3`), return it.
4. Inherited explicit attitude on `obsLord = UltimateLord(obsRoot)` (if `obsLord != 0 && obsLord != obsRoot`): check `targetID`, then `tgtRoot`, then `tgtLord = UltimateLord(tgtRoot)` (if `!= 0`). If valid, return it.
5. Same faction: if `obsLord != 0 && obsLord == tgtLord` -> `Friendly (1)`.
6. `obsRoot.DefaultAttitude` if valid (`1..3`).
7. `obsLord.DefaultAttitude` if valid (`1..3`).
8. Fallback -> `Neutral (2)`.

---

## 4. Global State Invariants (`LOCKED`)

Enforced on load and before save by `store.ValidateState(state)`:

1. **Calendar**: `Meta.Year >= 1`, `1 <= Meta.Lune <= 13`.
2. **IDs & Allocation**:
   - Every `Entity.ID > 0` and equals its map key in `State.Entities`.
   - `Meta.NextEntityID > max(all Entity.ID)`.
   - If `Meta.CapitalID != 0`, it must reference an existing `KindPlace` entity.
3. **Unique Names**: Every `Entity.Name` is non-empty after trimming and unique case-insensitively across all entities (including Places).
4. **Payload Integrity**:
   - `KindPlace` -> `Place != nil`; `0 <= Place.Damage <= MaxPlaceDamage (90)`; `Place.PeasantSilver >= 0`; all exits have `Direction > 0`, unique per Place, and valid `KindPlace` `DestID`.
   - `KindUnit` -> `Unit != nil`; `Count >= 1` if `!Dead`; `Armor >= 1`; `MercenarySalary >= 0`; `ContractLunes >= 0`.
   - `KindVehicle` -> `Vehicle != nil`; `TravelDays > 0`.
   - `KindThing` -> `Thing != nil`; `Thing.Count >= 0`.
   - `KindEvent` -> `Event != nil`.
5. **Locations**: Every living non-Place entity has `Location` pointing to an existing `KindPlace`.
6. **Control Tree**:
   - `e.Lord == 0` or points to an existing non-`Thing` entity with `e.Lord != e.ID`.
   - No entity has more than `MaxSubordinates` (`5`) direct living subordinates.
   - No cycles in `Lord` pointers.
   - Combat never directly changes `Lord`; only `PERSUADE`, `TERRORIZE`, `SWEAR`, `FORM`, magic creation, or dead-lord release may mutate `Lord`.
7. **Stack Tree**:
   - `Place` entities cannot have `StackParent != 0` and cannot be a `StackParent`.
   - `e.StackParent == 0` or points to an existing non-Place entity with `e.StackParent != e.ID`.
   - If `!e.IsDead()` and `e.StackParent != 0`, then `e.Location == Entities[e.StackParent].Location`.
   - No cycles in `StackParent` pointers.
8. **Entity Indivisibility**: Entities cannot be split into smaller entities.
9. **Bounds**: `Loyalty` clamped to `0..100`; `Morale` clamped to `0..100`; `Skills` levels `0..10`.
