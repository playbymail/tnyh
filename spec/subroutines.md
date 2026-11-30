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

### `CheckEncounter(mover, destID, isAttack, fought) -> (blockerID, blocked)` (`LOCKED`)

Checked upon arrival at `destID` in `MOVE` (`isAttack=false`) and `ATTACK` (`isAttack=true`):
1. Collect unique `StackRoot(occID)` for all `Occupants(destID)` excluding `mover.ID`, sorted ascending.
2. For each opposing root `opp` (skip `KindThing`, dead, already in `fought`, `Throttled(mover, opp, destID)`, or same non-zero `UltimateLord`):
   - `myAtt = EffectiveAttitude(mover.ID, opp.ID)`, `oppAtt = EffectiveAttitude(opp.ID, mover.ID)`.
   - Trigger if `(myAtt == Hostile || (isAttack && myAtt == Neutral)) && Spots(mover, opp)`.
   - Else trigger if `oppAtt == Hostile && Spots(opp, mover)`; the blocking stack is then revealed: `Reveal(mover, opp)` (see §7.2).
   - Spot rolls happen only when the attitude part of a condition holds.
3. Return the first triggering `opp.ID` (lowest `EntityID`).

On arrival the mover fights each triggering stack in turn (`fought` starts empty; each blocker is added before its battle) until a battle returns `entered = false` (no movement) or no stack triggers (the stack enters).

### 3.1 Combat Tuning Table (`LOCKED` names; values tunable)

All numbers below live in one struct, `engine.CombatTuning` (`internal/engine/combat_rules.go`). Playtest retuning changes that literal and this table together; formulas reference these names only.

| Name | Default | Meaning |
|---|---:|---|
| `Terrain[t]` | see table below | `{Melee, Archery, Cavalry}` multipliers for battles in terrain `t` |
| `DefaultTerrain` | `{1, 1, 1}` | Multipliers for terrains missing from `Terrain` |
| `Species[s]` | Human `1`, Horse `0`, Undead `1`, Demon `1` | Figure value multiplier (missing = `1`); Undead/Demon pending `[GAP G7.2]` |
| `UnarmedValue` | `0.2` | Floor on a figure's skill value |
| `MoraleFactorFloor` | `0.5` | Value multiplier at Morale `0` (linear to `1.0` at `100`) |
| `TacticsBonusPerLevel` | `0.10` | Side strength bonus per Tactics level of the stack top |
| `MaxRounds` | `3` | Rounds per battle |
| `HitRate` | `0.10` | Hits per round as a fraction of side strength |
| `HitVariance` | `0.5` | Width of the uniform hit roll centered on `1.0` (`0.75..1.25`) |
| `ArmorImmune` | `9` | Effective armor with `0` kill chance |
| `MoraleLossPerLoss` | `40` | Morale lost per round per `100%` of starting figures lost that round |
| `BreakLossFraction` | `0.5` | Loss fraction at which a side routs |
| `RoutMorale` | `25` | Average morale below which a side routs |
| `RoutMoralePerLevel` | `3` | Rout threshold reduction per Military Leadership level of the stack top |
| `PursuitHitMult` | `1.0` | Pursuit hits vs a routed side, in normal rounds |
| `PursuitReductionPerLevel` | `0.10` | Pursuit reduction per Military Leadership level of the routed stack top |
| `RoutMoralePenalty` | `10` | Extra morale lost by each surviving unit of a routed side |
| `MoraleRecovery` | `10` | End-of-Lune morale regained by units below `DefaultMorale` |
| `MoraleRecoveryPerLevel` | `2` | Extra recovery per Military Leadership level of the unit's stack top |
| `BootyShare[t]` | see table below | Victor's share of the loser's dropped silver in terrain `t` |
| `DefaultBootyShare` | `0.5` | Share for terrains missing from `BootyShare` |
| `BootyLoyaltyFloor` | `0.5` | Loyalty factor when the victor's followers have loyalty `0` |
| `PeasantSpendRate` | `0.25` | Fraction of `PeasantSilver` spent or hidden each End of Lune (rounded up) |

| Terrain | Melee | Archery | Cavalry |
|---|---:|---:|---:|
| Steppe, Desert | `1.0` | `1.0` | `1.5` |
| Forest, Swamp | `1.25` | `0.75` | `0.5` |
| Hills | `1.0` | `1.25` | `0.75` |
| Mountains | `1.0` | `1.25` | `0.25` |
| River | `1.0` | `1.0` | `0.75` |
| City, Castle, Tower | `1.0` | `1.0` | `0.5` |
| Ocean | `1.0` | `1.0` | `0` |

| Terrain | `BootyShare` |
|---|---:|
| Steppe, Desert | `0.7` |
| River | `0.6` |
| Forest, Swamp, Hills, Mountains | `0.5` |
| City, Castle, Tower | `0.4` |
| Ocean | `0.6` |

### 3.2 `ResolveCombat(mover, blocker, dest, arrival) -> entered` (`LOCKED`)

- **Sides**: attacker = living `KindUnit` members of `StackSubtree(mover.ID)`; defender = living `KindUnit` members of `StackSubtree(blocker.ID)`. Other stacks never join (allied or not). Things, Vehicles, and Places add nothing. `start` = total `Count` per side.
- **Terrain & Naval**: battles use `dest.Place.Terrain`. A battle is naval iff `dest` is `Ocean`: it uses `Naval Tactics` instead of `Military Tactics` (ships add nothing until `[GAP G2.3]`).
- **Command Skills**: taken from each side's root (`mover`, `blocker`) at battle start: `tactics` (Military or Naval Tactics) and `leadership` (Military Leadership).
- **Throttle**: before round 1, records every `(attackerUnit, defenderUnit, dest.ID)` pair (unordered) in the Runner's per-turn set (one turn = one Lune; not persisted). `Throttled(mover, opp, place)` is `true` iff at least one living unit pair exists between `StackSubtree(mover)` and `StackSubtree(opp)` and every such pair is recorded.
- **Figure Value**: `FV(u) = Species[u] × max(UnarmedValue, Melee×T.Melee + Archery×T.Archery + Cavalry×T.Cavalry) × (MoraleFactorFloor + (1 − MoraleFactorFloor) × Morale / 100)`.
- **Strength**: `S = Σ Count(u) × FV(u) × (1 + TacticsBonusPerLevel × tactics)` over living units, recomputed each round.
- **Kill Chance**: `KC(u) = clamp((ArmorImmune − EffArmor) / (ArmorImmune − 1), 0, 1)`, `EffArmor = Armor + (u on defender side ? dest.Place.Walls : 0)`. Walls may make defenders immune.
- **Rounds** (up to `MaxRounds`, while both sides have living figures; all RNG via `Runner.rng` in this order):
  1. `attHits = S_att × HitRate × (1 − HitVariance/2 + HitVariance × rng)`, then `defHits` likewise (both from pre-round strength).
  2. Apply `attHits` to the defender, then `defHits` to the attacker: each living unit in side order receives `share = hits × Count(u) / sideCount`, loses `min(Count, floor(share × KC(u) + rng))` figures.
  3. A unit reaching `Count == 0` dies (§3.4).
  4. Each side's living units lose `round(MoraleLossPerLoss × killedThisRound / start)` morale.
  5. Rout check (§3.3) for both sides; the battle ends after this round if either routs.
- **Pursuit**: if exactly one side routed, the other deals `rollHits(S_winner) × PursuitHitMult × max(0, 1 − PursuitReductionPerLevel × loser.leadership)` hits to it (step 2 allocation), then every surviving unit of the routed side loses `RoutMoralePenalty` morale.
- **Outcome**: `entered = !mover.Dead && !att.routed && (def has no living figures || def.routed || att.lost/att.start < def.lost/def.start)`. A side with `start == 0` has loss fraction `1`. The defender never moves; a blocked mover stays in its origin. With `arrival == false` (weekly check) nobody moves and `entered` means the attacker won. After the outcome, booty is distributed (§3.5) with the attacker as winner iff `entered`.
- **Reports**: battle header (day, place, terrain, opponent, figure counts) to `mover` and `blocker`; per-unit `"Fought at <place> as <attacker|defender>: count <n>, morale <m>"` or `"Killed in battle at <place>"`; outcome line (arrival: `entered` / `entry blocked`; weekly: `attacker won` / `defender held`; both sides' losses, `routed` flags) to `mover`, `blocker`, and `engine.log`; per-round numbers to `engine.log`.

### 3.3 Morale & Rout (`LOCKED`)

- A side routs after a round iff it has living figures and either `lost / start >= BreakLossFraction` or its figure-weighted average morale `< RoutMorale − RoutMoralePerLevel × leadership`.
- Morale recovers only at End of Lune (see [lifecycle.md](lifecycle.md#44-end-of-lune-pipeline--day-28)); low morale lowers figure value through `MoraleFactorFloor`.

### 3.4 Death in Combat (`LOCKED`)

- `Count = 0`, `Dead = true`, `StackParent = 0`. Applies to player characters too.
- Its stack children (`StackChildren`) are spliced: `KindThing` children drop loose (`StackParent = 0`); other children move up to the dead unit's former `StackParent` (or `0`).
- Its silver is dropped as booty (§3.5). Followers are released in End-of-Lune Phase 3b.

### 3.5 Booty (`LOCKED`)

Run once per battle after the outcome, with `winner` and `loser` sides:
- **Dropped silver**: for every unit `u` on a side, `killed = startCount(u) − Count(u)` (pursuit losses included); `dropped(u) = floor(Silver(u) × killed / startCount(u))` is removed from `u`. `own` = total dropped by the winner's units; `loot` = total dropped by the loser's units. Only the loser's units log `"Lost <n> silver on the field at <place>"`.
- **Recipient**: the winner's root if it survived, else its first surviving unit in `StackSubtree` pre-order, else none.
- **Split** (when a recipient exists):
  - `avgLoyalty` = figure-weighted `Loyalty` of the winner's surviving units; `IsPlayer` units and an unsworn root (`Lord == 0`) count as `100`.
  - `share = BootyShare[terrain] × (BootyLoyaltyFloor + (1 − BootyLoyaltyFloor) × avgLoyalty / 100)`.
  - `looted = floor(loot × share)`; the recipient gains `own + looted` and logs `"Booty at <place>: collected <n> silver (<own> recovered, <looted> looted)"`.
  - `toPeasants = loot − looted`.
- **No recipient**: `toPeasants = own + loot`.
- **Peasants**: `dest.Place.PeasantSilver += toPeasants`, except at `Ocean`, where it is lost at sea.
- `engine.log` records the split.

### 3.6 Deferred Combat Rules

- **Duels & Assassination** `[GAP G4.2]`: Martial or magical duels attempt to isolate a target unit from its stack.
- **Capture & Prisoners** `[GAP G4.5]`: `USE`ing a combat skill against an individual may capture them (`CaptiveOf`); doing so >1 time in a turn risks killing them. Prisoners attempt escape weekly.
- **Wounds** `[GAP G4.6]`: army combat kills figures and never adds `Wounds`.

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

### 7.1 Spotting Tuning Table (`LOCKED` names; values tunable)

All numbers live in one struct, `engine.SpottingTuning` (`internal/engine/spotting_rules.go`). Playtest retuning changes that literal and this table together.

| Name | Default | Meaning |
|---|---:|---|
| `Conceal.Stealth / Illusions / Intrigue` | `1.0 / 1.5 / 0.5` | Weight of each skill in a unit's concealment |
| `Detect.Tracking / Scrying / Stealth / Intrigue / Lore` | `1.0 / 1.5 / 0.5 / 0.5 / 0.5` | Weight of each skill in a unit's detection |
| `SizePenalty` | `0.5` | Concealment lost per doubling of the stack's figures |
| `BaseSpot` | `0.5` | Spot chance when detection equals concealment |
| `SpotPerLevel` | `0.10` | Spot chance change per level of `Detect − Conceal` |
| `MinSpot` / `MaxSpot` | `0.05` / `0.95` | Clamp on the spot chance |
| `ColorConcealLevel` | `5` | Own `Stealth + Intrigue` at which a unit hides its colors |

### 7.2 `Spots(observer, target) -> bool` (`LOCKED`)

Spotting is stack against stack: `oRoot = StackRoot(observer)`, `tRoot = StackRoot(target)`. Spotting a stack reveals every member.

- `UnitConceal(u) = Stealth×Conceal.Stealth + Illusions×Conceal.Illusions + Intrigue×Conceal.Intrigue`.
- `Conceal(root) = max UnitConceal(u) − SizePenalty × log2(figures)` over living `KindUnit` members of `StackSubtree(root)`; `0` when there are none.
- `UnitDetect(u) = max(Tracking×Detect.Tracking, Scrying×Detect.Scrying, Stealth×Detect.Stealth, Intrigue×Detect.Intrigue, Lore×Detect.Lore)`; `Detect(root)` = max over living units.
- **Always seen (no roll)**: `oRoot == tRoot`; same non-zero `UltimateLord`; or `Conceal(tRoot) <= 0` (Places, loose Things/Vehicles, and stacks with no concealment skill).
- **Otherwise**: `chance = clamp(BaseSpot + SpotPerLevel × (Detect(oRoot) − Conceal(tRoot)), MinSpot, MaxSpot)`; `seen = rng < chance` (`Runner.rng`). The result is cached per `(oRoot, tRoot, week = clock / 7)` in the Runner (not persisted) and reused for the rest of that week. Each roll is logged to `engine.log`.
- **`Reveal(observer, target)`**: sets the cache entry for the current week to `true`.
- **`ColorsVisible(observer, u)`**: `true` iff `u.Stealth + u.Intrigue < ColorConcealLevel`, or same non-zero `UltimateLord`, or `Detect(oRoot) >= u.Stealth + u.Intrigue`.

### 7.3 `ObservePlace(observer, showExits)` (`LOCKED`)

- Reveals current `Place` terrain, population, walls (if `> 0`), damage (if `> 0`), lord colors (if `Lord != 0`), and market entries.
- Lists each other living occupant in `Occupants(observer.Location)` for which `Spots(observer, occupant)`; a `KindUnit` occupant's colors are shown only if `ColorsVisible(observer, occupant)`.
- Emits exits iff `showExits == true` (on first visit via `MarkVisited(placeID)`, on explicit `EXPLORE`, or on character setup).
- Exact formatting is specified in [io.md](io.md#place-observation-block-observeplaceobserver-showexits).
- Spotted stacks are not told they were spotted.

### 7.4 Deferred Observation Rules (`[GAP G7.3]`)

- Revealing probable skills and attitudes of spotted entities.
- Market price/volume accuracy (`Trading`, `Herbalist`, `Scribe`, `Pottery`).
- Scrying into nearby provinces and piercing illusions beyond the concealment formula.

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
