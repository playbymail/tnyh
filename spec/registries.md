# Static Registries & Open Gap Index

Authoritative ID tables and consolidated index of unspecified `[GAP]` items.

---

## 1. Calendar & Lunes

- `1` Lune = `28` days (`4` weeks of `7` days).
- `1` Year = `13` Lunes (`364` days) + `YearTurn` (`0`-day wrap between Lune `13` and Lune `1`, `LOCKED`).

| Lune | Season | Imperial Name | Mechanical / Thematic Notes (`[GAP G1.2]`) |
|---:|---|---|---|
| `..` | Winter | YearTurn | 0-day wrap (`LOCKED`); snows melting |
| `1` | Spring | Seeds to the Soil | Planting time |
| `2` | Spring | Seeds to the Soil | Spring rains |
| `3` | Spring | Clouds of War | Summer showers |
| `4` | Summer | Clouds of War | Planting ends, war begins |
| `5` | Summer | Doom Thunder | Peak combat season |
| `6` | Summer | Doom Thunder | |
| `7` | Summer | Safe Harbor | Hurricane season (ship foundering risk) |
| `8` | Summer | Safe Harbor | Ships in port |
| `9` | Fall | Sunstrike | Storms end |
| `10` | Fall | Wanderer's Night | Weather cools; peasant militia return to harvest |
| `11` | Fall | Harvest Nights | Peasant militia return to harvest |
| `12` | Winter | Ice Death | Weather cools |
| `13` | Winter | Sunreturning | Shortest day |

- **Named Weeks (`[GAP G1.3]`)**: `Years' Turn`, `Ice Break Week`, `First Seed`, `Storm Birth`, `Fire Loom`, `Burn Day`, `Deserters' Day` (day mappings and mechanical hooks deferred).

---

## 2. Terrains (`TerrainID`) (`LOCKED`)

| ID | Name | `IsSublocation()` | Notes |
|---:|---|---|---|
| `0` | `Unknown` | `false` | Default/sentinel |
| `1` | `Ocean` | `false` | Requires `Vehicle` or `Swimming >= 1` for all living units in stack |
| `2` | `Steppe` | `false` | |
| `3` | `Forest` | `false` | |
| `4` | `Hills` | `false` | |
| `5` | `Mountains` | `false` | |
| `6` | `Swamp` | `false` | |
| `7` | `Desert` | `false` | |
| `8` | `River` | `false` | |
| `9` | `City` | `true` | Always 7-day transition; preferred random PC start |
| `10` | `Castle` | `true` | Always 7-day transition |
| `11` | `Tower` | `true` | Always 7-day transition |

---

## 3. Species (`SpeciesID`) (`LOCKED`)

| ID | Name | Formable via `FORM` | Recruitable via `RECRUIT` | Notes |
|---:|---|---|---|---|
| `0` | `Human` | Yes | Yes | Default species |
| `1` | `Horse` | No | No | Mounts; consumed at `Cavalry` L1 study |
| `2` | `Undead` | No | No | Created via `Necromancy`; decay/water rules `[GAP G7.2]` |
| `3` | `Demon` | No | No | Created via `Summoning`; binding/rebellion, immutable armor `[GAP G7.2]` |

---

## 4. Directions (`DirectionID`) (`LOCKED`)

| ID | Name | Notes |
|---:|---|---|
| `0` | `Hold` | Stay in current location (7 days) |
| `1` | `North` | |
| `2` | `North East` | |
| `3` | `East` | |
| `4` | `South East` | |
| `5` | `South` | |
| `6` | `South West` | |
| `7` | `West` | |
| `8` | `North West` | |
| `9` | `In` | Sub-location transition (always 7 days) |
| `10+` | *(named exit)* | Special exits (e.g., Castle); uses `Exit.Name` |

---

## 5. Attitudes (`Attitude`) (`LOCKED`)

| ID | Name | Notes |
|---:|---|---|
| `0` | `Unset` | Inherits from `UltimateLord` or falls back to `Neutral` |
| `1` | `Friendly` | Allows `JOIN`; not attacked by `MOVE` or `ATTACK` |
| `2` | `Neutral` | Default world attitude; attacked by `ATTACK`, not by `MOVE` |
| `3` | `Hostile` | Attacked by both `MOVE` and `ATTACK`; set by `TriggerGarrisons` |

---

## 6. Loyalty Scale (`LOCKED`)

| Numeric Score (`0..100`) | Grade | Notes |
|---:|---|---|
| *(special)* | `Player` | When `IsPlayer == true`; immune to coercion |
| `93..100` | `Fanatic` | |
| `80..92` | `Extreme` | Above `TERRORIZE` ceiling |
| `65..79` | `Very Loyal` | `MaxTerrorLoyalty = 79` |
| `51..64` | `Loyal` | |
| `38..50` | `Indifferent` | `DefaultNPCLoyalty = 45` |
| `25..37` | `Disgruntled` | |
| `13..24` | `Limited` | `PersuadeFlipScore = 15` |
| `1..12` | `Minuscule` | `TerrorFlipScore = 10` *(source spelling: `Minescule`)* |
| `0` | `None` | Hostile `PERSUADE`/`TERRORIZE` hitting `<= 0` triggers `ConvertEntity` |

---

## 7. Skills (`SkillID`)

### 7.1 Skill Table (`LOCKED` IDs; effect formulas `[GAP G3.4, G3.5, G6.1, G6.3, G6.4, G7.2]`)

- `IsCombat()` = `{2 (Archery), 3 (Cavalry), 13 (Melee)}`.
- `IsMagic()` = `32 <= id <= 41`.
- `IsValid()` = defined below and `id != 0`.

| ID | Name | Category | Mechanical Role |
|---:|---|---|---|
| `0` | `None` | — | Sentinel (`IsValid() == false`) |
| `1` | `Administration` | Personal | Governing cities/provinces; boosts economy & tax revenue |
| `2` | `Archery` | Combat | Ranged combat; makes unit armed |
| `3` | `Cavalry` | Combat | Mounted combat; requires/consumes 1 Horse/member at L1; cavalry speed |
| `4` | `Courtliness` | Personal | Etiquette; passive bonus to `PERSUADE` (`LOCKED`) |
| `5` | `Entertainment` | Personal | Safe `WORK` income (higher payoff for groups) |
| `6` | `Farming` | Production | Governing agricultural provinces; boosts economy & tax revenue |
| `7` | `Gaming` | Personal | Gambling via `WORK` (can gain or lose silver) |
| `8` | `Herding` | Production | Governing ranching provinces; boosts economy & tax revenue |
| `9` | `Intrigue` | Personal | Concealment/detection; `WORK` blackmail (risky); `USE` affects loyalty |
| `10` | `Lore` | Personal | Background info; aids detection/information |
| `11` | `Oratory` | Personal | Passive bonus to `PERSUADE` (`LOCKED`); `USE` affects province loyalty |
| `12` | `Medicine` | Personal | Healing wounds (personal combat); high maintenance & `WORK` pay |
| `13` | `Melee` | Combat | Hand-to-hand combat; makes unit armed |
| `14` | `Military Leadership` | Combat | Leading large armies; reduces routs; forced marches |
| `15` | `Military Tactics` | Combat | Land combat command bonus (top of stack) & tactical assessment |
| `16` | `Naval Tactics` | Combat | Sea combat command bonus (top of stack) & seascape assessment |
| `17` | `Sailing` | Personal | Ship captain skill; reduces storm foundering, improves navigation |
| `18` | `Shipbuilding` | Production | `[GAP G3.4]` No description in source rules |
| `19` | `Stealth` | Personal | Concealment, hides colors, larceny (`WORK`/`USE`), escapes, spotting |
| `20` | `Stewardship` | Production | Governing castles/fortresses; boosts economy & tax revenue |
| `21` | `Tracking` | Production | Woodcraft, alertness/spotting, governing trapping/herding provinces |
| `22` | `Trading` | Production | Market price/volume info & buy/sell edge |
| `23` | `Forestry` | Production | Governing forest provinces; boosts economy & tax revenue |
| `24` | `Mining` | Production | Governing mountain/mining provinces; boosts economy & tax revenue |
| `25` | `Fishing` | Production | `[GAP G3.4]` No description in source rules |
| `32` | `Magic Resistance` | Magic | Passive; reduces offensive spell effects |
| `33` | `Fire Magic` | Magic | Offensive/environmental fire & drought |
| `34` | `Earth Magic` | Magic | Earthquakes, mineral extraction (ineffective at sea) |
| `35` | `Air Magic` | Magic | Wind, weather, flight, pinning armies, mud |
| `36` | `Water Magic` | Magic | Seas, rivers, aquatic creatures, weather |
| `37` | `Scrying` | Magic | Passive & active peering into nearby provinces, piercing disguises/illusions |
| `38` | `Gatecraft` | Magic | Creating/sensing/using portals & hurling objects |
| `39` | `Illusions` | Magic | Concealment, fake units/things, disguises |
| `40` | `Summoning` | Magic | Conjuring/binding demons |
| `41` | `Necromancy` | Magic | Raising/commanding undead |
| `50` | `Scribe` | Province Prod | Province literary production & info |
| `51` | `Pottery` | Province Prod | Province ceramic production & info |
| `52` | `Herbalist` | Province Prod | Province herb cultivation & growing season info |
| `65` | `Swimming` | Movement | Crossing `Ocean` (`LOCKED`); only starting movement skill |

- `[GAP G3.4]` Source order examples reference `Engineering [57]`, which is absent from the official skill table.

### 7.2 Magic Cost Ordering (`[GAP G6.1, G6.2]`)
Cheapest to most expensive (for both `STUDY` and monthly upkeep):
`1. Magic Resistance` -> `2. Fire` -> `3. Earth` -> `4. Air` -> `5. Water` -> `6. Scrying` -> `7. Necromancy` -> `8. Gatecraft` -> `9. Illusions` -> `10. Summoning`.

---

## 8. Open Gap Index

All remaining design decisions required before converting `STUBBED`/`GAP` items to `LOCKED`:

| Gap ID | Topic | Primary Location |
|---|---|---|
| `G1.2` | Seasonal modifiers (rains, hurricanes, harvest militia, winter) | [lifecycle.md](lifecycle.md#1-calendar--determinism-locked), [registries.md](registries.md#1-calendar--lunes) |
| `G1.3` | Named weeks day numbers & hooks | [lifecycle.md](lifecycle.md#1-calendar--determinism-locked), [registries.md](registries.md#1-calendar--lunes) |
| `G2.1` | Terrain travel/combat multipliers | [subroutines.md](subroutines.md#1-movement--speed) |
| `G2.3` | Ship types, costs, capacities, storm foundering formula | [state.md](state.md#vehicledata-kind--vehicle) |
| `G2.5` | Persistent `Event` lifecycle, attachment & tick semantics | [state.md](state.md#eventdata-kind--event) |
| `G3.3` | `FOLLOW` duration (`28d` vs 1 target order) & edge cases | [orders.md](orders.md#12-follow) |
| `G3.4` | `18. Shipbuilding`, `25. Fishing`, and `57. Engineering` | [registries.md](registries.md#71-skill-table-locked-ids-effect-formulas-gap-g34-g35-g61-g63-g64-g72) |
| `G3.5` | `USE` per-skill dispatch table (params, costs, risks, effects) | [orders.md](orders.md#3-use) |
| `G3.7` | `ARMOR` costs/timing for `Place.Walls` & weekly retraining | [orders.md](orders.md#27-armor), [lifecycle.md](lifecycle.md#43-weekly-hooks--days-7-14-21-28-stubbed) |
| `G3.8` | `TELL` protocol & Heroic Adventure interaction | [orders.md](orders.md#28-tell) |
| `G4.1` | Land & naval combat formulas + per-Lune combat throttle state | [subroutines.md](subroutines.md#3-encounters-combat-capture--booty), [state.md](state.md#unitdata-kind--unit) |
| `G4.2` | Duels & assassination (isolating target from stack) | [subroutines.md](subroutines.md#3-encounters-combat-capture--booty) |
| `G4.3` | Morale rout thresholds & recovery | [state.md](state.md#unitdata-kind--unit), [subroutines.md](subroutines.md#3-encounters-combat-capture--booty) |
| `G4.4` | Booty split between victor and local peasants | [subroutines.md](subroutines.md#3-encounters-combat-capture--booty) |
| `G4.5` | Capture probability, multi-attack lethality, weekly escape, `EXECUTE` | [subroutines.md](subroutines.md#3-encounters-combat-capture--booty), [orders.md](orders.md#24-execute) |
| `G4.6` | Wound tracking, natural/`Medicine` healing, drowning checks | [state.md](state.md#unitdata-kind--unit), [lifecycle.md](lifecycle.md#44-end-of-lune-pipeline--day-28) |
| `G6.1` | `STUDY` exact costs, proration & partial progress | [subroutines.md](subroutines.md#81-skill-study--progression-gap-g61), [orders.md](orders.md#8-study) |
| `G6.2` | Monthly upkeep, downward stack flow & mercenary contracts | [lifecycle.md](lifecycle.md#44-end-of-lune-pipeline--day-28) |
| `G6.3` | `WORK` income & risk formulas | [orders.md](orders.md#9-work) |
| `G6.4` | `PILLAGE` / `TAX` revenue, economy damage & governance counters | [orders.md](orders.md#23-pillage--tax) |
| `G6.5` | Bazaar market clearing, order books, price drift & pioneering | [state.md](state.md#placedata-kind--place-stored-in-mapjson), [lifecycle.md](lifecycle.md#44-end-of-lune-pipeline--day-28), [orders.md](orders.md#10-buy--11-sell) |
| `G7.1` | Spotting / concealment vs detection math & color hiding | [subroutines.md](subroutines.md#7-observation--spotting) |
| `G7.2` | Magic spells, illusion evaporation, undead/demon decay & binding | [subroutines.md](subroutines.md#82-special-magic-units-gap-g72) |
