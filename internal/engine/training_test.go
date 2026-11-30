package engine_test

import (
	"math"
	"strings"
	"testing"

	"github.com/playbymail/tnyh/internal/engine"
	"github.com/playbymail/tnyh/internal/model"
	"github.com/playbymail/tnyh/internal/orders"
	"github.com/playbymail/tnyh/internal/store"
)

func TestStudyCostAndChanceFormulas(t *testing.T) {
	// L0->L1 non-magic: (20 + rank) * count * days / 28
	if got := engine.StudyCost(model.SkillAdministration, 0, 1, 28); got != 21 {
		t.Errorf("StudyCost(Admin, L0, 1, 28) = %d, want 21", got)
	}
	if got := engine.StudyCost(model.SkillMelee, 0, 1, 28); got != 33 {
		t.Errorf("StudyCost(Melee, L0, 1, 28) = %d, want 33", got)
	}
	if got := engine.StudyCost(model.SkillFishing, 0, 1, 28); got != 45 {
		t.Errorf("StudyCost(Fishing, L0, 1, 28) = %d, want 45", got)
	}
	// Prorated 14d for 10 figures: 33 * 10 * 14 / 28 = 165
	if got := engine.StudyCost(model.SkillMelee, 0, 10, 14); got != 165 {
		t.Errorf("StudyCost(Melee, L0, 10, 14) = %d, want 165", got)
	}

	// L0->L1 magic: 100 * magicRank (per spec/registries.md §7.2)
	magicL1 := map[model.SkillID]int{
		model.SkillMagicResistance: 100,
		model.SkillFireMagic:       200,
		model.SkillScrying:         600,
		model.SkillNecromancy:      700,
		model.SkillGatecraft:       800,
		model.SkillIllusions:       900,
		model.SkillSummoning:       1000,
	}
	for sk, want := range magicL1 {
		if got := engine.StudyCost(sk, 0, 1, 28); got != want {
			t.Errorf("StudyCost(%s, L0, 1, 28) = %d, want %d", sk, got, want)
		}
	}

	// L1+ weekly costs: non-magic (2 + rank/9) * ceil(days/7) * count; magic (5 * magicRank) * ceil(days/7) * count
	if got := engine.StudyCost(model.SkillAdministration, 1, 1, 7); got != 2 {
		t.Errorf("StudyCost(Admin, L1, 1, 7) = %d, want 2", got)
	}
	if got := engine.StudyCost(model.SkillMelee, 2, 5, 10); got != 3*2*5 {
		t.Errorf("StudyCost(Melee, L2, 5, 10) = %d, want %d", got, 3*2*5)
	}
	if got := engine.StudyCost(model.SkillFishing, 3, 1, 28); got != 4*4 {
		t.Errorf("StudyCost(Fishing, L3, 1, 28) = %d, want 16", got)
	}
	if got := engine.StudyCost(model.SkillSummoning, 1, 2, 14); got != 50*2*2 {
		t.Errorf("StudyCost(Summoning, L1, 2, 14) = %d, want 200", got)
	}

	// Success probabilities
	approxEq := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	if got := engine.StudySuccessChance(0, 28); !approxEq(got, 1.0) {
		t.Errorf("StudySuccessChance(0, 28) = %v, want 1.0", got)
	}
	if got := engine.StudySuccessChance(0, 14); !approxEq(got, 0.5) {
		t.Errorf("StudySuccessChance(0, 14) = %v, want 0.5", got)
	}
	if got := engine.StudySuccessChance(9, 28); !approxEq(got, 0.1) {
		t.Errorf("StudySuccessChance(9, 28) = %v, want 0.1", got)
	}
	if got := engine.StudySuccessChance(10, 28); !approxEq(got, 0.0) {
		t.Errorf("StudySuccessChance(10, 28) = %v, want 0.0", got)
	}
	if got := engine.StudySuccessChance(5, 45); !approxEq(got, 0.5*(45.0/28.0)) {
		t.Errorf("StudySuccessChance(5, 45) = %v, want %v", got, 0.5*(45.0/28.0))
	}
}

func TestStudyExecutionMultiTurnAndGuards(t *testing.T) {
	s := makeTestWorld()
	s.Entities[1].Lord = 101 // Give player control of Capital (Place) to test Place guard.
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Scholar", Kind: model.KindUnit, Location: 1,
		Unit: &model.UnitData{
			Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 500, Morale: 75, IsPlayer: true,
			Skills: map[model.SkillID]int{model.SkillOratory: 10},
		},
	}
	s.Entities[102] = &model.Entity{
		ID: 102, Name: "Mirage", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 50,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 1, Silver: 500, Morale: 75, IsIllusion: true},
	}
	s.Entities[103] = &model.Entity{
		ID: 103, Name: "Pauper", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 50,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 1, Silver: 10, Morale: 75},
	}
	s.Entities[104] = &model.Entity{
		ID: 104, Name: "Relic", Kind: model.KindThing, Location: 1, Lord: 101,
		Thing: &model.ThingData{CommodityID: 500, Portable: true, Silver: 100},
	}

	// Scholar tries invalid skill, negative days, max-level Oratory (10), then starts multi-turn STUDY Melee 42 (33*42/28 = 49s).
	// Mirage (illusion), Pauper (insufficient silver -> falls through to EXPLORE), Capital (Place), Relic (Thing) all fail cleanly.
	pf, err := orders.ParseOrderFile(101, `
Entity 101, Scholar
Orders: 4
study 99 28
study 13 -5
study 11 28
study 13 42

Entity 102, Mirage
Orders: 1
study 13 28

Entity 103, Pauper
Orders: 2
study 13 28
explore

Entity 1, Capital
Orders: 1
study 1 28

Entity 104, Relic
Orders: 1
study 1 28
`)
	if err != nil {
		t.Fatal(err)
	}
	res0, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf})
	if err != nil {
		t.Fatal(err)
	}

	// Scholar paid 49s upfront for STUDY 13 42 plus 22s upkeep (Armor 2 + Oratory 10*2) -> 429s left, 14 days remaining.
	if s.Entities[101].Silver() != 429 {
		t.Fatalf("expected Scholar silver=429, got %d", s.Entities[101].Silver())
	}
	if s.Entities[101].ActiveOrder == nil || s.Entities[101].ActiveOrder.RemainingDays != 14 {
		t.Fatalf("expected Scholar STUDY active with 14d remaining, got %+v", s.Entities[101].ActiveOrder)
	}
	rep0 := res0.PlayerReports[101]
	for _, wantSub := range []string{
		"invalid skill ID 99",
		"invalid duration -5 days",
		"already at maximum level 10",
		"illusions cannot study skills",
		"insufficient silver (have 10, need 33)",
		"Day 7: Explored current location",
		"place cannot study skills",
		"Things cannot execute timed orders",
	} {
		if !strings.Contains(rep0, wantSub) {
			t.Errorf("expected %q in turn 0 report:\n%s", wantSub, rep0)
		}
	}
	if err := store.ValidateState(res0.State); err != nil {
		t.Fatalf("turn 0 state invalid: %v", err)
	}

	// Turn 1: Scholar finishes STUDY 13 42 on Day 14 (P = 1.0 -> guaranteed Melee L1).
	res1, err := engine.RunTurn(s, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.Entities[101].SkillLevel(model.SkillMelee) != 1 {
		t.Fatalf("expected Scholar Melee=1 after turn 1, got %d", s.Entities[101].SkillLevel(model.SkillMelee))
	}
	if !strings.Contains(res1.PlayerReports[101], "Day 14: Completed STUDY Melee: advanced from level 0 to 1") {
		t.Fatalf("expected STUDY completion on Day 14:\n%s", res1.PlayerReports[101])
	}
	if err := store.ValidateState(res1.State); err != nil {
		t.Fatalf("turn 1 state invalid: %v", err)
	}
}

func TestStudyCavalryHorsesThingAndUnit(t *testing.T) {
	s := makeTestWorld()
	// 101 (Player, Count 1) with indirect horse stacked under 102 (should NOT count for 101!).
	// 102 (Troopers, Count 3) stacked directly above Horse Thing (103, Count 5) -> consumes 3, leaves 2.
	// 104 (Scouts, Count 2) stacked directly above Horse Thing (105, Count 1, Silver 50) + Horse Unit (106, Count 1, Silver 25),
	// with a Banner Thing (107) stacked beneath 105 -> consumes both 105 & 106, splices 107 up to 104, salvages 75 silver!
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Commander", Kind: model.KindUnit, Location: 1,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 500, Morale: 75, IsPlayer: true},
	}
	s.Entities[102] = &model.Entity{
		ID: 102, Name: "Troopers", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 60, StackParent: 101,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 3, Armor: 3, Silver: 500, Morale: 75},
	}
	s.Entities[103] = &model.Entity{
		ID: 103, Name: "Remount Herd", Kind: model.KindThing, Location: 1, StackParent: 102,
		Thing: &model.ThingData{CommodityID: model.CommodityHorse, Count: 5, TravelDays: 7},
	}
	s.Entities[104] = &model.Entity{
		ID: 104, Name: "Scouts", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 60,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 2, Armor: 2, Silver: 500, Morale: 75},
	}
	s.Entities[105] = &model.Entity{
		ID: 105, Name: "Pack Mare", Kind: model.KindThing, Location: 1, StackParent: 104,
		Thing: &model.ThingData{CommodityID: model.CommodityHorse, Count: 1, TravelDays: 7, Silver: 50},
	}
	s.Entities[106] = &model.Entity{
		ID: 106, Name: "Warhorse", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 50, StackParent: 104,
		Unit: &model.UnitData{Species: model.SpeciesHorse, Count: 1, Armor: 1, Silver: 25, Morale: 75},
	}
	s.Entities[107] = &model.Entity{
		ID: 107, Name: "Banner", Kind: model.KindThing, Location: 1, StackParent: 105,
		Thing: &model.ThingData{CommodityID: 500, Portable: true},
	}

	pf, err := orders.ParseOrderFile(101, `
Entity 101, Commander
Orders: 1
study 3 28

Entity 102, Troopers
Orders: 1
study 3 28

Entity 104, Scouts
Orders: 1
study 3 28
`)
	if err != nil {
		t.Fatal(err)
	}
	res, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf})
	if err != nil {
		t.Fatal(err)
	}

	// 101 failed (horses under 102 are not directly beneath 101) and only paid 2s upkeep -> 498 silver.
	if s.Entities[101].SkillLevel(model.SkillCavalry) != 0 || s.Entities[101].Silver() != 498 {
		t.Fatalf("Commander should fail Cavalry study without direct horses: cav=%d silver=%d",
			s.Entities[101].SkillLevel(model.SkillCavalry), s.Entities[101].Silver())
	}
	// 102 succeeded: Cavalry L0->L1 costs (20+3)*3 = 69s, minus 18s upkeep ((3+3)*3) -> 413s left; Remount Herd drops 5 -> 2.
	if s.Entities[102].SkillLevel(model.SkillCavalry) != 1 || s.Entities[102].Silver() != 413 {
		t.Fatalf("Troopers expected cav=1 silver=413, got cav=%d silver=%d",
			s.Entities[102].SkillLevel(model.SkillCavalry), s.Entities[102].Silver())
	}
	if s.Entities[103].Thing.Count != 2 {
		t.Fatalf("expected Remount Herd count=2, got %d", s.Entities[103].Thing.Count)
	}
	// 104 succeeded: Cavalry L0->L1 costs 23*2 = 46s, plus salvaged 50+25=75s, minus 8s upkeep ((2+2)*2) -> 521s.
	// Pack Mare (105) deleted, Warhorse (106) marked dead, Banner (107) spliced up to 104!
	if s.Entities[104].SkillLevel(model.SkillCavalry) != 1 || s.Entities[104].Silver() != 521 {
		t.Fatalf("Scouts expected cav=1 silver=521, got cav=%d silver=%d",
			s.Entities[104].SkillLevel(model.SkillCavalry), s.Entities[104].Silver())
	}
	if s.Entities[105] != nil {
		t.Fatalf("expected fully consumed Horse Thing 105 deleted")
	}
	if !s.Entities[106].IsDead() || s.Entities[106].Unit.Count != 0 || s.Entities[106].StackParent != 0 {
		t.Fatalf("expected fully consumed Horse Unit 106 dead & unstacked, got %+v", s.Entities[106].Unit)
	}
	if s.Entities[107].StackParent != 104 {
		t.Fatalf("expected Banner 107 spliced up to Scouts 104, got parent=%d", s.Entities[107].StackParent)
	}
	if err := store.ValidateState(res.State); err != nil {
		t.Fatalf("post-turn state invalid: %v", err)
	}

	// Verify L1->L2 Cavalry requires NO horses!
	pf2, _ := orders.ParseOrderFile(101, "Entity 104, Scouts\nOrders: 1\nstudy 3 7\n")
	if _, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf2}); err != nil {
		t.Fatal(err)
	}
	// Cost at L1 for 7 days (1 week), count 2: (2 + 3/9) * 1 * 2 = 4s, plus Phase 2 upkeep (depends on whether L2 succeeded).
	wantSilver := 521 - 4 - engine.UnitMonthlyUpkeep(s.Entities[104])
	if s.Entities[104].Silver() != wantSilver {
		t.Fatalf("expected Scouts L1->L2 study without horses to leave %d silver, got %d", wantSilver, s.Entities[104].Silver())
	}
}

func TestStudyDeterminism(t *testing.T) {
	runOnce := func() (int, string) {
		s := makeTestWorld()
		s.Entities[101] = &model.Entity{
			ID: 101, Name: "Adept", Kind: model.KindUnit, Location: 1,
			Unit: &model.UnitData{
				Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 500, Morale: 75, IsPlayer: true,
				Skills: map[model.SkillID]int{model.SkillMelee: 5},
			},
		}
		pf, _ := orders.ParseOrderFile(101, "Entity 101, Adept\nOrders: 2\nstudy 13 14\nstudy 13 14\n")
		res, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf})
		if err != nil {
			t.Fatal(err)
		}
		return s.Entities[101].SkillLevel(model.SkillMelee), res.PlayerReports[101]
	}

	lvlA, repA := runOnce()
	lvlB, repB := runOnce()
	if lvlA != lvlB || repA != repB {
		t.Fatalf("non-deterministic STUDY outcome: %d vs %d", lvlA, lvlB)
	}
}

func TestArmorDecreaseIncreaseCostsAndGuards(t *testing.T) {
	s := makeTestWorld()
	s.Entities[1].Lord = 101 // Player owns Capital to test KindPlace rejection.

	// 101: Unsworn PC (Armor 2, Silver 100) -> ARMOR 5 takes 21d and costs 0 silver!
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Free Knight", Kind: model.KindUnit, Location: 1,
		Unit: &model.UnitData{
			Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 100, Morale: 75, IsPlayer: true,
			Skills: map[model.SkillID]int{model.SkillMelee: 3},
		},
	}
	// 102: Heavy Infantry (Armor 8) -> ARMOR 2 decreases to 2 in 7 days for free, then EXPLOREs on Day 14.
	s.Entities[102] = &model.Entity{
		ID: 102, Name: "Stripped Guard", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 60,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 10, Armor: 8, Silver: 0, Morale: 75},
	}
	// 103: Unit (Count 2, Armor 2, Melee 1, FireMagic 1):
	//   At Armor 2: perFigure = 2 + 1*2 + 5*1*2 = 14 -> maintenance = 28s.
	//   At Armor 3: perFigure = 3 + 1*3 + 5*1*3 = 21 -> maintenance = 42s.
	//   Give 50s and order ARMOR 4 + EXPLORE:
	//     Day 0: pays 28s (22s left), steps 2->3 on Day 7.
	//     Day 7: needs 42s for 3->4, fails (only 22s left), KEEPS Armor 3, immediately runs EXPLORE (finishes Day 14)!
	s.Entities[103] = &model.Entity{
		ID: 103, Name: "Spellswords", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 60,
		Unit: &model.UnitData{
			Species: model.SpeciesHuman, Count: 2, Armor: 2, Silver: 50, Morale: 75,
			Skills: map[model.SkillID]int{model.SkillMelee: 1, model.SkillFireMagic: 1},
		},
	}
	// 104: Undead (Count 2, Armor 2, no skills): maintenance = 2*2 = 4s -> 5x Undead = 20s for 2->3!
	s.Entities[104] = &model.Entity{
		ID: 104, Name: "Wights", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 60,
		Unit: &model.UnitData{Species: model.SpeciesUndead, Count: 2, Armor: 2, Silver: 30, Morale: 75},
	}
	// 105: Demon (Armor 5) -> immutable!
	s.Entities[105] = &model.Entity{
		ID: 105, Name: "Imp", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 60,
		Unit: &model.UnitData{Species: model.SpeciesDemon, Count: 1, Armor: 5, Silver: 500, Morale: 75},
	}

	if got := engine.MonthlyMaintenanceCost(s.Entities[103]); got != 28 {
		t.Fatalf("MonthlyMaintenanceCost(Spellswords) = %d, want 28", got)
	}
	if got := engine.ArmorRetrainWeekCost(s.Entities[101]); got != 0 {
		t.Fatalf("ArmorRetrainWeekCost(unsworn PC) = %d, want 0", got)
	}
	if got := engine.ArmorRetrainWeekCost(s.Entities[104]); got != 20 {
		t.Fatalf("ArmorRetrainWeekCost(Undead) = %d, want 20", got)
	}

	pf, err := orders.ParseOrderFile(101, `
Entity 101, Free Knight
Orders: 4
armor 0
armor 10
armor 2
armor 5

Entity 102, Stripped Guard
Orders: 2
armor 2
explore

Entity 103, Spellswords
Orders: 2
armor 4
explore

Entity 104, Wights
Orders: 1
armor 3

Entity 105, Imp
Orders: 1
armor 6

Entity 1, Capital
Orders: 1
armor 2
`)
	if err != nil {
		t.Fatal(err)
	}
	res, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf})
	if err != nil {
		t.Fatal(err)
	}

	// Free Knight paid 0 for ARMOR retraining, then 20s Phase 2 upkeep (Armor 5 + Melee 3*5) -> 80s.
	if s.Entities[101].Unit.Armor != 5 || s.Entities[101].Silver() != 80 {
		t.Fatalf("Free Knight expected armor=5 silver=80, got armor=%d silver=%d",
			s.Entities[101].Unit.Armor, s.Entities[101].Silver())
	}
	if s.Entities[102].Unit.Armor != 2 || s.Entities[102].Silver() != 0 {
		t.Fatalf("Stripped Guard expected armor=2 silver=0, got armor=%d silver=%d",
			s.Entities[102].Unit.Armor, s.Entities[102].Silver())
	}
	// Spellswords had 22s after ARMOR 2->3, then spent all 22s toward 42s Phase 2 upkeep -> 0s left.
	if s.Entities[103].Unit.Armor != 3 || s.Entities[103].Silver() != 0 {
		t.Fatalf("Spellswords expected partial armor=3 silver=0, got armor=%d silver=%d",
			s.Entities[103].Unit.Armor, s.Entities[103].Silver())
	}
	// Wights spent 20s retraining + 6s upkeep (Armor 3 * Count 2) -> 4s left.
	if s.Entities[104].Unit.Armor != 3 || s.Entities[104].Silver() != 4 {
		t.Fatalf("Wights expected armor=3 silver=4, got armor=%d silver=%d",
			s.Entities[104].Unit.Armor, s.Entities[104].Silver())
	}
	if s.Entities[105].Unit.Armor != 5 {
		t.Fatalf("Imp armor should be unchanged (5), got %d", s.Entities[105].Unit.Armor)
	}

	rep := res.PlayerReports[101]
	for _, wantSub := range []string{
		"invalid target armor 0",
		"invalid target armor 10",
		"already at armor 2 (no change)",
		"Day 21: Increased armor from 4 to 5 (reached target 5)",
		"Day 7: Decreased armor from 8 to 2",
		"insufficient silver to retrain from 3 to 4 (have 22, need 42)",
		"Day 14: Explored current location",
		"Demon armor cannot be changed",
		"Places cannot adjust armor (deferred)",
	} {
		if !strings.Contains(rep, wantSub) {
			t.Errorf("expected %q in report:\n%s", wantSub, rep)
		}
	}
	if err := store.ValidateState(res.State); err != nil {
		t.Fatalf("post-turn state invalid: %v", err)
	}
}

func TestArmorMultiTurnContinuationAndCancel(t *testing.T) {
	s := makeTestWorld()
	// Unsworn PC Armor 1 -> ARMOR 6 takes 5 weeks (35 days):
	// Turn 0: Day 7 (2), Day 14 (3), Day 21 (4), Day 28 (5) -> queues ARMOR 6 at head of PendingOrders for Turn 1!
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Juggernaut", Kind: model.KindUnit, Location: 1,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 1, Silver: 0, Morale: 75, IsPlayer: true},
	}
	// Second PC (sworn to 101, so pays maintenance!) also does ARMOR 6, then CANCELs on Turn 1.
	s.Entities[201] = &model.Entity{
		ID: 201, Name: "Vassal PC", Kind: model.KindUnit, Location: 1, Lord: 101,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 1, Silver: 100, Morale: 75, IsPlayer: true},
	}

	pf0, _ := orders.ParseOrderFile(101, `
Entity 101, Juggernaut
Orders: 2
armor 6
explore

Entity 201, Vassal PC
Orders: 1
armor 6
`)
	res0, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf0})
	if err != nil {
		t.Fatal(err)
	}

	// After Turn 0 (28 days): both reached Armor 5, and ARMOR 6 is at PendingOrders[0].
	// Sworn Vassal PC paid 1 + 2 + 3 + 4 = 10 silver retraining + 5s Phase 2 upkeep -> 85s left.
	if s.Entities[101].Unit.Armor != 5 || len(s.Entities[101].PendingOrders) != 2 || s.Entities[101].PendingOrders[0].Command != model.CmdArmor {
		t.Fatalf("Juggernaut turn 0 state wrong: armor=%d pending=%+v", s.Entities[101].Unit.Armor, s.Entities[101].PendingOrders)
	}
	if s.Entities[201].Unit.Armor != 5 || s.Entities[201].Silver() != 85 {
		t.Fatalf("Vassal PC turn 0 state wrong: armor=%d silver=%d", s.Entities[201].Unit.Armor, s.Entities[201].Silver())
	}
	if err := store.ValidateState(res0.State); err != nil {
		t.Fatalf("turn 0 state invalid: %v", err)
	}

	// Turn 1: Juggernaut continues to Armor 6 on Day 7 and then EXPLOREs on Day 14; Vassal PC CANCELs and stays Armor 5!
	pf1, _ := orders.ParseOrderFile(101, "Entity 201, Vassal PC\nOrders: 0\ncancel\n")
	res1, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf1})
	if err != nil {
		t.Fatal(err)
	}

	if s.Entities[101].Unit.Armor != 6 {
		t.Fatalf("Juggernaut expected armor=6 in turn 1, got %d", s.Entities[101].Unit.Armor)
	}
	// Vassal PC pays 5s upkeep in turn 1 (85 -> 80) and stays Armor 5.
	if s.Entities[201].Unit.Armor != 5 || s.Entities[201].Silver() != 80 {
		t.Fatalf("Vassal PC should keep armor=5 silver=80 after CANCEL + upkeep, got armor=%d silver=%d",
			s.Entities[201].Unit.Armor, s.Entities[201].Silver())
	}
	rep1 := res1.PlayerReports[101]
	if !strings.Contains(rep1, "Day 7: Increased armor from 5 to 6 (reached target 6)") ||
		!strings.Contains(rep1, "Day 14: Explored current location") {
		t.Fatalf("expected Armor 6 on Day 7 and Explore on Day 14 in turn 1 report:\n%s", rep1)
	}
	if err := store.ValidateState(res1.State); err != nil {
		t.Fatalf("turn 1 state invalid: %v", err)
	}
}
