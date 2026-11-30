package engine

import (
	"math"

	"github.com/playbymail/tnyh/internal/model"
)

// UnitMonthlyUpkeep returns the monthly upkeep or mercenary salary due in End-of-Lune Phase 2 (spec/subroutines.md §8.1).
func UnitMonthlyUpkeep(e *model.Entity) int {
	if e == nil || e.Kind != model.KindUnit || e.Unit == nil || e.IsDead() || e.Unit.Count <= 0 || e.Unit.IsIllusion {
		return 0
	}
	if e.Unit.IsMercenary {
		if e.Unit.MercenarySalary > 0 {
			return e.Unit.MercenarySalary
		}
		return 2 * MonthlyMaintenanceCost(e)
	}
	return MonthlyMaintenanceCost(e)
}

// GovernanceSkillLevel returns the effective governance skill level of actor for taxing a Place of terrain (spec/subroutines.md §8.1).
func GovernanceSkillLevel(actor *model.Entity, terrain model.TerrainID) int {
	if actor == nil {
		return 0
	}
	var primary int
	switch terrain {
	case model.TerrainCity:
		primary = actor.SkillLevel(model.SkillAdministration)
	case model.TerrainCastle, model.TerrainTower:
		primary = actor.SkillLevel(model.SkillStewardship)
	case model.TerrainSteppe:
		primary = max(actor.SkillLevel(model.SkillFarming), actor.SkillLevel(model.SkillHerding))
	case model.TerrainForest:
		primary = actor.SkillLevel(model.SkillForestry)
	case model.TerrainHills:
		primary = max(actor.SkillLevel(model.SkillHerding), actor.SkillLevel(model.SkillTracking))
	case model.TerrainMountains:
		primary = actor.SkillLevel(model.SkillMining)
	default:
		primary = max(actor.SkillLevel(model.SkillAdministration), actor.SkillLevel(model.SkillTracking))
	}
	adminHalf := actor.SkillLevel(model.SkillAdministration) / 2
	return max(primary, adminHalf)
}

// runEndOfLunePhase2 executes End-of-Lune Phase 2: morale recovery, monthly upkeep, downward stack flow,
// unpaid penalties, mercenary contract expiry, and provincial damage recovery (spec/lifecycle.md §4.4).
func (r *Runner) runEndOfLunePhase2() {
	// 0. Morale recovery (before upkeep, so unpaid penalties stand).
	r.runMoraleRecovery()

	// 1. Unit monthly upkeep & downward stack silver flow.
	for _, id := range r.state.SortedEntityIDs() {
		e := r.state.Entities[id]
		due := UnitMonthlyUpkeep(e)
		if due <= 0 {
			continue
		}

		paid := min(e.Silver(), due)
		if paid > 0 {
			e.AddSilver(-paid)
		}
		shortfall := due - paid
		stackPaid := 0

		// Downward silver flow: walk up StackParent among same-faction living ancestors.
		if shortfall > 0 {
			unitUlt := r.state.UltimateLord(e.ID)
			if unitUlt != 0 {
				seen := map[model.EntityID]bool{e.ID: true}
				curr := e.StackParent
				for curr != 0 && shortfall > 0 && !seen[curr] {
					seen[curr] = true
					p := r.state.Entities[curr]
					if p == nil || p.IsDead() {
						break
					}
					if r.state.UltimateLord(p.ID) == unitUlt {
						if avail := p.Silver(); avail > 0 {
							draw := min(avail, shortfall)
							p.AddSilver(-draw)
							paid += draw
							stackPaid += draw
							shortfall -= draw
							r.reports.LogEntity(p.ID, "End of Lune: Paid %d silver down stack for %s [%d] upkeep", draw, e.Name, e.ID)
						}
					}
					curr = p.StackParent
				}
			}
		}

		if shortfall == 0 {
			if stackPaid > 0 {
				r.reports.LogEntity(e.ID, "End of Lune: Paid %d silver upkeep (%d from stack)", due, stackPaid)
			} else {
				r.reports.LogEntity(e.ID, "End of Lune: Paid %d silver upkeep", due)
			}
			continue
		}

		r.applyUnpaidUpkeepPenalty(e, paid, due, shortfall)
	}

	// 2. Mercenary contract countdown & expiry.
	for _, id := range r.state.SortedEntityIDs() {
		e := r.state.Entities[id]
		if e == nil || e.Kind != model.KindUnit || e.Unit == nil || e.IsDead() || !e.Unit.IsMercenary || e.Unit.ContractLunes <= 0 {
			continue
		}
		e.Unit.ContractLunes--
		if e.Unit.ContractLunes > 0 {
			continue
		}

		oldLord := e.Lord
		e.Loyalty = model.ClampLoyalty(e.Loyalty - 30)
		freed := false
		if e.Loyalty <= 0 && e.Lord != 0 {
			e.Lord = 0
			e.Loyalty = 0
			freed = true
		}

		if freed {
			r.reports.LogEntity(e.ID, "End of Lune: Mercenary contract expired — became a free agent")
			if oldLord != 0 {
				r.reports.LogEntity(oldLord, "End of Lune: Mercenary %s [%d] contract expired and departed service", e.Name, e.ID)
			}
			r.reports.LogEngine("End of Lune (Phase 2): Mercenary %s [%d] contract expired -> free agent", e.Name, e.ID)
		} else {
			r.reports.LogEntity(e.ID, "End of Lune: Mercenary contract expired (loyalty now %s, %d)", model.LoyaltyGrade(e.Loyalty, false), e.Loyalty)
			if oldLord != 0 {
				r.reports.LogEntity(oldLord, "End of Lune: Mercenary %s [%d] contract expired (loyalty now %s)", e.Name, e.ID, model.LoyaltyGrade(e.Loyalty, false))
			}
			r.reports.LogEngine("End of Lune (Phase 2): Mercenary %s [%d] contract expired (loyalty %d)", e.Name, e.ID, e.Loyalty)
		}
	}

	// 3. Natural provincial economic recovery.
	for _, id := range r.state.SortedEntityIDs() {
		e := r.state.Entities[id]
		if e == nil || e.Kind != model.KindPlace || e.Place == nil || e.Place.Damage <= 0 {
			continue
		}
		old := e.Place.Damage
		e.Place.Damage = max(0, e.Place.Damage-model.PlaceDamageRecovery)
		r.reports.LogEngine("End of Lune (Phase 2): %s [%d] economic damage recovered %d%% -> %d%%", e.Name, e.ID, old, e.Place.Damage)
	}

	// 4. Peasants spend or hide part of their battle loot.
	for _, id := range r.state.SortedEntityIDs() {
		e := r.state.Entities[id]
		if e == nil || e.Kind != model.KindPlace || e.Place == nil || e.Place.PeasantSilver <= 0 {
			continue
		}
		spent := int(math.Ceil(float64(e.Place.PeasantSilver) * CombatTuning.PeasantSpendRate))
		e.Place.PeasantSilver -= spent
		r.reports.LogEngine("End of Lune (Phase 2): %s [%d] peasants spent %d silver of battle loot (%d left)", e.Name, e.ID, spent, e.Place.PeasantSilver)
	}
}

func (r *Runner) applyUnpaidUpkeepPenalty(e *model.Entity, paid, due, shortfall int) {
	oldLord := e.Lord

	if e.IsPlayer() {
		e.Unit.Morale = model.ClampMorale(e.Unit.Morale - 10)
		r.reports.LogEntity(e.ID, "End of Lune: Unpaid upkeep (paid %d/%d silver, shortfall %d; morale now %d)", paid, due, shortfall, e.Unit.Morale)
		r.reports.LogEngine("End of Lune (Phase 2): PC %s [%d] unpaid upkeep (%d/%d)", e.Name, e.ID, paid, due)
		return
	}

	if e.Unit.Species == model.SpeciesDemon {
		// Splice stack children up to former parent before breaking free.
		oldParent := e.StackParent
		for _, childID := range r.state.StackChildren(e.ID) {
			if child := r.state.Entities[childID]; child != nil {
				child.StackParent = oldParent
			}
		}
		e.StackParent = 0
		e.Lord = 0
		e.Loyalty = 0
		e.DefaultAttitude = model.AttitudeHostile
		e.Unit.Morale = model.ClampMorale(e.Unit.Morale - 20)
		if oldLord != 0 {
			e.SetAttitude(oldLord, model.AttitudeHostile)
			r.reports.LogEntity(oldLord, "End of Lune: Demon %s [%d] went unpaid (%d/%d silver), broke binding, and turned Hostile!", e.Name, e.ID, paid, due)
		}
		r.reports.LogEntity(e.ID, "End of Lune: Unpaid upkeep (%d/%d silver) — broke binding and turned Hostile!", paid, due)
		r.reports.LogEngine("End of Lune (Phase 2): Demon %s [%d] rebelled (unpaid %d/%d)", e.Name, e.ID, paid, due)
		return
	}

	if e.Unit.IsMercenary {
		e.Loyalty = model.ClampLoyalty(e.Loyalty - 30)
		e.Unit.Morale = model.ClampMorale(e.Unit.Morale - 20)
		if e.Loyalty <= 0 {
			e.Lord = 0
			e.Loyalty = 0
			e.DefaultAttitude = model.AttitudeHostile
			if oldLord != 0 {
				e.SetAttitude(oldLord, model.AttitudeHostile)
				r.reports.LogEntity(oldLord, "End of Lune: Mercenary %s [%d] went unpaid (%d/%d silver), broke contract, and turned Hostile!", e.Name, e.ID, paid, due)
			}
			r.reports.LogEntity(e.ID, "End of Lune: Unpaid mercenary salary (%d/%d silver) — broke contract and turned Hostile!", paid, due)
			r.reports.LogEngine("End of Lune (Phase 2): Mercenary %s [%d] broke contract and turned Hostile (unpaid %d/%d)", e.Name, e.ID, paid, due)
		} else {
			if oldLord != 0 {
				r.reports.LogEntity(oldLord, "End of Lune: Mercenary %s [%d] went unpaid (%d/%d silver; loyalty now %s)", e.Name, e.ID, paid, due, model.LoyaltyGrade(e.Loyalty, false))
			}
			r.reports.LogEntity(e.ID, "End of Lune: Unpaid mercenary salary (%d/%d silver; loyalty now %s, morale %d)", paid, due, model.LoyaltyGrade(e.Loyalty, false), e.Unit.Morale)
			r.reports.LogEngine("End of Lune (Phase 2): Mercenary %s [%d] unpaid (%d/%d; loyalty %d)", e.Name, e.ID, paid, due, e.Loyalty)
		}
		return
	}

	// Standard NPC unit.
	loyaltyDrop := max(5, (20*shortfall)/due)
	e.Loyalty = model.ClampLoyalty(e.Loyalty - loyaltyDrop)
	e.Unit.Morale = model.ClampMorale(e.Unit.Morale - 10)

	deserted := 0
	if e.Unit.Count > 1 {
		deserted = max(1, (e.Unit.Count*shortfall)/(4*due))
		deserted = min(deserted, e.Unit.Count-1)
		e.Unit.Count -= deserted
	}

	abandoned := false
	if e.Loyalty <= 0 && e.Lord != 0 {
		e.Lord = 0
		e.Loyalty = 0
		abandoned = true
	}

	if deserted > 0 {
		r.reports.LogEntity(e.ID, "End of Lune: Unpaid upkeep (%d/%d silver); %d figure(s) deserted (count now %d, loyalty %s, morale %d)",
			paid, due, deserted, e.Unit.Count, model.LoyaltyGrade(e.Loyalty, false), e.Unit.Morale)
	} else {
		r.reports.LogEntity(e.ID, "End of Lune: Unpaid upkeep (%d/%d silver; loyalty now %s, morale %d)",
			paid, due, model.LoyaltyGrade(e.Loyalty, false), e.Unit.Morale)
	}
	if abandoned {
		r.reports.LogEntity(e.ID, "End of Lune: Abandoned lord due to unpaid upkeep (now a free agent)")
		if oldLord != 0 {
			r.reports.LogEntity(oldLord, "End of Lune: %s [%d] abandoned your service due to unpaid upkeep (%d/%d silver)", e.Name, e.ID, paid, due)
		}
	} else if oldLord != 0 {
		if deserted > 0 {
			r.reports.LogEntity(oldLord, "End of Lune: %s [%d] went unpaid (%d/%d silver; %d deserted, loyalty %s)",
				e.Name, e.ID, paid, due, deserted, model.LoyaltyGrade(e.Loyalty, false))
		} else {
			r.reports.LogEntity(oldLord, "End of Lune: %s [%d] went unpaid (%d/%d silver; loyalty %s)",
				e.Name, e.ID, paid, due, model.LoyaltyGrade(e.Loyalty, false))
		}
	}
	r.reports.LogEngine("End of Lune (Phase 2): %s [%d] unpaid upkeep (%d/%d; deserted=%d, loyalty=%d, abandoned=%v)",
		e.Name, e.ID, paid, due, deserted, e.Loyalty, abandoned)
}

// startTaxOrPillage validates and schedules 23 TAX / PILLAGE [Place] [Severity] (spec/orders.md #23).
func (r *Runner) startTaxOrPillage(e *model.Entity, order model.Order) (int, bool) {
	verb := r.resolveVerbForOrder(e, order)
	if e.Kind != model.KindUnit || e.Unit == nil {
		r.reports.LogEntity(e.ID, "Day %d: %s failed: %s cannot %s", r.clock, verb, e.Kind, verb)
		return 0, false
	}
	if e.Unit.IsIllusion {
		r.reports.LogEntity(e.ID, "Day %d: %s failed: illusions cannot %s", r.clock, verb, verb)
		return 0, false
	}

	placeID := model.EntityID(order.Params[0])
	if placeID == 0 {
		placeID = e.Location
	}
	place, ok := r.state.Entities[placeID]
	if !ok || place.Kind != model.KindPlace || place.Place == nil {
		r.reports.LogEntity(e.ID, "Day %d: %s %d failed: invalid place", r.clock, verb, placeID)
		return 0, false
	}
	if e.Location != place.ID {
		r.reports.LogEntity(e.ID, "Day %d: %s %s [%d] failed: not in target place", r.clock, verb, place.Name, place.ID)
		return 0, false
	}
	if place.Place.Terrain == model.TerrainOcean {
		r.reports.LogEntity(e.ID, "Day %d: %s failed: cannot %s Ocean", r.clock, verb, verb)
		return 0, false
	}
	if place.Place.Population <= 0 {
		r.reports.LogEntity(e.ID, "Day %d: %s failed: %s [%d] has no population", r.clock, verb, place.Name, place.ID)
		return 0, false
	}

	if verb == "TAX" {
		placeUlt := r.state.UltimateLord(place.ID)
		if placeUlt == 0 || placeUlt != r.state.UltimateLord(e.ID) {
			r.reports.LogEntity(e.ID, "Day %d: TAX %s [%d] failed: you do not rule this place (use PILLAGE instead)", r.clock, place.Name, place.ID)
			return 0, false
		}
	}

	return model.DaysPerWeek, true
}

// collectPeasantSilver takes severity × 10% of the peasants' battle loot for TAX / PILLAGE (spec/orders.md #23).
func (r *Runner) collectPeasantSilver(e, place *model.Entity, severity int) {
	taken := place.Place.PeasantSilver * severity / 10
	if taken <= 0 {
		return
	}
	place.Place.PeasantSilver -= taken
	e.AddSilver(taken)
	r.reports.LogEntity(e.ID, "Day %d: Collected %d silver of battle loot from the peasants of %s [%d]", r.clock, taken, place.Name, place.ID)
	r.reports.LogEngine("Day %d: %s [%d] collected %d peasant silver at %s [%d] (%d left)", r.clock, e.Name, e.ID, taken, place.Name, place.ID, place.Place.PeasantSilver)
}

// completeTaxOrPillage resolves 23 TAX / PILLAGE on completion (spec/orders.md #23).
func (r *Runner) completeTaxOrPillage(e *model.Entity, order model.Order) {
	verb := r.resolveVerbForOrder(e, order)
	if e.Kind != model.KindUnit || e.Unit == nil || e.Unit.IsIllusion {
		r.reports.LogEntity(e.ID, "Day %d: %s aborted: unit is no longer eligible", r.clock, verb)
		return
	}

	placeID := model.EntityID(order.Params[0])
	if placeID == 0 {
		placeID = e.Location
	}
	place, ok := r.state.Entities[placeID]
	if !ok || place.Kind != model.KindPlace || place.Place == nil || e.Location != place.ID ||
		place.Place.Terrain == model.TerrainOcean || place.Place.Population <= 0 {
		r.reports.LogEntity(e.ID, "Day %d: %s aborted: target place is no longer valid", r.clock, verb)
		return
	}

	severity := order.Params[1]
	if severity < 1 {
		severity = 1
	}
	if severity > 10 {
		severity = 10
	}
	healthPct := place.Place.HealthPct()

	if verb == "TAX" {
		placeUlt := r.state.UltimateLord(place.ID)
		if placeUlt == 0 || placeUlt != r.state.UltimateLord(e.ID) {
			r.reports.LogEntity(e.ID, "Day %d: TAX %s [%d] aborted: you no longer rule this place", r.clock, place.Name, place.ID)
			return
		}

		r.collectPeasantSilver(e, place, severity)
		govLevel := GovernanceSkillLevel(e, place.Place.Terrain)
		base := (place.Place.Population * severity * healthPct) / 2000
		revenue := (base * (10 + govLevel)) / 10
		e.AddSilver(revenue)

		safeSev := 2 + govLevel/2
		dmgDelta := 0
		popLoss := 0
		if severity > safeSev {
			excess := severity - safeSev
			oldDmg := place.Place.Damage
			place.Place.Damage = min(model.MaxPlaceDamage, place.Place.Damage+excess*5)
			dmgDelta = place.Place.Damage - oldDmg
			place.Loyalty = model.ClampLoyalty(place.Loyalty - excess*2)
			if severity >= 7 {
				popLoss = (place.Place.Population * (severity - 6)) / 200
				place.Place.Population = max(0, place.Place.Population-popLoss)
			}
		}

		if dmgDelta > 0 || popLoss > 0 {
			r.reports.LogEntity(e.ID, "Day %d: Taxed %s [%d] (severity %d, gov %d) for %d silver (economic damage now %d%%, loyalty %s, population %d)",
				r.clock, place.Name, place.ID, severity, govLevel, revenue, place.Place.Damage, model.LoyaltyGrade(place.Loyalty, false), place.Place.Population)
		} else {
			r.reports.LogEntity(e.ID, "Day %d: Taxed %s [%d] (severity %d, gov %d) for %d silver",
				r.clock, place.Name, place.ID, severity, govLevel, revenue)
		}
		r.reports.LogEngine("Day %d: %s [%d] taxed %s [%d] sev=%d gov=%d -> %d silver (dmg=%d%%, pop=%d)",
			r.clock, e.Name, e.ID, place.Name, place.ID, severity, govLevel, revenue, place.Place.Damage, place.Place.Population)
		return
	}

	// PILLAGE
	r.triggerGarrisons(e)
	r.collectPeasantSilver(e, place, severity)

	combatSkill := max(1, e.SkillLevel(model.SkillMelee)+e.SkillLevel(model.SkillArchery)+e.SkillLevel(model.SkillCavalry))
	forceCap := max(50, e.Unit.Count*combatSkill*25)
	raw := (place.Place.Population * severity * healthPct) / 1500
	revenue := min(raw, forceCap)
	e.AddSilver(revenue)

	place.Place.Damage = min(model.MaxPlaceDamage, place.Place.Damage+severity*4)
	popLoss := (place.Place.Population * severity) / 200
	place.Place.Population = max(0, place.Place.Population-popLoss)

	if place.Lord != 0 {
		if r.state.UltimateLord(place.ID) == r.state.UltimateLord(e.ID) {
			place.Loyalty = model.ClampLoyalty(place.Loyalty - severity*3)
		}
		r.reports.LogEntity(place.Lord, "Day %d: %s [%d] was pillaged by %s [%d] (lost %d silver, %d families, damage now %d%%)",
			r.clock, place.Name, place.ID, e.Name, e.ID, revenue, popLoss, place.Place.Damage)
	}

	r.reports.LogEntity(e.ID, "Day %d: Pillaged %s [%d] (severity %d) for %d silver (killed/drove off %d families, economic damage now %d%%)",
		r.clock, place.Name, place.ID, severity, revenue, popLoss, place.Place.Damage)
	r.reports.LogEngine("Day %d: %s [%d] pillaged %s [%d] sev=%d -> %d silver (popLoss=%d, dmg=%d%%)",
		r.clock, e.Name, e.ID, place.Name, place.ID, severity, revenue, popLoss, place.Place.Damage)
}

// startWork validates and schedules 9 WORK Skill [Intensity] (spec/orders.md #9).
func (r *Runner) startWork(e *model.Entity, order model.Order) (int, bool) {
	if e.Kind != model.KindUnit || e.Unit == nil {
		r.reports.LogEntity(e.ID, "Day %d: WORK failed: %s cannot work", r.clock, e.Kind)
		return 0, false
	}
	if e.Unit.IsIllusion {
		r.reports.LogEntity(e.ID, "Day %d: WORK failed: illusions cannot work", r.clock)
		return 0, false
	}

	place, ok := r.state.Entities[e.Location]
	if !ok || place.Kind != model.KindPlace || place.Place == nil || place.Place.Terrain == model.TerrainOcean {
		r.reports.LogEntity(e.ID, "Day %d: WORK failed: cannot work in current location", r.clock)
		return 0, false
	}
	if place.Place.Population <= 0 {
		r.reports.LogEntity(e.ID, "Day %d: WORK failed: %s [%d] has no population", r.clock, place.Name, place.ID)
		return 0, false
	}

	skill := model.SkillID(order.Params[0])
	if !skill.IsValid() {
		r.reports.LogEntity(e.ID, "Day %d: WORK failed: invalid skill ID %d", r.clock, int(skill))
		return 0, false
	}
	if e.SkillLevel(skill) < 1 {
		r.reports.LogEntity(e.ID, "Day %d: WORK %s failed: unit has no proficiency in %s", r.clock, skill, skill)
		return 0, false
	}
	if order.Params[1] < 0 {
		r.reports.LogEntity(e.ID, "Day %d: WORK %s failed: invalid intensity %d (must be 0..10)", r.clock, skill, order.Params[1])
		return 0, false
	}

	return model.DaysPerWeek, true
}

// completeWork resolves 9 WORK Skill [Intensity] on completion (spec/orders.md #9).
func (r *Runner) completeWork(e *model.Entity, order model.Order) {
	if e.Kind != model.KindUnit || e.Unit == nil || e.Unit.IsIllusion {
		r.reports.LogEntity(e.ID, "Day %d: WORK aborted: unit is no longer eligible", r.clock)
		return
	}
	place, ok := r.state.Entities[e.Location]
	if !ok || place.Kind != model.KindPlace || place.Place == nil ||
		place.Place.Terrain == model.TerrainOcean || place.Place.Population <= 0 {
		r.reports.LogEntity(e.ID, "Day %d: WORK aborted: location is no longer valid", r.clock)
		return
	}

	skill := model.SkillID(order.Params[0])
	level := e.SkillLevel(skill)
	if !skill.IsValid() || level < 1 {
		r.reports.LogEntity(e.ID, "Day %d: WORK aborted: unit lacks skill %s", r.clock, skill)
		return
	}

	intensity := order.Params[1]
	if intensity < 0 {
		intensity = 0
	}
	if intensity > 10 {
		intensity = 10
	}

	popPct := workPopulationPct(place.Place.Population)
	wealthPct := max(10, (popPct*place.Place.HealthPct())/100)
	base := max(1, (e.Unit.Count*level*(4+intensity)*wealthPct)/100)

	switch {
	case skill == model.SkillEntertainment:
		earned := base
		if e.Unit.Count > 1 {
			earned = (earned * 125) / 100
		}
		e.AddSilver(earned)
		r.reports.LogEntity(e.ID, "Day %d: Worked %s (intensity %d) in %s [%d] and earned %d silver",
			r.clock, skill, intensity, place.Name, place.ID, earned)
		r.reports.LogEngine("Day %d: %s [%d] worked %s (int=%d) -> +%d silver", r.clock, e.Name, e.ID, skill, intensity, earned)

	case skill == model.SkillGaming:
		winChance := clampFloat(0.45+0.04*float64(level)-0.02*float64(intensity), 0.15, 0.85)
		if r.rng.Float64() < winChance {
			earned := max(1, (base*(10+intensity))/10)
			e.AddSilver(earned)
			r.reports.LogEntity(e.ID, "Day %d: Worked %s (intensity %d) in %s [%d] and won %d silver",
				r.clock, skill, intensity, place.Name, place.ID, earned)
			r.reports.LogEngine("Day %d: %s [%d] worked Gaming (int=%d) -> won %d silver", r.clock, e.Name, e.ID, intensity, earned)
		} else {
			stake := max(1, (base*(5+intensity))/10)
			lost := min(e.Silver(), stake)
			e.AddSilver(-lost)
			r.reports.LogEntity(e.ID, "Day %d: Worked %s (intensity %d) in %s [%d] and lost %d silver",
				r.clock, skill, intensity, place.Name, place.ID, lost)
			r.reports.LogEngine("Day %d: %s [%d] worked Gaming (int=%d) -> lost %d silver", r.clock, e.Name, e.ID, intensity, lost)
		}

	case skill.IsCombat():
		risk := clampFloat(0.05*float64(intensity)-0.02*float64(level)-0.015*float64(e.Unit.Armor), 0.0, 0.75)
		if intensity > 0 && r.rng.Float64() < risk {
			r.applyWorkMishap(e, skill, intensity, place, false)
		} else {
			earned := (base * 150) / 100
			e.AddSilver(earned)
			r.reports.LogEntity(e.ID, "Day %d: Worked %s (intensity %d) in %s [%d] and earned %d silver",
				r.clock, skill, intensity, place.Name, place.ID, earned)
			r.reports.LogEngine("Day %d: %s [%d] worked %s (int=%d) -> +%d silver", r.clock, e.Name, e.ID, skill, intensity, earned)
		}

	case skill == model.SkillStealth || skill == model.SkillIntrigue:
		risk := 0.0
		unskilledBodies := 0
		if skill == model.SkillStealth {
			totalStealth := 0
			skilledUnits := 0
			for _, mID := range r.state.StackMembers(e.ID) {
				m := r.state.Entities[mID]
				if m == nil || m.Kind != model.KindUnit || m.Unit == nil || m.IsDead() {
					continue
				}
				if sl := m.SkillLevel(model.SkillStealth); sl > 0 {
					totalStealth += sl
					skilledUnits++
				} else {
					unskilledBodies += m.Unit.Count
				}
			}
			effLevel := totalStealth / max(1, skilledUnits)
			risk = clampFloat(0.05*float64(intensity)+0.03*float64(unskilledBodies)-0.025*float64(effLevel), 0.0, 0.85)
		} else {
			risk = clampFloat(0.05*float64(intensity)-0.025*float64(level), 0.0, 0.80)
		}

		if (intensity > 0 || (skill == model.SkillStealth && unskilledBodies > 0)) && r.rng.Float64() < risk {
			r.triggerGarrisons(e)
			r.applyWorkMishap(e, skill, intensity, place, true)
		} else {
			earned := (base * 160) / 100
			e.AddSilver(earned)
			r.reports.LogEntity(e.ID, "Day %d: Worked %s (intensity %d) in %s [%d] and earned %d silver",
				r.clock, skill, intensity, place.Name, place.ID, earned)
			r.reports.LogEngine("Day %d: %s [%d] worked %s (int=%d) -> +%d silver", r.clock, e.Name, e.ID, skill, intensity, earned)
		}

	case skill.IsMagic():
		scaled := (base * (100 + 25*skill.MagicCostRank())) / 100
		noWorkChance := 0.20 + 0.02*float64(intensity)
		if r.rng.Float64() < noWorkChance {
			if intensity >= 7 {
				e.Unit.Wounds++
				r.reports.LogEntity(e.ID, "Day %d: Worked %s (intensity %d) in %s [%d]: magical backlash (0 silver, wounds now %d)",
					r.clock, skill, intensity, place.Name, place.ID, e.Unit.Wounds)
				r.reports.LogEngine("Day %d: %s [%d] worked %s (int=%d) -> backlash (wounds=%d)", r.clock, e.Name, e.ID, skill, intensity, e.Unit.Wounds)
			} else {
				r.reports.LogEntity(e.ID, "Day %d: Worked %s (intensity %d) in %s [%d]: no local prospects (0 silver)",
					r.clock, skill, intensity, place.Name, place.ID)
				r.reports.LogEngine("Day %d: %s [%d] worked %s (int=%d) -> 0 silver (no prospects)", r.clock, e.Name, e.ID, skill, intensity)
			}
		} else {
			mult := 0.5 + 2.5*r.rng.Float64()
			earned := max(1, int(float64(scaled)*mult))
			e.AddSilver(earned)
			r.reports.LogEntity(e.ID, "Day %d: Worked %s (intensity %d) in %s [%d] and earned %d silver",
				r.clock, skill, intensity, place.Name, place.ID, earned)
			r.reports.LogEngine("Day %d: %s [%d] worked %s (int=%d) -> +%d silver", r.clock, e.Name, e.ID, skill, intensity, earned)
		}

	default:
		mult := 100
		switch skill {
		case model.SkillMedicine:
			mult = 150
		case model.SkillTrading, model.SkillScribe, model.SkillPottery, model.SkillHerbalist:
			if place.Place.Terrain == model.TerrainCity || len(place.Place.Market) > 0 {
				mult = 125
			}
		}
		earned := max(1, (base*mult)/100)
		e.AddSilver(earned)
		r.reports.LogEntity(e.ID, "Day %d: Worked %s (intensity %d) in %s [%d] and earned %d silver",
			r.clock, skill, intensity, place.Name, place.ID, earned)
		r.reports.LogEngine("Day %d: %s [%d] worked %s (int=%d) -> +%d silver", r.clock, e.Name, e.ID, skill, intensity, earned)
	}
}

func (r *Runner) applyWorkMishap(e *model.Entity, skill model.SkillID, intensity int, place *model.Entity, caught bool) {
	e.Unit.Morale = model.ClampMorale(e.Unit.Morale - 5)
	action := "suffered a mishap"
	if caught {
		action = "was caught"
	}
	if e.Unit.Count > 1 {
		e.Unit.Count--
		r.reports.LogEntity(e.ID, "Day %d: Worked %s (intensity %d) in %s [%d] and %s (0 silver, lost 1 figure -> count %d, morale %d)",
			r.clock, skill, intensity, place.Name, place.ID, action, e.Unit.Count, e.Unit.Morale)
		r.reports.LogEngine("Day %d: %s [%d] WORK %s mishap (caught=%v) -> count=%d", r.clock, e.Name, e.ID, skill, caught, e.Unit.Count)
	} else {
		e.Unit.Wounds++
		r.reports.LogEntity(e.ID, "Day %d: Worked %s (intensity %d) in %s [%d] and %s (0 silver, wounds now %d, morale %d)",
			r.clock, skill, intensity, place.Name, place.ID, action, e.Unit.Wounds, e.Unit.Morale)
		r.reports.LogEngine("Day %d: %s [%d] WORK %s mishap (caught=%v) -> wounds=%d", r.clock, e.Name, e.ID, skill, caught, e.Unit.Wounds)
	}
}

func workPopulationPct(pop int) int {
	switch {
	case pop >= 10000:
		return 150
	case pop >= 3000:
		return 120
	case pop >= 1000:
		return 100
	case pop >= 500:
		return 75
	default:
		return 50
	}
}

func clampFloat(v, lo, hi float64) float64 {
	return math.Max(lo, math.Min(hi, v))
}
