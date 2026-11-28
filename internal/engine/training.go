package engine

import (
	"math"

	"github.com/playbymail/tnyh/internal/model"
)

// StudyCost returns the upfront silver cost to study skill for days at currentLevel for a unit of count figures (spec/subroutines.md §8.1).
func StudyCost(skill model.SkillID, currentLevel, count, days int) int {
	if !skill.IsValid() || count <= 0 || days <= 0 {
		return 0
	}
	if currentLevel <= 0 {
		var base28 int
		if skill.IsMagic() {
			base28 = 100 * skill.MagicCostRank()
		} else {
			base28 = 20 + skill.NonMagicCostRank()
		}
		return max(1, (base28*count*days)/model.DaysPerLune)
	}

	var weekly int
	if skill.IsMagic() {
		weekly = 5 * skill.MagicCostRank()
	} else {
		weekly = 2 + skill.NonMagicCostRank()/9
	}
	weeks := (days + model.DaysPerWeek - 1) / model.DaysPerWeek
	return weekly * weeks * count
}

// StudySuccessChance returns the probability in [0.0, 1.0] of gaining +1 skill level (spec/subroutines.md §8.1).
func StudySuccessChance(currentLevel, days int) float64 {
	if currentLevel >= model.MaxSkillLevel || days <= 0 {
		return 0.0
	}
	lvl := max(0, currentLevel)
	base := 1.0 - 0.10*float64(lvl)
	p := base * (float64(days) / float64(model.DaysPerLune))
	return math.Max(0.0, math.Min(1.0, p))
}

// MonthlyMaintenanceCost returns the monthly upkeep silver for unit e based on armor, skills, and count (spec/subroutines.md §8.1).
func MonthlyMaintenanceCost(e *model.Entity) int {
	if e == nil || e.Unit == nil || e.Unit.Count <= 0 {
		return 0
	}
	armor := max(1, e.Unit.Armor)
	perFigure := armor
	for skillID, level := range e.Unit.Skills {
		if level <= 0 {
			continue
		}
		if skillID.IsMagic() {
			perFigure += 5 * level * armor
		} else {
			perFigure += level * armor
		}
	}
	return perFigure * e.Unit.Count
}

// ArmorRetrainWeekCost returns the silver cost for one 7-day +1 armor retraining step (spec/subroutines.md §8.1).
// Unsworn player characters are exempt; Undead pay 5x maintenance.
func ArmorRetrainWeekCost(e *model.Entity) int {
	if e == nil || e.Unit == nil {
		return 0
	}
	if e.IsPlayer() && e.Lord == 0 {
		return 0
	}
	cost := MonthlyMaintenanceCost(e)
	if e.Unit.Species == model.SpeciesUndead {
		cost *= 5
	}
	return cost
}

// startStudy validates and starts STUDY Skill [Days] (spec/orders.md #8).
func (r *Runner) startStudy(e *model.Entity, order model.Order) (int, bool) {
	if e.Kind != model.KindUnit || e.Unit == nil {
		r.reports.LogEntity(e.ID, "Day %d: STUDY failed: %s cannot study skills", r.clock, e.Kind)
		return 0, false
	}
	if e.Unit.IsIllusion {
		r.reports.LogEntity(e.ID, "Day %d: STUDY failed: illusions cannot study skills", r.clock)
		return 0, false
	}

	skill := model.SkillID(order.Params[0])
	if !skill.IsValid() {
		r.reports.LogEntity(e.ID, "Day %d: STUDY failed: invalid skill ID %d", r.clock, int(skill))
		return 0, false
	}

	days := order.Params[1]
	if days < 0 {
		r.reports.LogEntity(e.ID, "Day %d: STUDY %s failed: invalid duration %d days", r.clock, skill, days)
		return 0, false
	}
	if days == 0 {
		days = model.DaysPerLune
	}

	curr := e.SkillLevel(skill)
	if curr >= model.MaxSkillLevel {
		r.reports.LogEntity(e.ID, "Day %d: STUDY %s failed: already at maximum level %d", r.clock, skill, model.MaxSkillLevel)
		return 0, false
	}

	cost := StudyCost(skill, curr, e.Unit.Count, days)
	if e.Silver() < cost {
		r.reports.LogEntity(e.ID, "Day %d: STUDY %s failed: insufficient silver (have %d, need %d)",
			r.clock, skill, e.Silver(), cost)
		return 0, false
	}

	needHorses := skill == model.SkillCavalry && curr == 0
	if needHorses {
		avail := r.countDirectHorses(e.ID)
		if avail < e.Unit.Count {
			r.reports.LogEntity(e.ID, "Day %d: STUDY %s failed: requires %d horse(s) stacked directly beneath unit (found %d)",
				r.clock, skill, e.Unit.Count, avail)
			return 0, false
		}
	}

	e.AddSilver(-cost)
	if needHorses {
		r.consumeDirectHorses(e, e.Unit.Count)
		r.reports.LogEntity(e.ID, "Day %d: Began STUDY %s (level %d -> %d, %d days, cost %d silver, consumed %d horse(s))",
			r.clock, skill, curr, curr+1, days, cost, e.Unit.Count)
	} else {
		r.reports.LogEntity(e.ID, "Day %d: Began STUDY %s (level %d -> %d, %d days, cost %d silver)",
			r.clock, skill, curr, curr+1, days, cost)
	}
	return days, true
}

// completeStudy resolves STUDY Skill [Days] on completion (spec/orders.md #8).
func (r *Runner) completeStudy(e *model.Entity, order model.Order) {
	if e.Kind != model.KindUnit || e.Unit == nil || e.Unit.IsIllusion {
		r.reports.LogEntity(e.ID, "Day %d: STUDY aborted: unit is no longer eligible to study", r.clock)
		return
	}

	skill := model.SkillID(order.Params[0])
	if !skill.IsValid() {
		return
	}
	days := order.Params[1]
	if days <= 0 {
		days = model.DaysPerLune
	}

	curr := e.SkillLevel(skill)
	if curr >= model.MaxSkillLevel {
		r.reports.LogEntity(e.ID, "Day %d: Finished STUDY %s: already at maximum level %d", r.clock, skill, model.MaxSkillLevel)
		return
	}

	p := StudySuccessChance(curr, days)
	succeeded := p >= 1.0 || (p > 0 && r.rng.Float64() < p)
	if succeeded {
		if e.Unit.Skills == nil {
			e.Unit.Skills = make(map[model.SkillID]int)
		}
		e.Unit.Skills[skill] = curr + 1
		r.reports.LogEntity(e.ID, "Day %d: Completed STUDY %s: advanced from level %d to %d",
			r.clock, skill, curr, curr+1)
		r.reports.LogEngine("Day %d: %s [%d] studied %s (%dd) -> level %d",
			r.clock, e.Name, e.ID, skill, days, curr+1)
	} else {
		r.reports.LogEntity(e.ID, "Day %d: Completed STUDY %s (%d days): no improvement (remains level %d)",
			r.clock, skill, days, curr)
		r.reports.LogEngine("Day %d: %s [%d] studied %s (%dd) -> no gain (level %d)",
			r.clock, e.Name, e.ID, skill, days, curr)
	}
}

func horseCountForEntity(c *model.Entity) int {
	if c == nil || c.IsDead() {
		return 0
	}
	if c.Kind == model.KindThing && c.Thing != nil && c.Thing.CommodityID == model.CommodityHorse {
		return c.Thing.Quantity()
	}
	if c.Kind == model.KindUnit && c.Unit != nil && c.Unit.Species == model.SpeciesHorse {
		return c.Unit.Count
	}
	return 0
}

func (r *Runner) countDirectHorses(actorID model.EntityID) int {
	total := 0
	for _, childID := range r.state.StackChildren(actorID) {
		total += horseCountForEntity(r.state.Entities[childID])
	}
	return total
}

func (r *Runner) consumeDirectHorses(actor *model.Entity, need int) {
	for _, childID := range r.state.StackChildren(actor.ID) {
		if need <= 0 {
			return
		}
		c := r.state.Entities[childID]
		avail := horseCountForEntity(c)
		if avail <= 0 {
			continue
		}

		if avail > need {
			if c.Kind == model.KindThing && c.Thing != nil {
				c.Thing.Count = avail - need
			} else if c.Kind == model.KindUnit && c.Unit != nil {
				c.Unit.Count = avail - need
			}
			need = 0
			return
		}

		// Fully consume this horse entity: splice its stack children up to actor and salvage any silver.
		need -= avail
		if carried := c.Silver(); carried > 0 {
			c.AddSilver(-carried)
			actor.AddSilver(carried)
		}
		for _, grandID := range r.state.StackChildren(c.ID) {
			if gc := r.state.Entities[grandID]; gc != nil {
				gc.StackParent = actor.ID
			}
		}
		if c.Kind == model.KindThing {
			delete(r.state.Entities, c.ID)
		} else if c.Kind == model.KindUnit && c.Unit != nil {
			c.Unit.Count = 0
			c.Unit.Dead = true
			c.StackParent = 0
		}
	}
}

// startArmor validates and starts ARMOR NewRating (spec/orders.md #27).
func (r *Runner) startArmor(e *model.Entity, order model.Order) (int, bool) {
	if e.Kind == model.KindPlace {
		r.reports.LogEntity(e.ID, "Day %d: ARMOR failed: Places cannot adjust armor (deferred)", r.clock)
		return 0, false
	}
	if e.Kind != model.KindUnit || e.Unit == nil {
		r.reports.LogEntity(e.ID, "Day %d: ARMOR failed: %s cannot adjust armor", r.clock, e.Kind)
		return 0, false
	}
	if e.Unit.IsIllusion {
		r.reports.LogEntity(e.ID, "Day %d: ARMOR failed: illusions cannot change armor", r.clock)
		return 0, false
	}
	if e.Unit.Species == model.SpeciesDemon {
		r.reports.LogEntity(e.ID, "Day %d: ARMOR failed: Demon armor cannot be changed", r.clock)
		return 0, false
	}

	target := order.Params[0]
	if target < 1 || target > 9 {
		r.reports.LogEntity(e.ID, "Day %d: ARMOR failed: invalid target armor %d (must be 1..9)", r.clock, target)
		return 0, false
	}

	curr := e.Unit.Armor
	if target == curr {
		r.reports.LogEntity(e.ID, "Day %d: ARMOR %d: already at armor %d (no change)", r.clock, target, curr)
		return 0, false
	}

	if target < curr {
		r.reports.LogEntity(e.ID, "Day %d: Began ARMOR decrease from %d to %d (%d days, free)",
			r.clock, curr, target, model.DaysPerWeek)
		return model.DaysPerWeek, true
	}

	stepCost := ArmorRetrainWeekCost(e)
	if e.Silver() < stepCost {
		r.reports.LogEntity(e.ID, "Day %d: ARMOR %d failed: insufficient silver to retrain from %d to %d (have %d, need %d)",
			r.clock, target, curr, curr+1, e.Silver(), stepCost)
		return 0, false
	}
	if stepCost > 0 {
		e.AddSilver(-stepCost)
	}
	r.reports.LogEntity(e.ID, "Day %d: Began ARMOR retraining from %d toward %d (step %d -> %d, %d days, cost %d silver)",
		r.clock, curr, target, curr, curr+1, model.DaysPerWeek, stepCost)
	return model.DaysPerWeek, true
}

// completeArmor resolves one ARMOR decrease or one +1 armor retraining step (spec/orders.md #27).
func (r *Runner) completeArmor(e *model.Entity, order model.Order) {
	if e.Kind != model.KindUnit || e.Unit == nil || e.Unit.IsIllusion || e.Unit.Species == model.SpeciesDemon {
		r.reports.LogEntity(e.ID, "Day %d: ARMOR aborted: unit is no longer eligible to change armor", r.clock)
		return
	}

	target := order.Params[0]
	if target < 1 || target > 9 {
		return
	}

	curr := e.Unit.Armor
	if target < curr {
		e.Unit.Armor = target
		r.reports.LogEntity(e.ID, "Day %d: Decreased armor from %d to %d", r.clock, curr, target)
		r.reports.LogEngine("Day %d: %s [%d] decreased armor %d -> %d", r.clock, e.Name, e.ID, curr, target)
		return
	}

	if target > curr {
		e.Unit.Armor = curr + 1
		if e.Unit.Armor < target {
			// Re-queue at head so the next 7-day retraining step starts immediately (or next turn Day 0 if Day 28).
			e.PendingOrders = append([]model.Order{order}, e.PendingOrders...)
			r.reports.LogEntity(e.ID, "Day %d: Increased armor from %d to %d (continuing retraining toward %d)",
				r.clock, curr, e.Unit.Armor, target)
		} else {
			r.reports.LogEntity(e.ID, "Day %d: Increased armor from %d to %d (reached target %d)",
				r.clock, curr, e.Unit.Armor, target)
		}
		r.reports.LogEngine("Day %d: %s [%d] increased armor %d -> %d (target %d)",
			r.clock, e.Name, e.ID, curr, e.Unit.Armor, target)
	}
}
