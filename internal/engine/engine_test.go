package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/playbymail/tnyh/internal/engine"
	"github.com/playbymail/tnyh/internal/model"
	"github.com/playbymail/tnyh/internal/orders"
	"github.com/playbymail/tnyh/internal/store"
)

func makeTestWorld() *model.State {
	s := model.NewState(model.Meta{
		Turn:         0,
		Year:         1,
		Lune:         1,
		RNGSeed:      7,
		NextEntityID: 500,
		CapitalID:    1,
	})
	s.Entities[1] = &model.Entity{
		ID: 1, Name: "Capital", Kind: model.KindPlace, Loyalty: 50,
		Place: &model.PlaceData{
			Terrain: model.TerrainCity, Population: 5000, Walls: 3,
			Exits: []model.Exit{{Direction: 1, Name: "Out", Terrain: model.TerrainSteppe, DestID: 2, IsSublocation: true}},
		},
	}
	s.Entities[2] = &model.Entity{
		ID: 2, Name: "Plains", Kind: model.KindPlace, Loyalty: 45,
		Place: &model.PlaceData{
			Terrain: model.TerrainSteppe, Population: 2000,
			Exits: []model.Exit{
				{Direction: model.DirIn, Name: "In", Terrain: model.TerrainCity, DestID: 1, IsSublocation: true},
				{Direction: model.DirEast, Name: "East", Terrain: model.TerrainHills, DestID: 3},
				{Direction: model.DirWest, Name: "West", Terrain: model.TerrainOcean, DestID: 4},
			},
		},
	}
	s.Entities[3] = &model.Entity{
		ID: 3, Name: "Hills", Kind: model.KindPlace, Loyalty: 45,
		Place: &model.PlaceData{
			Terrain: model.TerrainHills, Population: 1000,
			Exits: []model.Exit{{Direction: model.DirWest, Name: "West", Terrain: model.TerrainSteppe, DestID: 2}},
		},
	}
	s.Entities[4] = &model.Entity{
		ID: 4, Name: "Sea", Kind: model.KindPlace,
		Place: &model.PlaceData{
			Terrain: model.TerrainOcean,
			Exits:   []model.Exit{{Direction: model.DirEast, Name: "East", Terrain: model.TerrainSteppe, DestID: 2}},
		},
	}
	return s
}

func TestDesertionReParentsChildrenAndDropsMorale(t *testing.T) {
	s := makeTestWorld()
	// Stack: 101 > 102 > 103 in Plains (2). 102 moves East (14d) without DROP -> deserts!
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Leader", Kind: model.KindUnit, Location: 2,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 3, Silver: 100, Morale: 75, IsPlayer: true},
	}
	s.Entities[102] = &model.Entity{
		ID: 102, Name: "Deserter", Kind: model.KindUnit, Location: 2, Lord: 101, Loyalty: 50, StackParent: 101,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 5, Armor: 3, Silver: 100, Morale: 75},
	}
	s.Entities[103] = &model.Entity{
		ID: 103, Name: "Rearguard", Kind: model.KindUnit, Location: 2, Lord: 101, Loyalty: 50, StackParent: 102,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 5, Armor: 3, Silver: 100, Morale: 75},
	}

	pf, err := orders.ParseOrderFile(101, "Entity 102, Deserter\nOrders: 1\nmove 3\n")
	if err != nil {
		t.Fatal(err)
	}
	res, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf})
	if err != nil {
		t.Fatal(err)
	}

	// 102 moved solo to Hills (3); 103 re-parented directly to 101 and stayed in Plains (2).
	if s.Entities[102].Location != 3 || s.Entities[102].StackParent != 0 {
		t.Fatalf("deserter state wrong: loc=%d parent=%d", s.Entities[102].Location, s.Entities[102].StackParent)
	}
	if s.Entities[103].Location != 2 || s.Entities[103].StackParent != 101 {
		t.Fatalf("rearguard state wrong: loc=%d parent=%d", s.Entities[103].Location, s.Entities[103].StackParent)
	}
	// 75 - 20 desertion = 55, then +10 End-of-Lune morale recovery = 65.
	if s.Entities[101].Unit.Morale != 65 || s.Entities[103].Unit.Morale != 65 {
		t.Fatalf("expected morale 65 on remaining stack, got leader=%d rearguard=%d",
			s.Entities[101].Unit.Morale, s.Entities[103].Unit.Morale)
	}
	if !strings.Contains(res.PlayerReports[101], "deserted the stack") {
		t.Fatalf("expected desertion message in report:\n%s", res.PlayerReports[101])
	}
}

func TestOceanMovementAndBlockedEntry(t *testing.T) {
	s := makeTestWorld()
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Landlubber", Kind: model.KindUnit, Location: 2, DefaultAttitude: model.AttitudeNeutral,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 2, Morale: 75, Skills: map[model.SkillID]int{model.SkillCavalry: 2}, IsPlayer: true},
	}
	s.Entities[201] = &model.Entity{
		ID: 201, Name: "Enemy", Kind: model.KindUnit, Location: 3, DefaultAttitude: model.AttitudeHostile,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 5, Armor: 3, Morale: 75, IsPlayer: true},
	}

	// Try West (Ocean -> fails immediately), falls through to East (Hills -> battle with hostile Enemy).
	// Neither side has combat skills, so neither loses proportionally more and entry is blocked.
	pf, err := orders.ParseOrderFile(101, "Entity 101, Landlubber\nOrders: 2\nmove 7\nmove 3\n")
	if err != nil {
		t.Fatal(err)
	}
	res, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf})
	if err != nil {
		t.Fatal(err)
	}

	if s.Entities[101].Location != 2 {
		t.Fatalf("expected 101 blocked at place 2, got %d", s.Entities[101].Location)
	}
	rep := res.PlayerReports[101]
	if !strings.Contains(rep, "cannot enter Ocean") {
		t.Fatalf("expected ocean failure in report:\n%s", rep)
	}
	if !strings.Contains(rep, "Battle outcome at Hills [3]: entry blocked") {
		t.Fatalf("expected blocked battle in report:\n%s", rep)
	}
}

func TestPersuadePoolingTerrorizeGarrisonAndSwearCap(t *testing.T) {
	s := makeTestWorld()
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Lord A", Kind: model.KindUnit, Location: 2, DefaultAttitude: model.AttitudeNeutral,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 1000, Morale: 75, Skills: map[model.SkillID]int{model.SkillOratory: 6}, IsPlayer: true},
	}
	s.Entities[102] = &model.Entity{
		ID: 102, Name: "Envoy A", Kind: model.KindUnit, Location: 2, Lord: 101, Loyalty: 70, DefaultAttitude: model.AttitudeNeutral,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 500, Morale: 75, Skills: map[model.SkillID]int{model.SkillCourtliness: 6}},
	}
	// Target NPC with loyalty 20 in Plains
	s.Entities[300] = &model.Entity{
		ID: 300, Name: "Neutral Mayor", Kind: model.KindUnit, Location: 2, Loyalty: 20, DefaultAttitude: model.AttitudeNeutral,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 2, Silver: 0, Morale: 75},
	}
	// Garrisoning guard of another faction
	s.Entities[400] = &model.Entity{
		ID: 400, Name: "Town Watch", Kind: model.KindUnit, Location: 2, Garrison: true, DefaultAttitude: model.AttitudeNeutral,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 10, Armor: 3, Morale: 75},
	}

	// Both 101 and 102 persuade 300 on Day 7 -> combined delta converts 300 to 101!
	// Then 101 terrorizes Plains (2) at severity 6 -> population drops and Town Watch turns Hostile!
	pf, err := orders.ParseOrderFile(101, `
Entity 101, Lord A
Orders: 2
persuade 300 11 400
terrorize 2 6

Entity 102, Envoy A
Orders: 1
persuade 300 4 100
`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf})
	if err != nil {
		t.Fatal(err)
	}

	if s.Entities[300].Lord != 101 || s.Entities[300].Loyalty != model.PersuadeFlipScore {
		t.Fatalf("expected 300 converted to 101 with loyalty %d, got lord=%d loyalty=%d",
			model.PersuadeFlipScore, s.Entities[300].Lord, s.Entities[300].Loyalty)
	}
	if s.Entities[2].Place.Population >= 2000 {
		t.Fatalf("expected Plains population to decrease from 2000, got %d", s.Entities[2].Place.Population)
	}
	if s.Entities[400].Attitudes[101] != model.AttitudeHostile {
		t.Fatalf("expected garrison 400 to declare 101 Hostile, got %v", s.Entities[400].Attitudes[101])
	}
}

func TestMultiTurnOrderCarryoverAndCancel(t *testing.T) {
	s := makeTestWorld()
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Scholar", Kind: model.KindUnit, Location: 1,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 2, Morale: 75, IsPlayer: true},
	}

	// Turn 0: WAIT 42 -> 14 days remain at end of turn 0.
	pf0, _ := orders.ParseOrderFile(101, "Entity 101, Scholar\nOrders: 1\nwait 42\n")
	res0, err := engine.RunTurn(s, nil, []*model.ParsedOrderFile{pf0})
	if err != nil {
		t.Fatal(err)
	}
	if s.Entities[101].ActiveOrder == nil || s.Entities[101].ActiveOrder.RemainingDays != 14 {
		t.Fatalf("expected 14 remaining days after turn 0, got %+v", s.Entities[101].ActiveOrder)
	}
	if !strings.Contains(res0.PlayerReports[101], "In progress: WAIT (14 days remaining)") {
		t.Fatalf("expected in-progress line in turn 0 report:\n%s", res0.PlayerReports[101])
	}

	// Turn 1: no new orders -> completes WAIT on day 14.
	res1, err := engine.RunTurn(s, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.Entities[101].ActiveOrder != nil {
		t.Fatalf("expected active order completed in turn 1, got %+v", s.Entities[101].ActiveOrder)
	}
	if !strings.Contains(res1.PlayerReports[101], "Day 14: Finished waiting (42 days)") {
		t.Fatalf("expected completion on Day 14 in turn 1 report:\n%s", res1.PlayerReports[101])
	}
}

func TestStoreRoundTripAndEndToEndTurnFolder(t *testing.T) {
	dir := t.TempDir()
	turn0Dir := store.TurnDir(dir, 0)
	turn1Dir := store.TurnDir(dir, 1)

	s := makeTestWorld()
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Hero", Kind: model.KindUnit, Location: 1, DefaultAttitude: model.AttitudeNeutral,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 3, Silver: 4000, Morale: 75, IsPlayer: true},
	}
	s.Entities[201] = &model.Entity{
		ID: 201, Name: "OtherPlayer", Kind: model.KindUnit, Location: 2, DefaultAttitude: model.AttitudeNeutral,
		Unit: &model.UnitData{Species: model.SpeciesHuman, Count: 1, Armor: 3, Silver: 4000, Morale: 75, IsPlayer: true},
	}
	if err := store.SaveTurn(turn0Dir, s); err != nil {
		t.Fatalf("SaveTurn: %v", err)
	}

	// Player 101 submits valid move + unauthorized order for 201 + stubbed order.
	ordText := "Entity 101, Hero\nOrders: 2\nmove 1\nstudy 13 28\n\nEntity 201, OtherPlayer\nOrders: 1\nmove 3\n"
	if err := os.WriteFile(filepath.Join(turn0Dir, "orders", "p101.txt"), []byte(ordText), 0o644); err != nil {
		t.Fatal(err)
	}

	loaded, err := store.LoadTurn(turn0Dir)
	if err != nil {
		t.Fatalf("LoadTurn: %v", err)
	}
	orderFiles, err := store.LoadOrderFiles(turn0Dir)
	if err != nil {
		t.Fatalf("LoadOrderFiles: %v", err)
	}
	res, err := engine.RunTurn(loaded, nil, orderFiles)
	if err != nil {
		t.Fatalf("RunTurn: %v", err)
	}
	if err := store.WriteReports(turn0Dir, res.PlayerReports, res.EngineLog); err != nil {
		t.Fatalf("WriteReports: %v", err)
	}
	if err := store.SaveTurn(turn1Dir, res.State); err != nil {
		t.Fatalf("SaveTurn turn 1: %v", err)
	}

	// Verify p101.txt, p201.txt, and engine.log exist.
	p101Rep, err := os.ReadFile(filepath.Join(turn0Dir, "reports", "p101.txt"))
	if err != nil {
		t.Fatalf("read p101.txt: %v", err)
	}
	if !strings.Contains(string(p101Rep), "Arrived in Plains [2]") {
		t.Errorf("expected arrival in p101.txt:\n%s", p101Rep)
	}
	if !strings.Contains(string(p101Rep), "you do not control OtherPlayer [201]") {
		t.Errorf("expected auth rejection in p101.txt:\n%s", p101Rep)
	}
	if _, err := os.Stat(filepath.Join(turn0Dir, "reports", "p201.txt")); err != nil {
		t.Errorf("missing p201.txt: %v", err)
	}
	engLog, err := os.ReadFile(filepath.Join(turn0Dir, "reports", "engine.log"))
	if err != nil {
		t.Fatalf("read engine.log: %v", err)
	}
	if !strings.Contains(string(engLog), "market clearing & price updates: not implemented") {
		t.Errorf("expected end-of-lune stub in engine.log:\n%s", engLog)
	}

	// Reload turn 1 state and verify persistence + calendar advance.
	reloaded, err := store.LoadTurn(turn1Dir)
	if err != nil {
		t.Fatalf("LoadTurn turn 1: %v", err)
	}
	if reloaded.Meta.Turn != 1 || reloaded.Meta.Lune != 2 {
		t.Fatalf("unexpected turn 1 meta: %+v", reloaded.Meta)
	}
	if reloaded.Entities[101].Location != 2 {
		t.Fatalf("expected Hero at place 2 in turn 1, got %d", reloaded.Entities[101].Location)
	}
	// STUDY 13 28 started on Day 7 (after 7-day move), so 7 days remain in turn 1.
	if reloaded.Entities[101].ActiveOrder == nil || reloaded.Entities[101].ActiveOrder.RemainingDays != 7 {
		t.Fatalf("expected STUDY active with 7 days remaining, got %+v", reloaded.Entities[101].ActiveOrder)
	}
}
