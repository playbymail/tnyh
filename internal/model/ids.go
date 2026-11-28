package model

import "fmt"

// EntityID uniquely identifies any entity in the world (Place, Unit, Vehicle, Thing, Event).
type EntityID int

// EntityKind discriminates entity categories.
type EntityKind string

const (
	KindPlace   EntityKind = "place"
	KindUnit    EntityKind = "unit"
	KindVehicle EntityKind = "vehicle"
	KindThing   EntityKind = "thing"
	KindEvent   EntityKind = "event"
)

// Attitude represents an entity's stance toward another entity or the world.
type Attitude int

const (
	AttitudeUnset    Attitude = 0
	AttitudeFriendly Attitude = 1
	AttitudeNeutral  Attitude = 2
	AttitudeHostile  Attitude = 3
)

func (a Attitude) String() string {
	switch a {
	case AttitudeFriendly:
		return "Friendly"
	case AttitudeNeutral:
		return "Neutral"
	case AttitudeHostile:
		return "Hostile"
	default:
		return "Unset"
	}
}

func (a Attitude) IsValid() bool {
	return a >= AttitudeFriendly && a <= AttitudeHostile
}

// TerrainID identifies a Place or Exit terrain type (§9.2).
type TerrainID int

const (
	TerrainUnknown   TerrainID = 0
	TerrainOcean     TerrainID = 1
	TerrainSteppe    TerrainID = 2
	TerrainForest    TerrainID = 3
	TerrainHills     TerrainID = 4
	TerrainMountains TerrainID = 5
	TerrainSwamp     TerrainID = 6
	TerrainDesert    TerrainID = 7
	TerrainRiver     TerrainID = 8
	TerrainCity      TerrainID = 9
	TerrainCastle    TerrainID = 10
	TerrainTower     TerrainID = 11
)

var terrainNames = map[TerrainID]string{
	TerrainUnknown:   "Unknown",
	TerrainOcean:     "Ocean",
	TerrainSteppe:    "Steppe",
	TerrainForest:    "Forest",
	TerrainHills:     "Hills",
	TerrainMountains: "Mountains",
	TerrainSwamp:     "Swamp",
	TerrainDesert:    "Desert",
	TerrainRiver:     "River",
	TerrainCity:      "City",
	TerrainCastle:    "Castle",
	TerrainTower:     "Tower",
}

func (t TerrainID) String() string {
	if name, ok := terrainNames[t]; ok {
		return name
	}
	return fmt.Sprintf("Terrain(%d)", int(t))
}

func (t TerrainID) IsSublocation() bool {
	return t == TerrainCity || t == TerrainCastle || t == TerrainTower
}

// SpeciesID identifies a unit's species (§9.2).
type SpeciesID int

const (
	SpeciesHuman  SpeciesID = 0
	SpeciesHorse  SpeciesID = 1
	SpeciesUndead SpeciesID = 2
	SpeciesDemon  SpeciesID = 3
)

var speciesNames = map[SpeciesID]string{
	SpeciesHuman:  "Human",
	SpeciesHorse:  "Horse",
	SpeciesUndead: "Undead",
	SpeciesDemon:  "Demon",
}

func (s SpeciesID) String() string {
	if name, ok := speciesNames[s]; ok {
		return name
	}
	return fmt.Sprintf("Species(%d)", int(s))
}

// DirectionID identifies an exit direction (§6.1).
type DirectionID int

const (
	DirHold      DirectionID = 0
	DirNorth     DirectionID = 1
	DirNorthEast DirectionID = 2
	DirEast      DirectionID = 3
	DirSouthEast DirectionID = 4
	DirSouth     DirectionID = 5
	DirSouthWest DirectionID = 6
	DirWest      DirectionID = 7
	DirNorthWest DirectionID = 8
	DirIn        DirectionID = 9
)

var directionNames = map[DirectionID]string{
	DirHold:      "Hold",
	DirNorth:     "North",
	DirNorthEast: "North East",
	DirEast:      "East",
	DirSouthEast: "South East",
	DirSouth:     "South",
	DirSouthWest: "South West",
	DirWest:      "West",
	DirNorthWest: "North West",
	DirIn:        "In",
}

func (d DirectionID) String() string {
	if name, ok := directionNames[d]; ok {
		return name
	}
	return fmt.Sprintf("Direction(%d)", int(d))
}

// SkillID identifies a skill from the §4.1 registry.
type SkillID int

const (
	SkillNone               SkillID = 0
	SkillAdministration     SkillID = 1
	SkillArchery            SkillID = 2
	SkillCavalry            SkillID = 3
	SkillCourtliness        SkillID = 4
	SkillEntertainment      SkillID = 5
	SkillFarming            SkillID = 6
	SkillGaming             SkillID = 7
	SkillHerding            SkillID = 8
	SkillIntrigue           SkillID = 9
	SkillLore               SkillID = 10
	SkillOratory            SkillID = 11
	SkillMedicine           SkillID = 12
	SkillMelee              SkillID = 13
	SkillMilitaryLeadership SkillID = 14
	SkillMilitaryTactics    SkillID = 15
	SkillNavalTactics       SkillID = 16
	SkillSailing            SkillID = 17
	SkillShipbuilding       SkillID = 18
	SkillStealth            SkillID = 19
	SkillStewardship        SkillID = 20
	SkillTracking           SkillID = 21
	SkillTrading            SkillID = 22
	SkillForestry           SkillID = 23
	SkillMining             SkillID = 24
	SkillFishing            SkillID = 25

	SkillMagicResistance SkillID = 32
	SkillFireMagic       SkillID = 33
	SkillEarthMagic      SkillID = 34
	SkillAirMagic        SkillID = 35
	SkillWaterMagic      SkillID = 36
	SkillScrying         SkillID = 37
	SkillGatecraft       SkillID = 38
	SkillIllusions       SkillID = 39
	SkillSummoning       SkillID = 40
	SkillNecromancy      SkillID = 41

	SkillScribe    SkillID = 50
	SkillPottery   SkillID = 51
	SkillHerbalist SkillID = 52

	SkillSwimming SkillID = 65
)

var skillNames = map[SkillID]string{
	SkillNone:               "None",
	SkillAdministration:     "Administration",
	SkillArchery:            "Archery",
	SkillCavalry:            "Cavalry",
	SkillCourtliness:        "Courtliness",
	SkillEntertainment:      "Entertainment",
	SkillFarming:            "Farming",
	SkillGaming:             "Gaming",
	SkillHerding:            "Herding",
	SkillIntrigue:           "Intrigue",
	SkillLore:               "Lore",
	SkillOratory:            "Oratory",
	SkillMedicine:           "Medicine",
	SkillMelee:              "Melee",
	SkillMilitaryLeadership: "Military Leadership",
	SkillMilitaryTactics:    "Military Tactics",
	SkillNavalTactics:       "Naval Tactics",
	SkillSailing:            "Sailing",
	SkillShipbuilding:       "Shipbuilding",
	SkillStealth:            "Stealth",
	SkillStewardship:        "Stewardship",
	SkillTracking:           "Tracking",
	SkillTrading:            "Trading",
	SkillForestry:           "Forestry",
	SkillMining:             "Mining",
	SkillFishing:            "Fishing",
	SkillMagicResistance:    "Magic Resistance",
	SkillFireMagic:          "Fire Magic",
	SkillEarthMagic:         "Earth Magic",
	SkillAirMagic:           "Air Magic",
	SkillWaterMagic:         "Water Magic",
	SkillScrying:            "Scrying",
	SkillGatecraft:          "Gatecraft",
	SkillIllusions:          "Illusions",
	SkillSummoning:          "Summoning",
	SkillNecromancy:         "Necromancy",
	SkillScribe:             "Scribe",
	SkillPottery:            "Pottery",
	SkillHerbalist:          "Herbalist",
	SkillSwimming:           "Swimming",
}

func (s SkillID) String() string {
	if name, ok := skillNames[s]; ok {
		return name
	}
	return fmt.Sprintf("Skill(%d)", int(s))
}

func (s SkillID) IsValid() bool {
	if s == SkillNone {
		return false
	}
	_, ok := skillNames[s]
	return ok
}

func (s SkillID) IsCombat() bool {
	return s == SkillArchery || s == SkillCavalry || s == SkillMelee
}

func (s SkillID) IsMagic() bool {
	return s >= SkillMagicResistance && s <= SkillNecromancy
}

// MagicCostRank returns 1..10 along the magic cost ordering (spec/registries.md §7.2), or 0 if non-magic.
func (s SkillID) MagicCostRank() int {
	switch s {
	case SkillMagicResistance:
		return 1
	case SkillFireMagic:
		return 2
	case SkillEarthMagic:
		return 3
	case SkillAirMagic:
		return 4
	case SkillWaterMagic:
		return 5
	case SkillScrying:
		return 6
	case SkillNecromancy:
		return 7
	case SkillGatecraft:
		return 8
	case SkillIllusions:
		return 9
	case SkillSummoning:
		return 10
	default:
		return 0
	}
}

// NonMagicCostRank returns 1..25 scaling with skill ID within non-magic groupings (spec/subroutines.md §8.1), or 0 if invalid/magic.
func (s SkillID) NonMagicCostRank() int {
	if !s.IsValid() || s.IsMagic() {
		return 0
	}
	switch {
	case s >= 1 && s <= 25:
		return int(s)
	case s >= SkillScribe && s <= SkillHerbalist:
		return int(s) - 40 // 10..12
	case s == SkillSwimming:
		return 10
	default:
		return 10
	}
}
