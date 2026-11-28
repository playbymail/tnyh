package engine

import (
	"fmt"
	"strings"

	"github.com/playbymail/tnyh/internal/model"
)

// FormHumanCost returns the silver cost to FORM a 1-member Human unit with armor 1..9 (§9.6).
// Linear from 500 silver at Armor 1 to 600 silver at Armor 9.
func FormHumanCost(armor int) int {
	if armor < 1 {
		armor = 1
	}
	if armor > 9 {
		armor = 9
	}
	return 500 + ((armor-1)*100)/8
}

// RecruitCostPerMember returns the required bonus silver per recruit matching unit e's armor and skills (§9.6).
func RecruitCostPerMember(e *model.Entity, ownedPlace bool) int {
	if e == nil || e.Unit == nil {
		return 1
	}
	req := 5 + e.Unit.Armor
	for skillID, level := range e.Unit.Skills {
		if level <= 0 {
			continue
		}
		if skillID.IsMagic() {
			req += 100 * level * level
		} else {
			req += 15 * level * level
		}
	}
	if ownedPlace {
		req = max(1, (req*4)/5)
	}
	return max(1, req)
}

// execPay handles 0-day PAY Entity Money [MoneyLeft] (§2.2, §5, §9.6).
func (r *Runner) execPay(e *model.Entity, order model.Order) {
	if e.Kind == model.KindThing || e.Kind == model.KindPlace {
		r.reports.LogEntity(e.ID, "Day %d: PAY failed: %s cannot pay silver", r.clock, e.Kind)
		return
	}

	targetID := model.EntityID(order.Params[0])
	moneyReq := order.Params[1]
	moneyLeft := order.Params[2]

	if moneyReq < 0 || moneyLeft < 0 {
		r.reports.LogEntity(e.ID, "Day %d: PAY %d failed: negative silver parameter", r.clock, targetID)
		return
	}

	target, ok := r.state.Entities[targetID]
	if !ok || target.IsDead() || target.Kind == model.KindPlace {
		r.reports.LogEntity(e.ID, "Day %d: PAY %d failed: invalid recipient", r.clock, targetID)
		return
	}
	if target.ID == e.ID {
		r.reports.LogEntity(e.ID, "Day %d: PAY %d failed: cannot pay self", r.clock, targetID)
		return
	}
	if target.Location != e.Location {
		r.reports.LogEntity(e.ID, "Day %d: PAY %d failed: recipient is not in your location", r.clock, targetID)
		return
	}

	// §2.2: Mercenaries will only PAY other mercenaries from the same force.
	if e.Unit != nil && e.Unit.IsMercenary {
		sameForce := target.Unit != nil && target.Unit.IsMercenary &&
			r.state.UltimateLord(e.ID) != 0 &&
			r.state.UltimateLord(e.ID) == r.state.UltimateLord(target.ID)
		if !sameForce {
			r.reports.LogEntity(e.ID, "Day %d: PAY %d failed: mercenaries may only pay other mercenaries from the same force", r.clock, targetID)
			return
		}
	}

	avail := e.Silver()
	desired := moneyReq
	if moneyReq == 0 {
		desired = avail
	}
	if moneyReq > 0 && moneyLeft == 0 && avail < moneyReq {
		r.reports.LogEntity(e.ID, "Day %d: PAY %d failed: insufficient silver (have %d, need %d)", r.clock, targetID, avail, moneyReq)
		return
	}

	maxPayable := max(0, avail-moneyLeft)
	actual := min(desired, maxPayable)
	if actual <= 0 {
		r.reports.LogEntity(e.ID, "Day %d: PAY %s [%d]: transferred 0 silver (retained %d, minimum %d)",
			r.clock, target.Name, target.ID, avail, moneyLeft)
		return
	}

	e.AddSilver(-actual)
	target.AddSilver(actual)

	if actual < desired && moneyLeft > 0 {
		r.reports.LogEntity(e.ID, "Day %d: Paid %d silver to %s [%d] (reduced from %d to keep %d silver)",
			r.clock, actual, target.Name, target.ID, desired, e.Silver())
	} else {
		r.reports.LogEntity(e.ID, "Day %d: Paid %d silver to %s [%d] (remaining %d silver)",
			r.clock, actual, target.Name, target.ID, e.Silver())
	}
	r.reports.LogEntity(target.ID, "Day %d: Received %d silver from %s [%d] (now %d silver)",
		r.clock, actual, e.Name, e.ID, target.Silver())
}

// execForm handles 0-day FORM Armor [Species] [Silver] [NumOrders] and Names: assignment (§5, §9.6).
func (r *Runner) execForm(e *model.Entity, order model.Order) {
	armor := order.Params[0]
	species := model.SpeciesID(order.Params[1])
	grantSilver := order.Params[2]
	numOrders := order.Params[3]

	failWithDiscard := func(reason string) {
		discarded := discardDelegatedOrders(e, numOrders)
		if discarded > 0 {
			r.reports.LogEntity(e.ID, "Day %d: FORM failed: %s (discarded %d delegated order(s))", r.clock, reason, discarded)
		} else {
			r.reports.LogEntity(e.ID, "Day %d: FORM failed: %s", r.clock, reason)
		}
	}

	if e.Kind == model.KindThing || e.Kind == model.KindPlace {
		failWithDiscard(fmt.Sprintf("%s cannot form units", e.Kind))
		return
	}
	if armor < 1 || armor > 9 {
		failWithDiscard(fmt.Sprintf("invalid armor %d (must be 1..9)", armor))
		return
	}
	if species != model.SpeciesHuman {
		failWithDiscard(fmt.Sprintf("species %s [%d] cannot be formed", species, int(species)))
		return
	}
	if grantSilver < 0 || numOrders < 0 {
		failWithDiscard("negative silver or order count parameter")
		return
	}
	if len(r.state.Subordinates(e.ID)) >= model.MaxSubordinates {
		failWithDiscard(fmt.Sprintf("already have maximum %d direct subordinates", model.MaxSubordinates))
		return
	}

	cost := FormHumanCost(armor)
	if e.Silver() < cost {
		failWithDiscard(fmt.Sprintf("insufficient silver for formation cost (have %d, need %d)", e.Silver(), cost))
		return
	}

	e.AddSilver(-cost)
	actualGrant := min(grantSilver, max(0, e.Silver()))
	if actualGrant > 0 {
		e.AddSilver(-actualGrant)
	}

	newID := r.allocateEntityID()
	name := r.resolveFormedUnitName(e.ID, newID)

	var delegated []model.Order
	if numOrders > 0 {
		take := min(numOrders, len(e.PendingOrders))
		if take > 0 {
			delegated = make([]model.Order, take)
			copy(delegated, e.PendingOrders[:take])
			e.PendingOrders = e.PendingOrders[take:]
		}
		if take < numOrders {
			r.reports.LogEntity(e.ID, "Day %d: FORM note: requested %d delegated order(s), only %d available", r.clock, numOrders, take)
		}
	}

	newUnit := &model.Entity{
		ID:              newID,
		Name:            name,
		Kind:            model.KindUnit,
		Location:        e.Location,
		Lord:            e.ID,
		Loyalty:         model.DefaultNPCLoyalty,
		DefaultAttitude: model.AttitudeNeutral,
		StackParent:     e.ID,
		PendingOrders:   delegated,
		VisitedPlaces:   map[model.EntityID]bool{e.Location: true},
		Unit: &model.UnitData{
			Species: species,
			Count:   1,
			Armor:   armor,
			Silver:  actualGrant,
			Morale:  model.DefaultMorale,
		},
	}
	r.state.Entities[newID] = newUnit

	if actualGrant < grantSilver {
		r.reports.LogEntity(e.ID, "Day %d: Formed %s [%d] (1 %s, armor %d, cost %d silver, granted %d/%d silver, %d delegated order(s))",
			r.clock, newUnit.Name, newUnit.ID, species, armor, cost, actualGrant, grantSilver, len(delegated))
	} else {
		r.reports.LogEntity(e.ID, "Day %d: Formed %s [%d] (1 %s, armor %d, cost %d silver, granted %d silver, %d delegated order(s))",
			r.clock, newUnit.Name, newUnit.ID, species, armor, cost, actualGrant, len(delegated))
	}
	r.reports.LogEntity(newUnit.ID, "Day %d: Formed under %s [%d] with %d silver", r.clock, e.Name, e.ID, actualGrant)
	r.reports.LogEngine("Day %d: %s [%d] formed %s [%d] at place %d (armor=%d, cost=%d, grant=%d, delegated=%d)",
		r.clock, e.Name, e.ID, newUnit.Name, newUnit.ID, e.Location, armor, cost, actualGrant, len(delegated))
}

func discardDelegatedOrders(e *model.Entity, numOrders int) int {
	if numOrders <= 0 || len(e.PendingOrders) == 0 {
		return 0
	}
	drop := min(numOrders, len(e.PendingOrders))
	e.PendingOrders = e.PendingOrders[drop:]
	return drop
}

func (r *Runner) allocateEntityID() model.EntityID {
	id := r.state.Meta.NextEntityID
	if id <= 0 {
		id = 1
	}
	for r.state.Entities[id] != nil {
		id++
	}
	r.state.Meta.NextEntityID = id + 1
	return id
}

func (r *Runner) resolveFormedUnitName(creatorID, newID model.EntityID) string {
	if queue := r.pendingNames[creatorID]; len(queue) > 0 {
		candidate := strings.TrimSpace(queue[0])
		r.pendingNames[creatorID] = queue[1:]
		if candidate != "" && !r.entityNameExists(candidate) {
			return candidate
		}
		if candidate != "" {
			r.reports.LogEntity(creatorID, "Day %d: FORM name %q already in use; assigned default name", r.clock, candidate)
		}
	}

	base := fmt.Sprintf("Unit %d", newID)
	if !r.entityNameExists(base) {
		return base
	}
	for suffix := 2; ; suffix++ {
		alt := fmt.Sprintf("Unit %d-%d", newID, suffix)
		if !r.entityNameExists(alt) {
			return alt
		}
	}
}

func (r *Runner) entityNameExists(name string) bool {
	for _, existing := range r.state.Entities {
		if existing != nil && strings.EqualFold(existing.Name, name) {
			return true
		}
	}
	return false
}

// startRecruit validates and begins 14-day RECRUIT NumberSought PayOffered (§2.1, §5, §9.6).
func (r *Runner) startRecruit(e *model.Entity, order model.Order) (int, bool) {
	if e.Kind != model.KindUnit || e.Unit == nil {
		r.reports.LogEntity(e.ID, "Day %d: RECRUIT failed: %s cannot recruit", r.clock, e.Kind)
		return 0, false
	}
	if e.IsPlayer() {
		r.reports.LogEntity(e.ID, "Day %d: RECRUIT failed: player characters cannot recruit additional members", r.clock)
		return 0, false
	}
	if e.Unit.IsIllusion {
		r.reports.LogEntity(e.ID, "Day %d: RECRUIT failed: illusions cannot recruit", r.clock)
		return 0, false
	}
	if e.Unit.Species != model.SpeciesHuman {
		r.reports.LogEntity(e.ID, "Day %d: RECRUIT failed: %s units cannot recruit", r.clock, e.Unit.Species)
		return 0, false
	}

	sought := order.Params[0]
	payOffered := order.Params[1]
	if sought < 1 {
		r.reports.LogEntity(e.ID, "Day %d: RECRUIT failed: number sought (%d) must be >= 1", r.clock, sought)
		return 0, false
	}
	if payOffered < 0 {
		r.reports.LogEntity(e.ID, "Day %d: RECRUIT failed: pay offered (%d) cannot be negative", r.clock, payOffered)
		return 0, false
	}

	place, ok := r.state.Entities[e.Location]
	if !ok || place.Kind != model.KindPlace || place.Place == nil {
		r.reports.LogEntity(e.ID, "Day %d: RECRUIT failed: invalid current location %d", r.clock, e.Location)
		return 0, false
	}
	if place.Place.Terrain == model.TerrainOcean || place.Place.Population <= 0 {
		r.reports.LogEntity(e.ID, "Day %d: RECRUIT failed: %s [%d] has no recruitable population", r.clock, place.Name, place.ID)
		return 0, false
	}

	dur := 2 * model.DaysPerWeek
	r.reports.LogEntity(e.ID, "Day %d: Began RECRUIT seeking up to %d recruits in %s [%d] (offering %d silver, %d days)",
		r.clock, sought, place.Name, place.ID, payOffered, dur)
	return dur, true
}

// completeRecruit resolves RECRUIT after 14 days (§9.6).
func (r *Runner) completeRecruit(e *model.Entity, order model.Order) {
	if e.Kind != model.KindUnit || e.Unit == nil || e.IsPlayer() || e.Unit.IsIllusion || e.Unit.Species != model.SpeciesHuman {
		r.reports.LogEntity(e.ID, "Day %d: RECRUIT aborted: unit is no longer eligible to recruit", r.clock)
		return
	}

	place, ok := r.state.Entities[e.Location]
	if !ok || place.Kind != model.KindPlace || place.Place == nil || place.Place.Terrain == model.TerrainOcean || place.Place.Population <= 0 {
		r.reports.LogEntity(e.ID, "Day %d: RECRUIT finished: no recruitable population in current location", r.clock)
		return
	}

	sought := order.Params[0]
	payOffered := order.Params[1]
	if sought < 1 || payOffered < 0 {
		return
	}

	actualOffer := min(payOffered, max(0, e.Silver()))
	ownedPlace := r.state.UltimateLord(place.ID) != 0 && r.state.UltimateLord(place.ID) == r.state.UltimateLord(e.ID)
	req := RecruitCostPerMember(e, ownedPlace)
	popCap := min(place.Place.Population, max(1, place.Place.Population/20))
	maxBySilver := actualOffer / req
	recruited := min(sought, min(popCap, maxBySilver))

	spent := 0
	if recruited > 0 {
		if actualOffer/sought >= req {
			spent = (actualOffer * recruited) / sought
		} else {
			spent = min(actualOffer, recruited*req)
		}
		e.Unit.Count += recruited
		e.AddSilver(-spent)
		place.Place.Population = max(0, place.Place.Population-recruited)
	}

	r.reports.LogEntity(e.ID, "Day %d: Recruited %d of %d sought in %s [%d] for %d silver (unit size now %d, remaining silver %d)",
		r.clock, recruited, sought, place.Name, place.ID, spent, e.Unit.Count, e.Silver())
	r.reports.LogEngine("Day %d: %s [%d] recruited %d/%d in %s [%d] (spent=%d, req=%d, count=%d, pop=%d)",
		r.clock, e.Name, e.ID, recruited, sought, place.Name, place.ID, spent, req, e.Unit.Count, place.Place.Population)
}
