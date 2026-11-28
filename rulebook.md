# T'Nyc (TNYC) — Game Engine Rulebook & Specification

> Authoritative mechanical specification distilled from `TNYC.txt` (Rules v0.1.11) for engine implementation.
> Flavor prose and historical PBM administration details are omitted.
> Anything marked **[GAP]** is unspecified in the original rules and requires an explicit design decision before implementation.

---

## 1. Time & Calendar

- **Turn length**: 1 Lune = **28 days** = **4 weeks** (7 days/week).
- **Year structure**: **13 Lunes** (364 days) plus a `YearTurn` winter transition boundary between Lune 13 and Lune 1.
- Seasonal commodity windows are expressed in **day-of-year** ranges (e.g., `between 0 and 300`).

| Lune | Season | Imperial Name | Mechanical / Thematic Notes |
|---:|---|---|---|
| `..` | Winter | YearTurn | Snows melting (`[GAP: 0-day boundary or extra days?]`) |
| 1 | Spring | Seeds to the Soil | Planting time |
| 2 | Spring | Seeds to the Soil | Spring rains |
| 3 | Spring | Clouds of War | Summer showers |
| 4 | Summer | Clouds of War | Planting ends, war begins |
| 5 | Summer | Doom Thunder | Peak combat season |
| 6 | Summer | Doom Thunder | |
| 7 | Summer | Safe Harbor | Hurricane season |
| 8 | Summer | Safe Harbor | Ships in port |
| 9 | Fall | Sunstrike | Storms end |
| 10 | Fall | Wanderer's Night | Weather cools; peasant militia return to harvest |
| 11 | Fall | Harvest Nights | Peasant militia return to harvest |
| 12 | Winter | Ice Death | Weather cools |
| 13 | Winter | Sunreturning | Shortest day |

- **Named weeks**: `Years' Turn`, `Ice Break Week`, `First Seed`, `Storm Birth`, `Fire Loom`, `Burn Day`, `Deserters' Day`.
  **[GAP G1: exact day mappings and gameplay effects of seasons, weather/storms, harvest, and named weeks.]**

---

## 2. Core Data Model

### 2.1 Entities

Every game object is an **Entity** with:
- `ID` (unique integer)
- `Name` (unique string)
- `Kind` (one of the categories below)
- `Location` (Place Entity ID; Places have parent/graph position)

Entities **cannot be subdivided** (e.g., a unit of 20 soldiers cannot be split into two units).

#### Entity Kinds

1. **Unit / Character** (PC, NPC, troop unit, mercenary unit, summoned/undead/illusory unit)
   - `Count`: number of figures/members (`>= 1`).
      Initial PC has `Count = 1` and cannot use `RECRUIT`.
   - `Species`: default `Human` (`0`).
      Non-humans, `Undead`, `Demon` exist.
   - `Armor`: integer `1..9` for standard units (`1..3` Light, `4..6` Medium, `7..9` Heavy).
      Monster/demon bosses may exceed `9` (e.g., `11`).
   - `Silver`: integer currency (silver pennies).
   - `Skills`: `map[SkillID]int`, proficiency `0..10` (default `0`).
   - `Lord`: controlling Entity ID (`0`/self = free agent).
   - `Subordinates`: up to **5** directly controlled Entity IDs.
   - `Loyalty`: loyalty grade toward `Lord` (see §2.2).
   - `DefaultAttitude`: `1` Friendly, `2` Neutral, `3` Hostile.
   - `EntityAttitudes`: `map[EntityID]Attitude`.
   - `Garrison`: `bool` (`0` off, `1` on).
   - `Morale`: numeric state affected by combat, routs, and stack desertion **[GAP G4]**.
   - `Wounds` / `CaptiveOf`: health and prisoner state **[GAP G4]**.
   - `Flags`: `IsPlayer`, `IsMercenary`, `IsIllusion`, `Decay/BindingState`.

2. **Place** (Province, City, Castle, Fortress, Tower)
   - `Terrain`: terrain type ID and name (e.g., `Steppe [2]`, `Hills`, `River`, `City`, `Castle`).
   - `Population`: integer (measured in families).
   - `Walls`: integer armor bonus added to defenders inside the place (most walled places are cities).
   - `Exits`: directed links indexed by `DirectionID` -> `{DirectionName, Terrain, DestinationPlaceID, BaseTravelDays}`.
   - `Market`: commodities produced and consumed, with optional `[StartDay, EndDay]` seasonal window, recent volume, and prices.
   - `Lord`, `Subordinates` (up to 5), `Loyalty`: Places are entities, can be persuaded/terrorized/sworn, can control followers, and can receive orders (movement orders fail; `WORK` is disallowed).

3. **Vehicle** (Ship, etc.)
   - Can control followers (up to 5).
   - Controlled in movement by its **captain**: the entity stacked directly on top of the vehicle.
   - Captain's `Sailing` skill reduces storm foundering risk and improves navigation.

4. **Thing** (Trade goods, horses, magical artifacts)
   - Cannot move independently; cannot control followers.
   - Cannot execute orders except a subset of `0`-day orders (specifically `JOIN` and `DROP`).
   - Must be stacked under a unit/character to be moved or sold.

5. **Persistent Event** (Curses, quests)
   - Represented as an Entity **[GAP G2: lifecycle, attachment, and execution semantics]**.

---

### 2.2 Control Hierarchy (Telepathy Tree) & Loyalty

- **Fan-out limit**: Every non-Thing entity can directly control at most **5** subordinates.
  Subordinates can each control 5 more, recursively forming a tree.
- **Ultimate Lord**: The root entity at the top of an entity's control chain.
- **Colors**: Non-stealthy entities display their direct lord's Entity ID ("wearing the colors of `<lord_id>`").
  Extremely sneaky entities conceal colors automatically; visibility depends on target stealth vs. observer discernment.
- **Loyalty Grades** (highest to lowest):
  1. `Fanatic`
  2. `Extreme`
  3. `Very Loyal`
  4. `Loyal`
  5. `Indifferent`
  6. `Disgruntled`
  7. `Limited`
  8. `Minescule` *(original spelling; normalize as `Minuscule` if desired)*
  9. `None`
  - Special: `Player` (PCs always control their own allegiance; cannot be coerced by `PERSUADE` or `TERRORIZE`; receive a report of who attempted persuasion and any silver gifted).

#### Control Invariants
- Combat does **not** directly transfer control of units or places.
- Existing entities change control only via `PERSUADE`, `TERRORIZE`, or `SWEAR`.
  New controlled entities are created via `FORM` or magic (`Summoning`, `Necromancy`, `Illusions`).
- **Defection**: When a unit changes lord, its entire subordinate subtree transfers with it.
- **Overflow to Free Agent**: If `PERSUADE` or `SWEAR` would assign an entity to a lord who already has 5 subordinates (or `SWEAR 0`), the entity becomes a **free agent** (unless it is the player's own primary PC).
- **Lord Death**: Subordinates of a killed entity become free agents at the **end of their turn**.
- **Mercenary Restrictions**:
  - Only the mercenary commander may be `SWEAR`ed, and only to a non-mercenary.
  - Mercenaries will only `PAY` other mercenaries from the same force.
  - Require regular salaries well above normal maintenance; default/contract expiry drops loyalty sharply.

---

### 2.3 Stacks

A **Stack** is a physical vertical ordering of entities (`Top -> ... -> Bottom`) in the same location.
A stack is **not** an entity, though the top entity's ID often acts as the stack handle.

- **Formation**: `FORM` automatically stacks the new unit under its creator.
  `JOIN` attaches the caller (and everything stacked beneath it) under a friendly target.
  `DROP` removes a unit from a stack.
- **Movement**:
  - Movement orders (`MOVE`, `ATTACK`) on the **top** entity move the entire stack together.
  - A **non-top** entity issuing a movement order extracts itself from the stack (leaving the rest intact: `A > B > C` becomes `A > C` plus solo `B`) and triggers a **desertion** morale penalty on the remaining stack equivalent to `B` dying in combat.
    Use `DROP` first to avoid desertion.
- **Combat**:
  - Attacks against any member of a stack generally engage the entire stack.
  - Top entity's `Military Tactics`, `Naval Tactics`, and `Military Leadership` apply to the stack.
  - Duels (martial or magical) attempt to isolate a target unit from its stack.
- **Attitude**:
  - Stack attitude = top unit's attitude toward the other entity.
  - If an entity has no specific attitude (or is Neutral/unset), it inherits its **ultimate lord's** attitude.
- **Stealth / Theft**:
  - All units in a stack participate.
    Units with `Stealth = 0` do not improve theft skill and increase detection risk, though their combat skills still help defend if caught.
- **Other Actions**:
  - Generally use only the issuing entity's active skill, while other stack members may incur passive/defensive consequences.
  - `PERSUADE` targets a single entity, never a stack.
- **Upkeep Flow**:
  - At end-of-month upkeep, silver automatically flows **downward** through a stack to cover subordinate salary and maintenance costs.
- **Items & Mounts**:
  - Things must be stacked under an entity to be moved or sold.
  - Studying `Cavalry` level 1 requires being stacked **immediately above** a unit of Horses (`>= Count` horses) and consumes 1 horse per unit member.

---

## 3. Character Creation

| Attribute | Rule |
|---|---|
| Name | Unique string |
| Skills | Up to **25 total points** distributed across up to **7 skills** (levels `1..10`) |
| Default Attitude | `1` Friendly, `2` Neutral *(default)*, `3` Hostile |
| Armor Rating | `1..9` (`1..3` Light, `4..6` Medium, `7..9` Heavy) |
| Start Location | Capital *(default)* or Random city |
| Starting Silver | **4,000** base; **8,000** (+100% bonus) if **no** starting skill is level 9 or 10. Replacement ("second generation") characters start elsewhere with fewer resources. |
| Starting Equipment | Well supplied with food. Starting with `Cavalry >= 1` grants a Horse (and implies Horse Riding). |
| Setup Report | Starting city trade goods, surroundings, period map, and Lore sheets for location, species, and skills. |

---

## 4. Skills

### 4.1 Skill Registry

| ID | Name | Category | Notes |
|---:|---|---|---|
| 0 | None | — | Sentinel |
| 1 | Administration | Personal | Governing cities/provinces; boosts economy & tax revenue |
| 2 | Archery | Combat | Ranged weapons; makes unit armed |
| 3 | Cavalry | Combat | Mounted combat; requires & consumes 1 Horse/member at L1; grants riding & cavalry speed |
| 4 | Courtliness | Personal | Etiquette; impressing nobility |
| 5 | Entertainment | Personal | Safe `WORK` income (higher payoff for groups/units) |
| 6 | Farming | Production | Governing agricultural provinces; boosts economy & tax revenue |
| 7 | Gaming | Personal | Gambling/games via `WORK` (can gain or lose silver) |
| 8 | Herding | Production | Governing ranching provinces; boosts economy & tax revenue |
| 9 | Intrigue | Personal | Underworld/political survival; affects concealment & detection; `WORK` blackmail (risky); `USE` can affect loyalty |
| 10 | Lore | Personal | Discovering background info; aids detection/information |
| 11 | Oratory | Personal | Public speaking; `USE` can affect province loyalty |
| 12 | Medicine | Personal | Healing wounds (primarily personal combat, not mass battlefield); high maintenance & `WORK` pay |
| 13 | Melee | Combat | Foot hand-to-hand combat; makes unit armed |
| 14 | Military Leadership | Combat | Leading large armies; reduces routs; future forced marches |
| 15 | Military Tactics | Combat | Land combat command bonus (top of stack) & tactical assessment |
| 16 | Naval Tactics | Combat | Sea combat command bonus (top of stack) & seascape assessment |
| 17 | Sailing | Personal | Ship captain skill; reduces storm foundering, improves navigation |
| 18 | Shipbuilding | Production | Listed in skill table; **[GAP G3: no description in source rules]** |
| 19 | Stealth | Personal | Concealment, hides colors, larceny/theft (`WORK`/`USE`), escapes, spotting sneaky units |
| 20 | Stewardship | Production | Governing castles/fortresses; boosts economy & tax revenue |
| 21 | Tracking | Production | Woodcraft, alertness/spotting, governing trapping/herding provinces |
| 22 | Trading | Production | Better market price/volume info & buy/sell edge |
| 23 | Forestry | Production | Governing forest provinces; boosts economy & tax revenue |
| 24 | Mining | Production | Governing mountainous/mining provinces; boosts economy & tax revenue |
| 25 | Fishing | Production | Listed in skill table; **[GAP G3: no description in source rules]** |
| 32 | Magic Resistance | Magic | Passive; reduces offensive spell effects |
| 33 | Fire Magic | Magic | Offensive/environmental fire & drought magic |
| 34 | Earth Magic | Magic | Earthquakes, mineral extraction, earth magic (ineffective at sea) |
| 35 | Air Magic | Magic | Wind, weather, flight, pinning armies, mud |
| 36 | Water Magic | Magic | Seas, rivers, aquatic creatures, weather |
| 37 | Scrying | Magic | Passive & active peering into nearby provinces, piercing disguises/illusions |
| 38 | Gatecraft | Magic | Creating/sensing/using portals & hurling objects |
| 39 | Illusions | Magic | Concealment, fake units/things, disguises (see §4.3) |
| 40 | Summoning | Magic | Conjuring/binding demons (see §4.3) |
| 41 | Necromancy | Magic | Raising/commanding undead (see §4.3) |
| 50 | Scribe | Province Prod | Province literary production & info |
| 51 | Pottery | Province Prod | Province ceramic production & info |
| 52 | Herbalist | Province Prod | Province herb cultivation & growing season info |
| 65 | Swimming | Movement | Crossing water; only starting movement skill |

*(Note: An order example in the original text references `Engineering [57]`, which is absent from the official skill table — see **[GAP G3]**.)*

### 4.2 Progression, Study & Maintenance

- **Proficiency range**: `0..10`.
  Every 3 levels marks a new tier.
  - Combat tiers: `1` Green, `2` Trained, `3` Veteran, `4` Elite, `>6` Heroic.
  - Magic tiers: `3` Apprentice complete, `6–7` Mastery.
- **Study success probability**:
  - For 1 full month (28 days): `P(level + 1) <= max(0, 1.0 - 0.10 * current_level)` (so `0 -> 1` is ~100%, `9 -> 10` is `<= 10%`, hard cap `10`).
  - Prorated downward for shorter durations (weeks).
- **Study costs (per figure in unit)** *(scales up with skill ID within each grouping)*:
  - Non-magic: `< 50` silver to reach Level 1 (includes weapons/tools); `< 5` silver per additional week (also stated as `10..100` silver/month/figure).
  - Magic: up to `1,000` silver to reach Level 1; up to `50` silver per additional week.
- **Monthly maintenance (per figure)**:
  - Non-magic: approximately `1 * armor_rating` (increases with skill level and skill ID within group).
  - Magic: approximately `5 * armor_rating`.
- **Magic cost ordering** (cheapest to most expensive, for both learning and maintenance):
  1. `Magic Resistance` -> 2. `Fire` -> 3. `Earth` -> 4. `Air` -> 5. `Water` -> 6. `Scrying` -> 7. `Necromancy` -> 8. `Gatecraft` -> 9. `Illusions` -> 10. `Summoning`.

### 4.3 Special Magic Unit Rules

- **Illusions**:
  Have a lord and accept orders.
  `MOVE` always works.
  Orders requiring real power (combat, skill use, selling) cause the illusion to evaporate (except high-level near-real illusions).
  Can represent units or Things, or conceal real forces.
- **Undead (Necromancy)**:
  Slow; hindered by running water; decay over time; replenished by battles or raiding high-population provinces; generally disliked by NPCs.
- **Demons (Summoning)**:
  Powerful, expensive maintenance, reliable while binding holds; rebel and turn hostile (including against the summoner) when binding weakens/expires or unpaid.
  Armor cannot be changed.

---

## 5. Commands (Orders)

Parameters in `[brackets]` are optional and default to `0`.

| ID | Command | Parameters | Duration | Summary & Rules |
|---:|---|---|---|---|
| 0 | `HOLD` | *(none)* | 7 days | Equivalent to `MOVE 0` (stay in current location). |
| 1 | `MOVE` | `Direction [Dir2 Dir3 Dir4]` | Varies (7–28d) | Move unit/stack in direction(s). Fights `Hostile` units encountered. Non-top stack unit deserts stack. *(Chaining up to 4 dirs shown in email example; see **[GAP G3]**.)* |
| 2 | `ATTACK` | `[Direction]` | Varies (7–28d) | Like `MOVE`, but fights `Neutral` as well as `Hostile` units. |
| 3 | `USE` | `[Skill] [Target] [Mod1] [Mod2]` | Varies (usually 28d) | Execute skill-specific ability. Risk modifier: `0` paranoid .. `10` suicidal. May trigger combat. Combat-skill `USE` on an individual can capture (>1 attack/turn risks killing). |
| 4 | `TAKE` | `Unit` | 7 days | Pick up an unstacked ("lying loose") Thing in current place. Cannot remove from a stack. |
| 5 | `DROP` | `[Unit]` | 0 days | Remove `Unit` from caller's stack. `0` = caller leaves its own stack. |
| 6 | `JOIN` | `Stack` | 0 days | Stack caller (and its sub-stack) under friendly `Stack` entity. Same-stack target = `DROP` then `JOIN`. |
| 8 | `STUDY` | `Skill [Days]` | Varies | Study `Skill` for `[Days]` (can span across turns, e.g., 42 days). Requires funds & materials (e.g., stacked directly over horses for Cavalry L1). |
| 9 | `WORK` | `[Skill] [Options]` | 7 days | Earn silver with `Skill`. `Options` = intensity/risk (`0..10`). Disallowed for Cities/Provinces. |
| 10 | `BUY` | `Thing [From] Offer [Number]` | 7 days | Bid `Offer` silver each for up to `Number` (default `1`) of commodity/thing `Thing` from `From` (`0` = local market). Cleared at end of month. |
| 11 | `SELL` | `Thing [To] Price [Number]` | 7 days | Offer up to `Number` (default `1`) of `Thing` (must be stacked under seller) at `Price` each to `To` (`0` = local market). Cleared at end of month. |
| 12 | `FOLLOW` | `[Entity]` | 28d / Varies | Attempt to mirror `Entity`'s action for one order. Best with same ultimate lord, same type, same start location. **[GAP G3: 28d in summary vs varies in text.]** |
| 14 | `EXPLORE` | *(none)* | 7 days | Generate detailed report (exits, population, walls, market, spotted entities) of current place immediately. |
| 15 | `PERSUADE` | `Entity [Skill] [Bribe]` | 7 days | Same location. Emphasized `[Skill]` counts at `2x` weight. Same ultimate lord increases loyalty; different decreases loyalty and may convert entity (if caller has `< 5` subordinates, else free agent). Multiple friendly persuaders combine. Cannot coerce PCs. |
| 16 | `SWEAR` | `[LordEntity]` | 0 days | Transfer control of caller (plus its subordinates and Things stacked under it) to `LordEntity`. `0` or full lord (5 subordinates) -> free agent (except primary PC). |
| 18 | `PAY` | `Entity Money [MoneyLeft]` | 0 days | Same location. Transfer `Money` silver (`0` = all silver) to `Entity`, capped so caller retains at least `MoneyLeft`. |
| 19 | `DECLARE` | `[Entity] Opinion` | 0 days | Set attitude (`1` Friendly, `2` Neutral, `3` Hostile) toward `Entity` (`0` = default world attitude). |
| 20 | `RECRUIT` | `NumberSought PayOffered` | 14 days | Offer `PayOffered` total bonus to recruit up to `NumberSought` members matching caller's species and skills. Disallowed for initial PC unit. |
| 21 | `FORM` | `Armor [Species] [Silver] [NumOrders]` | 0 days | Create a 1-member unit (`Species` default `0`=Human, average loyalty, no skills) stacked under caller. Costs ~500–600 silver (human, scales with armor), transfers `[Silver]` to new unit, and moves the next `[NumOrders]` from caller's order queue into the new unit's queue. |
| 23 | `PILLAGE` | `Place [Severity]` | 7 days | Extract silver from `Place` at `Severity` `1..10`, damaging economy/population. Triggers `Garrison` units. |
| 23 | `TAX` | `Place [Severity]` | 7 days | Shares ID `23` with `PILLAGE`. Used by ruler of `Place`; high severity damages economy unless countered by governance skills. |
| 24 | `EXECUTE` | `Captive` | 28 days | Execute a captured prisoner unit. |
| 25 | `TERRORIZE` | `[Province] [Severity] [Mode]` | 7 days | Coerce loyalty/control via combat strength & skills (`Severity` `1..10`). Cannot reach highest loyalty grade; high severity depopulates place. Triggers `Garrison` units. |
| 26 | `WAIT` | `[Days]` | Varies | Idle for `[Days]`. |
| 27 | `ARMOR` | `[NewRating]` | Varies | Change armor (`1..9`). Decreasing any amount: 7 days, free. Increasing: 7 days per `+1` level, unit is busy retraining, costs `>=` full monthly maintenance per week (exempt: unsworn PCs). Demons immutable; Undead very expensive. Decreasing Place walls costs time & silver. |
| 28 | `TELL` | `Entity Value [Number]` | 0+ days | In-turn communication / Heroic Adventure response (`1` = Yes, `0` = No). |
| 29 | `GARRISON` | `[State]` | 0 days | `1` = automatically become hostile to entities pillaging or terrorizing current location; `0` = off. *(Typo `28.` in original detail text; `29.` in all command tables.)* |
| — | `CANCEL` | *(none)* | Meta | Placed at start of resubmitted orders for a unit to replace previously stored orders instead of appending. |

*(Unused IDs: `7`, `13`, `17`, `22`.)*

---

## 6. Movement, Combat & Economy Rules

### 6.1 Movement & Travel Times

- **Directions**: `1` N, `2` NE, `3` E, `4` SE, `5` S, `6` SW, `7` W, `8` NW, `9` In (city/sub-location), `10+` special/named exits (e.g., Castle).
- **Sub-location transitions** (entering/leaving City, Castle, Tower, Fortress): always **7 days** regardless of unit speed.
- **Standard province-to-province travel times**:

| Unit / Movement Class | Armor Range | Travel Time |
|---|---|---:|
| Small ships | — | 7 days (1 week) |
| Light cavalry (`Cavalry >= 1`) | 1–3 | 7 days (1 week) |
| Medium / heavy cavalry (`Cavalry >= 1`) | 4–9 | 14 days (2 weeks) |
| Light infantry | 1–3 | 14 days (2 weeks) |
| Medium infantry | 4–6 | 21 days (3 weeks) |
| Heavy infantry | 7–9 | 28 days (4 weeks) |
| Things (trade goods) | — | 28 days (4 weeks) **[GAP G2: hauling penalty on carrier stack?]** |

- Moving into a place containing hostile units (or neutral units under `ATTACK`) triggers combat.
  Taking **significant losses** cancels entry into the destination province.
- **Combat throttle**: A unit can fight a specific enemy unit at most **once per Lune** in a given province due to movement (non-movement orders can still trigger additional combat).

### 6.2 Combat, Capture & Booty

- **Armed unit**: has `Archery >= 1`, `Cavalry >= 1`, or `Melee >= 1`.
- **Combat modifiers**: unit count, combat skills, armor, terrain, species, stack cohesion, stack-top `Military Tactics` / `Naval Tactics` / `Military Leadership`, and `Place.Walls` (adds to defender armor).
- **Armor benchmarks**:
  - `Armor 5` cuts wounds by nearly half.
  - `Armor 9` individual cannot be killed in army combat (only duels or skilled assassins).
- **Capture & Prisoners**:
  - `USE`ing a combat skill against an individual may capture them; doing so more than once in a turn risks killing them instead.
  - Prisoners automatically attempt to escape **every week** (7 days).
- **Booty**: Victor automatically takes a share of defeated opponent's wealth (scales with terrain and followers' loyalty); the rest goes to local peasants (extractable later via tax/pillage).

### 6.3 Economy, Trading & Spotting

- **Bazaar Market**: Imperfect market for luxury trade goods; prices drift over time with supply, demand, and provincial economic health.
- **Trade Pioneering**: Attempting to `SELL` an unlisted commodity may succeed (especially for distant goods) or fail.
- **Spotting & Limited Info**:
  - Spotting runs on-demand during turn actions, during each weekly combat phase, on `EXPLORE`, and at end of Lune.
  - Concealment skills (`Stealth`, `Illusions`, `Intrigue`) oppose detection skills (`Stealth`, `Tracking`, `Scrying`, `Lore`).
  - Governs whether entities are seen at all, whether their colors (lord ID), probable skills, and attitudes are revealed, and how accurately market prices/volumes are reported (`Trading`, `Herbalist`, `Scribe`, `Pottery`).

---

## 7. Turn Processing Engine

### 7.1 Execution Loop (1 Lune = Days 0..28)

1. **Order Ingestion**:
   Parse player order sheets.
   If `CANCEL` appears at the start of an entity's orders, clear its pending queue before enqueueing.
   Apply `Names:` mappings to units created by `FORM` (unnamed formed units receive auto-generated names next turn).
2. **Semi-Concurrent Discrete-Event Loop** (while `clock < 28`):
   - **Zero-day phase**: Repeatedly execute the head order of each entity whose head order has `duration == 0` (round-robin across entities) until every entity with orders is executing or waiting on a `duration > 0` order.
   - **Time advance**: Advance `clock` to the earliest completion day (`<= 28`) among active timed orders (and weekly boundaries at days 7, 14, 21, 28 for weekly spotting/combat, prisoner escape checks, weekly armor retraining).
   - **Order completion**: Resolve orders completing at `clock`.
     If an order fails, immediately advance the entity's queue to its next order (do not abort remaining orders).
     Multi-turn orders (e.g., `STUDY 13 42`) carry remaining days into the next Lune.
   - Repeat from Zero-day phase until `clock == 28`.
3. **End-of-Lune Phase** (Day 28):
   - **Economic cycle**: Clear all pending `BUY` bids and `SELL` offers; update market prices and provincial production/consumption.
   - **Upkeep**: Deduct monthly unit maintenance and mercenary salaries (pulling silver down stacks as needed); apply non-payment penalties.
   - **Status & Magic**: Process spell decay, undead decay, healing, drowning, and release subordinates of any lord killed during the turn.
   - **Reports**: Run automatic end-of-month exploration and emit per-player Turn Reports.

### 7.2 I/O Formats

#### Electronic Order Submission
```text
Entity <id>, <name>
Orders: <total_order_lines>
[cancel]
<command_name_or_id> [p1] [p2] [p3] [p4]
...
Names:
<creator_entity_id> <new_unit_name>
```
- Whitespace-delimited (avoid tabs); trailing `0` parameters optional.
- `Orders: <count>` includes orders that will be delegated to newly `FORM`ed units via `NumOrders`.

#### Turn Report (Place Exploration Block)
```text
<observer_id>:
<observer_id>: Sees <PlaceName> [<place_id>]:
<observer_id>:     Place, <TerrainName> [<terrain_id>], population <families>
<observer_id>:     Walls: <walls_rating>
<observer_id>:     wearing the colors of <lord_id>
<observer_id>:     direction <dir_id>, <DirName>, is <TerrainName>
<observer_id>:         goes to <DestName> [<dest_id>], <days> days
<observer_id>:     direction 9, In, is City
<observer_id>:         goes to <CityName> [<city_id>]
<observer_id>:       [between <start_day> and <end_day>] produces <CommodityName> [<comm_id>] at <price> silver
```
- Exit list is emitted only on first observation of a place or via `EXPLORE`.
- Sub-location exits (7 days) omit `, <days> days`.

---

## 8. Specification Gaps (Design Decisions Required)

The original game intentionally hid formulas as "limited information." Every item below must be specified before implementing its corresponding module.

### G1. Time, Calendar & Scheduling
- **G1.1 YearTurn**: Is `YearTurn` a 0-day marker, a 1-day holiday (365-day year), or an extra week?
- **G1.2 Seasonal Effects**: Concrete modifiers for spring rains, hurricane season (Lunes 7–8 ship foundering), fall harvest (Lunes 10–11 militia availability), and winter travel/upkeep.
- **G1.3 Named Weeks**: Day numbers and mechanical hooks (if any) for the 7 named weeks.
- **G1.4 Tie-Breaking**: Deterministic ordering for simultaneous `0`-day orders and same-day timed order completions (e.g., by Entity ID, seeded RNG shuffle per tick, or order priority).

### G2. World, Terrain, Species & Entities
- **G2.1 Terrain Table**: Complete list of Terrain IDs, travel-time modifiers, and combat skill modifiers.
- **G2.2 Species Table**: Complete list of Species IDs, `FORM` costs, base stats, movement rules, and NPC opinion biases.
- **G2.3 Ships & Vehicles**: Ship types, purchase/build costs, cargo/passenger capacities, speeds, and storm foundering formula.
- **G2.4 Things & Hauling**: Commodity catalog, weights/capacities, and whether stacking a Thing under a unit forces the stack to 28-day travel speed.
- **G2.5 Persistent Events**: Schema and tick hooks for curses and quests.
- **G2.6 World Map**: Map schema, initial world seed/authoring format, and dynamic province expansion.

### G3. Command Semantics & Inconsistencies
- **G3.1 Command ID Collisions & Typos**:
  - `PILLAGE` and `TAX` both use ID `23` (decide whether they are aliases differentiated by ownership or distinct IDs).
  - Standardize `GARRISON` on ID `29` (resolve `28` typo in original text).
- **G3.2 Multi-Direction `MOVE`**: Confirm whether a single `MOVE d1 d2 d3 d4` chains up to 4 sequential moves or should expand into 4 orders at parse time.
- **G3.3 `FOLLOW` Semantics**: Clarify duration (`28` days vs `1` target order) and exact behavior if target moves, splits, or disappears.
- **G3.4 Missing Skill Specs**: Define mechanics for `18. Shipbuilding`, `25. Fishing`, and clarify whether `57. Engineering` (from order example) exists.
- **G3.5 `USE` Dispatch Table**: Define parameters, durations, costs, failure risks, and effects for every usable skill (especially all 10 Magic schools, Stealth theft, Intrigue, Oratory, Medicine, and personal Combat duels/capture).
- **G3.6 `FORM` & `RECRUIT` Formulas**: Exact `FORM` cost function `f(armor, species)`, initial loyalty/morale of formed units, and `RECRUIT` yield function `f(NumberSought, PayOffered, species, skills, armor, province_population)`.
- **G3.7 `ARMOR` for Places**: Exact time and silver cost to build/reduce `Place.Walls`.
- **G3.8 `TELL` & `CANCEL`**: Formalize `CANCEL` syntax (keyword vs numeric ID) and `TELL` event/quest interface.

### G4. Combat, Morale & Prisoners
- **G4.1 Land & Naval Combat Formula**: Exact resolution math (Archery/Cavalry/Melee weights, Tactics/Leadership, terrain, Walls, Armor mitigation curve, Armor 9 immunity, casualties vs wounds, "significant losses" movement-block threshold).
- **G4.2 Duels & Assassination**: Mechanics for cutting a target out of a stack and resolving single combat.
- **G4.3 Morale & Rout**: Numeric morale scale, desertion penalty magnitude, rout threshold, and recovery.
- **G4.4 Booty Split**: Formula partitioning defeated wealth between victor and local peasants.
- **G4.5 Prisoners**: Capture probability on `USE`, multi-attack lethality rule, and weekly escape chance.
- **G4.6 Healing & Drowning**: Natural vs `Medicine` healing rates and `Swimming` / drowning checks.

### G5. Loyalty, Persuasion & Terror
- **G5.1 Loyalty Scale**: Numeric range mapping to the 9 grades (`None`..`Fanatic`) and the exact conversion threshold.
- **G5.2 `PERSUADE` Formula**: Skill impression weights per NPC/Place, `2x` emphasized skill math, diminishing returns on silver bribes, and multi-unit combination.
- **G5.3 `TERRORIZE` Formula**: Meaning of `[Mode]`, loyalty change from combat power/skills/severity, max loyalty cap under terror, and population/economy destruction curve.

### G6. Economy, Upkeep, Tax & Work
- **G6.1 `STUDY` Costs & Proration**: Exact cost formula by skill ID/level and weekly probability proration (`STUDY` < 28 days vs > 28 days).
- **G6.2 Monthly Upkeep & Mercenaries**: Exact maintenance formula (base + armor + skills + magic), mercenary salary & contract length, and exact consequences of insufficient silver.
- **G6.3 `WORK` Formula**: Silver yield and injury/failure probability by skill, `Options` (`0..10`), unit `Count`, and place wealth/attitude.
- **G6.4 `PILLAGE` / `TAX` & Governance**: Silver yield vs population/economy damage by `Severity` (`1..10`), and economic recovery formulas for `Administration`, `Farming`, `Forestry`, `Herding`, `Mining`, `Stewardship`, and `Tracking`.
- **G6.5 Market Clearing**: Exact bazaar matching algorithm for `BUY`/`SELL` bids & offers, price update dynamics, seasonal windows, trade pioneering odds, and `Trading` skill bonus.

### G7. Information, Spotting & Magic
- **G7.1 Spotting Formula**: Detection vs concealment math (`Stealth`, `Illusions`, `Intrigue` vs `Stealth`, `Tracking`, `Scrying`, `Lore`), color concealment threshold, and accuracy tiers for reported skills, attitudes, and market prices.
- **G7.2 Magic System**: Spell lists per magic skill level (1–10), power/silver costs, `Magic Resistance` mitigation, spell durations, undead decay/replenishment rates, demon binding/rebellion checks, illusion evaporation/mastery rules, and Gatecraft portal mechanics.

### G8. Engine Implementation & Scope
- **G8.1 Module Phasing**: Confirm which MVP modules to implement first (e.g., Phase 1: Entities, Map, Stacks, Control, Turn Loop, Movement, `FORM`/`RECRUIT`/`STUDY`/`PAY`/`DECLARE`/`SWEAR`/`EXPLORE`; Phase 2: Combat, `PILLAGE`/`TAX`, `PERSUADE`/`TERRORIZE`, Upkeep; Phase 3: Trading & `WORK`; Phase 4: Spotting, Prisoners, Magic).
- **G8.2 Persistence & Determinism**: Storage backend (JSON/SQLite/event-sourced snapshots), RNG seeding for reproducible turn resolution, and CLI/email I/O boundaries.
