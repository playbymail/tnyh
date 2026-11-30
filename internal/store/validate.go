package store

import (
	"fmt"
	"strings"

	"github.com/playbymail/tnyh/internal/model"
)

// ValidateState verifies structural, referential, and global state invariants for a world snapshot (spec/state.md).
func ValidateState(state *model.State) error {
	if state == nil {
		return fmt.Errorf("state is nil")
	}
	if state.Meta.Year < 1 {
		return fmt.Errorf("invalid meta.year %d (must be >= 1)", state.Meta.Year)
	}
	if state.Meta.Lune < 1 || state.Meta.Lune > model.LunesPerYear {
		return fmt.Errorf("invalid meta.lune %d (must be 1..%d)", state.Meta.Lune, model.LunesPerYear)
	}

	names := make(map[string]model.EntityID, len(state.Entities))
	subCounts := make(map[model.EntityID]int)
	var maxID model.EntityID

	for _, id := range state.SortedEntityIDs() {
		e := state.Entities[id]
		if e == nil {
			return fmt.Errorf("entity %d is nil", id)
		}
		if e.ID != id {
			return fmt.Errorf("entity map key %d does not match entity.id %d", id, e.ID)
		}
		if e.ID <= 0 {
			return fmt.Errorf("invalid entity id %d (must be > 0)", e.ID)
		}
		if e.ID > maxID {
			maxID = e.ID
		}
		trimmedName := strings.TrimSpace(e.Name)
		if trimmedName == "" {
			return fmt.Errorf("entity %d has empty name", id)
		}
		lowerName := strings.ToLower(trimmedName)
		if prevID, exists := names[lowerName]; exists {
			return fmt.Errorf("duplicate entity name %q on entities %d and %d", e.Name, prevID, id)
		}
		names[lowerName] = id

		if err := validateEntityPayload(e); err != nil {
			return err
		}

		// Location check for non-Place living entities.
		if e.Kind != model.KindPlace && !e.IsDead() {
			loc, ok := state.Entities[e.Location]
			if !ok || loc.Kind != model.KindPlace {
				return fmt.Errorf("entity %d (%s): invalid location %d", id, e.Name, e.Location)
			}
		}

		// Lord & subordinate limits.
		if e.Lord != 0 {
			lord, ok := state.Entities[e.Lord]
			if !ok {
				return fmt.Errorf("entity %d (%s): lord %d does not exist", id, e.Name, e.Lord)
			}
			if e.Lord == id {
				return fmt.Errorf("entity %d (%s): cannot be its own lord (use 0 for free agent)", id, e.Name)
			}
			if lord.Kind == model.KindThing {
				return fmt.Errorf("entity %d (%s): Thing %d cannot control subordinates", id, e.Name, lord.ID)
			}
			if !e.IsDead() {
				subCounts[e.Lord]++
			}
		}

		// Stack parent checks.
		if e.StackParent != 0 {
			if e.Kind == model.KindPlace {
				return fmt.Errorf("place %d (%s): places cannot be stacked", id, e.Name)
			}
			if e.StackParent == id {
				return fmt.Errorf("entity %d (%s): cannot stack under itself", id, e.Name)
			}
			parent, ok := state.Entities[e.StackParent]
			if !ok {
				return fmt.Errorf("entity %d (%s): stack parent %d does not exist", id, e.Name, e.StackParent)
			}
			if parent.Kind == model.KindPlace {
				return fmt.Errorf("entity %d (%s): cannot stack under place %d", id, e.Name, parent.ID)
			}
			if !e.IsDead() && parent.Location != e.Location {
				return fmt.Errorf("entity %d (%s): location %d does not match stack parent %d location %d", id, e.Name, e.Location, parent.ID, parent.Location)
			}
		}
	}

	if state.Meta.CapitalID != 0 {
		capEnt, ok := state.Entities[state.Meta.CapitalID]
		if !ok || capEnt.Kind != model.KindPlace {
			return fmt.Errorf("meta.capital_id %d is not a valid place", state.Meta.CapitalID)
		}
	}

	if state.Meta.NextEntityID <= maxID {
		return fmt.Errorf("meta.next_entity_id %d must be greater than max entity id %d", state.Meta.NextEntityID, maxID)
	}

	for lordID, count := range subCounts {
		if count > model.MaxSubordinates {
			return fmt.Errorf("entity %d has %d direct subordinates (max %d)", lordID, count, model.MaxSubordinates)
		}
	}

	// Check Place exits, Lord cycles, and Stack cycles.
	for _, id := range state.SortedEntityIDs() {
		e := state.Entities[id]
		if e.Kind == model.KindPlace && e.Place != nil {
			seenDirs := make(map[model.DirectionID]bool)
			for _, ex := range e.Place.Exits {
				if ex.Direction <= 0 {
					return fmt.Errorf("place %d (%s): invalid exit direction %d", id, e.Name, ex.Direction)
				}
				if seenDirs[ex.Direction] {
					return fmt.Errorf("place %d (%s): duplicate exit direction %d", id, e.Name, ex.Direction)
				}
				seenDirs[ex.Direction] = true
				dest, ok := state.Entities[ex.DestID]
				if !ok || dest.Kind != model.KindPlace {
					return fmt.Errorf("place %d (%s): exit %d references invalid place %d", id, e.Name, ex.Direction, ex.DestID)
				}
			}
		}

		if hasCycle(state, id, func(x *model.Entity) model.EntityID { return x.Lord }) {
			return fmt.Errorf("entity %d (%s): lord hierarchy contains a cycle", id, e.Name)
		}
		if hasCycle(state, id, func(x *model.Entity) model.EntityID { return x.StackParent }) {
			return fmt.Errorf("entity %d (%s): stack hierarchy contains a cycle", id, e.Name)
		}
	}

	return nil
}

func validateEntityPayload(e *model.Entity) error {
	switch e.Kind {
	case model.KindPlace:
		if e.Place == nil {
			return fmt.Errorf("entity %d (%s): kind=place missing place payload", e.ID, e.Name)
		}
		if e.Place.Damage < 0 || e.Place.Damage > model.MaxPlaceDamage {
			return fmt.Errorf("entity %d (%s): place damage %d must be in 0..%d", e.ID, e.Name, e.Place.Damage, model.MaxPlaceDamage)
		}
		if e.Place.PeasantSilver < 0 {
			return fmt.Errorf("entity %d (%s): peasant silver %d must be >= 0", e.ID, e.Name, e.Place.PeasantSilver)
		}
	case model.KindUnit:
		if e.Unit == nil {
			return fmt.Errorf("entity %d (%s): kind=unit missing unit payload", e.ID, e.Name)
		}
		if e.Unit.Count < 1 && !e.Unit.Dead {
			return fmt.Errorf("entity %d (%s): living unit count %d must be >= 1", e.ID, e.Name, e.Unit.Count)
		}
		if e.Unit.Armor < 1 {
			return fmt.Errorf("entity %d (%s): armor %d must be >= 1", e.ID, e.Name, e.Unit.Armor)
		}
		if e.Unit.MercenarySalary < 0 {
			return fmt.Errorf("entity %d (%s): mercenary salary %d must be >= 0", e.ID, e.Name, e.Unit.MercenarySalary)
		}
		if e.Unit.ContractLunes < 0 {
			return fmt.Errorf("entity %d (%s): contract lunes %d must be >= 0", e.ID, e.Name, e.Unit.ContractLunes)
		}
	case model.KindVehicle:
		if e.Vehicle == nil {
			return fmt.Errorf("entity %d (%s): kind=vehicle missing vehicle payload", e.ID, e.Name)
		}
		if e.Vehicle.TravelDays <= 0 {
			return fmt.Errorf("entity %d (%s): vehicle travel_days %d must be > 0", e.ID, e.Name, e.Vehicle.TravelDays)
		}
	case model.KindThing:
		if e.Thing == nil {
			return fmt.Errorf("entity %d (%s): kind=thing missing thing payload", e.ID, e.Name)
		}
		if e.Thing.Count < 0 {
			return fmt.Errorf("entity %d (%s): thing count %d must be >= 0", e.ID, e.Name, e.Thing.Count)
		}
	case model.KindEvent:
		if e.Event == nil {
			return fmt.Errorf("entity %d (%s): kind=event missing event payload", e.ID, e.Name)
		}
	default:
		return fmt.Errorf("entity %d (%s): unknown kind %q", e.ID, e.Name, e.Kind)
	}
	return nil
}

func hasCycle(state *model.State, start model.EntityID, next func(*model.Entity) model.EntityID) bool {
	seen := make(map[model.EntityID]bool)
	curr := start
	for curr != 0 {
		if seen[curr] {
			return true
		}
		seen[curr] = true
		e, ok := state.Entities[curr]
		if !ok {
			return false
		}
		curr = next(e)
	}
	return false
}
