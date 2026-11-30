package engine_test

import (
	"strings"
	"testing"

	"github.com/playbymail/tnyh/internal/engine"
	"github.com/playbymail/tnyh/internal/model"
	"github.com/playbymail/tnyh/internal/orders"
	"github.com/playbymail/tnyh/internal/store"
)

func TestEconomyHelperFormulas(t *testing.T) {
	// Regular unit: Count 5, Armor 3, Melee 2 -> (3 + 6) * 5 = 45.
	reg := &model.Entity{
		ID: 10, Kind: model.KindUnit,
		Unit: &model.UnitData{Count: 5, Armor: 3, Skills: map[model.SkillID]int{model.SkillMelee: 2}},
	}
	if got := engine.UnitMonthlyUpkeep(reg); got != 45 {
		t.Errorf("UnitMonthlyUpkeep(reg) = %d, want 45", got)
	}

	// Default mercenary: 2x maintenance = 90.
	mercDefault := &model.Entity{
		ID: 11, Kind: model.KindUnit,
		Unit: &model.UnitData{Count: 5, Armor: 3, IsMercenary: true, Skills: map[model.SkillID]int{model.SkillMelee: 2}},
	}
	if got := engine.UnitMonthlyUpkeep(mercDefault); got != 90 {
		t.Errorf("UnitMonthlyUpkeep(mercDefault) = %d, want 90", got)
	}

	// Explicit MercenarySalary overrides 2x default.
	mercCustom := &model.Entity{
		ID: 12, Kind: model.KindUnit,
		Unit: &model.UnitData{Count: 5, Armor: 3, IsMercenary: true, MercenarySalary: 150},
	}
	if got := engine.UnitMonthlyUpkeep(mercCustom); got != 150 {
		t.Errorf("UnitMonthlyUpkeep(mercCustom) = %d, want 150", got)
	}

	// Illusion pays 0 upkeep.
	illusion := &model.Entity{
		ID: 13, Kind: model.KindUnit,
		Unit: &model.UnitData{Count: 10, Armor: 5, IsIllusion: true},
	}
	if got := engine.UnitMonthlyUpkeep(illusion); got != 0 {
		t.Errorf("UnitMonthlyUpkeep(illusion) = %d, want 0", got)
	}

	// GovernanceSkillLevel mapping + Administration half-credit fallback.
	gov := &model.Entity{
		ID: 14, Kind: model.KindUnit,
		Unit: &model.UnitData{Count: 1, Armor: 2, Skills: map[model.SkillID]int{
			model.SkillAdministration: 6,
			model.SkillFarming:        4,
			model.SkillMining:         2,
		}},
	}
	if got := engine.GovernanceSkillLevel(gov, model.TerrainCity); got != 6 {
		t.Errorf("GovernanceSkillLevel(City) = %d, want 6", got)
	}
	if got := engine.GovernanceSkillLevel(gov, model.TerrainSteppe); got != 4 {
		t.Errorf("GovernanceSkillLevel(Steppe) = %d, want 4", got)
	}
	// Mountains has Mining 2 < Administration/2 (3), so fallback gives 3.
	if got := engine.GovernanceSkillLevel(gov, model.TerrainMountains); got != 3 {
		t.Errorf("GovernanceSkillLevel(Mountains) = %d, want 3", got)
	}
}

func TestPhase2DownwardStackFlowAndFactionIsolation(t *testing.T) {
	s := makeTestWorld()
	// Player 101 (Lord A, 1000s, Armor 2 -> 2s upkeep) stacked above:
	//   102 (Subordinate, 0s, Count 5, Armor 2 -> 10s upkeep; pulls 10s from 101)
	//   201 (Allied Player B, 0s, Armor 5 -> 5s upkeep; DIFFERENT faction, must NOT drain 101!)
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Lord A", Kind: model.KindUnit, Location: 1, DefaultAttitude: model.AttitudeFriendly,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 1000, Morale: 75, IsPlayer: true},
	}
	s.Entities[102] = &model.Entity{
		ID: 102, Name: "Guard A", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 60, StackParent: 101,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 5, Armor: 2, Silver: 0, Morale: 75},
	}
	s.Entities[201] = &model.Entity{
		ID: 201, Name: "Ally B", Kind: model.KindUnit, Location: 1, StackParent: 101, DefaultAttitude: model.AttitudeFriendly,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 5, Silver: 0, Morale: 75, IsPlayer: true},
	}
	// Illusion under 101 pays 0 upkeep.
	s.Entities[103] = &model.Entity{
		ID: 103, Name: "Phantom", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 50, StackParent: 101,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 20, Armor: 5, Silver: 0, Morale: 75, IsIllusion: true},
	}

	res, err := engine.RunTurn(s, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Lord A paid 2s own + 10s for Guard A = 12s -> 988s left.
	if s.Entities[101].Silver() != 988 {
		t.Fatalf("expected Lord A silver=988, got %d", s.Entities[101].Silver())
	}
	if s.Entities[102].Unit.Count != 5 || s.Entities[102].Loyalty != 60 {
		t.Fatalf("expected Guard A fully paid via stack: count=%d loyalty=%d", s.Entities[102].Unit.Count, s.Entities[102].Loyalty)
	}
	// Ally B did NOT drain Lord A and took unpaid PC morale penalty (75 -> 65).
	if s.Entities[201].Unit.Morale != 65 {
		t.Fatalf("expected Ally B unpaid morale=65, got %d", s.Entities[201].Unit.Morale)
	}
	if !strings.Contains(res.PlayerReports[101], "Paid 10 silver down stack for Guard A [102] upkeep") {
		t.Fatalf("expected stack flow log in report:\n%s", res.PlayerReports[101])
	}
	if err := store.ValidateState(res.State); err != nil {
		t.Fatalf("post-turn state invalid: %v", err)
	}
}

func TestPhase2UnpaidPenaltiesContractsAndDamageRecovery(t *testing.T) {
	s := makeTestWorld()
	s.Entities[1].Place.Damage = 12 // Should recover to 7 at End-of-Lune Phase 2.

	// Player 101 has 0 silver, not stacked above the unpaid units.
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Broke King", Kind: model.KindUnit, Location: 1,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 0, Morale: 75, IsPlayer: true},
	}
	// 102: Standard NPC (Count 8, Armor 5 -> 40s due, 0s paid):
	//   loyalty drops 20 (15 -> 0 -> becomes free agent!), morale -10 (65), 2 figures desert (8 -> 6).
	s.Entities[102] = &model.Entity{
		ID: 102, Name: "Starving Levies", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 15,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 8, Armor: 5, Silver: 0, Morale: 75},
	}
	// 103: Unpaid Demon stacked under 101 with a Thing (106) stacked beneath it -> rebels, splices 106 to 101, turns Hostile!
	s.Entities[103] = &model.Entity{
		ID: 103, Name: "Pit Fiend", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 80, StackParent: 101,
		Unit: &model.UnitData{Species: model.SpeciesDemon, Count: 1, Armor: 6, Silver: 0, Morale: 75},
	}
	s.Entities[106] = &model.Entity{
		ID: 106, Name: "Cursed Gem", Kind: model.KindThing, Location: 1, StackParent: 103,
		Thing: &model.ThingData{CommodityID: 500, Portable: true},
	}
	// 104: Unpaid Mercenary (Loyalty 25, 0s paid) -> -30 loyalty -> 0 -> breaks contract & turns Hostile to 101!
	s.Entities[104] = &model.Entity{
		ID: 104, Name: "Free Blades", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 25,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 4, Armor: 3, Silver: 0, Morale: 75, IsMercenary: true, MercenarySalary: 100},
	}
	// 105: Paid Mercenary whose ContractLunes = 1 expires this turn -> pays 50s salary, then contract expires (-30 loyalty: 50 -> 20).
	s.Entities[105] = &model.Entity{
		ID: 105, Name: "Silver Company", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 50,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 2, Armor: 2, Silver: 100, Morale: 75, IsMercenary: true, MercenarySalary: 50, ContractLunes: 1},
	}

	res, err := engine.RunTurn(s, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	if s.Entities[1].Place.Damage != 7 {
		t.Fatalf("expected Capital damage recovered 12->7, got %d", s.Entities[1].Place.Damage)
	}
	if s.Entities[101].Unit.Morale != 65 {
		t.Fatalf("expected Broke King morale=65, got %d", s.Entities[101].Unit.Morale)
	}
	if s.Entities[102].Lord != 0 || s.Entities[102].Loyalty != 0 || s.Entities[102].Unit.Count != 6 || s.Entities[102].Unit.Morale != 65 {
		t.Fatalf("Starving Levies state wrong: lord=%d loy=%d count=%d morale=%d",
			s.Entities[102].Lord, s.Entities[102].Loyalty, s.Entities[102].Unit.Count, s.Entities[102].Unit.Morale)
	}
	if s.Entities[103].Lord != 0 || s.Entities[103].StackParent != 0 || s.Entities[103].DefaultAttitude != model.AttitudeHostile ||
		s.Entities[103].Attitudes[101] != model.AttitudeHostile {
		t.Fatalf("Pit Fiend should have rebelled & turned Hostile: lord=%d parent=%d def=%v att101=%v",
			s.Entities[103].Lord, s.Entities[103].StackParent, s.Entities[103].DefaultAttitude, s.Entities[103].Attitudes[101])
	}
	if s.Entities[106].StackParent != 101 {
		t.Fatalf("expected Cursed Gem spliced up to 101, got parent=%d", s.Entities[106].StackParent)
	}
	if s.Entities[104].Lord != 0 || s.Entities[104].DefaultAttitude != model.AttitudeHostile || s.Entities[104].Attitudes[101] != model.AttitudeHostile {
		t.Fatalf("Free Blades should have broken contract & turned Hostile: lord=%d def=%v att101=%v",
			s.Entities[104].Lord, s.Entities[104].DefaultAttitude, s.Entities[104].Attitudes[101])
	}
	if s.Entities[105].Silver() != 50 || s.Entities[105].Unit.ContractLunes != 0 || s.Entities[105].Loyalty != 20 || s.Entities[105].Lord != 101 {
		t.Fatalf("Silver Company contract expiry state wrong: silver=%d lunes=%d loy=%d lord=%d",
			s.Entities[105].Silver(), s.Entities[105].Unit.ContractLunes, s.Entities[105].Loyalty, s.Entities[105].Lord)
	}

	if err := store.ValidateState(res.State); err != nil {
		t.Fatalf("post-turn state invalid: %v", err)
	}
}

func TestTaxAndPillageMechanicsGovernanceAndGarrisons(t *testing.T) {
	s := makeTestWorld()
	// Player 101 owns Capital (1, City, Pop 5000) and Plains (2, Steppe, Pop 2000).
	// Hills (3, Pop 1000) is owned by Player 201 and guarded by Garrison 202.
	s.Entities[1].Lord = 101
	s.Entities[2].Lord = 101
	s.Entities[3].Lord = 201

	// 101: Governor in Capital with Administration 6 (safeSev = 2 + 3 = 5).
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Governor", Kind: model.KindUnit, Location: 1,
		Unit: &model.UnitData{
			Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 200, Morale: 75, IsPlayer: true,
			Skills: map[model.SkillID]int{model.SkillAdministration: 6},
		},
	}
	// 102: Tax Collector in Plains (no Farming/Admin -> gov=0, safeSev=2) taxes via numeric "23" at severity 8 (over-taxes!).
	s.Entities[102] = &model.Entity{
		ID: 102, Name: "Bailiff", Kind: model.KindUnit, Location: 2, Lord: 101, Loyalty: 60,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 100, Morale: 75},
	}
	// 103: Raider in Hills (enemy territory, Count 5, Melee 4 -> forceCap = 5*4*25 = 500):
	//   first tries explicit TAX 3 5 (must fail — doesn't rule Hills), then numeric "23 3 6" (disambiguates to PILLAGE!).
	s.Entities[103] = &model.Entity{
		ID: 103, Name: "Raiders", Kind: model.KindUnit, Location: 3, Lord: 101, Loyalty: 60,
		Unit: &model.UnitData{
			Species: model.SpeciesHuman, Count: 5, Armor: 9, Silver: 200, Morale: 75,
			Skills: map[model.SkillID]int{model.SkillMelee: 4},
		},
	}
	// 201: Lord of Hills (in Capital so safely separate); 202: Garrison in Hills.
	// Raiders and Watch are both Armor 9 so the weekly battle the garrison starts kills nobody and moves no booty.
	s.Entities[201] = &model.Entity{
		ID: 201, Name: "Baron", Kind: model.KindUnit, Location: 1,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 200, Morale: 75, IsPlayer: true},
	}
	s.Entities[202] = &model.Entity{
		ID: 202, Name: "Hills Watch", Kind: model.KindUnit, Location: 3, Lord: 201, Loyalty: 70, Garrison: true,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 5, Armor: 9, Silver: 200, Morale: 75},
	}

	pf, err := orders.ParseOrderFile(101, `
Entity 101, Governor
Orders: 1
tax 1 5

Entity 102, Bailiff
Orders: 1
23 2 8

Entity 103, Raiders
Orders: 2
tax 3 5
23 3 6
`)
	if err != nil {
		t.Fatal(err)
	}
	res, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf})
	if err != nil {
		t.Fatal(err)
	}

	// Governor TAX 1 5 (gov 6, safeSev 5):
	//   base = 5000*5*100/2000 = 1250; revenue = 1250*16/10 = 2000; damage = 0, pop = 5000, loyalty = 50.
	//   upkeep = 2 + 6*2 = 14 -> silver = 200 + 2000 - 14 = 2186.
	if s.Entities[101].Silver() != 2186 {
		t.Fatalf("Governor expected silver=2186, got %d", s.Entities[101].Silver())
	}
	if s.Entities[1].Place.Damage != 0 || s.Entities[1].Place.Population != 5000 || s.Entities[1].Loyalty != 50 {
		t.Fatalf("Capital should have zero tax damage at safe severity: dmg=%d pop=%d loy=%d",
			s.Entities[1].Place.Damage, s.Entities[1].Place.Population, s.Entities[1].Loyalty)
	}

	// Bailiff numeric "23 2 8" -> TAX (gov 0, safeSev 2, excess 6):
	//   base = 2000*8*100/2000 = 800; revenue = 800; upkeep = 2 -> silver = 100 + 800 - 2 = 898.
	//   damage = 6*5 = 30, then Phase 2 recovery -5 -> 25!
	//   loyalty = 45 - 6*2 = 33.
	//   popLoss = 2000*(8-6)/200 = 20 -> pop = 1980.
	if s.Entities[102].Silver() != 898 {
		t.Fatalf("Bailiff expected silver=898, got %d", s.Entities[102].Silver())
	}
	if s.Entities[2].Place.Damage != 25 || s.Entities[2].Loyalty != 33 || s.Entities[2].Place.Population != 1980 {
		t.Fatalf("Plains over-tax state wrong: dmg=%d loy=%d pop=%d",
			s.Entities[2].Place.Damage, s.Entities[2].Loyalty, s.Entities[2].Place.Population)
	}

	// Raiders explicit TAX 3 5 failed; numeric "23 3 6" -> PILLAGE:
	//   raw = 1000*6*100/1500 = 400 (<= forceCap 500) -> revenue 400.
	//   upkeep = (9 + 4*9)*5 = 225 -> silver = 200 + 400 - 225 = 375.
	//   Hills damage = 6*4 = 24, then Phase 2 recovery -5 -> 19; popLoss = 1000*6/200 = 30 -> 970.
	//   Hills Watch (202) garrison flipped Hostile toward 103!
	if s.Entities[103].Silver() != 375 {
		t.Fatalf("Raiders expected silver=375, got %d", s.Entities[103].Silver())
	}
	if s.Entities[3].Place.Damage != 19 || s.Entities[3].Place.Population != 970 {
		t.Fatalf("Hills pillage state wrong: dmg=%d pop=%d", s.Entities[3].Place.Damage, s.Entities[3].Place.Population)
	}
	if s.Entities[202].Attitudes[103] != model.AttitudeHostile {
		t.Fatalf("expected Hills Watch garrison to turn Hostile toward Raiders, got %v", s.Entities[202].Attitudes[103])
	}

	if !strings.Contains(res.PlayerReports[101], "you do not rule this place (use PILLAGE instead)") {
		t.Fatalf("expected explicit TAX failure in player 101 report:\n%s", res.PlayerReports[101])
	}
	if !strings.Contains(res.PlayerReports[201], "Hills [3] was pillaged by Raiders [103]") {
		t.Fatalf("expected pillage alert in player 201 report:\n%s", res.PlayerReports[201])
	}
	if !strings.Contains(res.PlayerReports[101], "Economic damage: 25%") {
		t.Fatalf("expected Economic damage line in End-of-Lune place observation:\n%s", res.PlayerReports[101])
	}
	if err := store.ValidateState(res.State); err != nil {
		t.Fatalf("post-turn state invalid: %v", err)
	}
}

func TestWorkSkillClassesStackStealthGuardsAndDeterminism(t *testing.T) {
	runScenario := func() (*model.State, *engine.TurnResult) {
		s := makeTestWorld()
		s.Entities[1].Lord = 101 // Give player control of Capital (Place) to test Place guard.

		// 101: Entertainment troupe (Count 4, Entertainment 4) in Capital (Pop 5000 -> popPct 120):
		//   intensity 6: base = 4*4*10*120/100 = 192; troupe +25% -> 240 silver (safe!).
		s.Entities[101] = &model.Entity{
			ID: 101, Name: "Troupe", Kind: model.KindUnit, Location: 1,
			Unit: &model.UnitData{
				Species: model.SpeciesHuman, Count: 4, Armor: 1, Silver: 100, Morale: 75, IsPlayer: true,
				Skills: map[model.SkillID]int{model.SkillEntertainment: 4, model.SkillMedicine: 3, model.SkillTrading: 3},
			},
		}
		// 102: Clumsy stealth stack: Thief (Stealth 1) stacked above noisy 20-man mob (Stealth 0) in Plains with Garrison 202!
		//   With intensity 10 + 20 unskilled bodies -> risk = clamp(0.50 + 0.60 - 0.025, 0, 0.85) = 0.85; repeated 4 weeks -> guaranteed caught at least once!
		s.Entities[102] = &model.Entity{
			ID: 102, Name: "Pickpocket", Kind: model.KindUnit, Location: 2, Lord: 101, Loyalty: 60,
			Unit: &model.UnitData{
				Species: model.SpeciesHuman, Count: 1, Armor: 1, Silver: 100, Morale: 75,
				Skills: map[model.SkillID]int{model.SkillStealth: 1},
			},
		}
		s.Entities[103] = &model.Entity{
			ID: 103, Name: "Noisy Mob", Kind: model.KindUnit, Location: 2, Lord: 101, Loyalty: 60, StackParent: 102,
			Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 20, Armor: 1, Silver: 200, Morale: 75},
		}
		// 104: Gambler & Mage testing RNG skills and guards (unskilled, negative intensity).
		s.Entities[104] = &model.Entity{
			ID: 104, Name: "Adventurer", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 60,
			Unit: &model.UnitData{
				Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 50, Morale: 75,
				Skills: map[model.SkillID]int{model.SkillGaming: 2, model.SkillFireMagic: 3, model.SkillMelee: 2},
			},
		}
		// 105: Illusion cannot work.
		s.Entities[105] = &model.Entity{
			ID: 105, Name: "Mirage", Kind: model.KindUnit, Location: 1, Lord: 101, Loyalty: 60,
			Unit: &model.UnitData{
				Species: model.SpeciesHuman, Count: 1, Armor: 1, Silver: 0, Morale: 75, IsIllusion: true,
				Skills: map[model.SkillID]int{model.SkillEntertainment: 5},
			},
		}
		// 202: Neutral garrison in Plains (2) that should flip Hostile when Pickpocket is caught!
		s.Entities[202] = &model.Entity{
			ID: 202, Name: "Plains Watch", Kind: model.KindUnit, Location: 2, Garrison: true, DefaultAttitude: model.AttitudeNeutral,
			Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 5, Armor: 3, Silver: 200, Morale: 75},
		}

		pf, err := orders.ParseOrderFile(101, `
Entity 101, Troupe
Orders: 3
work 5 6
work 12 4
work 22 4

Entity 102, Pickpocket
Orders: 4
work 19 10
work 19 10
work 19 10
work 19 10

Entity 104, Adventurer
Orders: 6
work 99 5
work 11 5
work 7 -1
work 7 10
work 33 8
work 13 0

Entity 105, Mirage
Orders: 1
work 5 5

Entity 1, Capital
Orders: 1
work 5 5
`)
		if err != nil {
			t.Fatal(err)
		}
		res, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf})
		if err != nil {
			t.Fatal(err)
		}
		return s, res
	}

	sA, resA := runScenario()
	sB, resB := runScenario()

	// Strict determinism check across repeated runs.
	if resA.PlayerReports[101] != resB.PlayerReports[101] || resA.EngineLog != resB.EngineLog ||
		sA.Entities[104].Silver() != sB.Entities[104].Silver() || sA.Entities[102].Unit.Wounds != sB.Entities[102].Unit.Wounds {
		t.Fatalf("WORK produced non-deterministic output across identical runs")
	}

	// Verify Troupe exact deterministic safe earnings:
	//   1) Entertainment 4, int 6, Count 4, popPct 120: base=4*4*10*120/100=192 -> troupe 125% = 240.
	//   2) Medicine 3, int 4, Count 4, popPct 120: base=4*3*8*120/100=115 -> 150% = 172.
	//   3) Trading 3, int 4, Count 4, popPct 120, City: base=115 -> 125% = 143.
	//   Total earned = 240 + 172 + 143 = 555; upkeep = (1 + 4+3+3)*4 = 44 -> silver = 100 + 555 - 44 = 611.
	if sA.Entities[101].Silver() != 611 {
		t.Fatalf("Troupe expected silver=611, got %d", sA.Entities[101].Silver())
	}

	// Pickpocket with 20 noisy unskilled stackmates should have been caught, wounded, and triggered Plains Watch!
	if sA.Entities[102].Unit.Wounds == 0 {
		t.Fatalf("expected Pickpocket to suffer wounds from being caught")
	}
	if sA.Entities[202].Attitudes[102] != model.AttitudeHostile {
		t.Fatalf("expected Plains Watch garrison to turn Hostile toward caught Pickpocket, got %v", sA.Entities[202].Attitudes[102])
	}
	// Silver must never go negative (Gaming loss clamped to held silver).
	if sA.Entities[104].Silver() < 0 {
		t.Fatalf("Adventurer silver went negative: %d", sA.Entities[104].Silver())
	}

	rep := resA.PlayerReports[101]
	for _, wantSub := range []string{
		"Worked Entertainment (intensity 6) in Capital [1] and earned 240 silver",
		"Worked Medicine (intensity 4) in Capital [1] and earned 172 silver",
		"Worked Trading (intensity 4) in Capital [1] and earned 143 silver",
		"invalid skill ID 99",
		"unit has no proficiency in Oratory",
		"invalid intensity -1",
		"illusions cannot work",
		"place cannot work",
		"was caught",
	} {
		if !strings.Contains(rep, wantSub) {
			t.Errorf("expected %q in report:\n%s", wantSub, rep)
		}
	}
	if err := store.ValidateState(resA.State); err != nil {
		t.Fatalf("post-turn state invalid: %v", err)
	}
}
