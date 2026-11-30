package engine

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/playbymail/tnyh/internal/model"
	"github.com/playbymail/tnyh/internal/orders"
)

const maxZeroDayPasses = 1000

// TurnResult contains generated player reports, engine log, and post-turn state.
type TurnResult struct {
	PlayerReports map[model.EntityID]string
	EngineLog     string
	State         *model.State
}

// Runner executes a single 28-day Lune turn deterministically in memory.
type Runner struct {
	state        *model.State
	rng          *rand.Rand
	reports      *ReportBook
	clock        int
	pendingNames map[model.EntityID][]string
	throttle     map[throttleKey]bool // unit pairs that fought in a place this Lune
	spotted      map[spotKey]bool     // weekly spotting results by (observer root, target root, week)
}

// RunTurn ingests new characters and player orders, simulates days 0..28,
// generates reports, and advances the calendar in state.Meta (§9.1).
func RunTurn(state *model.State, newChars []orders.CharacterDesign, orderFiles []*model.ParsedOrderFile) (*TurnResult, error) {
	if state == nil {
		return nil, fmt.Errorf("state is nil")
	}

	rng := rand.New(rand.NewPCG(uint64(state.Meta.RNGSeed), uint64(state.Meta.Turn+1)))
	r := &Runner{
		state:        state,
		rng:          rng,
		reports:      NewReportBook(),
		clock:        0,
		pendingNames: make(map[model.EntityID][]string),
		throttle:     make(map[throttleKey]bool),
		spotted:      make(map[spotKey]bool),
	}

	r.reports.LogEngine("=== Turn %d (Year %d, Lune %d) START ===", state.Meta.Turn, state.Meta.Year, state.Meta.Lune)

	// Phase 0a: Load new player characters.
	if err := r.ingestCharacters(newChars); err != nil {
		return nil, err
	}

	// Phase 0b: Ingest player order files.
	r.ingestOrders(orderFiles)

	// Day 0: Run 0-day orders, then start initial timed orders.
	r.runQuiescentScheduling()

	// Discrete-event loop across Days 1..28 (§9.1).
	for r.clock < model.DaysPerLune {
		nextDay := r.nextEventDay()
		advance := nextDay - r.clock
		r.advanceActiveTimers(advance)
		r.clock = nextDay

		// Step 1: Complete timed orders finishing on day clock (ascending EntityID).
		r.completeReadyTimedOrders()

		// Step 2: Weekly hooks (days 7, 14, 21, 28).
		if r.clock%model.DaysPerWeek == 0 {
			r.runWeeklyStubs()
		}

		// Step 3 & 4: Run 0-day orders and start next timed orders if still before Day 28.
		if r.clock < model.DaysPerLune {
			r.runQuiescentScheduling()
		}
	}

	// Day 28 End-of-Lune pipeline (§9.1).
	r.runEndOfLunePhase1Stub()
	r.runEndOfLunePhase2()
	r.runEndOfLunePhase3Stub()
	r.releaseDeadLordSubordinates()
	r.runEndOfLuneObservations()

	r.reports.LogEngine("=== Turn %d (Year %d, Lune %d) COMPLETE ===", state.Meta.Turn, state.Meta.Year, state.Meta.Lune)

	// Build reports before advancing calendar so headers show the turn just processed.
	playerReports := r.reports.BuildPlayerReports(r.state)
	engineLog := r.reports.EngineLog()

	r.state.Meta = r.state.Meta.AdvanceCalendar()

	return &TurnResult{
		PlayerReports: playerReports,
		EngineLog:     engineLog,
		State:         r.state,
	}, nil
}

func (r *Runner) ingestCharacters(designs []orders.CharacterDesign) error {
	for _, d := range designs {
		ent, err := orders.ApplyCharacterDesign(r.state, d, r.rng)
		if err != nil {
			return fmt.Errorf("ingest character %q: %w", d.Name, err)
		}
		r.reports.LogEngine("Loaded new character %s [%d] at place %d (silver=%d)", ent.Name, ent.ID, ent.Location, ent.Silver())
		r.reports.LogEntity(ent.ID, "Setup: Created character %s [%d] with %d silver", ent.Name, ent.ID, ent.Silver())
		r.observePlace(ent, true)
	}
	return nil
}

func (r *Runner) ingestOrders(files []*model.ParsedOrderFile) {
	for _, pf := range files {
		if pf == nil {
			continue
		}
		for _, w := range pf.Warnings {
			r.reports.LogEngine("Order warning (p%d.txt): %s", pf.PlayerID, w)
			r.reports.LogEntity(pf.PlayerID, "Order parser warning: %s", w)
		}
		for _, block := range pf.Blocks {
			ent, ok := r.state.Entities[block.EntityID]
			if !ok {
				r.reports.LogEngine("Order rejected (p%d.txt): entity %d does not exist", pf.PlayerID, block.EntityID)
				r.reports.LogEntity(pf.PlayerID, "Order rejected: entity %d does not exist", block.EntityID)
				continue
			}
			if r.state.UltimateLord(ent.ID) != pf.PlayerID {
				r.reports.LogEngine("Order rejected (p%d.txt): player %d does not control entity %d (%s)", pf.PlayerID, pf.PlayerID, ent.ID, ent.Name)
				r.reports.LogEntity(pf.PlayerID, "Order rejected: you do not control %s [%d]", ent.Name, ent.ID)
				continue
			}
			if block.Cancel {
				ent.PendingOrders = nil
				ent.ActiveOrder = nil
				r.reports.LogEntity(ent.ID, "Day 0: Canceled prior pending orders")
			}
			ent.PendingOrders = append(ent.PendingOrders, block.Orders...)
			r.reports.LogEngine("Queued %d order(s) for %s [%d] (from p%d.txt)", len(block.Orders), ent.Name, ent.ID, pf.PlayerID)
		}
		for _, na := range pf.Names {
			creator, ok := r.state.Entities[na.CreatorID]
			if !ok {
				r.reports.LogEngine("Name rejected (p%d.txt): creator entity %d does not exist", pf.PlayerID, na.CreatorID)
				r.reports.LogEntity(pf.PlayerID, "Name rejected: entity %d does not exist", na.CreatorID)
				continue
			}
			if r.state.UltimateLord(creator.ID) != pf.PlayerID {
				r.reports.LogEngine("Name rejected (p%d.txt): player %d does not control entity %d (%s)", pf.PlayerID, pf.PlayerID, creator.ID, creator.Name)
				r.reports.LogEntity(pf.PlayerID, "Name rejected: you do not control %s [%d]", creator.Name, creator.ID)
				continue
			}
			trimmed := strings.TrimSpace(na.Name)
			if trimmed == "" {
				r.reports.LogEngine("Name rejected (p%d.txt): empty name for entity %d", pf.PlayerID, creator.ID)
				continue
			}
			r.pendingNames[creator.ID] = append(r.pendingNames[creator.ID], trimmed)
			r.reports.LogEngine("Queued formed-unit name %q for %s [%d] (from p%d.txt)", trimmed, creator.Name, creator.ID, pf.PlayerID)
		}
	}
}

// runQuiescentScheduling alternates 0-day round-robin execution and starting timed orders
// until no idle entity can run a 0-day order or start a new timed order (handling immediate start failures).
func (r *Runner) runQuiescentScheduling() {
	for pass := 0; pass < maxZeroDayPasses; pass++ {
		ranZero := r.runZeroDayRoundRobin()
		startedOrFailed := r.startIdleTimedOrders()
		if !ranZero && !startedOrFailed {
			return
		}
	}
	r.reports.LogEngine("Day %d: WARNING: zero-day scheduling hit pass limit (%d)", r.clock, maxZeroDayPasses)
}

func (r *Runner) runZeroDayRoundRobin() bool {
	anyRan := false
	for pass := 0; pass < maxZeroDayPasses; pass++ {
		passRan := false
		for _, id := range r.state.SortedEntityIDs() {
			e := r.state.Entities[id]
			if e == nil || e.IsDead() || e.ActiveOrder != nil || len(e.PendingOrders) == 0 {
				continue
			}
			head := e.PendingOrders[0]
			if !model.IsZeroDayCommand(head.Command) {
				continue
			}
			e.PendingOrders = e.PendingOrders[1:]
			r.execZeroDay(e, head)
			passRan = true
			anyRan = true
		}
		if !passRan {
			break
		}
	}
	return anyRan
}

func (r *Runner) startIdleTimedOrders() bool {
	progressed := false
	for _, id := range r.state.SortedEntityIDs() {
		e := r.state.Entities[id]
		if e == nil || e.IsDead() || e.ActiveOrder != nil || len(e.PendingOrders) == 0 {
			continue
		}
		head := e.PendingOrders[0]
		if model.IsZeroDayCommand(head.Command) {
			continue
		}
		e.PendingOrders = e.PendingOrders[1:]
		dur, ok := r.startTimed(e, head)
		progressed = true
		if ok && dur > 0 {
			e.ActiveOrder = &model.ActiveOrder{
				Order:         head,
				RemainingDays: dur,
				TotalDays:     dur,
				StartedTurn:   r.state.Meta.Turn,
				StartedDay:    r.clock,
			}
		}
	}
	return progressed
}

func (r *Runner) nextEventDay() int {
	nextWeek := ((r.clock / model.DaysPerWeek) + 1) * model.DaysPerWeek
	if nextWeek > model.DaysPerLune {
		nextWeek = model.DaysPerLune
	}
	best := nextWeek
	for _, id := range r.state.SortedEntityIDs() {
		e := r.state.Entities[id]
		if e == nil || e.IsDead() || e.ActiveOrder == nil {
			continue
		}
		finishDay := r.clock + e.ActiveOrder.RemainingDays
		if finishDay < best {
			best = finishDay
		}
	}
	if best <= r.clock {
		return min(r.clock+1, model.DaysPerLune)
	}
	return best
}

func (r *Runner) advanceActiveTimers(days int) {
	if days <= 0 {
		return
	}
	for _, id := range r.state.SortedEntityIDs() {
		e := r.state.Entities[id]
		if e == nil || e.IsDead() || e.ActiveOrder == nil {
			continue
		}
		e.ActiveOrder.RemainingDays -= days
	}
}

func (r *Runner) completeReadyTimedOrders() {
	persuades := make(map[persuadeKey]*persuadeAccum)
	for _, id := range r.state.SortedEntityIDs() {
		e := r.state.Entities[id]
		if e == nil || e.IsDead() || e.ActiveOrder == nil {
			continue
		}
		if e.ActiveOrder.RemainingDays > 0 {
			continue
		}
		ao := e.ActiveOrder
		e.ActiveOrder = nil
		r.completeTimed(e, ao.Order, persuades)
	}
	r.flushPersuadeBatch(persuades)
}

func (r *Runner) execZeroDay(e *model.Entity, order model.Order) {
	switch order.Command {
	case model.CmdDrop:
		r.execDrop(e, order)
	case model.CmdJoin:
		r.execJoin(e, order)
	case model.CmdSwear:
		r.execSwear(e, order)
	case model.CmdPay:
		r.execPay(e, order)
	case model.CmdDeclare:
		r.execDeclare(e, order)
	case model.CmdForm:
		r.execForm(e, order)
	case model.CmdGarrison:
		r.execGarrison(e, order)
	default:
		r.execZeroDayStub(e, order)
	}
}

func (r *Runner) startTimed(e *model.Entity, order model.Order) (int, bool) {
	// Things cannot execute timed orders (§2.1).
	if e.Kind == model.KindThing {
		r.reports.LogEntity(e.ID, "Day %d: %s failed: Things cannot execute timed orders", r.clock, order.DisplayVerb())
		return 0, false
	}

	switch order.Command {
	case model.CmdHold:
		return r.startHold(e)
	case model.CmdMove, model.CmdAttack:
		return r.startMoveOrAttack(e, order)
	case model.CmdTake:
		return r.startTake(e, order)
	case model.CmdStudy:
		return r.startStudy(e, order)
	case model.CmdWork:
		return r.startWork(e, order)
	case model.CmdExplore:
		return r.startExplore(e)
	case model.CmdPersuade:
		return r.startPersuade(e, order)
	case model.CmdRecruit:
		return r.startRecruit(e, order)
	case model.CmdPillage:
		return r.startTaxOrPillage(e, order)
	case model.CmdTerrorize:
		return r.startTerrorize(e, order)
	case model.CmdWait:
		return r.startWait(e, order)
	case model.CmdArmor:
		return r.startArmor(e, order)
	default:
		return r.startTimedStub(e, order)
	}
}

func (r *Runner) completeTimed(e *model.Entity, order model.Order, persuades map[persuadeKey]*persuadeAccum) {
	switch order.Command {
	case model.CmdHold:
		r.completeHold(e)
	case model.CmdMove, model.CmdAttack:
		r.completeMoveOrAttack(e, order)
	case model.CmdTake:
		r.completeTake(e, order)
	case model.CmdStudy:
		r.completeStudy(e, order)
	case model.CmdWork:
		r.completeWork(e, order)
	case model.CmdExplore:
		r.completeExplore(e)
	case model.CmdPersuade:
		r.completePersuade(e, order, persuades)
	case model.CmdRecruit:
		r.completeRecruit(e, order)
	case model.CmdPillage:
		r.completeTaxOrPillage(e, order)
	case model.CmdTerrorize:
		r.completeTerrorize(e, order)
	case model.CmdWait:
		r.completeWait(e, order)
	case model.CmdArmor:
		r.completeArmor(e, order)
	default:
		r.completeTimedStub(e, order)
	}
}

func (r *Runner) runEndOfLuneObservations() {
	for _, playerID := range r.state.Players() {
		for _, id := range r.state.ControlSubtree(playerID) {
			ent := r.state.Entities[id]
			if ent == nil || ent.Kind == model.KindPlace || ent.Kind == model.KindThing || ent.IsDead() {
				continue
			}
			firstVisit := ent.MarkVisited(ent.Location)
			r.observePlace(ent, firstVisit)
		}
	}
}
