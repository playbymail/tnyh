# Order Transitions

Every command is specified as a state transition: `(State, Actor, Params) -> (State', Logs)`.

- **General Rule (Timed Orders)**: `KindThing` entities cannot execute any timed (`duration > 0`) order (`startTimed` fails immediately and logs `"Things cannot execute timed orders"`). Only `0`-day `JOIN` and `DROP` are permitted for `Thing`s (`DECLARE`, `SWEAR`, `PAY`, `FORM`, `GARRISON` explicitly reject `KindThing` or no-op as noted below).
- **General Rule (Failure)**: A failed order never aborts remaining orders in `Actor.PendingOrders`; the entity immediately advances to its next queued order (except `FORM`, which explicitly discards `num_orders` delegated orders on failure).
- **General Rule (Parameters)**: Up to 4 integer params (`p0..p3`); omitted trailing params default to `0`.

---

## Command Index

Unused IDs: `7`, `13`, `17`, `22`.

| ID | Verb | Phase | Default Duration | Status |
|---:|---|---|---:|---|
| `0` | `HOLD` | Timed | `7d` | `LOCKED` |
| `1` | `MOVE` | Timed | `TravelDays` (`7..28d`) | `LOCKED` |
| `2` | `ATTACK` | Timed | `TravelDays` (`7..28d`) | `LOCKED` |
| `3` | `USE` | Timed | `28d` (varies) | `STUBBED` |
| `4` | `TAKE` | Timed | `7d` | `LOCKED` |
| `5` | `DROP` | `0`-day | `0d` | `LOCKED` |
| `6` | `JOIN` | `0`-day | `0d` | `LOCKED` |
| `8` | `STUDY` | Timed | `p1` if `> 0` else `28d` | `LOCKED` |
| `9` | `WORK` | Timed | `7d` | `LOCKED` |
| `10` | `BUY` | Timed | `7d` | `STUBBED` |
| `11` | `SELL` | Timed | `7d` | `STUBBED` |
| `12` | `FOLLOW` | Timed | `28d` (varies) | `STUBBED` |
| `14` | `EXPLORE` | Timed | `7d` | `LOCKED` |
| `15` | `PERSUADE` | Timed | `7d` | `LOCKED` |
| `16` | `SWEAR` | `0`-day | `0d` | `LOCKED` |
| `18` | `PAY` | `0`-day | `0d` | `LOCKED` |
| `19` | `DECLARE` | `0`-day | `0d` | `LOCKED` |
| `20` | `RECRUIT` | Timed | `14d` | `LOCKED` |
| `21` | `FORM` | `0`-day | `0d` | `LOCKED` |
| `23` | `PILLAGE` / `TAX` | Timed | `7d` | `LOCKED` |
| `24` | `EXECUTE` | Timed | `28d` | `STUBBED` |
| `25` | `TERRORIZE` | Timed | `7d` | `LOCKED` |
| `26` | `WAIT` | Timed | `p0` if `> 0` else `7d` | `LOCKED` |
| `27` | `ARMOR` | Timed | `7d` (per step if raising) | `LOCKED` (`Place.Walls` `[GAP G3.7]`) |
| `28` | `TELL` | `0`-day | `0d` (varies) | `STUBBED` |
| `29` | `GARRISON` | `0`-day | `0d` | `LOCKED` |
| — | `CANCEL` | Ingestion | Meta | `LOCKED` |

---

## 1. Movement & Idle Orders

### `0` `HOLD`
- **Signature**: `HOLD` | **Duration**: `7` days | **Status**: `LOCKED`
- **Intent**: Remain in current location for 1 week (equivalent to `MOVE 0`).
- **Preconditions**: `Actor.Kind != KindThing`.
- **State Mutations**: None.
- **Reports**: Logs `"Held position in place <Location>"` on completion.

### `26` `WAIT`
- **Signature**: `WAIT [Days]` | **Duration**: `Days` if `Days > 0` else `7` | **Status**: `LOCKED`
- **Intent**: Idle for a specified number of days (may span turns).
- **Preconditions**: `Actor.Kind != KindThing`.
- **State Mutations**: None.
- **Reports**: Logs `"Finished waiting (<days> days)"` on completion.

### `1` `MOVE` and `2` `ATTACK`
- **Signature**: `MOVE Direction [Dir2 Dir3 Dir4]` / `ATTACK [Direction]` | **Duration**: `TravelDays` (`7..28` days) | **Status**: `LOCKED`
- **Parse-Time Expansion**: Multi-direction parameters (`> 1` param) expand into sequential single-direction `MOVE`/`ATTACK` orders (skipping `0`s).
- **Intent**: Move `Actor` (and its stack if top-of-stack) along `Direction`. `MOVE` fights `Hostile` stacks; `ATTACK` fights `Hostile` and `Neutral` stacks.
- **Start Preconditions**:
  - `Actor.Kind` not in `{KindPlace, KindThing}`.
  - If `Direction == 0`: degenerates to 7-day `HOLD`.
  - `exit = PlaceExit(Actor.Location, Direction)` exists; `dest = Entities[exit.DestID]` is a valid `Place`.
  - **Side Effect Before Ocean Check**: If `Actor.StackParent != 0`, immediately invokes `ExtractDeserter(Actor)` (see [subroutines.md](subroutines.md#2-stack-desertion)).
  - If `dest.Place.Terrain == TerrainOcean`, `CanEnterOcean(State, Actor.ID)` must be `true`.
  - Duration = `TravelDays(State, Actor.ID, exit)`.
- **Completion Preconditions & Mutations**:
  - Re-verify `exit` and `dest` exist (abort without moving if gone).
  - Repeatedly run `CheckEncounter(Actor, dest.ID, isAttack=(cmd == ATTACK), fought)` and `ResolveCombat(Actor, blocker, dest)` for each triggering stack (see [subroutines.md](subroutines.md#3-encounters-combat-capture--booty)):
    - If any battle returns `entered = false`: **no movement**.
  - Else move entire subtree: for every living `m` in `StackSubtree(Actor.ID)`:
    - `m.Location = dest.ID`.
  - If `Actor.MarkVisited(dest.ID) == true` (first visit): invoke `ObservePlace(Actor, showExits=true)`.
- **Reports**: Logs departure on start; logs arrival to `Actor` and `"Moved with <Actor>"` to stack subordinates on completion.
- **Gaps**: `[GAP G2.1]` terrain travel multipliers.

---

## 2. Stack & Inventory Orders

### `5` `DROP`
- **Signature**: `DROP [Unit]` | **Duration**: `0` days | **Status**: `LOCKED`
- **Intent**: Detach caller or a stacked descendant from a stack cleanly (without triggering desertion).
- **Preconditions**:
  - `Actor.Kind != KindPlace`.
  - If `Unit == 0`: if `Actor.StackParent == 0`, logs no-op and returns.
  - If `Unit != 0`: `Unit != Actor.ID` and `IsInSubstack(Actor.ID, Unit)` must be `true`.
- **State Mutations**:
  - If `Unit == 0`: `Actor.StackParent = 0` (brings `Actor`'s own sub-stack along).
  - If `Unit != 0`: `Entities[Unit].StackParent = 0` (brings `Unit`'s sub-stack along).
- **Reports**: Logs detachment to both actor and detached/former-parent entity.

### `6` `JOIN`
- **Signature**: `JOIN Stack` | **Duration**: `0` days | **Status**: `LOCKED`
- **Intent**: Stack `Actor` (and its entire sub-stack) directly beneath friendly entity `Stack`.
- **Preconditions**:
  - `Actor.Kind != KindPlace`.
  - `target = Entities[Stack]` exists, `target.Kind != KindPlace`, `!target.IsDead()`, `target.ID != Actor.ID`.
  - `target.Location == Actor.Location`.
  - `!IsInSubstack(Actor.ID, target.ID)` (cycle guard).
  - `EffectiveAttitude(target.ID, Actor.ID) == Friendly (1)`.
- **State Mutations**:
  - `Actor.StackParent = target.ID` (implicitly detaches from prior parent if already stacked).
- **Reports**: Logs join to `Actor` and `target`.

### `4` `TAKE`
- **Signature**: `TAKE Thing` | **Duration**: `7` days | **Status**: `LOCKED`
- **Intent**: Pick up an unstacked ("lying loose") `Thing` in the current place.
- **Start & Completion Preconditions**:
  - `Actor.Kind` not in `{KindPlace, KindThing}`.
  - `target = Entities[Thing]` exists, `target.Kind == KindThing`, `target.Location == Actor.Location`, `target.StackParent == 0`.
- **State Mutations (on completion)**:
  - `target.StackParent = Actor.ID`.
- **Reports**: Logs pickup to `Actor`.

---

## 3. Control, Diplomacy & Loyalty Orders

### `19` `DECLARE`
- **Signature**: `DECLARE [Entity] Opinion` | **Duration**: `0` days | **Status**: `LOCKED`
- **Intent**: Set default world attitude (`Entity == 0`) or explicit attitude toward `Entity`.
- **Preconditions**:
  - `Opinion` in `{1 (Friendly), 2 (Neutral), 3 (Hostile)}`.
  - If `Entity != 0`: `Entities[Entity]` exists.
- **State Mutations**:
  - If `Entity == 0`: `Actor.DefaultAttitude = Opinion`.
  - Else: `Actor.Attitudes[Entity] = Opinion`.
- **Reports**: Logs attitude change to `Actor`.

### `29` `GARRISON`
- **Signature**: `GARRISON [State]` | **Duration**: `0` days | **Status**: `LOCKED`
- **Intent**: Toggle automatic hostility response to `PILLAGE` or `TERRORIZE` in `Actor.Location`. (Strictly ID `29`; original detail text typo `28` ignored.)
- **Preconditions**: `Actor.Kind` not in `{KindThing, KindPlace}`.
- **State Mutations**: `Actor.Garrison = (State != 0)`.
- **Reports**: Logs `"Garrison state set ON/OFF"`.

### `16` `SWEAR`
- **Signature**: `SWEAR [LordEntity]` | **Duration**: `0` days | **Status**: `LOCKED`
- **Intent**: Voluntarily transfer allegiance of `Actor` (and implicitly its subordinate subtree) to `LordEntity`, or become a free agent.
- **Preconditions**:
  - `Actor.Kind != KindThing`.
  - **Mercenary Restrictions**: If `Actor.Unit != nil && Actor.Unit.IsMercenary`:
    - If `Actor.Lord != 0` and `Entities[Actor.Lord]` is also a mercenary -> **fail** (only the mercenary commander may be sworn).
    - If `LordEntity != 0` and `Entities[LordEntity]` is a mercenary -> **fail** (mercenaries may only swear to non-mercenaries).
  - If `LordEntity != 0 && LordEntity != Actor.ID`:
    - `newLord = Entities[LordEntity]` exists and `newLord.CanHaveSubordinates()`.
    - `LordEntity` not in `ControlSubtree(Actor.ID)` (cycle guard).
- **State Mutations**:
  - If `LordEntity == 0 || LordEntity == Actor.ID`: `Actor.Lord = 0`.
  - Else if `Actor.Lord != LordEntity && len(Subordinates(LordEntity)) >= MaxSubordinates (5)`:
    - **Overflow to Free Agent**: `Actor.Lord = 0`.
  - Else: `Actor.Lord = LordEntity`.
  - *(Note: `Actor.Loyalty` is not reset by `SWEAR`; Things stacked under `Actor` remain stacked under `Actor`.)*
- **Reports**: Logs allegiance change to `Actor`, `newLord`, and `oldLord` (if changed).

### `15` `PERSUADE`
- **Signature**: `PERSUADE Entity [Skill] [Bribe]` | **Duration**: `7` days | **Status**: `LOCKED`
- **Intent**: Strengthen loyalty of a friendly entity or erode/convert loyalty of a foreign entity via skill + optional silver bribe. Targets a single entity, never a stack.
- **Start Preconditions**:
  - `Actor.Kind != KindThing`.
  - `target = Entities[Entity]` exists, `target.Kind != KindThing`, `!target.IsDead()`, `SameLocation(Actor, target)`.
- **Completion Behavior & State Mutations**:
  - Re-verify `target` exists, `target.Kind != KindThing`, `!target.IsDead()`, `SameLocation(Actor, target)`.
  - **Bribe Transfer** (happens even if `target.IsPlayer()`):
    - If `Bribe > 0` and `Actor.Silver() > 0`: `actualBribe = min(Bribe, Actor.Silver())`; `Actor.AddSilver(-actualBribe)`; `target.AddSilver(actualBribe)`.
  - **PC Immunity**: If `target.IsPlayer()`: log attempt + `actualBribe` to both `Actor` and `target`; **stop** (no loyalty/lord mutation).
  - **Power Calculation**:
    - `skillScore = (2 * SkillLevel(Skill) if Skill.IsValid()) + (SkillLevel(Oratory) if Skill != Oratory) + (SkillLevel(Courtliness) if Skill != Courtliness)`
    - `bribeBonus = floor(sqrt(actualBribe / 10.0))` (if `actualBribe > 0`, else `0`)
    - `delta = 2 + skillScore / 2 + bribeBonus`
  - **Same-Day Batching**: Accumulate `delta` into `batch[(target.ID, UltimateLord(Actor.ID))]`, tracking `BestPersuaderID` (highest individual `delta`, tie-break lowest `EntityID`).
  - **Batch Flush** (after all timed completions on day `clock`, sorted by `(TargetID, UltimateLordID)`):
    - Let `targetUlt = UltimateLord(target.ID)`.
    - If `targetUlt != 0 && targetUlt == batchKey.UltimateLordID` (friendly):
      - `target.Loyalty = ClampLoyalty(target.Loyalty + totalDelta)`
    - Else (hostile):
      - `target.Loyalty -= totalDelta`
      - If `target.Loyalty <= 0`: call `ConvertEntity(target, bestPersuader, PersuadeFlipScore=15, "persuasion")`.
- **Reports**: Logs persuasion power, loyalty delta, conversion, or subversion alert to `target.Lord`.

### `25` `TERRORIZE`
- **Signature**: `TERRORIZE [Target] [Severity] [Mode]` | **Duration**: `7` days | **Status**: `LOCKED` (`Mode` currently unused)
- **Intent**: Coerce loyalty/control via combat power and severity (`1..10`); triggers local garrisons and depopulates Places at high severity.
- **Start Preconditions**:
  - `Actor.Kind != KindThing`.
  - `targetID = Target` if `Target != 0` else `Actor.Location`.
  - `target = Entities[targetID]` exists, `target.Kind != KindThing`, `!target.IsDead()`, `SameLocation(Actor, target)`.
- **Completion Behavior & State Mutations**:
  - Clamp `severity` to `1..10`.
  - Re-verify `target` present and valid.
  - **Garrison Trigger**: Call `TriggerGarrisons(Actor)`.
  - **Population Damage**: If `target.Kind == KindPlace && severity > 3`:
    - `loss = (target.Place.Population * (severity - 3)) / 100`
    - `target.Place.Population = max(0, target.Place.Population - loss)`
  - **PC Immunity**: If `target.IsPlayer()`: log attempt to both; **stop**.
  - **Power Calculation**:
    - `combatPower = max(1, Actor.Unit.Count * (Melee + Archery + Cavalry))` (or `1` if non-`Unit`)
    - `delta = severity + min(10, combatPower / 10)`
  - **Loyalty / Conversion**:
    - If `UltimateLord(target.ID) != 0 && UltimateLord(target.ID) == UltimateLord(Actor.ID)` (friendly):
      - If `target.Loyalty < MaxTerrorLoyalty (79)`: `target.Loyalty = min(79, target.Loyalty + delta)` (never lowers loyalty if already `>= 79`).
    - Else (hostile):
      - `target.Loyalty -= delta`
      - If `target.Loyalty <= 0`: call `ConvertEntity(target, Actor, TerrorFlipScore=10, "terror")`.
- **Reports**: Logs population loss, loyalty change, conversion, or terror alert to `target.Lord`.

---

## 4. Unit Lifecycle & Silver Orders

### `18` `PAY`
- **Signature**: `PAY Entity Money [MoneyLeft]` | **Duration**: `0` days | **Status**: `LOCKED`
- **Intent**: Transfer silver to another entity in the same location while optionally retaining a floor (`MoneyLeft`).
- **Preconditions**:
  - `Actor.Kind` not in `{KindThing, KindPlace}`.
  - `Money >= 0`, `MoneyLeft >= 0`.
  - `target = Entities[Entity]` exists, `!target.IsDead()`, `target.Kind != KindPlace`, `target.ID != Actor.ID`, `target.Location == Actor.Location`.
  - **Mercenary Rule**: If `Actor.Unit.IsMercenary`, `target` must have `target.Unit.IsMercenary == true` and same non-zero `UltimateLord`.
  - Let `avail = Actor.Silver()`, `desired = (avail if Money == 0 else Money)`.
  - If `Money > 0 && MoneyLeft == 0 && avail < Money` -> **fail** (`insufficient silver`).
- **State Mutations**:
  - `actual = min(desired, max(0, avail - MoneyLeft))`
  - If `actual > 0`: `Actor.AddSilver(-actual)`; `target.AddSilver(actual)`.
- **Reports**: Logs transfer (or `0` silver retained) to `Actor`, and receipt to `target` if `actual > 0`.

### `21` `FORM`
- **Signature**: `FORM Armor [Species] [Silver] [NumOrders]` | **Duration**: `0` days | **Status**: `LOCKED`
- **Intent**: Create a new 1-member Human unit stacked beneath `Actor`, optionally transferring silver and delegating queued orders.
- **Formation Cost**: `cost = 500 + ((clamp(Armor, 1, 9) - 1) * 100) / 8` (`500` at Armor 1 .. `600` at Armor 9).
- **Preconditions**:
  - `Actor.Kind` not in `{KindThing, KindPlace}`.
  - `1 <= Armor <= 9`.
  - `Species == SpeciesHuman (0)` (Undead/Demons require magic).
  - `Silver >= 0`, `NumOrders >= 0`.
  - `len(Subordinates(Actor.ID)) < MaxSubordinates (5)`.
  - `Actor.Silver() >= cost`.
- **Failure Behavior (Special)**:
  - On **any** precondition failure above, discard `min(NumOrders, len(Actor.PendingOrders))` orders from the front of `Actor.PendingOrders` so `Actor` does not execute orders intended for the child unit.
- **State Mutations (on success)**:
  - `Actor.AddSilver(-cost)`
  - `actualGrant = min(Silver, max(0, Actor.Silver()))`; `Actor.AddSilver(-actualGrant)`
  - `newID = AllocateEntityID()`
  - `name = ResolveFormedUnitName(Actor.ID, newID)`
  - Pop `take = min(NumOrders, len(Actor.PendingOrders))` orders from front of `Actor.PendingOrders` into `delegated`.
  - Create `State.Entities[newID]`:
    - `Kind = KindUnit`, `Location = Actor.Location`, `Lord = Actor.ID`, `Loyalty = 45 (Indifferent)`, `DefaultAttitude = Neutral (2)`, `StackParent = Actor.ID`, `PendingOrders = delegated`, `VisitedPlaces = {Actor.Location: true}`.
    - `Unit = { Species: Human(0), Count: 1, Armor: Armor, Silver: actualGrant, Skills: nil, Morale: 75 }`.
  - Because zero-day round-robin re-reads `SortedEntityIDs()`, `newUnit` can execute delegated `0`-day orders on the same day.
- **Reports**: Logs creation to `Actor`, `newUnit`, and `engine.log`.

### `20` `RECRUIT`
- **Signature**: `RECRUIT NumberSought PayOffered` | **Duration**: `14` days | **Status**: `LOCKED`
- **Intent**: Recruit additional members matching `Actor`'s species, armor, and skills from local `Place.Population`.
- **Start & Completion Preconditions**:
  - `Actor.Kind == KindUnit`, `Actor.Unit != nil`, `!Actor.IsPlayer()`, `!Actor.Unit.IsIllusion`, `Actor.Unit.Species == SpeciesHuman (0)`.
  - `NumberSought >= 1`, `PayOffered >= 0`.
  - `place = Entities[Actor.Location]` is a valid `Place` with `Terrain != TerrainOcean` and `Population > 0`.
- **Completion Formulas & State Mutations**:
  - `actualOffer = min(PayOffered, max(0, Actor.Silver()))`
  - `ownedPlace = (UltimateLord(place.ID) != 0 && UltimateLord(place.ID) == UltimateLord(Actor.ID))`
  - Required bonus per recruit:
    - `req = 5 + Actor.Unit.Armor + sum(15 * L * L for non-magic skills with L > 0) + sum(100 * L * L for magic skills with L > 0)`
    - If `ownedPlace`: `req = max(1, (req * 4) / 5)` (20% discount).
  - `popCap = min(place.Place.Population, max(1, place.Place.Population / 20))`
  - `recruited = min(NumberSought, popCap, actualOffer / req)`
  - If `recruited > 0`:
    - `spent = (actualOffer * recruited) / NumberSought` if `actualOffer / NumberSought >= req`, else `min(actualOffer, recruited * req)`
    - `Actor.Unit.Count += recruited`
    - `Actor.AddSilver(-spent)`
    - `place.Place.Population = max(0, place.Place.Population - recruited)`
- **Reports**: Logs recruitment start, completion summary to `Actor`, and telemetry to `engine.log`.

### `8` `STUDY`
- **Signature**: `STUDY Skill [Days]` | **Duration**: `Days` if `Days > 0` else `28` days | **Status**: `LOCKED`
- **Intent**: Train `Skill` across `Days` (may span turns via `ActiveOrder`) to attempt a `+1` proficiency increase (up to `MaxSkillLevel = 10`).
- **Start Preconditions**:
  - `Actor.Kind == KindUnit`, `Actor.Unit != nil`, `!Actor.Unit.IsIllusion`.
  - `Skill` is valid (`Skill.IsValid()`).
  - `Days >= 0` (if `0`, defaults to `28`).
  - `curr = Actor.SkillLevel(Skill) < MaxSkillLevel (10)`.
  - `cost = StudyCost(Skill, curr, Actor.Unit.Count, dur)` (see [subroutines.md](subroutines.md#81-skill-study--maintenance-costs-locked)); `Actor.Silver() >= cost`.
  - **Cavalry L0 -> L1 Prerequisite**: If `Skill == SkillCavalry (3) && curr == 0`, direct stack children (`StackChildren(Actor.ID)`) must provide at least `Actor.Unit.Count` horses (`KindThing` with `CommodityID == CommodityHorse (1)` or living `KindUnit` with `Species == SpeciesHorse (1)`).
- **Start State Mutations**:
  - `Actor.AddSilver(-cost)`.
  - If `Skill == SkillCavalry && curr == 0`: consume `Actor.Unit.Count` horses from qualifying direct stack children in ascending `EntityID` order (splicing any children under consumed entities up to `Actor.ID` and transferring any carried silver to `Actor`).
- **Completion Preconditions & Mutations**:
  - Re-verify `Actor.Kind == KindUnit`, `Actor.Unit != nil`, `!Actor.Unit.IsIllusion`, `Skill.IsValid()`, and `curr = Actor.SkillLevel(Skill) < MaxSkillLevel`.
  - Compute `p = StudySuccessChance(curr, dur)`.
  - Succeed iff `p >= 1.0` or (`p > 0` and `Runner.rng.Float64() < p`).
  - On success: `Actor.Unit.Skills[Skill] = curr + 1`.
- **Reports**: Logs study start (cost and horse consumption if applicable) to `Actor`, and completion outcome (new level or failure) to `Actor` and `engine.log`.

### `27` `ARMOR`
- **Signature**: `ARMOR NewRating` | **Duration**: `7` days (decreasing) or `7` days per `+1` level step (increasing) | **Status**: `LOCKED` (`Place.Walls` deferred `[GAP G3.7]`)
- **Intent**: Adjust a unit's `Armor` rating (`1..9`) down in one free week or up one level per week of paid retraining.
- **Start Preconditions**:
  - `Actor.Kind == KindUnit`, `Actor.Unit != nil` (`KindPlace` rejected until Place treasury/economy exists `[GAP G3.7]`).
  - `!Actor.Unit.IsIllusion`.
  - `Actor.Unit.Species != SpeciesDemon (3)` (Demon armor is immutable).
  - `1 <= NewRating <= 9`.
  - If `NewRating == Actor.Unit.Armor`: logs no-op and returns without consuming time.
  - If `NewRating > Actor.Unit.Armor`: `stepCost = ArmorRetrainWeekCost(Actor)` (see [subroutines.md](subroutines.md#81-skill-study--maintenance-costs-locked)); `Actor.Silver() >= stepCost` (unsworn PCs `IsPlayer && Lord == 0` pay `0`; `SpeciesUndead` pays `5x`).
- **Start State Mutations**:
  - If `NewRating > Actor.Unit.Armor && stepCost > 0`: `Actor.AddSilver(-stepCost)`.
  - Schedules a `7`-day timed order.
- **Completion State Mutations**:
  - Re-verify `Actor.Kind == KindUnit && Actor.Unit != nil && !Actor.Unit.IsIllusion && Actor.Unit.Species != SpeciesDemon`.
  - If `NewRating < Actor.Unit.Armor`: `Actor.Unit.Armor = NewRating`.
  - If `NewRating > Actor.Unit.Armor`:
    - `Actor.Unit.Armor += 1`.
    - If `Actor.Unit.Armor < NewRating`: prepend the same `ARMOR NewRating` order to the front of `Actor.PendingOrders` so the next `7`-day retraining step begins immediately (or on Day 0 of the next turn if completed on Day 28). Partial armor progress is preserved if silver runs out on a subsequent step or if `CANCEL`ed.
- **Reports**: Logs start/step cost, completion/step gain (and continuation if still below target) to `Actor` and `engine.log`.

### `23` `TAX` / `PILLAGE`
- **Signatures**: `TAX [Place] [Severity]` / `PILLAGE [Place] [Severity]` | **Duration**: `7` days | **Status**: `LOCKED`
- **Disambiguation**: Both verbs share numeric ID `23`. Named verbs preserve `"TAX"` or `"PILLAGE"`; numeric `23` resolves via `resolveVerbForOrder` checking `placeID = (Place != 0 ? Place : Actor.Location)`: `"TAX"` iff `UltimateLord(placeID) != 0 && UltimateLord(placeID) == UltimateLord(Actor.ID)`, else `"PILLAGE"`.
- **Start & Completion Preconditions**:
  - `Actor.Kind == KindUnit`, `Actor.Unit != nil`, `!Actor.Unit.IsIllusion`.
  - `placeID = Place` if `Place != 0` else `Actor.Location`.
  - `place = Entities[placeID]` exists, `place.Kind == KindPlace`, `place.Place != nil`, `Actor.Location == place.ID`.
  - `place.Place.Terrain != TerrainOcean`, `place.Place.Population > 0`.
  - If resolved verb is `"TAX"`: `UltimateLord(place.ID) != 0 && UltimateLord(place.ID) == UltimateLord(Actor.ID)` (must rule the place to `TAX`).
- **Completion Formulas & State Mutations** (`severity = clamp(Severity, 1, 10)`, `healthPct = place.Place.HealthPct() = max(10, 100 - Damage)`):
  - **Peasant Loot** (both verbs, after the `TAX` rule check and after `PILLAGE`'s `TriggerGarrisons`): `taken = place.Place.PeasantSilver * severity / 10`; `PeasantSilver -= taken`; `Actor.AddSilver(taken)`; not limited by `forceCap`. Logs `"Collected <taken> silver of battle loot from the peasants of <place>"` when `taken > 0`.
  - **`TAX`**:
    - `govLevel = GovernanceSkillLevel(Actor, place.Place.Terrain)` (see [subroutines.md](subroutines.md#81-skill-study--maintenance-costs-locked)).
    - `base = (place.Place.Population * severity * healthPct) / 2000`.
    - `revenue = (base * (10 + govLevel)) / 10`; `Actor.AddSilver(revenue)`.
    - `safeSev = 2 + govLevel / 2`. If `severity > safeSev`: `excess = severity - safeSev`; `place.Place.Damage = min(90, Damage + excess * 5)`; `place.Loyalty = ClampLoyalty(place.Loyalty - excess * 2)`; if `severity >= 7`, `popLoss = (Population * (severity - 6)) / 200` and `Population = max(0, Population - popLoss)`.
  - **`PILLAGE`**:
    - Invokes `TriggerGarrisons(Actor)`.
    - `combatSkill = max(1, Melee + Archery + Cavalry)`; `forceCap = max(50, Actor.Unit.Count * combatSkill * 25)`.
    - `raw = (place.Place.Population * severity * healthPct) / 1500`; `revenue = min(raw, forceCap)`; `Actor.AddSilver(revenue)`.
    - `place.Place.Damage = min(90, Damage + severity * 4)`.
    - `popLoss = (place.Place.Population * severity) / 200`; `place.Place.Population = max(0, Population - popLoss)`.
    - If `place.Lord != 0`: notifies `place.Lord` (and if `UltimateLord(place.ID) == UltimateLord(Actor.ID)`, drops `place.Loyalty = ClampLoyalty(place.Loyalty - severity * 3)`).
- **Reports**: Logs revenue, damage, and population/loyalty impacts to `Actor`, `place.Lord` (on `PILLAGE`), and `engine.log`.

### `9` `WORK`
- **Signature**: `WORK Skill [Intensity]` | **Duration**: `7` days | **Status**: `LOCKED`
- **Intent**: Earn silver directly using a known skill for one week; `Intensity` (`0..10`) scales both reward and risk.
- **Start & Completion Preconditions**:
  - `Actor.Kind == KindUnit`, `Actor.Unit != nil`, `!Actor.Unit.IsIllusion` (Places, Things, Vehicles rejected).
  - `place = Entities[Actor.Location]` exists, `place.Kind == KindPlace`, `place.Place != nil`, `place.Place.Terrain != TerrainOcean`, `place.Place.Population > 0`.
  - `Skill.IsValid()` and `Actor.SkillLevel(Skill) >= 1`.
  - `Intensity >= 0` (values `> 10` clamped to `10`).
- **Completion Formulas & State Mutations**:
  - `popPct`: `150` (`Pop >= 10000`), `120` (`>= 3000`), `100` (`>= 1000`), `75` (`>= 500`), `50` (`< 500`).
  - `wealthPct = max(10, (popPct * place.Place.HealthPct()) / 100)`.
  - `base = max(1, (Actor.Unit.Count * level * (4 + intensity) * wealthPct) / 100)`.
  - **Skill-Class Dispatch** (all RNG via `Runner.rng`):
    - **`Entertainment` (5)**: Safe. `earned = base` (`* 125 / 100` troupe bonus if `Count > 1`); `Actor.AddSilver(earned)`.
    - **`Gaming` (7)**: `winChance = clamp(0.45 + 0.04*level - 0.02*intensity, 0.15, 0.85)`. Win: `earned = max(1, base*(10+intensity)/10)`, `Actor.AddSilver(earned)`. Loss: `stake = max(1, base*(5+intensity)/10)`, `lost = min(Actor.Silver(), stake)`, `Actor.AddSilver(-lost)`.
    - **Combat (`Melee`, `Archery`, `Cavalry`)**: `risk = clamp(0.05*intensity - 0.02*level - 0.015*Armor, 0.0, 0.75)`. If `intensity > 0 && rng < risk`: mishap (`0` silver, `Morale -= 5`, if `Count > 1` -> `Count -= 1`, else `Wounds += 1`). Else: `earned = (base * 150) / 100`, `Actor.AddSilver(earned)`.
    - **Criminal (`Stealth`, `Intrigue`)**:
      - `Stealth`: inspects all living `KindUnit` members of `StackMembers(Actor.ID)`. `unskilledBodies` = total `Count` of stack units with `Stealth == 0`; `effLevel` = integer average of `Stealth` across stealthy stack units. `risk = clamp(0.05*intensity + 0.03*unskilledBodies - 0.025*effLevel, 0.0, 0.85)`.
      - `Intrigue`: `risk = clamp(0.05*intensity - 0.025*level, 0.0, 0.80)`.
      - If `(intensity > 0 || (skill == Stealth && unskilledBodies > 0)) && rng < risk`: caught (`0` silver, invokes `TriggerGarrisons(Actor)`, `Morale -= 5`, if `Count > 1` -> `Count -= 1`, else `Wounds += 1`). Else: `earned = (base * 160) / 100`, `Actor.AddSilver(earned)`.
    - **Magic (`skill.IsMagic()`)**: `scaled = (base * (100 + 25*MagicCostRank)) / 100`. If `rng < 0.20 + 0.02*intensity`: `0` silver (and `Wounds += 1` if `intensity >= 7`). Else: `earned = max(1, int(scaled * (0.5 + 2.5*rng)))`, `Actor.AddSilver(earned)`.
    - **Other Valid Skills**: Safe. `Medicine` = `150%`; `Trading`/`Scribe`/`Pottery`/`Herbalist` = `125%` in `City` or places with `len(Market) > 0`; all others = `100%`. `earned = max(1, (base * mult) / 100)`, `Actor.AddSilver(earned)`.
- **Reports**: Logs work outcome (earnings, losses, injuries/casualties, or garrison alerts) to `Actor` and `engine.log`.

---

## 5. Exploration & Meta Directives

### `14` `EXPLORE`
- **Signature**: `EXPLORE` | **Duration**: `7` days | **Status**: `LOCKED`
- **Intent**: Inspect current place immediately, forcing exit listing regardless of prior visits.
- **Start Preconditions**: `Actor.Kind` not in `{KindThing, KindPlace}`.
- **Completion State Mutations**: `Actor.MarkVisited(Actor.Location)`; calls `ObservePlace(Actor, showExits=true)`.

### `CANCEL` (Meta-Directive)
- **Placement**: First line inside an `Entity` block in `orders/p<id>.txt` (ignored with warning if placed after order lines).
- **Duration**: Ingestion-time (`Phase 0b`) | **Status**: `LOCKED`
- **State Mutations**: Clears `Actor.PendingOrders = nil` and `Actor.ActiveOrder = nil` before enqueueing new orders from the block.

---

## 6. Stubbed / Deferred Orders (`STUBBED`)

All commands below currently parse, schedule for their default duration, and emit `"<COMMAND>: not implemented"` to entity report and `engine.log` without mutating game state. Preserved design contracts and `[GAP]` references follow:

### `3` `USE`
- **Signature**: `USE [Skill] [Target] [Mod1] [Mod2]` | **Default Stub Duration**: `28` days | **Status**: `STUBBED` (`[GAP G3.5]`)
- **Preserved Rules**: Execute skill-specific ability (magic, combat capture/duel, stealth theft, `Oratory`/`Intrigue` loyalty effects). Risk modifier `0` (paranoid) .. `10` (suicidal). May trigger combat. Combat-skill `USE` on an individual can capture (`> 1` attempt/turn risks killing).

### `10` `BUY` & `11` `SELL`
- **Signatures**: `BUY Thing [From] Offer [Number]` / `SELL Thing [To] Price [Number]` | **Default Stub Duration**: `7` days | **Status**: `STUBBED` (`[GAP G6.5]`)
- **Preserved Rules**: Bid/offer up to `Number` (default `1`) at `Offer`/`Price` silver each against `From`/`To` (`0` = local market). For `SELL`, `Thing` must be stacked under seller. Pending bids/offers clear at End-of-Lune Phase 1. Trade pioneering allowed for unlisted commodities.

### `12` `FOLLOW`
- **Signature**: `FOLLOW [Entity]` | **Default Stub Duration**: `28` days | **Status**: `STUBBED` (`[GAP G3.3]`)
- **Preserved Rules**: Attempt to mirror `Entity`'s action for one order (best with same ultimate lord, same type, same start location). Exact duration (`28d` vs `1` target order) and target-disappearance semantics are `[GAP G3.3]`.

### `24` `EXECUTE`
- **Signature**: `EXECUTE Captive` | **Default Stub Duration**: `28` days | **Status**: `STUBBED` (`[GAP G4.5]`)
- **Preserved Rules**: Execute a captured prisoner entity (`Captive.Unit.CaptiveOf == Actor.ID`).

### `28` `TELL`
- **Signature**: `TELL Entity Value [Number]` | **Default Stub Duration**: `0` days (`0`-day phase) | **Status**: `STUBBED` (`[GAP G3.8]`)
- **Preserved Rules**: In-turn communication / Heroic Adventure response (`1` = Yes, `0` = No).
