package engine_test

import (
	"strings"
	"testing"

	"github.com/playbymail/tnyh/internal/engine"
	"github.com/playbymail/tnyh/internal/model"
	"github.com/playbymail/tnyh/internal/orders"
	"github.com/playbymail/tnyh/internal/store"
)

func TestFormHumanCostScale(t *testing.T) {
	want := map[int]int{
		1: 500,
		2: 512,
		3: 525,
		4: 537,
		5: 550,
		6: 562,
		7: 575,
		8: 587,
		9: 600,
	}
	for armor, exp := range want {
		if got := engine.FormHumanCost(armor); got != exp {
			t.Errorf("FormHumanCost(%d) = %d, want %d", armor, got, exp)
		}
	}
}

func TestPaySemanticsAndMercenaryRestrictions(t *testing.T) {
	s := makeTestWorld()
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Patron", Kind: model.KindUnit, Location: 1,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 500, Morale: 75, IsPlayer: true},
	}
	s.Entities[102] = &model.Entity{
		ID: 102, Name: "Aide", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 60,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 50, Morale: 75},
	}
	s.Entities[103] = &model.Entity{
		ID: 103, Name: "Distant", Kind: model.KindUnit, Location: 2, Lord: 101, Loyalty: 60,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 0, Morale: 75},
	}
	// Mercenary company under 101 plus an outsider mercenary
	s.Entities[104] = &model.Entity{
		ID: 104, Name: "Merc Captain", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 50,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 5, Armor: 4, Silver: 300, Morale: 75, IsMercenary: true},
	}
	s.Entities[105] = &model.Entity{
		ID: 105, Name: "Merc Trooper", Kind: model.KindUnit, Location: 1, Lord: 104, Loyalty: 50,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 5, Armor: 4, Silver: 0, Morale: 75, IsMercenary: true},
	}
	s.Entities[201] = &model.Entity{
		ID: 201, Name: "Rival Merc", Kind: model.KindUnit, Location: 1,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 5, Armor: 4, Silver: 0, Morale: 75, IsMercenary: true, IsPlayer: true},
	}

	// 101 starts with 500:
	// - pay 103 100 -> fails (wrong location)
	// - pay 1 100 -> fails (place)
	// - pay 102 600 -> fails (insufficient silver with moneyLeft=0)
	// - pay 102 400 200 -> reduced to 300, leaving 200 on 101 (102 now 350)
	// - pay 102 0 150 -> transfers 50, leaving 150 on 101 (102 now 400)
	// - pay 102 50 200 -> transfers 0 (already below floor 200)
	// 104 (merc, 300s):
	// - pay 102 100 -> fails (non-mercenary)
	// - pay 201 100 -> fails (different mercenary force)
	// - pay 105 120 -> succeeds (same force mercenary)
	pf, err := orders.ParseOrderFile(101, `
Entity 101, Patron
Orders: 6
pay 103 100
pay 1 100
pay 102 600
pay 102 400 200
pay 102 0 150
pay 102 50 200

Entity 104, Merc Captain
Orders: 3
pay 102 100
pay 201 100
pay 105 120
`)
	if err != nil {
		t.Fatal(err)
	}
	res, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf})
	if err != nil {
		t.Fatal(err)
	}

	// End-of-Lune Phase 2 deducts monthly upkeep:
	// Patron (1*2=2): 150-2=148; Aide (1*2=2): 400-2=398;
	// Merc Captain (2*5*4=40): 180-40=140; Merc Trooper (2*5*4=40): 120-40=80.
	if s.Entities[101].Silver() != 148 {
		t.Fatalf("expected Patron silver=148, got %d", s.Entities[101].Silver())
	}
	if s.Entities[102].Silver() != 398 {
		t.Fatalf("expected Aide silver=398, got %d", s.Entities[102].Silver())
	}
	if s.Entities[104].Silver() != 140 || s.Entities[105].Silver() != 80 {
		t.Fatalf("expected Merc Captain=140, Merc Trooper=80, got %d, %d", s.Entities[104].Silver(), s.Entities[105].Silver())
	}
	if s.Entities[201].Silver() != 0 {
		t.Fatalf("expected Rival Merc silver=0, got %d", s.Entities[201].Silver())
	}
	rep := res.PlayerReports[101]
	for _, wantSub := range []string{
		"recipient is not in your location",
		"invalid recipient",
		"insufficient silver (have 500, need 600)",
		"Paid 300 silver to Aide [102]",
		"Paid 50 silver to Aide [102]",
		"transferred 0 silver",
		"mercenaries may only pay other mercenaries from the same force",
		"Paid 120 silver to Merc Trooper [105]",
	} {
		if !strings.Contains(rep, wantSub) {
			t.Errorf("expected %q in report:\n%s", wantSub, rep)
		}
	}
	if err := store.ValidateState(res.State); err != nil {
		t.Fatalf("post-turn state invalid: %v", err)
	}
}

func TestFormWithNamesDelegationAndRecruitRulebookExample(t *testing.T) {
	s := makeTestWorld()
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "King Loric", Kind: model.KindUnit, Location: 1,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 4, Silver: 2000, Morale: 75, IsPlayer: true},
	}

	// Mirrors the TNYC.txt §21 example:
	// - FORM 5 0 230 1 -> cost 550, grant 230, delegates RECRUIT 5 30 -> ID 500 ("Iron Vanguard")
	// - FORM 9 0 100 1 -> cost 600, grant 100, delegates STUDY 1 28 -> ID 501 ("Unit 501", unnamed)
	// - King Loric still has a full turn free and executes MOVE 1 (7d to Plains)
	//   Wait: first let's give Iron Vanguard DROP 0 + RECRUIT 5 30 so we test delegated 0-day + timed orders on Day 0!
	pf, err := orders.ParseOrderFile(101, `
Entity 101, King Loric
Orders: 6
form 5 0 230 2
drop 0
recruit 5 30
form 9 0 100 1
study 1 28
explore

Names:
101 Iron Vanguard
`)
	if err != nil {
		t.Fatal(err)
	}
	res, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf})
	if err != nil {
		t.Fatal(err)
	}

	// King Loric spent 550 + 230 + 600 + 100 = 1480, leaving 520 silver, minus 4s upkeep = 516.
	if s.Entities[101].Silver() != 516 {
		t.Fatalf("expected King Loric silver=516, got %d", s.Entities[101].Silver())
	}

	u500 := s.Entities[500]
	if u500 == nil {
		t.Fatalf("expected formed unit 500 to exist")
	}
	if u500.Name != "Iron Vanguard" {
		t.Fatalf("expected unit 500 name %q, got %q", "Iron Vanguard", u500.Name)
	}
	if u500.Lord != 101 || u500.Loyalty != model.DefaultNPCLoyalty || u500.Unit.Armor != 5 {
		t.Fatalf("unexpected unit 500 metadata: lord=%d loyalty=%d armor=%d", u500.Lord, u500.Loyalty, u500.Unit.Armor)
	}
	// Delegated DROP 0 ran on Day 0, unstacking 500 from 101.
	if u500.StackParent != 0 {
		t.Fatalf("expected unit 500 to have dropped from stack on Day 0, parent=%d", u500.StackParent)
	}
	// Unskilled Armor 5 in unowned Capital: req = 5 + 5 = 10s/recruit.
	// RECRUIT 5 30 -> recruits 3 men for 30 silver -> Count = 1 + 3 = 4, Silver = 230 - 30 - 20(upkeep) = 180.
	if u500.Unit.Count != 4 || u500.Silver() != 180 {
		t.Fatalf("expected unit 500 count=4 silver=180, got count=%d silver=%d", u500.Unit.Count, u500.Silver())
	}
	if s.Entities[1].Place.Population != 4997 {
		t.Fatalf("expected Capital population 4997, got %d", s.Entities[1].Place.Population)
	}

	u501 := s.Entities[501]
	if u501 == nil {
		t.Fatalf("expected formed unit 501 to exist")
	}
	if u501.Name != "Unit 501" {
		t.Fatalf("expected auto-generated name %q, got %q", "Unit 501", u501.Name)
	}
	// Unit 501 received 100 silver and delegated STUDY 1 28 (Administration L0->L1 costs 21 silver, 100% success),
	// minus Phase 2 upkeep (Armor 9 + Admin 1*9 = 18s) -> 100 - 21 - 18 = 61 silver.
	if u501.StackParent != 101 || u501.Unit.Armor != 9 || u501.Silver() != 61 || u501.SkillLevel(model.SkillAdministration) != 1 {
		t.Fatalf("unexpected unit 501 state: parent=%d armor=%d silver=%d admin=%d",
			u501.StackParent, u501.Unit.Armor, u501.Silver(), u501.SkillLevel(model.SkillAdministration))
	}

	// King Loric executed EXPLORE on Day 7, showing his own turn was free.
	rep := res.PlayerReports[101]
	if !strings.Contains(rep, "Day 7: Explored current location") {
		t.Fatalf("expected King Loric EXPLORE on Day 7:\n%s", rep)
	}
	if !strings.Contains(rep, "Day 14: Recruited 3 of 5 sought") {
		t.Fatalf("expected Day 14 recruit completion:\n%s", rep)
	}
	if !strings.Contains(rep, "=== Iron Vanguard [500] (unit) ===") || !strings.Contains(rep, "=== Unit 501 [501] (unit) ===") {
		t.Fatalf("expected both formed units in player report:\n%s", rep)
	}
	if err := store.ValidateState(res.State); err != nil {
		t.Fatalf("post-turn state invalid: %v", err)
	}
}

func TestFormValidationFailuresDiscardDelegatedOrdersAndGuardNames(t *testing.T) {
	s := makeTestWorld()
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Lord", Kind: model.KindUnit, Location: 1,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 600, Morale: 75, IsPlayer: true},
	}
	s.Entities[201] = &model.Entity{
		ID: 201, Name: "Rival", Kind: model.KindUnit, Location: 1,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 1000, Morale: 75, IsPlayer: true},
	}

	// Test:
	// 1. Duplicate name ("Rival") falls back to default name "Unit 500".
	// 2. Grant clamping: Lord has 600s, Armor 1 costs 500, requests 300 grant -> clamped to 100.
	// 3. Second FORM fails (0 silver left) and MUST discard its 1 delegated order (SWEAR 201)
	//    so Lord does NOT accidentally swear to Rival!
	// 4. Unauthorized Names entry for 201 is rejected.
	pf, err := orders.ParseOrderFile(101, `
Entity 101, Lord
Orders: 4
form 1 0 300 0
form 5 0 0 1
swear 201
explore

Names:
101 Rival
201 Stolen Name
`)
	if err != nil {
		t.Fatal(err)
	}
	res, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf})
	if err != nil {
		t.Fatal(err)
	}

	u500 := s.Entities[500]
	if u500 == nil {
		t.Fatalf("expected unit 500 created")
	}
	if u500.Name != "Unit 500" {
		t.Fatalf("expected fallback name Unit 500 on collision, got %q", u500.Name)
	}
	// Unit 500 received clamped grant 100s minus 1s upkeep (Armor 1) = 99s.
	if u500.Silver() != 99 || s.Entities[101].Silver() != 0 {
		t.Fatalf("expected clamped grant minus upkeep=99, lord silver=0; got u500=%d lord=%d", u500.Silver(), s.Entities[101].Silver())
	}
	if s.Entities[101].Lord != 0 {
		t.Fatalf("Lord accidentally executed discarded SWEAR order! lord=%d", s.Entities[101].Lord)
	}
	if s.Entities[501] != nil {
		t.Fatalf("second FORM should have failed, but entity 501 exists")
	}

	rep := res.PlayerReports[101]
	for _, wantSub := range []string{
		`Name rejected: you do not control Rival [201]`,
		`FORM name "Rival" already in use`,
		`granted 100/300 silver`,
		`insufficient silver for formation cost`,
		`discarded 1 delegated order(s)`,
		`Day 7: Explored current location`,
	} {
		if !strings.Contains(rep, wantSub) {
			t.Errorf("expected %q in report:\n%s", wantSub, rep)
		}
	}
	if err := store.ValidateState(res.State); err != nil {
		t.Fatalf("post-turn state invalid: %v", err)
	}
}

func TestFormSubordinateCapAndSpeciesRejection(t *testing.T) {
	s := makeTestWorld()
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Commander", Kind: model.KindUnit, Location: 1,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 5000, Morale: 75, IsPlayer: true},
	}
	// Pre-populate 5 subordinates (cap reached).
	for i := 0; i < model.MaxSubordinates; i++ {
		id := model.EntityID(110 + i)
		s.Entities[id] = &model.Entity{
			ID: id, Name: "Guard " + string(rune('A'+i)), Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 50,
			Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 2, Morale: 75},
		}
	}

	pf, err := orders.ParseOrderFile(101, `
Entity 101, Commander
Orders: 2
form 3 2 0 0
form 3 0 0 0
`)
	if err != nil {
		t.Fatal(err)
	}
	res, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf})
	if err != nil {
		t.Fatal(err)
	}
	if s.Entities[500] != nil {
		t.Fatalf("no unit should be formed when species invalid or at subordinate cap")
	}
	rep := res.PlayerReports[101]
	if !strings.Contains(rep, "cannot be formed") || !strings.Contains(rep, "already have maximum 5 direct subordinates") {
		t.Fatalf("expected species & subordinate cap errors in report:\n%s", rep)
	}
}

func TestRecruitRestrictionsSkillsOwnershipAndPopCap(t *testing.T) {
	s := makeTestWorld()
	// Make Capital (1) owned by player 101 for 20% discount check.
	s.Entities[1].Lord = 101
	// Make Hills (3) a tiny village of 20 families (popCap = 1).
	s.Entities[3].Place.Population = 20

	s.Entities[101] = &model.Entity{
		ID: 101, Name: "PC Hero", Kind: model.KindUnit, Location: 1,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 3, Silver: 5000, Morale: 75, IsPlayer: true},
	}
	// Skilled subordinate in owned Capital: Armor 3, Melee 3 -> base = 5+3+15*9 = 143; owned 20% discount -> (143*4)/5 = 114
	s.Entities[102] = &model.Entity{
		ID: 102, Name: "Veterans", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 60,
		Unit: &model.UnitData{
			Species: model.SpeciesHuman, Count: 2, Armor: 3, Silver: 600, Morale: 75,
			Skills: map[model.SkillID]int{model.SkillMelee: 3},
		},
	}
	// Unskilled subordinate in tiny village Hills (pop=20 -> popCap=1): Armor 5 -> req = 10.
	// Offers 100s for 5 men (20s/man) -> capped to 1 recruit, prorated spend = 20s!
	s.Entities[103] = &model.Entity{
		ID: 103, Name: "Village Recruiter", Kind: model.KindUnit, Location: 3, Lord: 101, Loyalty: 60,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 5, Silver: 200, Morale: 75},
	}
	// Undead subordinate cannot recruit.
	s.Entities[104] = &model.Entity{
		ID: 104, Name: "Skeletons", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 60,
		Unit: &model.UnitData{Species: model.SpeciesUndead, Count: 5, Armor: 2, Silver: 200, Morale: 75},
	}

	if got := engine.RecruitCostPerMember(s.Entities[102], true); got != 114 {
		t.Fatalf("RecruitCostPerMember(Veterans, owned) = %d, want 114", got)
	}
	if got := engine.RecruitCostPerMember(s.Entities[102], false); got != 143 {
		t.Fatalf("RecruitCostPerMember(Veterans, unowned) = %d, want 143", got)
	}

	pf, err := orders.ParseOrderFile(101, `
Entity 101, PC Hero
Orders: 1
recruit 5 500

Entity 102, Veterans
Orders: 1
recruit 4 456

Entity 103, Village Recruiter
Orders: 1
recruit 5 100

Entity 104, Skeletons
Orders: 1
recruit 5 100
`)
	if err != nil {
		t.Fatal(err)
	}
	res, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf})
	if err != nil {
		t.Fatal(err)
	}

	// PC Hero: rejected, stays count 1
	if s.Entities[101].Unit.Count != 1 {
		t.Fatalf("PC should not recruit, count=%d", s.Entities[101].Unit.Count)
	}
	// Veterans: 456 / 114 = 4 exact -> count 2+4=6, silver 600-456-72(upkeep)=72
	if s.Entities[102].Unit.Count != 6 || s.Entities[102].Silver() != 72 {
		t.Fatalf("Veterans expected count=6 silver=72, got count=%d silver=%d", s.Entities[102].Unit.Count, s.Entities[102].Silver())
	}
	// Village Recruiter: popCap=1 -> count 1+1=2, spent = (100*1)/5 = 20, minus 10s upkeep -> silver 170, Hills pop = 19
	if s.Entities[103].Unit.Count != 2 || s.Entities[103].Silver() != 170 {
		t.Fatalf("Village Recruiter expected count=2 silver=170, got count=%d silver=%d", s.Entities[103].Unit.Count, s.Entities[103].Silver())
	}
	if s.Entities[3].Place.Population != 19 {
		t.Fatalf("Hills expected pop=19, got %d", s.Entities[3].Place.Population)
	}
	// Skeletons: rejected, stays count 5
	if s.Entities[104].Unit.Count != 5 {
		t.Fatalf("Skeletons should not recruit, count=%d", s.Entities[104].Unit.Count)
	}

	rep := res.PlayerReports[101]
	for _, wantSub := range []string{
		"player characters cannot recruit additional members",
		"Recruited 4 of 4 sought in Capital [1] for 456 silver",
		"Recruited 1 of 5 sought in Hills [3] for 20 silver",
		"Undead units cannot recruit",
	} {
		if !strings.Contains(rep, wantSub) {
			t.Errorf("expected %q in report:\n%s", wantSub, rep)
		}
	}
	if err := store.ValidateState(res.State); err != nil {
		t.Fatalf("post-turn state invalid: %v", err)
	}
}
