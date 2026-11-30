# Shared Transition Mechanics (Subroutines)

Cross-cutting rules invoked by multiple orders or system phases. Order specs in [orders.md](orders.md) reference these subroutines by name rather than duplicating their logic.

---

## 1. Movement & Speed

### `TravelDays(state, id, exit) -> int` (`LOCKED`)

Computes travel duration in days for entity `id` and its entire stack (`StackMembers(id)`) along `exit`:

1. **Sub-location Override (Always `7` days)**:
   If `exit != nil` and ANY of:
   - `exit.Direction == DirIn (9)`
   - `exit.IsSublocation == true`
   - Origin `Place.Terrain.IsSublocation()` (`City [9]`, `Castle [10]`, `Tower [11]`)
   - Destination `Place.Terrain.IsSublocation()`
   -> return `7`.
2. **Exit Base Override**:
   If `exit != nil && exit.BaseDays > 0` -> return `exit.BaseDays`.
3. **Vehicle Override**:
   If any member in `StackMembers(id)` has `Kind == KindVehicle`:
   -> return `vehicle.TravelDays` (fallback `7` if `<= 0`).
4. **Slowest Stack Member**:
   Return `max(7, max over living members m in StackMembers(id) of SingleEntityTravelDays(m))`:

| Entity Kind / Class | Condition | Days |
|---|---|---:|
| `Unit` — Light Cavalry | `SkillLevel(Cavalry) >= 1 && Armor <= 3` | `7` |
| `Unit` — Med/Heavy Cavalry | `SkillLevel(Cavalry) >= 1 && Armor >= 4` | `14` |
| `Unit` — Light Infantry | `SkillLevel(Cavalry) == 0 && Armor <= 3` | `14` |
| `Unit` — Medium Infantry | `SkillLevel(Cavalry) == 0 && 4 <= Armor <= 6` | `21` |
| `Unit` — Heavy Infantry | `SkillLevel(Cavalry) == 0 && Armor >= 7` | `28` |
| `Thing` — Portable | `Thing == nil \|\| Thing.Portable == true` | `0` |
| `Thing` — Trade Good / Heavy | `Thing.TravelDays > 0` else default | `Thing.TravelDays` (default `28`) |
| `Vehicle` | `Vehicle.TravelDays > 0` else default | `Vehicle.TravelDays` (default `7`) |
| Other | — | `7` |

- `[GAP G2.1]` Terrain travel multipliers (e.g., mountains, swamp, winter) are deferred.

### `CanEnterOcean(state, id) -> bool` (`LOCKED`)

Determines whether `StackMembers(id)` may enter a `Place` with `Terrain == TerrainOcean (1)`:
1. If any member has `Kind == KindVehicle` -> `true`.
2. Otherwise, `true` iff there is at least one living `KindUnit` member AND **every** living `KindUnit` member in the stack has `SkillLevel(Swimming) >= 1`.

---

## 2. Stack Desertion

### `ExtractDeserter(entity)` (`LOCKED`)

Invoked immediately at `MOVE`/`ATTACK` start when `entity.StackParent != 0`:

1. Record `oldParent = entity.StackParent` and `oldRoot = StackRoot(entity.ID)`.
2. **Splice Out**: For every `childID` in `StackChildren(entity.ID)`, set `child.StackParent = oldParent` (`A > B > C` becomes `A > C` plus solo `B`).
3. Set `entity.StackParent = 0`.
4. **Morale Penalty**: For every living `m` in `StackSubtree(oldRoot)`:
   - If `m.Unit != nil`: `m.Unit.Morale = ClampMorale(m.Unit.Morale - 20)` (`DesertionMorale`).
   - Log desertion message to `m` and to `entity`.

---

## 3. Encounters, Combat, Capture & Booty

### `CheckEncounter(mover, destID, isAttack) -> (blockerID, blocked)` (`LOCKED` stub trigger)

Checked upon arrival at `destID` in `MOVE` (`isAttack=false`) and `ATTACK` (`isAttack=true`):
1. Collect unique `StackRoot(occID)` for all `Occupants(destID)` excluding `mover.ID`, sorted ascending.
2. For each opposing root `opp` (skip `KindThing`, dead, or same non-zero `UltimateLord`):
   - `myAtt = EffectiveAttitude(mover.ID, opp.ID)`
   - `oppAtt = EffectiveAttitude(opp.ID, mover.ID)`
   - Trigger if `myAtt == Hostile || oppAtt == Hostile || (isAttack && myAtt == Neutral)`.
3. Return the first triggering `opp.ID` (lowest `EntityID`).

### `ResolveCombat` (`STUBBED` / `[GAP G4.1–G4.5]`)

- **Current MVP Behavior**: Logs `"combat: not implemented (vs Entity <id> ...)"` to mover, blocker, and engine log; **blocks entry** (mover stack remains in origin `Place`).
- **Preserved Mechanical Rules for Full Implementation**:
  - **Stack Participation**: Attacks against any stack member engage the whole stack. Stack-top entity's `Military Tactics`, `Naval Tactics`, and `Military Leadership` apply to the stack.
  - **Modifiers**: Unit `Count`, combat skills (`Archery`, `Cavalry`, `Melee`), `Armor`, `Terrain`, `Species`, stack cohesion, command skills, and `Place.Walls` (added to defender armor).
  - **Armor Benchmarks**: `Armor 5` cuts wounds nearly in half; an `Armor 9` individual cannot be killed in army combat (only duels or skilled assassins).
  - **Blocked Entry**: Taking significant losses cancels entry into the destination province.
  - **Combat Throttle**: A unit can fight a specific enemy unit at most **once per Lune** in a given province due to movement (non-movement orders may still trigger combat).
  - **Duels & Assassination** `[GAP G4.2]`: Martial or magical duels attempt to isolate a target unit from its stack.
  - **Capture & Prisoners** `[GAP G4.5]`: `USE`ing a combat skill against an individual may capture them (`CaptiveOf`); doing so >1 time in a turn risks killing them. Prisoners attempt escape weekly.
  - **Booty** `[GAP G4.4]`: Victor automatically takes a share of defeated opponent's wealth (scaling with terrain and followers' loyalty); remainder goes to local peasants (later extractable via `TAX`/`PILLAGE`).
  - **Morale & Rout** `[GAP G4.3]`: Morale (`0..100`) drops on losses/desertion; rout threshold and recovery formula deferred.

---

## 4. Control Transfer & Loyalty

### `ConvertEntity(target, actor, resetLoyalty, cause)` (`LOCKED`)

Invoked when hostile `PERSUADE` or `TERRORIZE` reduces a non-player `target.Loyalty <= 0`:

1. Record `oldLord = target.Lord`.
2. Check `canTake`:
   - `actor.CanHaveSubordinates()` (`Kind != KindThing && !IsDead()`)
   - `actor.ID` is NOT in `ControlSubtree(target.ID)` (cycle guard)
   - `len(Subordinates(actor.ID)) < MaxSubordinates (5)`
3. **If `canTake`**:
   - `target.Lord = actor.ID`
   - `target.Loyalty = resetLoyalty` (`15` for `PERSUADE`, `10` for `TERRORIZE`)
   - Note: `target`'s entire subordinate subtree automatically transfers with `target` (since subordinates point to `target.ID`).
4. **Else (Overflow / Free Agent)**:
   - `target.Lord = 0`
   - `target.Loyalty = 0`
5. Log conversion to `actor`, `target`, and (if `oldLord != 0 && oldLord != actor.ID`) `oldLord`.

---

## 5. Garrison Trigger

### `TriggerGarrisons(actor)` (`LOCKED`)

Invoked when `actor` executes `TERRORIZE` (and intended for `PILLAGE` once implemented):

1. Let `actorUlt = UltimateLord(actor.ID)`.
2. For each `occID` in `Occupants(actor.Location)` (`occID != actor.ID`):
   - Skip if `!occ.Garrison || occ.IsDead()`.
   - Skip if `actorUlt != 0 && UltimateLord(occ.ID) == actorUlt` (allies do not trigger).
   - If `occ.Attitudes[actor.ID] != Hostile (3)`:
     - `occ.SetAttitude(actor.ID, Hostile)`
     - Log trigger to `occ` and `actor`.

---

## 6. Entity ID & Name Allocation

### `AllocateEntityID() -> EntityID` (`LOCKED`)
1. Start at `id = max(1, State.Meta.NextEntityID)`.
2. Increment `id` while `State.Entities[id] != nil`.
3. Set `State.Meta.NextEntityID = id + 1` and return `id`.

### `ResolveFormedUnitName(creatorID, newID) -> string` (`LOCKED`)
1. If `pendingNames[creatorID]` is non-empty, pop the front `candidate` (FIFO):
   - If trimmed `candidate != ""` and no existing entity has `EqualFold(Name, candidate)`: return `candidate`.
   - Else log collision note to `creatorID` and fall through.
2. Fallback: try `"Unit <newID>"`; if taken (case-insensitive), try `"Unit <newID>-2"`, `"Unit <newID>-3"`, ... until unique.

---

## 7. Observation & Spotting

### `ObservePlace(observer, showExits)` (`LOCKED` MVP bypass / `[GAP G7.1]`)

- **Current MVP Visibility (`STUBBED` spotting)**:
  - Reveals current `Place` terrain, population, walls (if `> 0`), lord colors (if `Lord != 0`), market entries, and **all** other living occupants in `Occupants(observer.Location)` (including kind/count/species/armor, lord colors, and `StackParent`).
  - Emits exits iff `showExits == true` (on first visit via `MarkVisited(placeID)`, on explicit `EXPLORE`, or on character setup).
  - Exact formatting is specified in [io.md](io.md#place-observation-block-observeplaceobserver-showexits).
- **Full Spotting Rules (`[GAP G7.1]`)**:
  - Runs on-demand during actions, during weekly combat phase, on `EXPLORE`, and at End-of-Lune.
  - Concealment (`Stealth`, `Illusions`, `Intrigue`) opposes detection (`Stealth`, `Tracking`, `Scrying`, `Lore`).
  - Determines whether entities are seen, whether colors/skills/attitudes are revealed, and market price/volume accuracy (`Trading`, `Herbalist`, `Scribe`, `Pottery`).
  - Extremely sneaky entities automatically conceal their colors (`Lord`).
  - **Stack Stealth/Theft**: All units in a stack participate; units with `Stealth == 0` add no theft skill and raise detection risk, though their combat skills still defend if caught.

---

## 8. Training, Maintenance & Deferred Subsystems

### 8.1 Skill Study & Maintenance Costs (`LOCKED`)

- **Proficiency Range**: `0..10` (`MaxSkillLevel = 10`). Tier labels: Combat (`1` Green, `2` Trained, `3` Veteran, `4` Elite, `>6` Heroic); Magic (`3` Apprentice complete, `6–7` Mastery).
- **Skill Cost Ranks**:
  - `MagicCostRank(skill)` (`1..10`): `Magic Resistance (1)` -> `Fire (2)` -> `Earth (3)` -> `Air (4)` -> `Water (5)` -> `Scrying (6)` -> `Necromancy (7)` -> `Gatecraft (8)` -> `Illusions (9)` -> `Summoning (10)`.
  - `NonMagicCostRank(skill)` (`1..25`): `int(skill)` for `1..25`; `int(skill) - 40` for `50..52` (`10..12`); `10` for `65` (`Swimming`).
- **`StudyCost(skill, currentLevel, count, days) -> int`**:
  - Returns `0` if `!skill.IsValid() || count <= 0 || days <= 0`.
  - **L0 -> L1 (`currentLevel <= 0`)**:
    - `base28 = 100 * MagicCostRank(skill)` (`100..1000`) if `skill.IsMagic()`, else `20 + NonMagicCostRank(skill)` (`21..45`).
    - Return `max(1, (base28 * count * days) / 28)` (prorated by `days / 28`, scaled by `count`).
  - **L1+ (`currentLevel >= 1`)**:
    - `weekly = 5 * MagicCostRank(skill)` (`5..50`) if `skill.IsMagic()`, else `2 + NonMagicCostRank(skill) / 9` (`2..4`).
    - `weeks = (days + 6) / 7` (`ceil(days / 7)`).
    - Return `weekly * weeks * count`.
- **`StudySuccessChance(currentLevel, days) -> float64`**:
  - `0.0` if `currentLevel >= 10 || days <= 0`.
  - Else `clamp((1.0 - 0.10 * currentLevel) * (days / 28.0), 0.0, 1.0)` (`0->1` over `28d` = `1.0`; `9->10` over `28d` = `0.10`; shorter/longer durations scale linearly).
- **Cavalry L0 -> L1 Horse Prerequisite**:
  - Requires `>= Actor.Unit.Count` total horses across direct stack children (`StackChildren(Actor.ID)` in ascending `EntityID` order), accepting both `KindThing` (`Thing.CommodityID == CommodityHorse (1)`, quantity `Thing.Quantity()`) and living `KindUnit` (`Unit.Species == SpeciesHorse (1)`, quantity `Unit.Count`).
  - Consumes `Actor.Unit.Count` horses upfront at `STUDY` start; if a child entity is fully consumed, any silver it holds transfers to `Actor`, its `StackChildren` splice up to `Actor.ID`, and the entity is deleted (`KindThing`) or marked `Dead = true, Count = 0, StackParent = 0` (`KindUnit`).
- **`MonthlyMaintenanceCost(entity) -> int`** (basis for `ARMOR` weekly retraining and End-of-Lune Phase 2 upkeep):
  - `0` if non-`Unit` or `Count <= 0`.
  - `armor = max(1, Unit.Armor)`.
  - `perFigure = armor + sum(level * armor for non-magic skills with level > 0) + sum(5 * level * armor for magic skills with level > 0)`.
  - Return `perFigure * Unit.Count`.
- **`UnitMonthlyUpkeep(entity) -> int`** (End-of-Lune Phase 2 upkeep due):
  - `0` if `entity == nil || entity.Kind != KindUnit || entity.Unit == nil || entity.IsDead() || entity.Unit.Count <= 0 || entity.Unit.IsIllusion`.
  - If `entity.Unit.IsMercenary`: returns `entity.Unit.MercenarySalary` if `> 0`, else `2 * MonthlyMaintenanceCost(entity)`.
  - Else: returns `MonthlyMaintenanceCost(entity)`.
- **`ArmorRetrainWeekCost(entity) -> int`**:
  - `0` if unsworn player character (`IsPlayer() && Lord == 0`).
  - Else `MonthlyMaintenanceCost(entity)` (`* 5` if `Species == SpeciesUndead`).
- **`GovernanceSkillLevel(actor, terrain) -> int`** (used by `TAX`):
  - Primary terrain skill: `City -> Administration`; `Castle`/`Tower -> Stewardship`; `Steppe -> max(Farming, Herding)`; `Forest -> Forestry`; `Hills -> max(Herding, Tracking)`; `Mountains -> Mining`; other non-Ocean -> `max(Administration, Tracking)`.
  - Return `max(primary, actor.SkillLevel(Administration) / 2)`.

### 8.2 Special Magic Units (`[GAP G7.2]`)
- **Illusions (`IsIllusion`)**: Have a `Lord` and accept orders. `MOVE` always works. Orders requiring real power (combat, skill `USE`, selling) evaporate the illusion (except high-level near-real illusions). Can represent Units or Things, or conceal real forces. Cannot `RECRUIT` (`LOCKED`).
- **Undead (`SpeciesUndead`)**: Slow; hindered by running water; decay over time; replenished by battles or raiding high-population places; generally disliked by NPCs; very expensive to change `ARMOR`.
- **Demons (`SpeciesDemon`)**: High combat power, expensive maintenance, reliable while binding holds; rebel and turn `Hostile` (including against summoner) when binding weakens/expires or unpaid. `Armor` is immutable.

### 8.3 Economy & Markets (`[GAP G6.5]`)
- **Bazaar Market**: Imperfect market for luxury trade goods; prices drift with supply, demand, and provincial economic health.
- **Trade Pioneering**: `SELL`ing an unlisted commodity may succeed (especially for distant goods) or fail.
- **Governance Skills (`LOCKED` for `TAX`)**: `Administration`, `Farming`, `Herding`, `Stewardship`, `Tracking`, `Forestry`, and `Mining` boost `TAX` yield (`+10%`/level) and raise safe taxation severity (`2 + govLevel / 2`).
