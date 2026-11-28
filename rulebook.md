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
- **G1.1 YearTurn** `[DECIDED -> §9.1]`: 0-day wrap from Lune 13 to Year+1 Lune 1 for MVP.
- **G1.2 Seasonal Effects** `[DEFERRED]`: Concrete modifiers for spring rains, hurricane season (Lunes 7–8 ship foundering), fall harvest (Lunes 10–11 militia availability), and winter travel/upkeep.
- **G1.3 Named Weeks** `[DEFERRED]`: Day numbers and mechanical hooks (if any) for the 7 named weeks.
- **G1.4 Tie-Breaking** `[DECIDED -> §9.1]`: Ascending `EntityID` order + persisted per-turn `rng_seed`.

### G2. World, Terrain, Species & Entities
- **G2.1 Terrain Table** `[DECIDED -> §9.2]`: Minimal terrain ID table defined; terrain travel/combat multipliers deferred.
- **G2.2 Species Table** `[DECIDED -> §9.2]`: Minimal species ID table (`0=Human`, `1=Horse`, `2=Undead`, `3=Demon`).
- **G2.3 Ships & Vehicles** `[DEFERRED]`: Ship types, purchase/build costs, cargo/passenger capacities, speeds, and storm foundering formula.
- **G2.4 Things & Hauling** `[DECIDED -> §9.3]`: Per-thing `travel_days` (`28` for trade goods, `0` for portable gear); stack travel time uses max speed across members.
- **G2.5 Persistent Events** `[DEFERRED]`: Schema and tick hooks for curses and quests.
- **G2.6 World Map** `[DECIDED -> §9.2]`: JSON `map.json` schema for places, exits, and markets.

### G3. Command Semantics & Inconsistencies
- **G3.1 Command ID Collisions & Typos** `[DECIDED -> §9.5]`: `GARRISON = 29`; `PILLAGE`/`TAX` both accepted by name and disambiguated by ownership on numeric `23`.
- **G3.2 Multi-Direction `MOVE`** `[DECIDED -> §9.3]`: Expanded at parse time into sequential single-direction orders.
- **G3.3 `FOLLOW` Semantics** `[DEFERRED]`: Clarify duration (`28` days vs `1` target order) and exact behavior if target moves, splits, or disappears.
- **G3.4 Missing Skill Specs** `[DEFERRED]`: Define mechanics for `18. Shipbuilding`, `25. Fishing`, and clarify whether `57. Engineering` (from order example) exists.
- **G3.5 `USE` Dispatch Table** `[DEFERRED]`: Define parameters, durations, costs, failure risks, and effects for every usable skill.
- **G3.6 `FORM` & `RECRUIT` Formulas** `[DECIDED -> §9.6]`: Human `FORM` cost `500 + ((armor - 1) * 100) / 8`, default loyalty `45` (`Indifferent`), morale `75`, FIFO `Names:` queue, and deterministic `RECRUIT` yield based on armor, skills, hometown ownership, and local population cap.
- **G3.7 `ARMOR` for Places** `[DEFERRED]`: Exact time and silver cost to build/reduce `Place.Walls`.
- **G3.8 `TELL` & `CANCEL`** `[PARTIAL -> §9.5]`: `CANCEL` keyword finalized; `TELL` protocol deferred.

### G4. Combat, Morale & Prisoners
- **G4.1 Land & Naval Combat Formula** `[STUBBED -> §9.3]`: Full resolution math deferred; MVP emits `"combat: not implemented"` and blocks hostile entry.
- **G4.2 Duels & Assassination** `[DEFERRED]`: Mechanics for cutting a target out of a stack and resolving single combat.
- **G4.3 Morale & Rout** `[PARTIAL -> §9.3]`: MVP uses `0..100` morale (default `75`) with `-20` desertion penalty; rout threshold/recovery deferred.
- **G4.4 Booty Split** `[DEFERRED]`: Formula partitioning defeated wealth between victor and local peasants.
- **G4.5 Prisoners** `[DEFERRED]`: Capture probability on `USE`, multi-attack lethality rule, and weekly escape chance.
- **G4.6 Healing & Drowning** `[DEFERRED]`: Natural vs `Medicine` healing rates and `Swimming` / drowning checks.

### G5. Loyalty, Persuasion & Terror
- **G5.1 Loyalty Scale** `[DECIDED -> §9.4]`: `0..100` integer scale mapped to 9 grades, conversion at `<= 0`.
- **G5.2 `PERSUADE` Formula** `[DECIDED -> §9.4]`: Provisional deterministic skill + bribe formula for MVP.
- **G5.3 `TERRORIZE` Formula** `[DECIDED -> §9.4]`: Provisional combat-power + severity formula, capped at `Very Loyal` (`79`), with population damage and garrison trigger.

### G6. Economy, Upkeep, Tax & Work
- **G6.1 `STUDY` Costs & Proration** `[DEFERRED]`
- **G6.2 Monthly Upkeep & Mercenaries** `[DEFERRED]`
- **G6.3 `WORK` Formula** `[DEFERRED]`
- **G6.4 `PILLAGE` / `TAX` & Governance** `[DEFERRED]`
- **G6.5 Market Clearing** `[DEFERRED]`

### G7. Information, Spotting & Magic
- **G7.1 Spotting Formula** `[BYPASSED -> §9.5]`: Full stealth/scrying math deferred; MVP reveals all entities in the observer's current Place.
- **G7.2 Magic System** `[DEFERRED]`

### G8. Engine Implementation & Scope
- **G8.1 Module Phasing** `[DECIDED -> §9]`: MVP covers map reader, character loader, movement, stacking, loyalty, and full turn loop with `"not implemented"` stubs.
- **G8.2 Persistence & Determinism** `[DECIDED -> §9.5]`: Immutable per-turn folders with JSON state files (`meta.json`, `map.json`, `entities.json`), `orders/`, and `reports/`.

---

## 9. MVP Decisions (Locked)

These concrete defaults resolve the MVP-blocking gaps above and govern initial engine implementation.

### 9.1 Calendar, Clock & Deterministic Scheduling (G1.1, G1.4)

- **Calendar**:
  Starts at `Year = 1, Lune = 1`.
  Each turn processes days `1..28`.
  After `Lune 13`, the next turn wraps directly to `Year + 1, Lune = 1` (`YearTurn` is a 0-day boundary).
  Day-of-Year is `(Lune - 1) * 28 + Day` (`1..364`).
- **RNG**:
  `meta.json` stores `rng_seed` (`int64`).
  Each turn derives a deterministic PRNG from `(rng_seed, turn_number)`.
- **Intra-Turn Execution Order**:
  - **Day 0 (turn start)**:
    Run zero-day round-robin phase, then start the next timed order for every idle entity with queued orders.
  - **Day Loop (`clock` advances to next event day `d <= 28`)**, where event days are timed-order completions and weekly ticks (`7, 14, 21, 28`):
    1. Complete all timed orders finishing on day `d` in **ascending `EntityID`** order.
    2. If `d % 7 == 0`, execute weekly hooks (weekly combat/spotting check, prisoner escape stub, weekly armor stub) in ascending `EntityID` order.
    3. Run zero-day round-robin phase: iterate entities in **ascending `EntityID`** order, executing at most 1 ready `0`-day order per entity per pass, repeating until a full pass executes 0 orders.
    4. Start the next queued timed order (setting `remaining_days`) for every idle entity whose head order has `duration > 0`.
  - **End-of-Lune (Day 28)**:
    Run pipeline phases in fixed order—(1) Economic/Market Clearing (`not implemented`), (2) Upkeep/Salaries (`not implemented`), (3) Magic/Decay/Healing/Lord-Death subordinate release, (4) Automatic End-of-Turn Exploration & Report Generation.

### 9.2 Terrain, Species, Map & Character Loader (G2.1, G2.2, G2.6)

- **Terrain Registry**:
  - `0`: Unknown, `1`: Ocean, `2`: Steppe, `3`: Forest, `4`: Hills, `5`: Mountains, `6`: Swamp, `7`: Desert, `8`: River, `9`: City, `10`: Castle, `11`: Tower.
- **Species Registry**:
  - `0`: Human *(default)*, `1`: Horse, `2`: Undead, `3`: Demon.
- **Map JSON (`map.json`)**:
  - Contains `places[]` where each Place has: `id`, `name`, `terrain`, `population`, `walls`, `lord`, `loyalty`, `exits[]` (`direction`, `name`, `terrain`, `dest_id`, `is_sublocation`, `base_days`), and `market[]` (`commodity_id`, `name`, `side` `"produces"|"consumes"`, `price`, `start_day`, `end_day`).
- **Character Loader**:
  - Loads existing turn entities from `entities.json`.
  - Optionally ingests new player character design files from `characters/*.json`, validating §3 creation rules (`sum(skills) == 25`, `len(skills) <= 7`, `1 <= armor <= 9`, `attitude in {1,2,3}`), granting `8000` silver if `max(skills) <= 8` else `4000`, placing at Capital (or specified/random city), and assigning the next `EntityID`.
  - Note: Starting with `Cavalry >= 1` already implies mounted status (no extra unconsumed Horse `Thing` required).

### 9.3 Movement, Stacking & Combat/Desertion Stubs (G2.4, G3.2, G4.1, G4.3)

- **Multi-Direction Chaining**: `MOVE d1 d2 d3 d4` (and `ATTACK`) expands at parse time into sequential single-direction orders.
- **Travel Time Calculation**:
  - Sub-location transitions (`direction == 9` or `exit.is_sublocation == true` or either endpoint terrain in `{City, Castle, Tower}`) always take **7 days**.
  - Entering `Ocean [1]` requires a `Vehicle` (Ship) or `Swimming >= 1`; otherwise the move fails.
  - Standard unit travel days follow §6.1 (`Light Cav: 7`, `Med/Heavy Cav: 14`, `Light Inf: 14`, `Med Inf: 21`, `Heavy Inf: 28`).
  - `Thing` entities carry a `travel_days` field (default `28` for trade goods, `0` for portable artifacts).
  - Stack travel time = `max(member_travel_days)` across all entities in the stack (unless the stack is aboard a `Vehicle`, which uses the vehicle's speed).
    If `exit.base_days > 0`, it overrides the base province step.
- **Stack Topology**:
  - Modeled as a rooted tree via `stack_parent_id` (`0` = top of stack / unstacked).
  - `JOIN target`: Same location; requires `target`'s effective attitude toward caller to be `Friendly (1)` or same ultimate lord; prevents cycles; moves caller **and its entire sub-stack** under `target`.
  - `DROP [unit]`: `DROP 0` detaches caller (with its sub-stack) from `stack_parent_id`.
    `DROP X` (where `X` is a descendant of caller in the stack) detaches `X` (with `X`'s sub-stack) from `X`'s parent.
  - `TAKE thing`: 7 days; requires same location, `thing.kind == "thing"`, and `thing.stack_parent_id == 0`; attaches `thing` under caller.
- **Non-Top Movement (Desertion)**:
  - If a non-top unit issues `MOVE` or `ATTACK`, only that unit is extracted (`A > B > C` re-parents `C` to `A` so `A > C` remains and `B` moves solo).
    Remaining stack members take `Morale = max(0, Morale - 20)` (morale range `0..100`, default `75`) and receive a desertion log message.
- **Combat Stub**:
  - If `MOVE` enters a place with any `Hostile` stack (either side hostile) or `ATTACK` enters a place with any `Hostile` or `Neutral` stack, log `"combat: not implemented (vs Entity <id>)"` to both sides and **block entry** (caller stays in origin place).

### 9.4 Loyalty, Persuasion & Terror (G5.1, G5.2, G5.3)

- **Numeric Loyalty Scale (`0..100`)**:

| Score | Grade |
|---:|---|
| 93–100 | `Fanatic` |
| 80–92 | `Extreme` |
| 65–79 | `Very Loyal` |
| 51–64 | `Loyal` |
| 38–50 | `Indifferent` *(default NPC start = `45`)* |
| 25–37 | `Disgruntled` |
| 13–24 | `Limited` |
| 1–12 | `Minuscule` |
| 0 | `None` |

- **Conversion**: When hostile `PERSUADE` or `TERRORIZE` reduces a non-player entity's loyalty to `<= 0`:
  - Control transfers (along with its subordinate subtree) to the persuading/terrorizing entity if it has `< 5` direct subordinates; otherwise `lord = 0` (free agent).
  - Post-conversion loyalty resets to `15` (`Limited`) for `PERSUADE` or `10` (`Minuscule`) for `TERRORIZE`.
- **`PERSUADE target [skill] [bribe]`** (7 days, same location):
  - Transfer `actual_bribe = min(bribe, caller.silver)` from caller to target.
  - If `target.is_player`: log persuasion attempt & bribe received to target's report; do not alter loyalty or lord.
  - Compute `skill_score = 2 * caller.Skills[skill] + caller.Skills[Oratory] + caller.Skills[Courtliness]` (without double-counting if `skill` is `Oratory` or `Courtliness`).
  - `delta = 2 + skill_score/2 + floor(sqrt(actual_bribe / 10))`.
  - Multiple entities with the same ultimate lord persuading the same target on the same day combine their `delta` values.
  - Same ultimate lord -> `loyalty = min(100, loyalty + delta)`; different ultimate lord -> `loyalty -= delta` (check conversion at `<= 0`).
- **`TERRORIZE [place] [severity] [mode]`** (7 days, same location, `severity` clamped `1..10`, `place=0` defaults to caller's current location):
  - Any entity in the same place with `Garrison == true` sets its attitude toward caller to `Hostile (3)`.
  - `combat_power = max(1, caller.count * (caller.Skills[Melee] + caller.Skills[Archery] + caller.Skills[Cavalry]))`.
  - `delta = severity + min(10, combat_power / 10)`.
  - Same ultimate lord -> `loyalty = min(79, loyalty + delta)` (capped at `Very Loyal`).
  - Different ultimate lord -> `loyalty -= delta` (check conversion at `<= 0`).
  - If target is a `Place` and `severity > 3`: `population = max(0, population - (population * (severity - 3)) / 100)`.

### 9.5 Turn Folder Layout, Parser & Report Visibility (G3.1, G7.1, G8.2)

- **Directory Layout**:
  ```text
  <game_dir>/
    turn-0000/
      meta.json          # turn, year, lune, rng_seed, next_entity_id, capital_id
      map.json           # places, exits, markets
      entities.json      # units, vehicles, things, events (includes pending order queues)
      characters/        # optional new character JSON files ingested before Day 0
      orders/            # normalized UTF-8 player order files (p<player_id>.txt)
      reports/           # generated UTF-8 turn reports (p<player_id>.txt) + engine.log
    turn-0001/
      meta.json          # post-turn snapshot ready for next turn
      map.json
      entities.json
      orders/
      reports/
  ```
- **Order Ingestion Assumptions**:
  - An external process fetches player orders, rejects invalid UTF-8, strips BOM, normalizes line endings to LF, strips trailing spaces (preserving blank lines), and writes `orders/p<player_id>.txt`.
  - A player file `p<player_id>.txt` may only submit orders for entities whose `UltimateLord == player_id`; unauthorized entity blocks are logged and ignored.
  - Each player receives one combined UTF-8 text report `reports/p<player_id>.txt` covering the PC and all entities in its Telepathy control subtree, plus an engine-wide `reports/engine.log`.
- **Order Parser**:
  - Accepts case-insensitive command names or numeric IDs.
  - `GARRISON` is strictly ID `29`.
  - `PILLAGE` and `TAX` both map to ID `23`; by name they preserve intent, by numeric `23` the engine treats it as `TAX` if caller's ultimate lord rules the place, else `PILLAGE`.
  - `CANCEL` as the first order line in an entity block clears its persisted pending queue before enqueueing new orders.
  - Unimplemented commands (`USE`, `STUDY`, `WORK`, `BUY`, `SELL`, `FOLLOW`, `PILLAGE`, `TAX`, `EXECUTE`, `ARMOR`, `TELL`) parse, validate basic arity, schedule on the clock, and emit `<id>: <COMMAND> not implemented` when resolved.
- **MVP Visibility (Spotting Bypass)**:
  - `EXPLORE` and end-of-Lune automatic reports display **all** entities in the observer's current `Place`, including colors (`wearing the colors of <lord_id>` when `lord != 0`) and stack relationships.
  - Exits are printed on first visit to a Place (tracked via `visited_places` per entity) or on explicit `EXPLORE`.

### 9.6 Unit Lifecycle & Silver Transfer (`PAY`, `FORM` / `Names:`, `RECRUIT`) (G3.6)

- **`PAY target money [money_left]`** (0 days, same location):
  - Places and Things cannot pay; Places cannot receive silver; an entity cannot pay itself.
  - `money >= 0`, `money_left >= 0`.
  - Mercenary restriction (§2.2): if the payer is a mercenary, the recipient must also be a mercenary with the same `UltimateLord`.
  - If `money == 0`, desired payment is all silver the payer currently holds; otherwise desired payment is `money`.
  - If `money > 0 && money_left == 0 && payer.silver < money`, the order fails (`insufficient silver`).
  - Otherwise `actual = min(desired, max(0, payer.silver - money_left))` is transferred from payer to target (retaining at least `money_left` silver).
- **`FORM armor [species] [silver] [num_orders]`** (0 days) & **`Names:`**:
  - Places and Things cannot `FORM`.
  - `armor` must be `1..9`; `species` defaults to `0` (`Human`) and only `Human` is formable via `FORM` (Undead/Demons require magic).
  - `silver >= 0`, `num_orders >= 0`.
  - Creator must have `< 5` direct subordinates (`MaxSubordinates`).
  - Formation cost for Humans: `cost = 500 + ((armor - 1) * 100) / 8` (`500` at Armor 1 up to `600` at Armor 9).
  - Creator must have at least `cost` silver. After paying `cost`, `actual_grant = min(silver, creator.silver)` is transferred to the new unit.
  - New unit starts with: allocated `NextEntityID`, `Count = 1`, `Species = Human`, `Armor = armor`, `Silver = actual_grant`, empty `Skills`, `Lord = creator.ID`, `Loyalty = 45` (`Indifferent`), `Morale = 75`, `DefaultAttitude = Neutral`, `Location = creator.Location`, `StackParent = creator.ID` (stacked directly beneath creator), `VisitedPlaces = {creator.Location: true}`.
  - **Delegated orders (`num_orders`)**: Moves the next `min(num_orders, len(creator.PendingOrders))` queued orders from `creator.PendingOrders` to the new unit's `PendingOrders`.
    If `FORM` fails after basic parameter validation (e.g., full subordinates or insufficient silver), those `num_orders` delegated orders are discarded from the creator's queue so the creator does not accidentally execute orders intended for the child unit.
  - **Naming (`Names:`)**: During order ingestion, `Names:` entries are authorized by `UltimateLord(creator_id) == player_id` and queued FIFO per `creator_id`.
    When `FORM` succeeds, it pops the next queued name if present and unique (case-insensitive across all entities); otherwise it assigns `Unit <id>` (ensuring uniqueness).
  - Zero-day round-robin re-reads entity IDs between passes so newly formed units with delegated 0-day orders execute on the same day.
- **`RECRUIT number_sought pay_offered`** (14 days):
  - Only living non-player, non-illusion `Human` `Unit` entities may `RECRUIT` (initial PCs cannot recruit per §2.1/§5).
  - `number_sought >= 1`, `pay_offered >= 0`.
  - Caller's current `Place` must not be `Ocean` and must have `Population > 0`.
  - Required bonus per recruit: `req = 5 + armor + sum(15 * L * L for non-magic skills) + sum(100 * L * L for magic skills)`.
    If caller's `UltimateLord` rules the current `Place`, `req = max(1, (req * 4) / 5)` (20% discount).
  - Local population cap per 14-day order: `pop_cap = min(place.Population, max(1, place.Population / 20))` (0 if `Population <= 0`).
  - At completion (Day `clock`), `actual_offer = min(pay_offered, unit.silver)`, `recruited = min(number_sought, pop_cap, actual_offer / req)`.
  - Silver spent: `0` if `recruited == 0`; if `actual_offer / number_sought >= req`, `spent = (actual_offer * recruited) / number_sought` (prorated offered bonus); otherwise `spent = min(actual_offer, recruited * req)`.
  - Updates `unit.Count += recruited`, `unit.Silver -= spent`, and `place.Population = max(0, place.Population - recruited)`.
