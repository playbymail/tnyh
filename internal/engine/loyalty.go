package engine

import (
	"math"
	"slices"

	"github.com/playbymail/tnyh/internal/model"
)

type persuadeKey struct {
	TargetID       model.EntityID
	UltimateLordID model.EntityID
}

type persuadeAccum struct {
	TotalDelta      int
	BestPersuaderID model.EntityID
	BestDelta       int
}

// execDeclare handles 0-day DECLARE [Entity] Opinion (§5).
func (r *Runner) execDeclare(e *model.Entity, order model.Order) {
	targetID := model.EntityID(order.Params[0])
	att := model.Attitude(order.Params[1])
	if !att.IsValid() {
		r.reports.LogEntity(e.ID, "Day %d: DECLARE failed: invalid opinion %d (must be 1..3)", r.clock, order.Params[1])
		return
	}
	if targetID != 0 {
		if _, ok := r.state.Entities[targetID]; !ok {
			r.reports.LogEntity(e.ID, "Day %d: DECLARE %d failed: target does not exist", r.clock, targetID)
			return
		}
	}
	e.SetAttitude(targetID, att)
	if targetID == 0 {
		r.reports.LogEntity(e.ID, "Day %d: Declared default world attitude %s", r.clock, att)
	} else {
		tgt := r.state.Entities[targetID]
		r.reports.LogEntity(e.ID, "Day %d: Declared attitude toward %s [%d] as %s", r.clock, tgt.Name, tgt.ID, att)
	}
}

// execGarrison handles 0-day GARRISON [State] (§5, §9.5).
func (r *Runner) execGarrison(e *model.Entity, order model.Order) {
	if e.Kind == model.KindThing || e.Kind == model.KindPlace {
		r.reports.LogEntity(e.ID, "Day %d: GARRISON failed: %s cannot garrison", r.clock, e.Kind)
		return
	}
	on := order.Params[0] != 0
	e.Garrison = on
	if on {
		r.reports.LogEntity(e.ID, "Day %d: Garrison state set ON", r.clock)
	} else {
		r.reports.LogEntity(e.ID, "Day %d: Garrison state set OFF", r.clock)
	}
}

// execSwear handles 0-day SWEAR [LordEntity] (§2.2, §5).
func (r *Runner) execSwear(e *model.Entity, order model.Order) {
	if e.Kind == model.KindThing {
		r.reports.LogEntity(e.ID, "Day %d: SWEAR failed: Things cannot swear allegiance", r.clock)
		return
	}

	newLordID := model.EntityID(order.Params[0])
	oldLordID := e.Lord

	// Mercenary restrictions (§2.2).
	if e.Unit != nil && e.Unit.IsMercenary {
		if oldLordID != 0 {
			if oldLord := r.state.Entities[oldLordID]; oldLord != nil && oldLord.Unit != nil && oldLord.Unit.IsMercenary {
				r.reports.LogEntity(e.ID, "Day %d: SWEAR failed: only a mercenary commander may be sworn", r.clock)
				return
			}
		}
		if newLordID != 0 {
			if newLord := r.state.Entities[newLordID]; newLord != nil && newLord.Unit != nil && newLord.Unit.IsMercenary {
				r.reports.LogEntity(e.ID, "Day %d: SWEAR failed: mercenaries may only swear to non-mercenaries", r.clock)
				return
			}
		}
	}

	if newLordID == 0 || newLordID == e.ID {
		e.Lord = 0
		r.reports.LogEntity(e.ID, "Day %d: Swore to self (now a free agent)", r.clock)
		if oldLordID != 0 && oldLordID != e.ID {
			r.reports.LogEntity(oldLordID, "Day %d: %s [%d] is no longer sworn to you", r.clock, e.Name, e.ID)
		}
		return
	}

	newLord, ok := r.state.Entities[newLordID]
	if !ok || !newLord.CanHaveSubordinates() {
		r.reports.LogEntity(e.ID, "Day %d: SWEAR %d failed: target cannot hold subordinates", r.clock, newLordID)
		return
	}

	// Prevent control cycles.
	if slices.Contains(r.state.ControlSubtree(e.ID), newLordID) {
		r.reports.LogEntity(e.ID, "Day %d: SWEAR %d failed: would create control cycle", r.clock, newLordID)
		return
	}

	// §2.2: Swearing to a lord who already has 5 followers releases entity as a free agent.
	if e.Lord != newLordID && len(r.state.Subordinates(newLordID)) >= model.MaxSubordinates {
		e.Lord = 0
		r.reports.LogEntity(e.ID, "Day %d: %s [%d] already has %d subordinates; you became a free agent", r.clock, newLord.Name, newLord.ID, model.MaxSubordinates)
		if oldLordID != 0 {
			r.reports.LogEntity(oldLordID, "Day %d: %s [%d] failed to swear to %s [%d] (full) and became a free agent", r.clock, e.Name, e.ID, newLord.Name, newLord.ID)
		}
		return
	}

	e.Lord = newLordID
	r.reports.LogEntity(e.ID, "Day %d: Swore allegiance to %s [%d]", r.clock, newLord.Name, newLord.ID)
	r.reports.LogEntity(newLord.ID, "Day %d: %s [%d] swore allegiance to you", r.clock, e.Name, e.ID)
	if oldLordID != 0 && oldLordID != newLordID {
		r.reports.LogEntity(oldLordID, "Day %d: %s [%d] transferred allegiance to %s [%d]", r.clock, e.Name, e.ID, newLord.Name, newLord.ID)
	}
}

func (r *Runner) startPersuade(e *model.Entity, order model.Order) (int, bool) {
	if e.Kind == model.KindThing {
		r.reports.LogEntity(e.ID, "Day %d: PERSUADE failed: Things cannot persuade", r.clock)
		return 0, false
	}
	targetID := model.EntityID(order.Params[0])
	target, ok := r.state.Entities[targetID]
	if !ok || target.Kind == model.KindThing || target.IsDead() {
		r.reports.LogEntity(e.ID, "Day %d: PERSUADE %d failed: invalid target", r.clock, targetID)
		return 0, false
	}
	if !r.sameLocation(e, target) {
		r.reports.LogEntity(e.ID, "Day %d: PERSUADE %d failed: target is not in your location", r.clock, targetID)
		return 0, false
	}
	return model.DaysPerWeek, true
}

func (r *Runner) completePersuade(e *model.Entity, order model.Order, batch map[persuadeKey]*persuadeAccum) {
	targetID := model.EntityID(order.Params[0])
	skillID := model.SkillID(order.Params[1])
	bribeReq := order.Params[2]

	target, ok := r.state.Entities[targetID]
	if !ok || target.Kind == model.KindThing || target.IsDead() || !r.sameLocation(e, target) {
		r.reports.LogEntity(e.ID, "Day %d: PERSUADE %d failed: target no longer present", r.clock, targetID)
		return
	}

	actualBribe := 0
	if bribeReq > 0 {
		avail := e.Silver()
		if avail > 0 {
			actualBribe = min(bribeReq, avail)
			e.AddSilver(-actualBribe)
			target.AddSilver(actualBribe)
		}
	}

	if target.IsPlayer() {
		r.reports.LogEntity(e.ID, "Day %d: Attempted to persuade %s [%d] (bribe %d silver)", r.clock, target.Name, target.ID, actualBribe)
		r.reports.LogEntity(target.ID, "Day %d: %s [%d] attempted to persuade you (received %d silver)", r.clock, e.Name, e.ID, actualBribe)
		return
	}

	// §9.4: skill_score = 2 * skill + Oratory + Courtliness (without double counting).
	skillScore := 0
	if skillID.IsValid() {
		skillScore += 2 * e.SkillLevel(skillID)
	}
	if skillID != model.SkillOratory {
		skillScore += e.SkillLevel(model.SkillOratory)
	}
	if skillID != model.SkillCourtliness {
		skillScore += e.SkillLevel(model.SkillCourtliness)
	}
	bribeBonus := 0
	if actualBribe > 0 {
		bribeBonus = int(math.Floor(math.Sqrt(float64(actualBribe) / 10.0)))
	}
	delta := 2 + skillScore/2 + bribeBonus

	r.reports.LogEntity(e.ID, "Day %d: Persuaded %s [%d] (bribe %d silver, power %d)", r.clock, target.Name, target.ID, actualBribe, delta)

	key := persuadeKey{
		TargetID:       target.ID,
		UltimateLordID: r.state.UltimateLord(e.ID),
	}
	acc, exists := batch[key]
	if !exists {
		acc = &persuadeAccum{BestPersuaderID: e.ID, BestDelta: delta}
		batch[key] = acc
	}
	acc.TotalDelta += delta
	if delta > acc.BestDelta || (delta == acc.BestDelta && e.ID < acc.BestPersuaderID) {
		acc.BestDelta = delta
		acc.BestPersuaderID = e.ID
	}
}

func (r *Runner) flushPersuadeBatch(batch map[persuadeKey]*persuadeAccum) {
	if len(batch) == 0 {
		return
	}
	keys := make([]persuadeKey, 0, len(batch))
	for k := range batch {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b persuadeKey) int {
		if a.TargetID != b.TargetID {
			return int(a.TargetID - b.TargetID)
		}
		return int(a.UltimateLordID - b.UltimateLordID)
	})

	for _, k := range keys {
		acc := batch[k]
		target := r.state.Entities[k.TargetID]
		persuader := r.state.Entities[acc.BestPersuaderID]
		if target == nil || persuader == nil || target.IsPlayer() || target.IsDead() {
			continue
		}

		targetUlt := r.state.UltimateLord(target.ID)
		if targetUlt != 0 && targetUlt == k.UltimateLordID {
			target.Loyalty = model.ClampLoyalty(target.Loyalty + acc.TotalDelta)
			r.reports.LogEntity(persuader.ID, "Day %d: %s [%d] loyalty increased to %s (%d)",
				r.clock, target.Name, target.ID, model.LoyaltyGrade(target.Loyalty, false), target.Loyalty)
			continue
		}

		target.Loyalty -= acc.TotalDelta
		if target.Loyalty <= 0 {
			r.convertEntity(target, persuader, model.PersuadeFlipScore, "persuasion")
		} else {
			r.reports.LogEntity(persuader.ID, "Day %d: %s [%d] loyalty weakened to %s (%d)",
				r.clock, target.Name, target.ID, model.LoyaltyGrade(target.Loyalty, false), target.Loyalty)
			if target.Lord != 0 {
				r.reports.LogEntity(target.Lord, "Day %d: Subversion attempt against %s [%d] (loyalty now %s)",
					r.clock, target.Name, target.ID, model.LoyaltyGrade(target.Loyalty, false))
			}
		}
	}
}

func (r *Runner) startTerrorize(e *model.Entity, order model.Order) (int, bool) {
	if e.Kind == model.KindThing {
		r.reports.LogEntity(e.ID, "Day %d: TERRORIZE failed: Things cannot terrorize", r.clock)
		return 0, false
	}
	targetID := model.EntityID(order.Params[0])
	if targetID == 0 {
		targetID = e.Location
	}
	target, ok := r.state.Entities[targetID]
	if !ok || target.Kind == model.KindThing || target.IsDead() {
		r.reports.LogEntity(e.ID, "Day %d: TERRORIZE %d failed: invalid target", r.clock, targetID)
		return 0, false
	}
	if !r.sameLocation(e, target) {
		r.reports.LogEntity(e.ID, "Day %d: TERRORIZE %d failed: target is not in your location", r.clock, targetID)
		return 0, false
	}
	return model.DaysPerWeek, true
}

func (r *Runner) completeTerrorize(e *model.Entity, order model.Order) {
	targetID := model.EntityID(order.Params[0])
	if targetID == 0 {
		targetID = e.Location
	}
	severity := order.Params[1]
	if severity < 1 {
		severity = 1
	}
	if severity > 10 {
		severity = 10
	}

	target, ok := r.state.Entities[targetID]
	if !ok || target.Kind == model.KindThing || target.IsDead() || !r.sameLocation(e, target) {
		r.reports.LogEntity(e.ID, "Day %d: TERRORIZE %d failed: target no longer present", r.clock, targetID)
		return
	}

	// §9.4: Trigger Garrison units in current location to become Hostile.
	r.triggerGarrisons(e)

	// Population damage if target is a Place and severity > 3 (§9.4).
	if target.Kind == model.KindPlace && target.Place != nil && severity > 3 {
		loss := (target.Place.Population * (severity - 3)) / 100
		if loss > 0 {
			target.Place.Population = max(0, target.Place.Population-loss)
			r.reports.LogEntity(e.ID, "Day %d: Terrorization of %s [%d] killed/drove off %d families (population now %d)",
				r.clock, target.Name, target.ID, loss, target.Place.Population)
		}
	}

	if target.IsPlayer() {
		r.reports.LogEntity(e.ID, "Day %d: Terrorized %s [%d] (player character cannot be coerced)", r.clock, target.Name, target.ID)
		r.reports.LogEntity(target.ID, "Day %d: %s [%d] attempted to terrorize you", r.clock, e.Name, e.ID)
		return
	}

	combatPower := 1
	if e.Unit != nil {
		cp := e.Unit.Count * (e.SkillLevel(model.SkillMelee) + e.SkillLevel(model.SkillArchery) + e.SkillLevel(model.SkillCavalry))
		if cp > combatPower {
			combatPower = cp
		}
	}
	delta := severity + min(10, combatPower/10)

	callerUlt := r.state.UltimateLord(e.ID)
	targetUlt := r.state.UltimateLord(target.ID)
	if targetUlt != 0 && targetUlt == callerUlt {
		if target.Loyalty < model.MaxTerrorLoyalty {
			target.Loyalty = min(model.MaxTerrorLoyalty, target.Loyalty+delta)
		}
		r.reports.LogEntity(e.ID, "Day %d: Terrorized %s [%d] (loyalty now %s, %d)",
			r.clock, target.Name, target.ID, model.LoyaltyGrade(target.Loyalty, false), target.Loyalty)
		return
	}

	target.Loyalty -= delta
	if target.Loyalty <= 0 {
		r.convertEntity(target, e, model.TerrorFlipScore, "terror")
	} else {
		r.reports.LogEntity(e.ID, "Day %d: Terrorized %s [%d] (loyalty weakened to %s, %d)",
			r.clock, target.Name, target.ID, model.LoyaltyGrade(target.Loyalty, false), target.Loyalty)
		if target.Lord != 0 {
			r.reports.LogEntity(target.Lord, "Day %d: %s [%d] is being terrorized by %s [%d] (loyalty now %s)",
				r.clock, target.Name, target.ID, e.Name, e.ID, model.LoyaltyGrade(target.Loyalty, false))
		}
	}
}

func (r *Runner) triggerGarrisons(actor *model.Entity) {
	actorUlt := r.state.UltimateLord(actor.ID)
	for _, occID := range r.state.Occupants(actor.Location) {
		if occID == actor.ID {
			continue
		}
		occ := r.state.Entities[occID]
		if occ == nil || !occ.Garrison || occ.IsDead() {
			continue
		}
		if actorUlt != 0 && r.state.UltimateLord(occ.ID) == actorUlt {
			continue
		}
		if occ.Attitudes == nil || occ.Attitudes[actor.ID] != model.AttitudeHostile {
			occ.SetAttitude(actor.ID, model.AttitudeHostile)
			r.reports.LogEntity(occ.ID, "Day %d: Garrison triggered — declared %s [%d] Hostile", r.clock, actor.Name, actor.ID)
			r.reports.LogEntity(actor.ID, "Day %d: Garrison %s [%d] became Hostile toward you", r.clock, occ.Name, occ.ID)
		}
	}
}

func (r *Runner) convertEntity(target *model.Entity, actor *model.Entity, resetLoyalty int, cause string) {
	oldLord := target.Lord

	// Guard against control cycles and 5-subordinate limit (§2.2, §9.4).
	canTake := actor.CanHaveSubordinates() &&
		!slices.Contains(r.state.ControlSubtree(target.ID), actor.ID) &&
		len(r.state.Subordinates(actor.ID)) < model.MaxSubordinates

	if canTake {
		target.Lord = actor.ID
		target.Loyalty = resetLoyalty
		r.reports.LogEntity(actor.ID, "Day %d: %s [%d] switched allegiance to you via %s (loyalty %s)",
			r.clock, target.Name, target.ID, cause, model.LoyaltyGrade(target.Loyalty, false))
		r.reports.LogEntity(target.ID, "Day %d: Switched allegiance to %s [%d] via %s", r.clock, actor.Name, actor.ID, cause)
	} else {
		target.Lord = 0
		target.Loyalty = 0
		r.reports.LogEntity(actor.ID, "Day %d: %s [%d] broke from its lord via %s and became a free agent (subordinate slots full)",
			r.clock, target.Name, target.ID, cause)
		r.reports.LogEntity(target.ID, "Day %d: Broke allegiance via %s and became a free agent", r.clock, cause)
	}

	if oldLord != 0 && oldLord != actor.ID {
		r.reports.LogEntity(oldLord, "Day %d: Lost control of %s [%d] due to %s by %s [%d]",
			r.clock, target.Name, target.ID, cause, actor.Name, actor.ID)
	}
}

func (r *Runner) sameLocation(actor, target *model.Entity) bool {
	if target.Kind == model.KindPlace {
		return actor.Location == target.ID
	}
	return actor.Location == target.Location
}

// releaseDeadLordSubordinates releases followers of any entity killed during the turn (§2.2, §9.1).
func (r *Runner) releaseDeadLordSubordinates() {
	for _, id := range r.state.SortedEntityIDs() {
		e := r.state.Entities[id]
		if e == nil || e.Lord == 0 || e.IsDead() {
			continue
		}
		lord := r.state.Entities[e.Lord]
		if lord == nil || lord.IsDead() {
			oldLord := e.Lord
			e.Lord = 0
			e.Loyalty = 0
			r.reports.LogEntity(e.ID, "End of Lune: Lord %d died; you are now a free agent", oldLord)
			r.reports.LogEngine("End of Lune: released %s [%d] from dead lord %d", e.Name, e.ID, oldLord)
		}
	}
}
