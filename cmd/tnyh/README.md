# `tnyh play`

`play` runs a script that builds a world in memory, queues orders and new characters, runs turns through `engine.RunTurn`, and checks state and reports.
It prints one deterministic JSON object per command, so the same script always prints the same output.

```sh
go run ./cmd/tnyh play scripts/battle.jsonl
go run ./cmd/tnyh play -keep-going one.jsonl two.jsonl
```

A script is one JSON object per line. Blank lines and lines starting with `#` or `//` are skipped.
With no script files named (or `-`), commands are read from standard input; lines are numbered across all files.
Unknown JSON members are rejected on every command, including inside `entity` and `design`.

`-keep-going` continues after a failed command; `play` still exits with status 1.

## Commands

| `do` | Members | What it does |
|---|---|---|
| `world` | optional `seed`, `turn`, `year`, `lune`, `capital` | Starts an empty world (year and lune default to 1). |
| `sample` | | Starts from the `init-sample` world (state only, without its sample orders). |
| `load` | `dir`, optional `turn` | Starts from `<dir>/turn-NNNN`, including its `characters/` and `orders/`. |
| `entity` | `entity` | Adds an entity, or replaces the one with its ID, in the `map.json`/`entities.json` schema ([spec/io.md](../../spec/io.md)). Raises `next_entity_id` past it. |
| `character` | `design` | Validates and queues a character design (`characters/*.json` schema) for the next run. |
| `orders` | `player`, `lines` | Parses and queues one player's order file, one array element per line. Parser warnings appear in `warnings`. |
| `seed` | `seed` | Sets `meta.rng_seed`. |
| `run` | optional `times` (1 to 100) | Validates the world, runs turns, and validates every result. Queued input goes into the first turn only, and after `times` the report commands see only the last turn's reports. A turn that fails leaves the world as it was before that turn, as `tnyh run` does by not saving it, and leaves no reports, so report commands fail until the next successful run. |
| `show` | `id` | Prints the entity as `entity`. |
| `save` | `dir` | Writes the world to `<dir>/turn-NNNN`, and the last run's reports into the turn it processed. |
| `assert_meta` | any of `turn`, `year`, `lune` | `turn` is the next turn to run. |
| `assert_entity` | `id`, plus any of `location`, `lord`, `stack_parent_id`, `loyalty`, `default_attitude`, `attitudes` (entity ID → attitude; 0 is unset), `garrison`, `pending_orders` (queued order count), `active_order` (verb of the order in progress, `""` for none), `active_days_left`, `silver`, `silver_min`, `silver_max`, and for units `count`, `count_min`, `count_max`, `morale`, `morale_min`, `morale_max`, `armor`, `dead`, `skills` (skill ID → level) | Reports every mismatch at once. |
| `assert_place` | `id`, plus any of `lord`, `loyalty`, `population`, `walls`, `damage`, `peasant_silver`, `peasant_silver_min`, `peasant_silver_max` | |
| `assert_report` | `player` or `engine_log: true`, plus `contains` and/or `lacks` | Checks the last run's report; `outcome` is the first line containing `contains`. `contains` must match within one line, but `lacks` fails if the text appears anywhere in the report, so give it an entity prefix such as `"102: Day 14: Battle"` to avoid matching other units' lines. |
| `report` | `player` or `engine_log: true`, optional `grep` | Prints the last run's report lines containing `grep` (every line when empty) as `lines`. Checks nothing; use it to see what the engine said while writing a script. |

Every command also accepts `comment` and `expect_error`: a case-insensitive substring the command's error must contain, which turns that error into success.

## Output

```json
{"line":11,"do":"run","ok":true,"outcome":"ran turn 0","turn":1,"year":1,"lune":2,"reports":[101,201]}
{"line":18,"do":"assert_report","ok":false,"error":"not as expected: report of player 201 of turn 0 lacks \"Lost\"","turn":1,"year":1,"lune":2}
```

`turn`, `year`, and `lune` are the world's calendar after the command.

## Scripts

Every `scripts/*.jsonl` file runs in `go test ./cmd/tnyh` (`TestPlayScripts`), which also checks that two runs print the same output.

- `scripts/battle.jsonl`: a host marches into hostile hills, wins, and loots the field.
- `scripts/combat.jsonl`: who `MOVE` and `ATTACK` fight on arrival, walls, and the strength formula (terrain multipliers and Military Tactics), with fighters no hit can kill.
- `scripts/movement.jsonl`: travel times by unit class, multi-direction `MOVE`, sub-locations, ocean entry, and failed moves.
- `scripts/stacking.jsonl`: `JOIN`, a stack moving at its slowest member's pace, `TAKE` and its failures, desertion, and `DROP`.
- `scripts/vehicles.jsonl`: ships setting a stack's pace and carrying it onto the Ocean, a vehicle leading a stack, a ship's silver paying its crew, `base_days` exits, heavy goods, and a naval battle with Naval Tactics.
- `scripts/pay.jsonl`: `PAY` amounts, the `MoneyLeft` floor, paying everything, failures, and the mercenary rule.
- `scripts/form.jsonl`: `FORM` cost and grants, delegated orders, `Names:` and default names, discarded orders on failure, and the subordinate cap.
- `scripts/recruit.jsonl`: `RECRUIT` cost per recruit, the owned-place discount, the population cap, partial pay, and failures.
- `scripts/declare.jsonl`: `DECLARE` default and explicit attitudes, failures, and how attitudes reach a lord's units and the other side's faction.
- `scripts/swear.jsonl`: `SWEAR` moving a whole subtree, overflow to free agent, swearing to no one, cycle and Thing guards, and the mercenary rules.
- `scripts/persuade.jsonl`: `PERSUADE` power, bribes, same-day batching, conversion with a vassal, conversion to a free agent when the persuader is full, player-character immunity, and failures.
- `scripts/garrison.jsonl`: `GARRISON` on and off, garrisons turning Hostile on `TERRORIZE` and `PILLAGE` (but not for allies), and the weekly attack that follows.
- `scripts/terrorize.jsonl`: `TERRORIZE` power, the friendly loyalty ceiling, weakening and conversion, population loss, severity clamping, player-character immunity, and failures.
- `scripts/explore.jsonl`: `EXPLORE` listing exits with the observer's travel times, exits shown on a first visit but not a return visit, and failures.
- `scripts/characters.jsonl`: new character designs: automatic and explicit IDs, every start location mode, starting silver, every validation rule, and failed turns leaving the world unchanged.
- `scripts/orders.jsonl`: timed orders and leftover queues carried into the next turn, `CANCEL` (with and without new orders, and ignored after an order), appending to a carried queue, and orders for another player's units.
- `scripts/study.jsonl`: `STUDY` costs, durations that make success certain, study carried across turns, the Cavalry horse rule, and failures.
- `scripts/armor.jsonl`: `ARMOR` free decreases, weekly paid steps up (free for unsworn player characters, 5x for Undead), kept partial progress, and failures.
- `scripts/work.jsonl`: `WORK` earnings by skill class and place wealth, using only the cases with no risk roll, and failures.
- `scripts/upkeep.jsonl`: End of Lune: morale recovery, upkeep drawn up the stack from the same faction only, every kind of unpaid unit (NPCs, player characters, demons, mercenaries, illusions), contract expiry, place recovery, peasant spending, and release from a dead lord.
- `scripts/weekly.jsonl`: the weekly combat check (who attacks whom, factions, Neutral stacks, the once-per-Lune limit) and spotting (each roll's chance, no-roll cases, and hidden colors), with outcomes made certain by unkillable fighters and zero concealment.
- `scripts/taxes.jsonl`: `TAX`, `PILLAGE` (including numeric `23` and the force cap), peasant loot, and End-of-Lune recovery, with every number worked from the spec.
