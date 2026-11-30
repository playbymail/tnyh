package engine

import (
	"slices"

	"github.com/playbymail/tnyh/internal/model"
)

func (r *Runner) startHold(e *model.Entity) (int, bool) {
	return model.DaysPerWeek, true
}

func (r *Runner) completeHold(e *model.Entity) {
	r.reports.LogEntity(e.ID, "Day %d: Held position in place %d", r.clock, e.Location)
}

func (r *Runner) startWait(e *model.Entity, order model.Order) (int, bool) {
	days := order.Params[0]
	if days <= 0 {
		days = model.DaysPerWeek
	}
	return days, true
}

func (r *Runner) completeWait(e *model.Entity, order model.Order) {
	days := order.Params[0]
	if days <= 0 {
		days = model.DaysPerWeek
	}
	r.reports.LogEntity(e.ID, "Day %d: Finished waiting (%d days)", r.clock, days)
}

// startMoveOrAttack validates and begins MOVE (1) or ATTACK (2) (§6.1, §9.3).
func (r *Runner) startMoveOrAttack(e *model.Entity, order model.Order) (int, bool) {
	verb := order.DisplayVerb()
	if e.Kind == model.KindPlace || e.Kind == model.KindThing {
		r.reports.LogEntity(e.ID, "Day %d: %s failed: %s cannot move", r.clock, verb, e.Kind)
		return 0, false
	}

	dir := model.DirectionID(order.Params[0])
	if dir == model.DirHold {
		return model.DaysPerWeek, true
	}

	exit, ok := r.state.PlaceExit(e.Location, dir)
	if !ok {
		r.reports.LogEntity(e.ID, "Day %d: %s %d failed: no exit in direction %d from place %d", r.clock, verb, dir, dir, e.Location)
		return 0, false
	}
	dest, ok := r.state.Entities[exit.DestID]
	if !ok || dest.Kind != model.KindPlace || dest.Place == nil {
		r.reports.LogEntity(e.ID, "Day %d: %s %d failed: invalid destination %d", r.clock, verb, dir, exit.DestID)
		return 0, false
	}

	// Non-top movement deserts the stack immediately on departure (§2.3, §9.3).
	if e.StackParent != 0 {
		r.extractDeserter(e)
	}

	if dest.Place.Terrain == model.TerrainOcean && !CanEnterOcean(r.state, e.ID) {
		r.reports.LogEntity(e.ID, "Day %d: %s %d failed: cannot enter Ocean %s [%d] without a ship or Swimming skill", r.clock, verb, dir, dest.Name, dest.ID)
		return 0, false
	}

	days := TravelDays(r.state, e.ID, exit)
	r.reports.LogEntity(e.ID, "Day %d: Began %s toward %s [%d] (%d days)", r.clock, verb, dest.Name, dest.ID, days)
	return days, true
}

// completeMoveOrAttack finishes MOVE or ATTACK on arrival, checking the combat stub (§9.3).
func (r *Runner) completeMoveOrAttack(e *model.Entity, order model.Order) {
	verb := order.DisplayVerb()
	dir := model.DirectionID(order.Params[0])
	if dir == model.DirHold {
		r.completeHold(e)
		return
	}

	exit, ok := r.state.PlaceExit(e.Location, dir)
	if !ok {
		r.reports.LogEntity(e.ID, "Day %d: %s %d aborted: exit no longer available from place %d", r.clock, verb, dir, e.Location)
		return
	}
	dest, ok := r.state.Entities[exit.DestID]
	if !ok || dest.Kind != model.KindPlace || dest.Place == nil {
		r.reports.LogEntity(e.ID, "Day %d: %s %d aborted: invalid destination %d", r.clock, verb, dir, exit.DestID)
		return
	}

	// Fight each opposing stack in destination, one battle at a time, until one blocks entry (spec/subroutines.md §3).
	fought := make(map[model.EntityID]bool)
	for {
		blockerID, blocked := r.checkEncounter(e, dest.ID, order.Command == model.CmdAttack, fought)
		if !blocked {
			break
		}
		fought[blockerID] = true
		if !r.resolveCombat(e, r.state.Entities[blockerID], dest, true) {
			return
		}
	}

	// Move entire stack into destination.
	members := r.state.StackSubtree(e.ID)
	for _, mid := range members {
		m := r.state.Entities[mid]
		if m == nil || m.IsDead() {
			continue
		}
		m.Location = dest.ID
		if mid == e.ID {
			r.reports.LogEntity(m.ID, "Day %d: Arrived in %s [%d]", r.clock, dest.Name, dest.ID)
		} else {
			r.reports.LogEntity(m.ID, "Day %d: Moved with %s [%d] to %s [%d]", r.clock, e.Name, e.ID, dest.Name, dest.ID)
		}
	}

	// Emit full exit report on first visit to this place (§7.2, §9.5).
	if e.MarkVisited(dest.ID) {
		r.observePlace(e, true)
	}
}

// checkEncounter returns the lowest-ID opposing stack root in destID that triggers combat with mover,
// skipping roots already fought on this arrival and stacks throttled for this Lune (spec/subroutines.md §3).
func (r *Runner) checkEncounter(mover *model.Entity, destID model.EntityID, isAttack bool, fought map[model.EntityID]bool) (model.EntityID, bool) {
	moverLord := r.state.UltimateLord(mover.ID)
	seenRoots := make(map[model.EntityID]bool)
	var roots []model.EntityID

	for _, occID := range r.state.Occupants(destID) {
		rootID := r.state.StackRoot(occID)
		if rootID == mover.ID || seenRoots[rootID] {
			continue
		}
		seenRoots[rootID] = true
		roots = append(roots, rootID)
	}
	slices.Sort(roots)

	for _, rootID := range roots {
		opp := r.state.Entities[rootID]
		if opp == nil || opp.Kind == model.KindThing || opp.IsDead() || fought[rootID] {
			continue
		}
		if r.throttled(mover.ID, rootID, destID) {
			continue
		}
		oppLord := r.state.UltimateLord(rootID)
		if moverLord != 0 && moverLord == oppLord {
			continue
		}

		myAtt := r.state.EffectiveAttitude(mover.ID, rootID)
		oppAtt := r.state.EffectiveAttitude(rootID, mover.ID)

		// The mover fights stacks it spots; a stack that spots and blocks the mover is spotted in turn (spec/subroutines.md §3).
		moverFights := myAtt == model.AttitudeHostile || (isAttack && myAtt == model.AttitudeNeutral)
		if moverFights && r.spots(mover.ID, rootID) {
			return rootID, true
		}
		if oppAtt == model.AttitudeHostile && r.spots(rootID, mover.ID) {
			r.reveal(mover.ID, rootID)
			return rootID, true
		}
	}
	return 0, false
}
