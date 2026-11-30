package engine

import (
	"math"
	"slices"

	"github.com/playbymail/tnyh/internal/model"
)

// spotKey caches whether an observer stack spotted a target stack in one week (spec/subroutines.md §7.2).
type spotKey struct {
	observer, target model.EntityID // stack roots
	week             int
}

func (r *Runner) week() int {
	return r.clock / model.DaysPerWeek
}

func unitConceal(u *model.Entity) float64 {
	w := SpottingTuning.Conceal
	return float64(u.SkillLevel(model.SkillStealth))*w.Stealth +
		float64(u.SkillLevel(model.SkillIllusions))*w.Illusions +
		float64(u.SkillLevel(model.SkillIntrigue))*w.Intrigue
}

func unitDetect(u *model.Entity) float64 {
	w := SpottingTuning.Detect
	return max(float64(u.SkillLevel(model.SkillTracking))*w.Tracking,
		float64(u.SkillLevel(model.SkillScrying))*w.Scrying,
		float64(u.SkillLevel(model.SkillStealth))*w.Stealth,
		float64(u.SkillLevel(model.SkillIntrigue))*w.Intrigue,
		float64(u.SkillLevel(model.SkillLore))*w.Lore)
}

// livingUnits returns the living KindUnit members of root's stack.
func (r *Runner) livingUnits(root model.EntityID) []*model.Entity {
	var out []*model.Entity
	for _, id := range r.state.StackSubtree(root) {
		m := r.state.Entities[id]
		if m != nil && m.Kind == model.KindUnit && m.Unit != nil && !m.IsDead() && m.Unit.Count > 0 {
			out = append(out, m)
		}
	}
	return out
}

// stackConceal is the best hider's concealment minus the size penalty (0 for stacks without units).
func (r *Runner) stackConceal(root model.EntityID) float64 {
	best, figures := 0.0, 0
	for _, u := range r.livingUnits(root) {
		best = max(best, unitConceal(u))
		figures += u.Unit.Count
	}
	if figures == 0 {
		return 0
	}
	return best - SpottingTuning.SizePenalty*math.Log2(float64(figures))
}

// stackDetect is the best spotter's detection in root's stack.
func (r *Runner) stackDetect(root model.EntityID) float64 {
	best := 0.0
	for _, u := range r.livingUnits(root) {
		best = max(best, unitDetect(u))
	}
	return best
}

// alwaysSeen reports the no-roll cases: same stack, same faction, or no positive concealment.
func (r *Runner) alwaysSeen(oRoot, tRoot model.EntityID) bool {
	if oRoot == tRoot {
		return true
	}
	if lord := r.state.UltimateLord(oRoot); lord != 0 && lord == r.state.UltimateLord(tRoot) {
		return true
	}
	return r.stackConceal(tRoot) <= 0
}

// spots reports whether observer's stack sees target's stack this week (spec/subroutines.md §7.2).
func (r *Runner) spots(observerID, targetID model.EntityID) bool {
	oRoot, tRoot := r.state.StackRoot(observerID), r.state.StackRoot(targetID)
	if r.alwaysSeen(oRoot, tRoot) {
		return true
	}
	key := spotKey{observer: oRoot, target: tRoot, week: r.week()}
	if seen, ok := r.spotted[key]; ok {
		return seen
	}
	t := &SpottingTuning
	detect, conceal := r.stackDetect(oRoot), r.stackConceal(tRoot)
	chance := max(t.MinSpot, min(t.MaxSpot, t.BaseSpot+t.SpotPerLevel*(detect-conceal)))
	seen := r.rng.Float64() < chance
	r.spotted[key] = seen
	r.reports.LogEngine("Day %d: spot %d -> %d (detect %.2f vs conceal %.2f, chance %.2f): %v",
		r.clock, oRoot, tRoot, detect, conceal, chance, seen)
	return seen
}

// reveal marks target's stack as spotted by observer's stack for the rest of the week.
func (r *Runner) reveal(observerID, targetID model.EntityID) {
	key := spotKey{observer: r.state.StackRoot(observerID), target: r.state.StackRoot(targetID), week: r.week()}
	r.spotted[key] = true
}

// colorsVisible reports whether observer sees the colors (Lord) of spotted unit u (spec/subroutines.md §7.2).
func (r *Runner) colorsVisible(observerID model.EntityID, u *model.Entity) bool {
	own := u.SkillLevel(model.SkillStealth) + u.SkillLevel(model.SkillIntrigue)
	if own < SpottingTuning.ColorConcealLevel {
		return true
	}
	oRoot := r.state.StackRoot(observerID)
	if lord := r.state.UltimateLord(oRoot); lord != 0 && lord == r.state.UltimateLord(u.ID) {
		return true
	}
	return r.stackDetect(oRoot) >= float64(own)
}

// runWeeklyCombatCheck starts battles between hostile stacks sharing a place (spec/lifecycle.md §4.3).
func (r *Runner) runWeeklyCombatCheck() {
	for _, pid := range r.state.SortedEntityIDs() {
		place := r.state.Entities[pid]
		if place.Kind != model.KindPlace || place.Place == nil {
			continue
		}
		var roots []model.EntityID
		for _, occID := range r.state.Occupants(pid) {
			if root := r.state.StackRoot(occID); !slices.Contains(roots, root) {
				roots = append(roots, root)
			}
		}
		slices.Sort(roots)
		for i, a := range roots {
			for _, b := range roots[i+1:] {
				r.weeklyPair(place, a, b)
			}
		}
	}
}

func (r *Runner) weeklyPair(place *model.Entity, a, b model.EntityID) {
	// Earlier battles this week may have killed or unstacked either side.
	for _, id := range []model.EntityID{a, b} {
		e := r.state.Entities[id]
		if e.IsDead() || e.StackParent != 0 || e.Location != place.ID || len(r.livingUnits(id)) == 0 {
			return
		}
	}
	if lord := r.state.UltimateLord(a); lord != 0 && lord == r.state.UltimateLord(b) {
		return
	}
	if r.throttled(a, b, place.ID) {
		return
	}
	attacker, defender := model.EntityID(0), model.EntityID(0)
	switch {
	case r.state.EffectiveAttitude(a, b) == model.AttitudeHostile && r.spots(a, b):
		attacker, defender = a, b
	case r.state.EffectiveAttitude(b, a) == model.AttitudeHostile && r.spots(b, a):
		attacker, defender = b, a
	default:
		return
	}
	r.reveal(defender, attacker)
	r.resolveCombat(r.state.Entities[attacker], r.state.Entities[defender], place, false)
}
