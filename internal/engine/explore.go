package engine

import (
	"fmt"
	"strings"

	"github.com/playbymail/tnyh/internal/model"
)

func (r *Runner) startExplore(e *model.Entity) (int, bool) {
	if e.Kind == model.KindThing || e.Kind == model.KindPlace {
		r.reports.LogEntity(e.ID, "Day %d: EXPLORE failed: %s cannot explore", r.clock, e.Kind)
		return 0, false
	}
	return model.DaysPerWeek, true
}

func (r *Runner) completeExplore(e *model.Entity) {
	e.MarkVisited(e.Location)
	r.reports.LogEntity(e.ID, "Day %d: Explored current location", r.clock)
	r.observePlace(e, true)
}

// observePlace emits a §7.2-formatted place description to observer's report (MVP spotting bypass §9.5).
func (r *Runner) observePlace(observer *model.Entity, showExits bool) {
	if observer == nil || observer.Kind == model.KindPlace || observer.IsDead() {
		return
	}
	place, ok := r.state.Entities[observer.Location]
	if !ok || place.Place == nil {
		return
	}

	r.reports.LogEntity(observer.ID, "")
	r.reports.LogEntity(observer.ID, "Sees %s [%d]:", place.Name, place.ID)
	r.reports.LogEntity(observer.ID, "    Place, %s [%d], population %d", place.Place.Terrain, int(place.Place.Terrain), place.Place.Population)
	if place.Place.Walls > 0 {
		r.reports.LogEntity(observer.ID, "    Walls: %d", place.Place.Walls)
	}
	if place.Place.Damage > 0 {
		r.reports.LogEntity(observer.ID, "    Economic damage: %d%%", place.Place.Damage)
	}
	if place.Lord != 0 {
		r.reports.LogEntity(observer.ID, "    wearing the colors of %d", place.Lord)
	}

	if showExits {
		for i := range place.Place.Exits {
			ex := &place.Place.Exits[i]
			dirName := ex.Name
			if dirName == "" {
				dirName = ex.Direction.String()
			}
			r.reports.LogEntity(observer.ID, "    direction %d, %s, is %s", int(ex.Direction), dirName, ex.Terrain)
			dest := r.state.Entities[ex.DestID]
			destName := fmt.Sprintf("Place %d", ex.DestID)
			destIsSub := false
			if dest != nil {
				destName = dest.Name
				if dest.Place != nil && dest.Place.Terrain.IsSublocation() {
					destIsSub = true
				}
			}
			isSub := ex.Direction == model.DirIn || ex.IsSublocation || place.Place.Terrain.IsSublocation() || destIsSub
			if isSub {
				r.reports.LogEntity(observer.ID, "        goes to %s [%d]", destName, ex.DestID)
			} else {
				days := TravelDays(r.state, observer.ID, ex)
				r.reports.LogEntity(observer.ID, "        goes to %s [%d], %d days", destName, ex.DestID, days)
			}
		}
	}

	for _, m := range place.Place.Market {
		prefix := ""
		if m.StartDay > 0 || m.EndDay > 0 {
			prefix = fmt.Sprintf("between %d and %d ", m.StartDay, m.EndDay)
		}
		r.reports.LogEntity(observer.ID, "      %s%s %s [%d] at %d silver", prefix, m.Side, m.Name, m.CommodityID, m.Price)
	}

	// Show the other living occupants whose stacks the observer spots (spec/subroutines.md §7.3).
	for _, occID := range r.state.Occupants(place.ID) {
		if occID == observer.ID {
			continue
		}
		occ := r.state.Entities[occID]
		if occ == nil || !r.spots(observer.ID, occID) {
			continue
		}
		showColors := occ.Kind != model.KindUnit || r.colorsVisible(observer.ID, occ)
		r.reports.LogEntity(observer.ID, "    Sees %s", formatOccupantSummary(occ, showColors))
	}
}

func formatOccupantSummary(e *model.Entity, showColors bool) string {
	var parts []string
	switch e.Kind {
	case model.KindUnit:
		if e.Unit != nil {
			parts = append(parts, fmt.Sprintf("%d %s, armor %d", e.Unit.Count, e.Unit.Species, e.Unit.Armor))
		}
	case model.KindVehicle:
		parts = append(parts, "vehicle")
	case model.KindThing:
		parts = append(parts, "thing")
	default:
		parts = append(parts, string(e.Kind))
	}
	if e.Lord != 0 && showColors {
		parts = append(parts, fmt.Sprintf("wearing the colors of %d", e.Lord))
	}
	if e.StackParent != 0 {
		parts = append(parts, fmt.Sprintf("stacked under %d", e.StackParent))
	}
	return fmt.Sprintf("%s [%d] (%s)", e.Name, e.ID, strings.Join(parts, ", "))
}
