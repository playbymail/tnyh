package engine

import "github.com/playbymail/tnyh/internal/model"

// TravelDays computes travel duration in days for entity id (and its stack) along exit (§6.1, §9.3).
func TravelDays(state *model.State, id model.EntityID, exit *model.Exit) int {
	e := state.Entities[id]
	if e == nil {
		return model.DaysPerLune
	}

	if exit != nil {
		if exit.Direction == model.DirIn || exit.IsSublocation {
			return model.DaysPerWeek
		}
		if origin, ok := state.Entities[e.Location]; ok && origin.Place != nil && origin.Place.Terrain.IsSublocation() {
			return model.DaysPerWeek
		}
		if dest, ok := state.Entities[exit.DestID]; ok && dest.Place != nil && dest.Place.Terrain.IsSublocation() {
			return model.DaysPerWeek
		}
		if exit.BaseDays > 0 {
			return exit.BaseDays
		}
	}

	members := state.StackMembers(id)
	// If the stack contains a Vehicle (e.g., Ship), the vehicle sets the stack's speed (§9.3).
	for _, mid := range members {
		m := state.Entities[mid]
		if m != nil && m.Kind == model.KindVehicle && m.Vehicle != nil {
			if m.Vehicle.TravelDays > 0 {
				return m.Vehicle.TravelDays
			}
			return model.DaysPerWeek
		}
	}

	maxDays := model.DaysPerWeek
	for _, mid := range members {
		m := state.Entities[mid]
		if m == nil || m.IsDead() {
			continue
		}
		d := singleEntityTravelDays(m)
		if d > maxDays {
			maxDays = d
		}
	}
	return maxDays
}

func singleEntityTravelDays(e *model.Entity) int {
	switch e.Kind {
	case model.KindUnit:
		if e.Unit == nil {
			return model.DaysPerLune
		}
		if e.SkillLevel(model.SkillCavalry) >= 1 {
			if e.Unit.Armor <= 3 {
				return model.DaysPerWeek // 7 days: light cavalry
			}
			return 2 * model.DaysPerWeek // 14 days: medium/heavy cavalry
		}
		switch {
		case e.Unit.Armor <= 3:
			return 2 * model.DaysPerWeek // 14 days: light infantry
		case e.Unit.Armor <= 6:
			return 3 * model.DaysPerWeek // 21 days: medium infantry
		default:
			return 4 * model.DaysPerWeek // 28 days: heavy infantry
		}
	case model.KindThing:
		if e.Thing == nil || e.Thing.Portable {
			return 0
		}
		if e.Thing.TravelDays > 0 {
			return e.Thing.TravelDays
		}
		return model.DaysPerLune // 28 days default for trade goods
	case model.KindVehicle:
		if e.Vehicle != nil && e.Vehicle.TravelDays > 0 {
			return e.Vehicle.TravelDays
		}
		return model.DaysPerWeek
	default:
		return model.DaysPerWeek
	}
}

// CanEnterOcean reports whether the stack containing id can enter an Ocean place (§9.3).
func CanEnterOcean(state *model.State, id model.EntityID) bool {
	members := state.StackMembers(id)
	for _, mid := range members {
		m := state.Entities[mid]
		if m != nil && m.Kind == model.KindVehicle {
			return true
		}
	}
	hasLivingUnit := false
	for _, mid := range members {
		m := state.Entities[mid]
		if m == nil || m.IsDead() || m.Kind != model.KindUnit {
			continue
		}
		hasLivingUnit = true
		if m.SkillLevel(model.SkillSwimming) < 1 {
			return false
		}
	}
	return hasLivingUnit
}

// execJoin handles 0-day JOIN Stack (§5, §9.3).
func (r *Runner) execJoin(e *model.Entity, order model.Order) {
	if e.Kind == model.KindPlace {
		r.reports.LogEntity(e.ID, "Day %d: JOIN failed: places cannot join stacks", r.clock)
		return
	}
	targetID := model.EntityID(order.Params[0])
	target, ok := r.state.Entities[targetID]
	if !ok || target.Kind == model.KindPlace || target.IsDead() {
		r.reports.LogEntity(e.ID, "Day %d: JOIN %d failed: invalid target", r.clock, targetID)
		return
	}
	if targetID == e.ID {
		r.reports.LogEntity(e.ID, "Day %d: JOIN %d failed: cannot join self", r.clock, targetID)
		return
	}
	if target.Location != e.Location {
		r.reports.LogEntity(e.ID, "Day %d: JOIN %d failed: target is not in the same location", r.clock, targetID)
		return
	}
	if r.state.IsInSubstack(e.ID, targetID) {
		r.reports.LogEntity(e.ID, "Day %d: JOIN %d failed: target is already stacked beneath you", r.clock, targetID)
		return
	}

	att := r.state.EffectiveAttitude(targetID, e.ID)
	if att != model.AttitudeFriendly {
		r.reports.LogEntity(e.ID, "Day %d: JOIN %d failed: %s [%d] is not Friendly (%s)", r.clock, targetID, target.Name, target.ID, att)
		return
	}

	e.StackParent = targetID
	r.reports.LogEntity(e.ID, "Day %d: Joined stack under %s [%d]", r.clock, target.Name, target.ID)
	r.reports.LogEntity(target.ID, "Day %d: %s [%d] joined your stack", r.clock, e.Name, e.ID)
}

// execDrop handles 0-day DROP [Unit] (§5, §9.3).
func (r *Runner) execDrop(e *model.Entity, order model.Order) {
	if e.Kind == model.KindPlace {
		r.reports.LogEntity(e.ID, "Day %d: DROP failed: places cannot be stacked", r.clock)
		return
	}
	targetID := model.EntityID(order.Params[0])
	if targetID == 0 {
		if e.StackParent == 0 {
			r.reports.LogEntity(e.ID, "Day %d: DROP 0: not currently in a stack", r.clock)
			return
		}
		oldParent := e.StackParent
		e.StackParent = 0
		r.reports.LogEntity(e.ID, "Day %d: Left stack under entity %d", r.clock, oldParent)
		r.reports.LogEntity(oldParent, "Day %d: %s [%d] left your stack", r.clock, e.Name, e.ID)
		return
	}

	if targetID == e.ID || !r.state.IsInSubstack(e.ID, targetID) {
		r.reports.LogEntity(e.ID, "Day %d: DROP %d failed: entity %d is not stacked beneath you", r.clock, targetID, targetID)
		return
	}
	target := r.state.Entities[targetID]
	target.StackParent = 0
	r.reports.LogEntity(e.ID, "Day %d: Dropped %s [%d] from stack", r.clock, target.Name, target.ID)
	r.reports.LogEntity(target.ID, "Day %d: Dropped from stack by %s [%d]", r.clock, e.Name, e.ID)
}

// startTake validates 7-day TAKE Thing (§5, §9.3).
func (r *Runner) startTake(e *model.Entity, order model.Order) (int, bool) {
	if e.Kind == model.KindPlace || e.Kind == model.KindThing {
		r.reports.LogEntity(e.ID, "Day %d: TAKE failed: %s cannot take things", r.clock, e.Kind)
		return 0, false
	}
	targetID := model.EntityID(order.Params[0])
	target, ok := r.state.Entities[targetID]
	if !ok || target.Kind != model.KindThing {
		r.reports.LogEntity(e.ID, "Day %d: TAKE %d failed: not a valid Thing", r.clock, targetID)
		return 0, false
	}
	if target.Location != e.Location {
		r.reports.LogEntity(e.ID, "Day %d: TAKE %d failed: Thing is not in this location", r.clock, targetID)
		return 0, false
	}
	if target.StackParent != 0 {
		r.reports.LogEntity(e.ID, "Day %d: TAKE %d failed: Thing is stacked under entity %d", r.clock, targetID, target.StackParent)
		return 0, false
	}
	return model.DaysPerWeek, true
}

func (r *Runner) completeTake(e *model.Entity, order model.Order) {
	targetID := model.EntityID(order.Params[0])
	target, ok := r.state.Entities[targetID]
	if !ok || target.Kind != model.KindThing || target.Location != e.Location || target.StackParent != 0 {
		r.reports.LogEntity(e.ID, "Day %d: TAKE %d failed: Thing is no longer loose here", r.clock, targetID)
		return
	}
	target.StackParent = e.ID
	r.reports.LogEntity(e.ID, "Day %d: Picked up %s [%d]", r.clock, target.Name, target.ID)
}

// extractDeserter removes a non-top unit from its stack when it moves independently (§2.3, §9.3).
// Re-parents direct children to the unit's former parent (A > B > C -> A > C + solo B)
// and applies the desertion morale penalty to the remaining stack.
func (r *Runner) extractDeserter(e *model.Entity) {
	oldParent := e.StackParent
	if oldParent == 0 {
		return
	}
	oldRoot := r.state.StackRoot(e.ID)

	for _, childID := range r.state.StackChildren(e.ID) {
		r.state.Entities[childID].StackParent = oldParent
	}
	e.StackParent = 0

	r.reports.LogEntity(e.ID, "Day %d: Slipped out of stack under %d (desertion)", r.clock, oldParent)
	for _, memberID := range r.state.StackSubtree(oldRoot) {
		m := r.state.Entities[memberID]
		if m == nil || m.IsDead() {
			continue
		}
		if m.Unit != nil {
			m.Unit.Morale = model.ClampMorale(m.Unit.Morale - model.DesertionMorale)
		}
		r.reports.LogEntity(m.ID, "Day %d: %s [%d] deserted the stack (morale -%d)", r.clock, e.Name, e.ID, model.DesertionMorale)
	}
}
