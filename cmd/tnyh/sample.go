package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/playbymail/tnyh/internal/model"
	"github.com/playbymail/tnyh/internal/orders"
	"github.com/playbymail/tnyh/internal/store"
)

// BuildSampleState constructs a small runnable T'Nyc world exercising movement,
// stacking, loyalty, character loading, and stubbed commands/phases.
func BuildSampleState() *model.State {
	state := model.NewState(model.Meta{
		Turn:         0,
		Year:         1,
		Lune:         1,
		RNGSeed:      42,
		NextEntityID: 400,
		CapitalID:    1,
	})

	// Places (1..5)
	state.Entities[1] = &model.Entity{
		ID:      1,
		Name:    "Golden City",
		Kind:    model.KindPlace,
		Loyalty: 60,
		Place: &model.PlaceData{
			Terrain:    model.TerrainCity,
			Population: 12000,
			Walls:      4,
			Exits: []model.Exit{
				{Direction: 1, Name: "Out", Terrain: model.TerrainSteppe, DestID: 2, IsSublocation: true},
			},
			Market: []model.MarketEntry{
				{CommodityID: 40, Name: "Spices", Side: "produces", Price: 35},
				{CommodityID: 97, Name: "Toads, Black Horn", Side: "consumes", Price: 24, StartDay: 1, EndDay: 300},
			},
		},
	}
	state.Entities[2] = &model.Entity{
		ID:      2,
		Name:    "Golden Plains",
		Kind:    model.KindPlace,
		Loyalty: 45,
		Place: &model.PlaceData{
			Terrain:    model.TerrainSteppe,
			Population: 3500,
			Exits: []model.Exit{
				{Direction: model.DirIn, Name: "In", Terrain: model.TerrainCity, DestID: 1, IsSublocation: true},
				{Direction: model.DirEast, Name: "East", Terrain: model.TerrainForest, DestID: 3},
				{Direction: model.DirSouth, Name: "South", Terrain: model.TerrainHills, DestID: 4},
				{Direction: model.DirWest, Name: "West", Terrain: model.TerrainOcean, DestID: 5},
			},
		},
	}
	state.Entities[3] = &model.Entity{
		ID:      3,
		Name:    "Whispering Woods",
		Kind:    model.KindPlace,
		Loyalty: 45,
		Place: &model.PlaceData{
			Terrain:    model.TerrainForest,
			Population: 1200,
			Exits: []model.Exit{
				{Direction: model.DirWest, Name: "West", Terrain: model.TerrainSteppe, DestID: 2},
			},
		},
	}
	state.Entities[4] = &model.Entity{
		ID:      4,
		Name:    "Deep Hills",
		Kind:    model.KindPlace,
		Loyalty: 45,
		Place: &model.PlaceData{
			Terrain:    model.TerrainHills,
			Population: 800,
			Exits: []model.Exit{
				{Direction: model.DirNorth, Name: "North", Terrain: model.TerrainSteppe, DestID: 2},
			},
			Market: []model.MarketEntry{
				{CommodityID: 12, Name: "Iron Ore", Side: "produces", Price: 18},
			},
		},
	}
	state.Entities[5] = &model.Entity{
		ID:   5,
		Name: "Amber Sea",
		Kind: model.KindPlace,
		Place: &model.PlaceData{
			Terrain: model.TerrainOcean,
			Exits: []model.Exit{
				{Direction: model.DirEast, Name: "East", Terrain: model.TerrainSteppe, DestID: 2},
			},
		},
	}

	// Player 101: Conan (light cavalry, starts in Golden City with guard 102 stacked beneath)
	state.Entities[101] = &model.Entity{
		ID:              101,
		Name:            "Conan",
		Kind:            model.KindUnit,
		Location:        1,
		DefaultAttitude: model.AttitudeFriendly,
		VisitedPlaces:   map[model.EntityID]bool{1: true},
		Unit: &model.UnitData{
			Species: model.SpeciesHuman,
			Count:   1,
			Armor:   3,
			Silver:  4000,
			Morale:  model.DefaultMorale,
			Skills: map[model.SkillID]int{
				model.SkillMelee:           10,
				model.SkillCavalry:         4,
				model.SkillMilitaryTactics: 3,
				model.SkillSwimming:        1,
				model.SkillSailing:         2,
				model.SkillStealth:         5,
			},
			IsPlayer: true,
		},
	}

	// Subordinate 102: Mylian Guard (sworn to & stacked under 101)
	state.Entities[102] = &model.Entity{
		ID:              102,
		Name:            "Mylian Guard",
		Kind:            model.KindUnit,
		Location:        1,
		Lord:            101,
		Loyalty:         60,
		DefaultAttitude: model.AttitudeNeutral,
		StackParent:     101,
		VisitedPlaces:   map[model.EntityID]bool{1: true},
		Unit: &model.UnitData{
			Species: model.SpeciesHuman,
			Count:   10,
			Armor:   3,
			Silver:  250,
			Morale:  model.DefaultMorale,
			Skills: map[model.SkillID]int{
				model.SkillMelee: 3,
			},
		},
	}

	// Thing 103: loose portable artifact in Golden Plains
	state.Entities[103] = &model.Entity{
		ID:       103,
		Name:     "Imperial Signet",
		Kind:     model.KindThing,
		Location: 2,
		Thing: &model.ThingData{
			CommodityID: 500,
			TravelDays:  0,
			Portable:    true,
		},
	}

	// Player 201: Lady Vex (diplomat in Golden Plains)
	state.Entities[201] = &model.Entity{
		ID:              201,
		Name:            "Lady Vex",
		Kind:            model.KindUnit,
		Location:        2,
		DefaultAttitude: model.AttitudeNeutral,
		VisitedPlaces:   map[model.EntityID]bool{2: true},
		Unit: &model.UnitData{
			Species: model.SpeciesHuman,
			Count:   1,
			Armor:   2,
			Silver:  8000,
			Morale:  model.DefaultMorale,
			Skills: map[model.SkillID]int{
				model.SkillOratory:     8,
				model.SkillCourtliness: 7,
				model.SkillIntrigue:    5,
				model.SkillLore:        5,
			},
			IsPlayer: true,
		},
	}

	// NPC 202: Village Bailiff (free agent with low loyalty in Golden Plains)
	state.Entities[202] = &model.Entity{
		ID:              202,
		Name:            "Village Bailiff",
		Kind:            model.KindUnit,
		Location:        2,
		Loyalty:         12,
		DefaultAttitude: model.AttitudeNeutral,
		Unit: &model.UnitData{
			Species: model.SpeciesHuman,
			Count:   1,
			Armor:   2,
			Silver:  100,
			Morale:  model.DefaultMorale,
			Skills: map[model.SkillID]int{
				model.SkillAdministration: 3,
			},
		},
	}

	// NPC 301: Hostile bandits garrisoning Deep Hills
	state.Entities[301] = &model.Entity{
		ID:              301,
		Name:            "Iron Bandits",
		Kind:            model.KindUnit,
		Location:        4,
		Loyalty:         50,
		DefaultAttitude: model.AttitudeHostile,
		Garrison:        true,
		Unit: &model.UnitData{
			Species: model.SpeciesHuman,
			Count:   15,
			Armor:   4,
			Silver:  500,
			Morale:  model.DefaultMorale,
			Skills: map[model.SkillID]int{
				model.SkillMelee: 4,
			},
		},
	}

	return state
}

// WriteSampleScenario writes turn-0000 state, a sample new character JSON,
// and sample order files p101.txt and p201.txt into baseDir.
func WriteSampleScenario(baseDir string) error {
	turnDir := store.TurnDir(baseDir, 0)
	if err := store.SaveTurn(turnDir, BuildSampleState()); err != nil {
		return err
	}

	charDir := filepath.Join(turnDir, "characters")
	if err := os.MkdirAll(charDir, 0o755); err != nil {
		return fmt.Errorf("create characters dir: %w", err)
	}
	marcus := orders.CharacterDesign{
		Name:          "Marcus the Trader",
		Armor:         2,
		Attitude:      model.AttitudeNeutral,
		StartLocation: "capital",
		Skills: map[model.SkillID]int{
			model.SkillTrading:     8,
			model.SkillCourtliness: 6,
			model.SkillOratory:     5,
			model.SkillStewardship: 4,
			model.SkillSailing:     2,
		},
		Description: "An ambitious merchant seeking routes along the River Gold.",
	}
	charJSON, err := json.MarshalIndent(marcus, "", "  ")
	if err != nil {
		return err
	}
	charJSON = append(charJSON, '\n')
	if err := os.WriteFile(filepath.Join(charDir, "marcus.json"), charJSON, 0o644); err != nil {
		return err
	}

	p101Orders := `Entity 101, Conan
Orders: 5
drop 102
move 1
take 103
move 5
work 13 5

Entity 102, Mylian Guard
Orders: 2
move 1 3
explore
`
	if err := os.WriteFile(filepath.Join(turnDir, "orders", "p101.txt"), []byte(p101Orders), 0o644); err != nil {
		return err
	}

	p201Orders := `Entity 201, Lady Vex
Orders: 3
persuade 202 11 500
terrorize 2 5
study 11 28
`
	if err := os.WriteFile(filepath.Join(turnDir, "orders", "p201.txt"), []byte(p201Orders), 0o644); err != nil {
		return err
	}

	return nil
}
