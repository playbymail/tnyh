package engine

import (
	"math"

	"github.com/playbymail/tnyh/internal/model"
)

// throttleKey records that two units fought each other in a place this Lune via movement (spec/subroutines.md §3).
type throttleKey struct {
	lo, hi model.EntityID
	place  model.EntityID
}

func newThrottleKey(a, b, place model.EntityID) throttleKey {
	if a > b {
		a, b = b, a
	}
	return throttleKey{lo: a, hi: b, place: place}
}

// combatSide is one side of a battle: the living units of one stack.
type combatSide struct {
	label      string
	root       *model.Entity
	units      []*model.Entity        // living KindUnit members in StackSubtree pre-order
	startCount map[model.EntityID]int // each unit's Count at the start of the battle
	start      int                    // figures at the start of the battle
	lost       int
	walls      int // added to every unit's armor (defender in a walled place)
	tactics    int
	leadership int
	routed     bool
}

func (r *Runner) newCombatSide(label string, root *model.Entity, naval bool, walls int) *combatSide {
	s := &combatSide{label: label, root: root, walls: walls, startCount: make(map[model.EntityID]int)}
	for _, id := range r.state.StackSubtree(root.ID) {
		m := r.state.Entities[id]
		if m == nil || m.Kind != model.KindUnit || m.Unit == nil || m.IsDead() || m.Unit.Count <= 0 {
			continue
		}
		s.units = append(s.units, m)
		s.startCount[m.ID] = m.Unit.Count
		s.start += m.Unit.Count
	}
	if naval {
		s.tactics = root.SkillLevel(model.SkillNavalTactics)
	} else {
		s.tactics = root.SkillLevel(model.SkillMilitaryTactics)
	}
	s.leadership = root.SkillLevel(model.SkillMilitaryLeadership)
	return s
}

func (s *combatSide) alive() int {
	n := 0
	for _, u := range s.units {
		if !u.IsDead() {
			n += u.Unit.Count
		}
	}
	return n
}

func (s *combatSide) lossFraction() float64 {
	if s.start == 0 {
		return 1
	}
	return float64(s.lost) / float64(s.start)
}

// averageMorale returns the figure-weighted morale of the side's living units.
func (s *combatSide) averageMorale() float64 {
	sum, n := 0, 0
	for _, u := range s.units {
		if !u.IsDead() {
			sum += u.Unit.Count * u.Unit.Morale
			n += u.Unit.Count
		}
	}
	if n == 0 {
		return 0
	}
	return float64(sum) / float64(n)
}

// figureValue is the combat value of one figure of u fighting on terrain (spec/subroutines.md §3.2).
func figureValue(u *model.Entity, terrain model.TerrainID) float64 {
	rules := &CombatTuning
	tm, ok := rules.Terrain[terrain]
	if !ok {
		tm = rules.DefaultTerrain
	}
	species, ok := rules.Species[u.Unit.Species]
	if !ok {
		species = 1
	}
	skill := float64(u.SkillLevel(model.SkillMelee))*tm.Melee +
		float64(u.SkillLevel(model.SkillArchery))*tm.Archery +
		float64(u.SkillLevel(model.SkillCavalry))*tm.Cavalry
	morale := rules.MoraleFactorFloor + (1-rules.MoraleFactorFloor)*float64(u.Unit.Morale)/100
	return species * math.Max(rules.UnarmedValue, skill) * morale
}

func (s *combatSide) strength(terrain model.TerrainID) float64 {
	total := 0.0
	for _, u := range s.units {
		if !u.IsDead() {
			total += float64(u.Unit.Count) * figureValue(u, terrain)
		}
	}
	return total * (1 + CombatTuning.TacticsBonusPerLevel*float64(s.tactics))
}

// killChance is the chance that one hit kills a figure of u (spec/subroutines.md §3.2).
func killChance(u *model.Entity, walls int) float64 {
	immune := CombatTuning.ArmorImmune
	eff := u.Unit.Armor + walls
	return math.Max(0, math.Min(1, float64(immune-eff)/float64(immune-1)))
}

// rollHits returns the hits a side with strength deals in one round.
func (r *Runner) rollHits(strength float64) float64 {
	v := CombatTuning.HitVariance
	return strength * CombatTuning.HitRate * (1 - v/2 + v*r.rng.Float64())
}

// applyHits spreads hits over the side's living units in proportion to Count and returns figures killed.
func (r *Runner) applyHits(s *combatSide, hits float64) int {
	total := s.alive()
	if total == 0 || hits <= 0 {
		return 0
	}
	killed := 0
	for _, u := range s.units {
		if u.IsDead() {
			continue
		}
		share := hits * float64(u.Unit.Count) / float64(total)
		k := min(u.Unit.Count, int(math.Floor(share*killChance(u, s.walls)+r.rng.Float64())))
		if k <= 0 {
			continue
		}
		u.Unit.Count -= k
		killed += k
		if u.Unit.Count == 0 {
			r.killUnit(u)
		}
	}
	s.lost += killed
	return killed
}

// killUnit marks u dead after combat: stacked units and vehicles move up to u's parent,
// carried Things drop loose in the place (spec/subroutines.md §3.4).
func (r *Runner) killUnit(u *model.Entity) {
	parent := u.StackParent
	for _, cid := range r.state.StackChildren(u.ID) {
		c := r.state.Entities[cid]
		if c.Kind == model.KindThing {
			c.StackParent = 0
		} else {
			c.StackParent = parent
		}
	}
	u.Unit.Count = 0
	u.Unit.Dead = true
	u.StackParent = 0
}

// loseMorale lowers the morale of every living unit on the side.
func (s *combatSide) loseMorale(points int) {
	if points <= 0 {
		return
	}
	for _, u := range s.units {
		if !u.IsDead() {
			u.Unit.Morale = model.ClampMorale(u.Unit.Morale - points)
		}
	}
}

// checkRout reports whether the side breaks (spec/subroutines.md §3.3).
func (s *combatSide) checkRout() bool {
	if s.start == 0 || s.alive() == 0 {
		return false
	}
	if s.lossFraction() >= CombatTuning.BreakLossFraction {
		return true
	}
	threshold := CombatTuning.RoutMorale - CombatTuning.RoutMoralePerLevel*s.leadership
	return s.averageMorale() < float64(threshold)
}

// throttled reports whether every unit pairing between the two stacks already fought in place this Lune.
func (r *Runner) throttled(moverID, oppRootID, placeID model.EntityID) bool {
	pairs := 0
	for _, a := range r.state.StackSubtree(moverID) {
		ua := r.state.Entities[a]
		if ua == nil || ua.Kind != model.KindUnit || ua.IsDead() {
			continue
		}
		for _, b := range r.state.StackSubtree(oppRootID) {
			ub := r.state.Entities[b]
			if ub == nil || ub.Kind != model.KindUnit || ub.IsDead() {
				continue
			}
			if !r.throttle[newThrottleKey(a, b, placeID)] {
				return false
			}
			pairs++
		}
	}
	return pairs > 0
}

// resolveCombat fights one battle between mover's stack (attacking in dest) and blocker's stack
// (defending in dest) and reports whether the attacker won. Arrival battles decide entry into dest;
// weekly battles (arrival == false) move nobody (spec/subroutines.md §3.2).
func (r *Runner) resolveCombat(mover, blocker, dest *model.Entity, arrival bool) bool {
	rules := &CombatTuning
	terrain := dest.Place.Terrain
	naval := terrain == model.TerrainOcean
	att := r.newCombatSide("attacker", mover, naval, 0)
	def := r.newCombatSide("defender", blocker, naval, dest.Place.Walls)

	for _, a := range att.units {
		for _, d := range def.units {
			r.throttle[newThrottleKey(a.ID, d.ID, dest.ID)] = true
		}
	}

	kind := "Battle"
	if naval {
		kind = "Naval battle"
	}
	r.reports.LogEntity(mover.ID, "Day %d: %s at %s [%d] (%s): attacking %s [%d] (%d vs %d figures)",
		r.clock, kind, dest.Name, dest.ID, terrain, blocker.Name, blocker.ID, att.start, def.start)
	r.reports.LogEntity(blocker.ID, "Day %d: %s at %s [%d] (%s): defending against %s [%d] (%d vs %d figures)",
		r.clock, kind, dest.Name, dest.ID, terrain, mover.Name, mover.ID, def.start, att.start)
	r.reports.LogEngine("Day %d: %s at %s [%d] (%s): %s [%d] (%d fig, tactics %d) vs %s [%d] (%d fig, tactics %d, walls %d)",
		r.clock, kind, dest.Name, dest.ID, terrain, mover.Name, mover.ID, att.start, att.tactics,
		blocker.Name, blocker.ID, def.start, def.tactics, def.walls)

	for round := 1; round <= rules.MaxRounds && att.alive() > 0 && def.alive() > 0; round++ {
		attStr, defStr := att.strength(terrain), def.strength(terrain)
		attHits, defHits := r.rollHits(attStr), r.rollHits(defStr)
		defKilled := r.applyHits(def, attHits)
		attKilled := r.applyHits(att, defHits)
		att.loseMorale(int(math.Round(rules.MoraleLossPerLoss * float64(attKilled) / float64(max(1, att.start)))))
		def.loseMorale(int(math.Round(rules.MoraleLossPerLoss * float64(defKilled) / float64(max(1, def.start)))))
		att.routed, def.routed = att.checkRout(), def.checkRout()
		r.reports.LogEngine("Day %d:   round %d: strength %.1f vs %.1f, hits %.1f vs %.1f, killed %d vs %d, morale %.0f vs %.0f, routed %v vs %v",
			r.clock, round, attStr, defStr, attHits, defHits, attKilled, defKilled,
			att.averageMorale(), def.averageMorale(), att.routed, def.routed)
		if att.routed || def.routed {
			break
		}
	}

	// Pursuit of a side that routed alone (spec/subroutines.md §3.2).
	if att.routed != def.routed {
		winner, loser := att, def
		if att.routed {
			winner, loser = def, att
		}
		reduction := math.Max(0, 1-rules.PursuitReductionPerLevel*float64(loser.leadership))
		hits := r.rollHits(winner.strength(terrain)) * rules.PursuitHitMult * reduction
		killed := r.applyHits(loser, hits)
		loser.loseMorale(rules.RoutMoralePenalty)
		r.reports.LogEngine("Day %d:   %s routed: pursuit hits %.1f, killed %d", r.clock, loser.label, hits, killed)
	}

	entered := !mover.IsDead() && !att.routed &&
		(def.alive() == 0 || def.routed || att.lossFraction() < def.lossFraction())

	r.reportCombatSide(att, dest)
	r.reportCombatSide(def, dest)
	var outcome string
	switch {
	case arrival && entered:
		outcome = "entered"
	case arrival:
		outcome = "entry blocked"
	case entered:
		outcome = "attacker won"
	default:
		outcome = "defender held"
	}
	summary := "Day %d: Battle outcome at %s [%d]: %s (attacker lost %d/%d figures%s, defender lost %d/%d figures%s)"
	args := []any{r.clock, dest.Name, dest.ID, outcome, att.lost, att.start, routedNote(att), def.lost, def.start, routedNote(def)}
	r.reports.LogEntity(mover.ID, summary, args...)
	r.reports.LogEntity(blocker.ID, summary, args...)
	r.reports.LogEngine(summary, args...)
	if entered {
		r.distributeBooty(att, def, dest)
	} else {
		r.distributeBooty(def, att, dest)
	}
	return entered
}

func routedNote(s *combatSide) string {
	if s.routed {
		return ", routed"
	}
	return ""
}

func (r *Runner) reportCombatSide(s *combatSide, dest *model.Entity) {
	for _, u := range s.units {
		if u.IsDead() {
			r.reports.LogEntity(u.ID, "Day %d: Killed in battle at %s [%d]", r.clock, dest.Name, dest.ID)
			continue
		}
		r.reports.LogEntity(u.ID, "Day %d: Fought at %s [%d] as %s: count %d, morale %d",
			r.clock, dest.Name, dest.ID, s.label, u.Unit.Count, u.Unit.Morale)
	}
}

// runMoraleRecovery restores morale toward DefaultMorale at End of Lune (spec/lifecycle.md §4.4).
func (r *Runner) runMoraleRecovery() {
	for _, id := range r.state.SortedEntityIDs() {
		e := r.state.Entities[id]
		if e == nil || e.Kind != model.KindUnit || e.Unit == nil || e.IsDead() || e.Unit.Morale >= model.DefaultMorale {
			continue
		}
		top := r.state.Entities[r.state.StackRoot(e.ID)]
		gain := CombatTuning.MoraleRecovery + CombatTuning.MoraleRecoveryPerLevel*top.SkillLevel(model.SkillMilitaryLeadership)
		e.Unit.Morale = min(model.DefaultMorale, e.Unit.Morale+gain)
		r.reports.LogEntity(e.ID, "End of Lune: Morale recovered to %d", e.Unit.Morale)
	}
}

// distributeBooty pays out the silver dropped by killed figures: the winner recovers its own in full,
// takes a terrain- and loyalty-scaled share of the loser's, and the peasants keep the rest (spec/subroutines.md §3.5).
func (r *Runner) distributeBooty(winner, loser *combatSide, dest *model.Entity) {
	rules := &CombatTuning
	terrain := dest.Place.Terrain
	own := r.dropSilver(winner, dest, false)
	loot := r.dropSilver(loser, dest, true)
	if own+loot == 0 {
		return
	}

	looted, toPeasants := 0, own+loot
	if recipient := winner.bootyRecipient(); recipient != nil {
		share, ok := rules.BootyShare[terrain]
		if !ok {
			share = rules.DefaultBootyShare
		}
		share *= rules.BootyLoyaltyFloor + (1-rules.BootyLoyaltyFloor)*winner.averageLoyalty()/100
		looted = int(math.Floor(float64(loot) * share))
		toPeasants = loot - looted
		recipient.AddSilver(own + looted)
		r.reports.LogEntity(recipient.ID, "Day %d: Booty at %s [%d]: collected %d silver (%d recovered, %d looted)",
			r.clock, dest.Name, dest.ID, own+looted, own, looted)
	}

	where := "peasants"
	if terrain == model.TerrainOcean {
		where = "lost at sea"
	} else {
		dest.Place.PeasantSilver += toPeasants
	}
	r.reports.LogEngine("Day %d: Booty at %s [%d]: dropped %d (%s side) + %d (%s side), victor looted %d, %s %d",
		r.clock, dest.Name, dest.ID, own, winner.label, loot, loser.label, looted, where, toPeasants)
}

// dropSilver removes from each unit the fraction of its silver carried by its killed figures and returns the total.
func (r *Runner) dropSilver(s *combatSide, dest *model.Entity, report bool) int {
	total := 0
	for _, u := range s.units {
		start := s.startCount[u.ID]
		killed := start - u.Unit.Count
		if killed <= 0 || start <= 0 {
			continue
		}
		dropped := u.Silver() * killed / start
		if dropped <= 0 {
			continue
		}
		u.AddSilver(-dropped)
		total += dropped
		if report {
			r.reports.LogEntity(u.ID, "Day %d: Lost %d silver on the field at %s [%d]", r.clock, dropped, dest.Name, dest.ID)
		}
	}
	return total
}

// bootyRecipient is the side's root, or its first surviving unit in stack order if the root died.
func (s *combatSide) bootyRecipient() *model.Entity {
	if !s.root.IsDead() && s.root.Kind == model.KindUnit {
		return s.root
	}
	for _, u := range s.units {
		if !u.IsDead() {
			return u
		}
	}
	return nil
}

// averageLoyalty is the figure-weighted loyalty of the side's surviving units; player characters
// and an unsworn root count as 100.
func (s *combatSide) averageLoyalty() float64 {
	sum, n := 0, 0
	for _, u := range s.units {
		if u.IsDead() {
			continue
		}
		loyalty := u.Loyalty
		if u.IsPlayer() || (u.ID == s.root.ID && u.Lord == 0) {
			loyalty = 100
		}
		sum += u.Unit.Count * loyalty
		n += u.Unit.Count
	}
	if n == 0 {
		return 0
	}
	return float64(sum) / float64(n)
}
