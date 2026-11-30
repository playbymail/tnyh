package engine

import "github.com/playbymail/tnyh/internal/model"

// resolveVerbForOrder handles numeric 23 disambiguation (TAX vs PILLAGE) per §9.5.
func (r *Runner) resolveVerbForOrder(e *model.Entity, order model.Order) string {
	if order.Command == model.CmdPillage && order.Verb == "" {
		placeID := model.EntityID(order.Params[0])
		if placeID == 0 {
			placeID = e.Location
		}
		if r.state.UltimateLord(placeID) != 0 && r.state.UltimateLord(placeID) == r.state.UltimateLord(e.ID) {
			return "TAX"
		}
		return "PILLAGE"
	}
	return order.DisplayVerb()
}

// execZeroDayStub emits "not implemented" for deferred 0-day commands.
func (r *Runner) execZeroDayStub(e *model.Entity, order model.Order) {
	verb := r.resolveVerbForOrder(e, order)
	r.reports.LogEntity(e.ID, "Day %d: %s: not implemented", r.clock, verb)
	r.reports.LogEngine("Day %d: entity %d (%s): %s: not implemented", r.clock, e.ID, e.Name, verb)
}

// startTimedStub schedules deferred timed commands using their spec default duration (spec/orders.md).
func (r *Runner) startTimedStub(e *model.Entity, order model.Order) (int, bool) {
	dur := model.DefaultCommandDuration(order.Command, order.Params)
	if dur <= 0 {
		dur = model.DaysPerWeek
	}
	return dur, true
}

// completeTimedStub emits "not implemented" when a deferred timed command finishes.
func (r *Runner) completeTimedStub(e *model.Entity, order model.Order) {
	verb := r.resolveVerbForOrder(e, order)
	r.reports.LogEntity(e.ID, "Day %d: %s: not implemented", r.clock, verb)
	r.reports.LogEngine("Day %d: entity %d (%s): %s: not implemented", r.clock, e.ID, e.Name, verb)
}

// runWeeklyStubs executes periodic weekly engine hooks (days 7, 14, 21, 28).
func (r *Runner) runWeeklyStubs() {
	r.reports.LogEngine("Day %d (week %d): weekly spotting/combat check: not implemented", r.clock, r.clock/model.DaysPerWeek)
	r.reports.LogEngine("Day %d (week %d): weekly prisoner escape check: not implemented", r.clock, r.clock/model.DaysPerWeek)
}

// runEndOfLunePhase1Stub logs the deferred End-of-Lune Phase 1 market clearing stub (spec/lifecycle.md §4.4).
func (r *Runner) runEndOfLunePhase1Stub() {
	r.reports.LogEngine("End of Lune (Phase 1): market clearing & price updates: not implemented")
}

// runEndOfLunePhase3Stub logs the deferred End-of-Lune Phase 3 magic/healing/drowning stub (spec/lifecycle.md §4.4).
func (r *Runner) runEndOfLunePhase3Stub() {
	r.reports.LogEngine("End of Lune (Phase 3): magic decay, undead decay, healing & drowning: not implemented")
}
