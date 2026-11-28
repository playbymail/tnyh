package orders

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/playbymail/tnyh/internal/model"
)

const (
	StartingSkillPoints = 25
	MaxStartingSkills   = 7
	BaseStartingSilver  = 4000
	BonusStartingSilver = 8000
)

// CharacterDesign represents a new player character design JSON file (§3, §9.2).
type CharacterDesign struct {
	ID            model.EntityID        `json:"id,omitempty"`
	Name          string                `json:"name"`
	Armor         int                   `json:"armor"`
	Attitude      model.Attitude        `json:"attitude,omitempty"`
	StartLocation string                `json:"start_location,omitempty"` // "capital" (default) or "random"
	LocationID    model.EntityID        `json:"location_id,omitempty"`    // optional explicit starting place
	Skills        map[model.SkillID]int `json:"skills"`
	Description   string                `json:"description,omitempty"`
	Rumors        string                `json:"rumors,omitempty"`
}

// ValidateCharacterDesign verifies §3 character creation rules.
func ValidateCharacterDesign(d CharacterDesign) error {
	if strings.TrimSpace(d.Name) == "" {
		return fmt.Errorf("character name is required")
	}
	if d.Armor < 1 || d.Armor > 9 {
		return fmt.Errorf("character %q: armor %d must be between 1 and 9", d.Name, d.Armor)
	}
	if d.Attitude != model.AttitudeUnset && !d.Attitude.IsValid() {
		return fmt.Errorf("character %q: invalid attitude %d (must be 1..3)", d.Name, d.Attitude)
	}
	if len(d.Skills) > MaxStartingSkills {
		return fmt.Errorf("character %q: %d skills exceeds maximum %d", d.Name, len(d.Skills), MaxStartingSkills)
	}

	total := 0
	for skillID, level := range d.Skills {
		if !skillID.IsValid() {
			return fmt.Errorf("character %q: invalid skill id %d", d.Name, skillID)
		}
		if level < 1 || level > 10 {
			return fmt.Errorf("character %q: skill %s level %d must be between 1 and 10", d.Name, skillID, level)
		}
		total += level
	}
	if total != StartingSkillPoints {
		return fmt.Errorf("character %q: skill points total %d, expected %d", d.Name, total, StartingSkillPoints)
	}
	return nil
}

// ApplyCharacterDesign validates and adds a new player character to state (§3, §9.2).
func ApplyCharacterDesign(state *model.State, d CharacterDesign, rng *rand.Rand) (*model.Entity, error) {
	if err := ValidateCharacterDesign(d); err != nil {
		return nil, err
	}

	for _, existing := range state.Entities {
		if strings.EqualFold(existing.Name, d.Name) {
			return nil, fmt.Errorf("character name %q already exists (entity %d)", d.Name, existing.ID)
		}
	}

	locID, err := resolveStartLocation(state, d, rng)
	if err != nil {
		return nil, fmt.Errorf("character %q: %w", d.Name, err)
	}

	id := d.ID
	if id == 0 {
		id = state.Meta.NextEntityID
		if id <= 0 {
			id = 1
		}
		for state.Entities[id] != nil {
			id++
		}
	} else if state.Entities[id] != nil {
		return nil, fmt.Errorf("character %q: entity id %d already exists", d.Name, id)
	}
	if state.Meta.NextEntityID <= id {
		state.Meta.NextEntityID = id + 1
	}

	att := d.Attitude
	if att == model.AttitudeUnset {
		att = model.AttitudeNeutral
	}

	silver := BonusStartingSilver
	skillsCopy := make(map[model.SkillID]int, len(d.Skills))
	for k, v := range d.Skills {
		skillsCopy[k] = v
		if v >= 9 {
			silver = BaseStartingSilver
		}
	}

	ent := &model.Entity{
		ID:              id,
		Name:            d.Name,
		Kind:            model.KindUnit,
		Location:        locID,
		DefaultAttitude: att,
		VisitedPlaces:   map[model.EntityID]bool{locID: true},
		Unit: &model.UnitData{
			Species:  model.SpeciesHuman,
			Count:    1,
			Armor:    d.Armor,
			Silver:   silver,
			Skills:   skillsCopy,
			Morale:   model.DefaultMorale,
			IsPlayer: true,
		},
	}
	state.Entities[id] = ent
	return ent, nil
}

func resolveStartLocation(state *model.State, d CharacterDesign, rng *rand.Rand) (model.EntityID, error) {
	if d.LocationID > 0 {
		p, ok := state.Entities[d.LocationID]
		if !ok || p.Kind != model.KindPlace {
			return 0, fmt.Errorf("explicit start location %d is not a valid place", d.LocationID)
		}
		return d.LocationID, nil
	}

	mode := strings.ToLower(strings.TrimSpace(d.StartLocation))
	if mode == "" || mode == "capital" {
		if p, ok := state.Entities[state.Meta.CapitalID]; ok && p.Kind == model.KindPlace {
			return state.Meta.CapitalID, nil
		}
		return 0, fmt.Errorf("capital place %d not found in map", state.Meta.CapitalID)
	}

	if mode == "random" {
		var cities []model.EntityID
		var land []model.EntityID
		for _, id := range state.SortedEntityIDs() {
			e := state.Entities[id]
			if e.Kind != model.KindPlace || e.Place == nil {
				continue
			}
			if e.Place.Terrain == model.TerrainCity {
				cities = append(cities, id)
			}
			if e.Place.Terrain != model.TerrainOcean {
				land = append(land, id)
			}
		}
		pool := cities
		if len(pool) == 0 {
			pool = land
		}
		if len(pool) == 0 {
			return 0, fmt.Errorf("no valid starting place available")
		}
		slices.Sort(pool)
		if rng == nil {
			return pool[0], nil
		}
		return pool[rng.IntN(len(pool))], nil
	}

	return 0, fmt.Errorf("unknown start_location %q (expected \"capital\" or \"random\")", d.StartLocation)
}
