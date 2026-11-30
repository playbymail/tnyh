package engine

import "github.com/playbymail/tnyh/internal/model"

// SkillMults scales the combat skills of a figure for one terrain.
type SkillMults struct {
	Melee, Archery, Cavalry float64
}

// CombatRules holds every tunable number for combat (G4.1) and rout & morale recovery (G4.3).
// Playtest tuning edits CombatTuning below (tests derive their expectations from it); spec/subroutines.md §3.1 lists the same names and defaults.
type CombatRules struct {
	Terrain        map[model.TerrainID]SkillMults // per-terrain skill multipliers (lookup only)
	DefaultTerrain SkillMults                     // terrains missing from Terrain
	Species        map[model.SpeciesID]float64    // per-species multiplier on figure value (missing = 1.0)

	UnarmedValue         float64 // per-figure value floor for figures with weak or no combat skills
	MoraleFactorFloor    float64 // value multiplier at Morale 0 (rises linearly to 1.0 at Morale 100)
	TacticsBonusPerLevel float64 // side strength bonus per Military/Naval Tactics level of the stack top

	MaxRounds   int     // rounds per battle
	HitRate     float64 // hits per round as a fraction of side strength
	HitVariance float64 // total width of the uniform hit roll, centered on 1.0
	ArmorImmune int     // effective armor at which kill chance reaches 0

	MoraleLossPerLoss  float64 // morale lost per round per 100% of the side's starting figures lost that round
	BreakLossFraction  float64 // a side that has lost this fraction of its starting figures routs
	RoutMorale         int     // a side whose average morale falls below this routs
	RoutMoralePerLevel int     // rout threshold reduction per Military Leadership level of the stack top

	PursuitHitMult           float64 // pursuit hits vs a routed side, as a multiple of one normal round
	PursuitReductionPerLevel float64 // pursuit hit reduction per Military Leadership level of the routed top
	RoutMoralePenalty        int     // extra morale lost by every surviving unit of a routed side

	MoraleRecovery         int // End-of-Lune morale regained by units below DefaultMorale
	MoraleRecoveryPerLevel int // extra End-of-Lune recovery per Military Leadership level of the stack top

	// Booty (G4.4).
	BootyShare        map[model.TerrainID]float64 // victor's share of the loser's dropped silver per terrain (lookup only)
	DefaultBootyShare float64                     // terrains missing from BootyShare
	BootyLoyaltyFloor float64                     // loyalty factor when the victor's followers have loyalty 0
	PeasantSpendRate  float64                     // fraction of PeasantSilver spent or hidden each End of Lune
}

var CombatTuning = CombatRules{
	Terrain: map[model.TerrainID]SkillMults{
		model.TerrainSteppe:    {Melee: 1.0, Archery: 1.0, Cavalry: 1.5},
		model.TerrainDesert:    {Melee: 1.0, Archery: 1.0, Cavalry: 1.5},
		model.TerrainForest:    {Melee: 1.25, Archery: 0.75, Cavalry: 0.5},
		model.TerrainSwamp:     {Melee: 1.25, Archery: 0.75, Cavalry: 0.5},
		model.TerrainHills:     {Melee: 1.0, Archery: 1.25, Cavalry: 0.75},
		model.TerrainMountains: {Melee: 1.0, Archery: 1.25, Cavalry: 0.25},
		model.TerrainRiver:     {Melee: 1.0, Archery: 1.0, Cavalry: 0.75},
		model.TerrainCity:      {Melee: 1.0, Archery: 1.0, Cavalry: 0.5},
		model.TerrainCastle:    {Melee: 1.0, Archery: 1.0, Cavalry: 0.5},
		model.TerrainTower:     {Melee: 1.0, Archery: 1.0, Cavalry: 0.5},
		model.TerrainOcean:     {Melee: 1.0, Archery: 1.0, Cavalry: 0},
	},
	DefaultTerrain: SkillMults{Melee: 1.0, Archery: 1.0, Cavalry: 1.0},
	Species: map[model.SpeciesID]float64{
		model.SpeciesHuman:  1.0,
		model.SpeciesHorse:  0,
		model.SpeciesUndead: 1.0,
		model.SpeciesDemon:  1.0,
	},

	UnarmedValue:         0.2,
	MoraleFactorFloor:    0.5,
	TacticsBonusPerLevel: 0.10,

	MaxRounds:   3,
	HitRate:     0.10,
	HitVariance: 0.5,
	ArmorImmune: 9,

	MoraleLossPerLoss:  40,
	BreakLossFraction:  0.5,
	RoutMorale:         25,
	RoutMoralePerLevel: 3,

	PursuitHitMult:           1.0,
	PursuitReductionPerLevel: 0.10,
	RoutMoralePenalty:        10,

	MoraleRecovery:         10,
	MoraleRecoveryPerLevel: 2,

	BootyShare: map[model.TerrainID]float64{
		model.TerrainSteppe:    0.7,
		model.TerrainDesert:    0.7,
		model.TerrainRiver:     0.6,
		model.TerrainForest:    0.5,
		model.TerrainSwamp:     0.5,
		model.TerrainHills:     0.5,
		model.TerrainMountains: 0.5,
		model.TerrainCity:      0.4,
		model.TerrainCastle:    0.4,
		model.TerrainTower:     0.4,
		model.TerrainOcean:     0.6,
	},
	DefaultBootyShare: 0.5,
	BootyLoyaltyFloor: 0.5,
	PeasantSpendRate:  0.25,
}
