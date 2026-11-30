package engine_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/playbymail/tnyh/internal/engine"
	"github.com/playbymail/tnyh/internal/model"
)

// hidingStealth is the smallest Stealth level whose concealment pins an unskilled observer at MinSpot.
func hidingStealth(t *testing.T) int {
	t.Helper()
	tu := engine.SpottingTuning
	level := int(math.Ceil((tu.BaseSpot - tu.MinSpot) / (tu.SpotPerLevel * tu.Conceal.Stealth)))
	if level > 10 {
		t.Skipf("tuning needs Stealth %d to hide from an unskilled observer", level)
	}
	return level
}

// spymaster splits ten agents between lords 201 and 202 (at most 5 direct subordinates each).
func spymaster(i int) model.EntityID {
	return model.EntityID(201 + i%2)
}

func addUnit(s *model.State, id, lord, loc model.EntityID, name string, att model.Attitude, skills map[model.SkillID]int) {
	s.Entities[id] = &model.Entity{
		ID: id, Name: name, Kind: model.KindUnit, Location: loc, Lord: lord, Loyalty: 60, DefaultAttitude: att,
		Unit: &model.UnitData{Count: 1, Armor: 3, Silver: 1000, Morale: 75, Skills: skills, IsPlayer: lord == 0},
	}
}

func TestSpottingHidesStealthyStacksAndAlwaysShowsUnskilled(t *testing.T) {
	stealth := hidingStealth(t)
	build := func() *model.State {
		s := makeTestWorld()
		addUnit(s, 101, 0, 2, "Townsman", model.AttitudeNeutral, nil)
		addUnit(s, 301, 0, 2, "Ranger", model.AttitudeNeutral, map[model.SkillID]int{model.SkillTracking: 10})
		addUnit(s, 201, 0, 3, "Spymaster", model.AttitudeNeutral, nil)
		addUnit(s, 202, 0, 3, "Spymistress", model.AttitudeNeutral, nil)
		for i := range 10 {
			addUnit(s, model.EntityID(401+i), spymaster(i), 2, fmt.Sprintf("Scout%d", i), model.AttitudeNeutral,
				map[model.SkillID]int{model.SkillStealth: stealth})
		}
		addUnit(s, 411, 0, 2, "Porter", model.AttitudeNeutral, nil)
		return s
	}

	s := build()
	res := runOrders(t, s, 101, "Entity 101, Townsman\nOrders: 1\nhold\n")
	plain, ranger := res.PlayerReports[101], res.PlayerReports[301]

	if n := strings.Count(plain, "Sees Scout"); n >= 5 {
		t.Errorf("unskilled observer saw %d/10 hidden scouts, want fewer than half:\n%s", n, plain)
	}
	if n := strings.Count(ranger, "Sees Scout"); n < 5 {
		t.Errorf("tracker saw %d/10 scouts, want at least half:\n%s", n, ranger)
	}
	for name, rep := range map[string]string{"unskilled": plain, "tracker": ranger} {
		if !strings.Contains(rep, "Sees Porter [411] (1 Human, armor 3)") {
			t.Errorf("%s observer did not see the unskilled porter:\n%s", name, rep)
		}
	}

	res2 := runOrders(t, build(), 101, "Entity 101, Townsman\nOrders: 1\nhold\n")
	if res.EngineLog != res2.EngineLog || res.PlayerReports[101] != res2.PlayerReports[101] {
		t.Error("spotting is not deterministic across identical runs")
	}
}

func TestSpottingHidesColorsFromWeakerDetection(t *testing.T) {
	own := engine.SpottingTuning.ColorConcealLevel + 1
	s := makeTestWorld()
	// Both observers out-detect the agents' concealment, but only 101 matches their own Stealth + Intrigue.
	addUnit(s, 101, 0, 2, "Inquisitor", model.AttitudeNeutral, map[model.SkillID]int{model.SkillTracking: own})
	addUnit(s, 301, 0, 2, "Watchman", model.AttitudeNeutral, map[model.SkillID]int{model.SkillTracking: own - 1})
	addUnit(s, 201, 0, 3, "Spymaster", model.AttitudeNeutral, nil)
	addUnit(s, 202, 0, 3, "Spymistress", model.AttitudeNeutral, nil)
	for i := range 10 {
		addUnit(s, model.EntityID(401+i), spymaster(i), 2, fmt.Sprintf("Agent%d", i), model.AttitudeNeutral,
			map[model.SkillID]int{model.SkillIntrigue: own})
	}
	res := runOrders(t, s, 101, "Entity 101, Inquisitor\nOrders: 1\nhold\n")

	strong, weak := res.PlayerReports[101], res.PlayerReports[301]
	if n := strings.Count(weak, "Sees Agent"); n < 5 {
		t.Fatalf("watchman saw %d/10 agents, want at least half:\n%s", n, weak)
	}
	if strings.Contains(weak, "wearing the colors of 20") {
		t.Errorf("watchman saw hidden colors:\n%s", weak)
	}
	if seen, colors := strings.Count(strong, "Sees Agent"), strings.Count(strong, "wearing the colors of 20"); seen == 0 || colors != seen {
		t.Errorf("inquisitor saw %d agents but %d colors, want all colors:\n%s", seen, colors, strong)
	}
}

func TestSpottingDecidesArrivalCombat(t *testing.T) {
	stealth := hidingStealth(t)

	// A hidden neutral stack is not attacked: the ATTACKing mover cannot see it and enters.
	s := makeTestWorld()
	addUnit(s, 101, 0, 2, "Raider", model.AttitudeNeutral, nil)
	addUnit(s, 201, 0, 3, "Hermit", model.AttitudeNeutral, map[model.SkillID]int{model.SkillStealth: stealth})
	res := runOrders(t, s, 101, "Entity 101, Raider\nOrders: 1\nattack 3\n")
	if strings.Contains(res.EngineLog, "Battle at") || s.Entities[101].Location != 3 {
		t.Errorf("mover fought or was blocked by a hidden neutral stack; location %d:\n%s", s.Entities[101].Location, res.PlayerReports[101])
	}

	// Control: the same hermit without Stealth is seen and attacked.
	s = makeTestWorld()
	addUnit(s, 101, 0, 2, "Raider", model.AttitudeNeutral, nil)
	addUnit(s, 201, 0, 3, "Hermit", model.AttitudeNeutral, nil)
	res = runOrders(t, s, 101, "Entity 101, Raider\nOrders: 1\nattack 3\n")
	if !strings.Contains(res.PlayerReports[101], "Battle at Hills [3] (Hills): attacking Hermit [201]") {
		t.Errorf("mover did not attack a visible neutral stack:\n%s", res.PlayerReports[101])
	}

	// A hidden hostile stack that spots the mover blocks it: the mover fights it despite not seeing it.
	s = makeTestWorld()
	addUnit(s, 101, 0, 2, "Traveler", model.AttitudeNeutral, nil)
	addUnit(s, 201, 0, 3, "Ambusher", model.AttitudeHostile, map[model.SkillID]int{model.SkillStealth: stealth})
	res = runOrders(t, s, 101, "Entity 101, Traveler\nOrders: 1\nmove 3\n")
	if !strings.Contains(res.PlayerReports[101], "attacking Ambusher [201]") {
		t.Errorf("hidden hostile stack did not block the mover:\n%s", res.PlayerReports[101])
	}
}

func TestWeeklyCombatCheckFightsOncePerLune(t *testing.T) {
	immune := engine.CombatTuning.ArmorImmune
	s := makeTestWorld()
	addUnit(s, 101, 0, 2, "Settler", model.AttitudeNeutral, nil)
	addUnit(s, 201, 0, 2, "Brigand", model.AttitudeNeutral, nil)
	s.Entities[201].SetAttitude(101, model.AttitudeHostile)
	addUnit(s, 301, 0, 2, "Pilgrim", model.AttitudeNeutral, nil)
	// In Hills the hostile side has the lower ID.
	addUnit(s, 105, 0, 3, "Hunter", model.AttitudeNeutral, nil)
	s.Entities[105].SetAttitude(106, model.AttitudeHostile)
	addUnit(s, 106, 0, 3, "Quarry", model.AttitudeNeutral, nil)
	for _, id := range []model.EntityID{101, 201, 105, 106} {
		s.Entities[id].Unit.Armor = immune // nobody dies, so each pair stays together all Lune
	}
	res := runOrders(t, s, 101, "Entity 101, Settler\nOrders: 1\nhold\n")
	if !strings.Contains(res.PlayerReports[105], "Day 7: Battle at Hills [3] (Hills): attacking Quarry [106]") {
		t.Errorf("hostile lower-ID hunter did not attack:\n%s", res.PlayerReports[105])
	}

	brigand := res.PlayerReports[201]
	if n := strings.Count(brigand, "Battle at Plains"); n != 1 {
		t.Errorf("brigand fought %d battles, want 1 (once per Lune):\n%s", n, brigand)
	}
	if !strings.Contains(brigand, "Day 7: Battle at Plains [2] (Steppe): attacking Settler [101]") {
		t.Errorf("hostile brigand did not attack the settler in week 1:\n%s", brigand)
	}
	// The neutral pilgrim is neither attacked by nor attacks anyone.
	if strings.Contains(res.PlayerReports[301], "Battle at") {
		t.Errorf("neutral pilgrim fought:\n%s", res.PlayerReports[301])
	}
}
