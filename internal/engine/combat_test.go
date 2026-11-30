package engine_test

import (
	"strings"
	"testing"

	"github.com/playbymail/tnyh/internal/engine"
	"github.com/playbymail/tnyh/internal/model"
	"github.com/playbymail/tnyh/internal/orders"
	"github.com/playbymail/tnyh/internal/store"
)

// Scenarios derive armor and morale values from engine.CombatTuning so playtest retuning
// keeps these contract tests valid.

func runOrders(t *testing.T, s *model.State, playerID model.EntityID, text string) *engine.TurnResult {
	t.Helper()
	pf, err := orders.ParseOrderFile(playerID, text)
	if err != nil {
		t.Fatal(err)
	}
	res, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ValidateState(s); err != nil {
		t.Fatalf("ValidateState after turn: %v", err)
	}
	return res
}

// strongAttacker places player 101 with an immune 200-figure Melee army in Plains (2).
func strongAttacker(s *model.State) {
	immune := engine.CombatTuning.ArmorImmune
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Warlord", Kind: model.KindUnit, Location: 2, DefaultAttitude: model.AttitudeNeutral,
		Unit: &model.UnitData{Count: 1, Armor: immune, Silver: 5000, Morale: 75, IsPlayer: true,
			Skills: map[model.SkillID]int{model.SkillMelee: 5}},
	}
	s.Entities[102] = &model.Entity{
		ID: 102, Name: "Host", Kind: model.KindUnit, Location: 2, Lord: 101, Loyalty: 60, StackParent: 101,
		Unit: &model.UnitData{Count: 200, Armor: immune, Silver: 1000000, Morale: 75,
			Skills: map[model.SkillID]int{model.SkillMelee: 5}},
	}
}

func TestCombatVictoryKillsSplicesStacksAndEnters(t *testing.T) {
	build := func() *model.State {
		s := makeTestWorld()
		strongAttacker(s)
		// Defender stack in Hills (3): player 201 > 202 (carries Thing 203, and immune 204 beneath it).
		s.Entities[201] = &model.Entity{
			ID: 201, Name: "Rival", Kind: model.KindUnit, Location: 3, DefaultAttitude: model.AttitudeHostile,
			Unit: &model.UnitData{Count: 1, Armor: 1, Morale: 75, IsPlayer: true},
		}
		s.Entities[202] = &model.Entity{
			ID: 202, Name: "Militia", Kind: model.KindUnit, Location: 3, Lord: 201, Loyalty: 60, StackParent: 201,
			Unit: &model.UnitData{Count: 3, Armor: 1, Silver: 40, Morale: 75},
		}
		s.Entities[203] = &model.Entity{
			ID: 203, Name: "Chest", Kind: model.KindThing, Location: 3, StackParent: 202,
			Thing: &model.ThingData{Portable: true},
		}
		// Neutral toward everyone, so once loose it does not trigger a second battle.
		s.Entities[204] = &model.Entity{
			ID: 204, Name: "Champion", Kind: model.KindUnit, Location: 3, Lord: 201, Loyalty: 60, StackParent: 202,
			DefaultAttitude: model.AttitudeNeutral,
			Unit:            &model.UnitData{Count: 1, Armor: engine.CombatTuning.ArmorImmune, Silver: 100, Morale: 75},
		}
		return s
	}

	s := build()
	res := runOrders(t, s, 101, "Entity 101, Warlord\nOrders: 1\nmove 3\n")

	for _, id := range []model.EntityID{101, 102} {
		if s.Entities[id].Location != 3 {
			t.Errorf("attacker %d location = %d, want 3 (entered)", id, s.Entities[id].Location)
		}
		if s.Entities[id].Unit.Count != map[model.EntityID]int{101: 1, 102: 200}[id] {
			t.Errorf("immune attacker %d lost figures: count %d", id, s.Entities[id].Unit.Count)
		}
	}
	// Player characters can die in army combat.
	for _, id := range []model.EntityID{201, 202} {
		u := s.Entities[id].Unit
		if !u.Dead || u.Count != 0 {
			t.Errorf("defender %d: dead=%v count=%d, want killed", id, u.Dead, u.Count)
		}
	}
	// Killed units release their stack: Things drop loose, units move up (to 0 once both parents die).
	if s.Entities[203].StackParent != 0 || s.Entities[203].Location != 3 {
		t.Errorf("chest: parent=%d loc=%d, want loose in 3", s.Entities[203].StackParent, s.Entities[203].Location)
	}
	champ := s.Entities[204]
	if champ.IsDead() || champ.Unit.Count != 1 || champ.StackParent != 0 {
		t.Errorf("immune champion: dead=%v count=%d parent=%d, want alive, unstacked", champ.IsDead(), champ.Unit.Count, champ.StackParent)
	}
	if !strings.Contains(res.PlayerReports[101], "Battle outcome at Hills [3]: entered") {
		t.Errorf("attacker report missing entered outcome:\n%s", res.PlayerReports[101])
	}
	if !strings.Contains(res.PlayerReports[201], "Killed in battle at Hills [3]") {
		t.Errorf("defender report missing death line:\n%s", res.PlayerReports[201])
	}

	// Determinism: an identical world produces identical reports and engine log.
	s2 := build()
	res2 := runOrders(t, s2, 101, "Entity 101, Warlord\nOrders: 1\nmove 3\n")
	if res.EngineLog != res2.EngineLog || res.PlayerReports[101] != res2.PlayerReports[101] {
		t.Error("combat is not deterministic across identical runs")
	}
}

func TestCombatWallsMakeDefendersImmuneAndBlockEntry(t *testing.T) {
	walls := 3 // makeTestWorld Capital (1)
	armor := engine.CombatTuning.ArmorImmune - walls

	defender := func(loc model.EntityID) *model.Entity {
		return &model.Entity{
			ID: 201, Name: "Guard", Kind: model.KindUnit, Location: loc, DefaultAttitude: model.AttitudeHostile,
			Unit: &model.UnitData{Count: 20, Armor: armor, Silver: 1000, Morale: 75, IsPlayer: true,
				Skills: map[model.SkillID]int{model.SkillMelee: 1}},
		}
	}

	// Behind walls: armor + walls reaches immunity, so no defender dies and entry fails.
	s := makeTestWorld()
	strongAttacker(s)
	s.Entities[201] = defender(1)
	runOrders(t, s, 101, "Entity 101, Warlord\nOrders: 1\nmove 9\n")
	if got := s.Entities[201].Unit.Count; got != 20 {
		t.Errorf("walled defender count = %d, want 20 (immune)", got)
	}
	if s.Entities[101].Location != 2 {
		t.Errorf("attacker entered walled city; location = %d, want 2", s.Entities[101].Location)
	}

	// Control: the same defender without walls takes losses and the attacker enters.
	s = makeTestWorld()
	strongAttacker(s)
	s.Entities[201] = defender(3)
	runOrders(t, s, 101, "Entity 101, Warlord\nOrders: 1\nmove 3\n")
	if got := s.Entities[201].Unit.Count; got >= 20 {
		t.Errorf("unwalled defender count = %d, want losses", got)
	}
	if s.Entities[101].Location != 3 {
		t.Errorf("attacker blocked by unwalled defender; location = %d, want 3", s.Entities[101].Location)
	}
}

func TestCombatThrottleAllowsSecondMoveWithoutBattle(t *testing.T) {
	s := makeTestWorld()
	// Immune heavy cavalry on both sides (14-day moves): the first battle blocks entry (neither loses figures).
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Scout", Kind: model.KindUnit, Location: 2, DefaultAttitude: model.AttitudeNeutral,
		Unit: &model.UnitData{Count: 1, Armor: engine.CombatTuning.ArmorImmune, Silver: 1000, Morale: 75, IsPlayer: true,
			Skills: map[model.SkillID]int{model.SkillCavalry: 1}},
	}
	s.Entities[201] = &model.Entity{
		ID: 201, Name: "Picket", Kind: model.KindUnit, Location: 3, DefaultAttitude: model.AttitudeHostile,
		Unit: &model.UnitData{Count: 1, Armor: engine.CombatTuning.ArmorImmune, Silver: 1000, Morale: 75, IsPlayer: true,
			Skills: map[model.SkillID]int{model.SkillCavalry: 1}},
	}
	res := runOrders(t, s, 101, "Entity 101, Scout\nOrders: 2\nmove 3\nmove 3\n")

	rep := res.PlayerReports[101]
	if n := strings.Count(rep, "Battle at Hills"); n != 1 {
		t.Errorf("battles = %d, want 1 (second move throttled):\n%s", n, rep)
	}
	if !strings.Contains(rep, "entry blocked") || s.Entities[101].Location != 3 {
		t.Errorf("want first move blocked and second move entered; location = %d:\n%s", s.Entities[101].Location, rep)
	}
}

func TestCombatRoutLeadershipAndMoraleRecovery(t *testing.T) {
	tuning := engine.CombatTuning
	lowMorale := tuning.RoutMorale - 1
	run := func(leadership int) *model.State {
		s := makeTestWorld()
		strongAttacker(s)
		for _, id := range []model.EntityID{101, 102} {
			s.Entities[id].Unit.Morale = lowMorale
		}
		s.Entities[101].Unit.Skills[model.SkillMilitaryLeadership] = leadership
		s.Entities[201] = &model.Entity{
			ID: 201, Name: "Rival", Kind: model.KindUnit, Location: 3, DefaultAttitude: model.AttitudeHostile,
			Unit: &model.UnitData{Count: 50, Armor: 1, Silver: 5000, Morale: 75, IsPlayer: true},
		}
		runOrders(t, s, 101, "Entity 101, Warlord\nOrders: 1\nmove 3\n")
		return s
	}

	// Without leadership the stronger, immune attacker still routs on morale and is blocked.
	s := run(0)
	if s.Entities[101].Location != 2 {
		t.Errorf("low-morale attacker entered; location = %d, want 2 (routed)", s.Entities[101].Location)
	}
	wantRouted := min(model.DefaultMorale, max(0, lowMorale-tuning.RoutMoralePenalty)+tuning.MoraleRecovery)
	if got := s.Entities[102].Unit.Morale; got != wantRouted {
		t.Errorf("routed morale after recovery = %d, want %d", got, wantRouted)
	}

	// Enough Military Leadership lowers the rout threshold below the army's morale: it holds and enters.
	level := 1
	for tuning.RoutMorale-tuning.RoutMoralePerLevel*level >= lowMorale {
		level++
	}
	s = run(level)
	if s.Entities[101].Location != 3 {
		t.Errorf("led attacker blocked; location = %d, want 3", s.Entities[101].Location)
	}
	wantLed := min(model.DefaultMorale, lowMorale+tuning.MoraleRecovery+tuning.MoraleRecoveryPerLevel*level)
	if got := s.Entities[102].Unit.Morale; got != wantLed {
		t.Errorf("led morale after recovery = %d, want %d", got, wantLed)
	}
}
