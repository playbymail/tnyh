# Persistence, Order Parsing & Report Projections

Pure I/O contracts (decoders and projections over `State`). None of these define game rules directly; they define the exact disk layout, input grammar, and output formatting.

---

## 1. Immutable Turn Directory Layout (`LOCKED`)

Each turn snapshot lives in `<game_dir>/turn-NNNN/` (4-digit zero-padded):

```text
<game_dir>/
  turn-0000/
    meta.json          # World Meta snapshot (pre-turn)
    map.json           # { "places": [ ...KindPlace entities... ] }
    entities.json      # { "entities": [ ...non-Place entities... ] }
    characters/        # Optional *.json new CharacterDesign files (ingested before Day 0)
    orders/            # Optional p<player_id>.txt player order files (ingested before Day 0)
    reports/           # Generated UTF-8 outputs: p<player_id>.txt + engine.log
  turn-0001/
    meta.json          # Post-turn snapshot ready for Turn 1
    map.json
    entities.json
    orders/
    reports/
```

### Load / Save Contracts (`internal/store/store.go`)
- **`LoadTurn(turnDir)`**:
  1. Reads `meta.json`, `map.json` (defaults `Kind = "place"` if empty), and `entities.json`.
  2. Rejects duplicate `Entity.ID` across or within files.
  3. Runs `ValidateState(state)` (see [state.md](state.md#4-global-state-invariants-locked)).
- **`SaveTurn(turnDir, state)`**:
  1. Runs `ValidateState(state)` first.
  2. Creates `turnDir`, `orders/`, and `reports/`.
  3. Writes entities sorted by ascending `EntityID`: `KindPlace` -> `map.json`, all others -> `entities.json` (empty arrays serialize as `[]`, never `null`).
  4. Pretty-printed 2-space indented JSON with trailing LF.

---

## 2. Character Design Input (`characters/*.json`) (`LOCKED`)

Loaded in ascending filename order before Day 0.

```json
{
  "id": 101,
  "name": "Aric of Valen",
  "armor": 3,
  "attitude": 2,
  "start_location": "capital",
  "location_id": 0,
  "skills": { "13": 8, "15": 6, "11": 6, "19": 5 },
  "description": "optional",
  "rumors": "optional"
}
```

- `id`, `attitude`, `start_location`, `location_id`, `description`, `rumors` are optional.
- Validation and state mutations are specified in [lifecycle.md](lifecycle.md#41-phase-0a-character-ingestion-locked).

---

## 3. Electronic Order File Grammar (`orders/p<player_id>.txt`) (`LOCKED`)

### Normalization Assumptions
External intake guarantees valid UTF-8, no BOM, LF line endings, and stripped trailing spaces (preserving blank lines). Filenames must match `p<positive_int>.txt`; files are loaded in ascending `player_id` order.

### Grammar

```text
# or ; starts a comment line (ignored); blank lines ignored

Entity <id>, <name>       # comma optional: "Entity <id> [<name>]" also accepted
Orders: <line_count>      # optional; mismatch vs raw order lines emits parser warning
cancel                    # optional; MUST appear before any order line in block
<cmd_name_or_id> [p0] [p1] [p2] [p3]
...

Names:
<creator_entity_id> <new_unit_name>
...
```

### Parsing Rules
1. **Keywords**: `Entity`, `Orders:`, `cancel`, `Names:`, and command verbs are case-insensitive.
2. **`Orders: <count>`**: Checked against raw order lines parsed in the block (prior to multi-direction expansion) and includes orders that will be delegated via `FORM`'s `NumOrders`. Mismatch emits a non-fatal parser warning.
3. **Parameters**: Whitespace-delimited integers (max `4`); omitted trailing parameters default to `0`. Non-numeric parameters or `> 4` parameters emit a warning and skip the line.
4. **Command Resolution**:
   - Integer token -> validated against `IsValidCommandID`. For numeric `23`, `Order.Verb` is left `""` so the engine disambiguates `TAX` vs `PILLAGE` by place ownership at execution time.
   - Word token -> looked up case-insensitively (`TAX` maps to `CmdPillage (23)` with `Verb = "TAX"`).
5. **Multi-Direction Expansion**: If command is `MOVE (1)` or `ATTACK (2)` and `> 1` parameter was provided, emit one sequential single-direction `Order` per non-zero parameter.
6. **`Names:` Section**: Switches parser into name-assignment mode until the next `Entity` header. Also supports an inline entry on the `Names:` line itself (`Names: 101 Iron Guard`). Remainder of line after `<creator_id>` is the unit name (spaces preserved).
7. **Authorization**: Enforced during Phase 0b ingestion (`UltimateLord(entityID) == playerID`), not during parsing.

---

## 4. Turn Report Projection (`reports/p<player_id>.txt` & `engine.log`) (`LOCKED`)

### Player Report Structure
One UTF-8 file per player in `Players()`, covering `ControlSubtree(playerID)` in ascending `EntityID` order:

```text
T'Nyc Turn Report — Turn <turn>, Year <year>, Lune <lune>
Player: <PC.Name> [<PC.ID>]

<id>: === <Name> [<id>] (<kind>) ===
<id>: Location: <PlaceName> [<place_id>]        # omitted for KindPlace
<id>: Unit: <Count> <Species>, Armor <Armor>, Silver <Silver>, Morale <Morale>, Attitude <DefaultAttitude>
<id>: Lord: <Lord>, Loyalty: <Grade> (<Score>)  # or "Loyalty: Player" for unsworn PC
<id>: Stacked under: <StackParent>              # if StackParent != 0
<id>: Stacked above: [<child_ids...>]           # if StackChildren non-empty
<id>: Garrison: ON                              # if Garrison == true
<id>: In progress: <Verb> (<RemainingDays> days remaining)  # if ActiveOrder != nil
<id>: <chronological entity log lines...>
```

### Place Observation Block (`ObservePlace(observer, showExits)`)

```text
<obs_id>:
<obs_id>: Sees <PlaceName> [<place_id>]:
<obs_id>:     Place, <TerrainName> [<terrain_id>], population <families>
<obs_id>:     Walls: <walls_rating>                                      # only if Walls > 0
<obs_id>:     Economic damage: <damage>%                                 # only if Damage > 0
<obs_id>:     wearing the colors of <lord_id>                            # only if Place.Lord != 0
<obs_id>:     direction <dir_id>, <DirName>, is <TerrainName>            # exits only if showExits
<obs_id>:         goes to <DestName> [<dest_id>], <days> days            # omits ", <days> days" for sub-locations
<obs_id>:       [between <start_day> and <end_day> ]<side> <CommName> [<comm_id>] at <price> silver
<obs_id>:     Sees <OccName> [<occ_id>] (<summary>[, wearing the colors of <lord>][, stacked under <parent>])   # only spotted stacks; colors only if ColorsVisible
```

- **Sub-location Exit Formatting**: Exits where `dir == 9`, `exit.IsSublocation`, or either endpoint terrain is `{City, Castle, Tower}` omit `, <days> days`.
- **Exit Travel Days**: Non-sublocation exits display `TravelDays(state, observer.ID, exit)` tailored to the observer's current stack.
- **Occupant Summary**:
  - `KindUnit`: `"<Count> <Species>, armor <Armor>"`
  - `KindVehicle`: `"vehicle"`
  - `KindThing`: `"thing"`
  - Other: `"<kind>"`
- **`engine.log`**: Chronological global diagnostic log of turn boundaries, character loads, order queuing/rejections, stub triggers, conversions, formations, recruitments, and end-of-Lune phases.
