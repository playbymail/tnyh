package engine_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/playbymail/tnyh/internal/engine"
	"github.com/playbymail/tnyh/internal/model"
)

// afterSpend is what PeasantSilver holds after one End-of-Lune spend.
func afterSpend(silver int) int {
	return silver - int(math.Ceil(float64(silver)*engine.CombatTuning.PeasantSpendRate))
}

func TestBootyLootsLoserRecoversOwnLossesAndFeedsPeasants(t *testing.T) {
	tu := engine.CombatTuning
	s := makeTestWorld()
	// Attacker 101 > 102 in Plains (2): armored but not immune, so it takes some losses while winning.
	s.Entities[101] = &model.Entity{
		ID: 101, Name: "Warlord", Kind: model.KindUnit, Location: 2, DefaultAttitude: model.AttitudeNeutral,
		Unit: &model.UnitData{Count: 1, Armor: tu.ArmorImmune, Silver: 100000, Morale: 75, IsPlayer: true,
			Skills: map[model.SkillID]int{model.SkillMelee: 5}},
	}
	s.Entities[102] = &model.Entity{
		ID: 102, Name: "Host", Kind: model.KindUnit, Location: 2, Lord: 101, Loyalty: 60, StackParent: 101,
		Unit: &model.UnitData{Count: 100, Armor: 5, Silver: 100000, Morale: 75,
			Skills: map[model.SkillID]int{model.SkillMelee: 5}},
	}
	// Defender 201 > 202 in Hills (3): skilled but lightly armored.
	s.Entities[201] = &model.Entity{
		ID: 201, Name: "Rival", Kind: model.KindUnit, Location: 3, DefaultAttitude: model.AttitudeHostile,
		Unit: &model.UnitData{Count: 1, Armor: tu.ArmorImmune, Silver: 50000, Morale: 75, IsPlayer: true},
	}
	s.Entities[202] = &model.Entity{
		ID: 202, Name: "Levy", Kind: model.KindUnit, Location: 3, Lord: 201, Loyalty: 60, StackParent: 201,
		Unit: &model.UnitData{Count: 40, Armor: 1, Silver: 50000, Morale: 75,
			Skills: map[model.SkillID]int{model.SkillMelee: 3}},
	}
	start := map[model.EntityID][2]int{} // id -> {count, silver}
	for _, id := range []model.EntityID{101, 102, 201, 202} {
		start[id] = [2]int{s.Entities[id].Unit.Count, s.Entities[id].Unit.Silver}
	}

	res := runOrders(t, s, 101, "Entity 101, Warlord\nOrders: 1\nmove 3\n")
	if s.Entities[101].Location != 3 {
		t.Fatalf("scenario expects the attacker to win and enter; location = %d", s.Entities[101].Location)
	}
	if s.Entities[102].Unit.Count == start[102][0] {
		t.Fatal("scenario no longer exercises the victor's own losses; retune the setup")
	}

	dropped := func(id model.EntityID) int {
		c, sv := start[id][0], start[id][1]
		return sv * (c - s.Entities[id].Unit.Count) / c
	}
	upkeep := func(id model.EntityID) int { return engine.UnitMonthlyUpkeep(s.Entities[id]) }

	// Loser's drops are split; the victor's own drops all come back to the victor (101).
	loot := dropped(201) + dropped(202)
	own := dropped(101) + dropped(102)
	survivors := s.Entities[102].Unit.Count
	avgLoyalty := float64(100+60*survivors) / float64(1+survivors)
	share := tu.BootyShare[model.TerrainHills] * (tu.BootyLoyaltyFloor + (1-tu.BootyLoyaltyFloor)*avgLoyalty/100)
	looted := int(math.Floor(float64(loot) * share))

	if got, want := s.Entities[101].Unit.Silver, start[101][1]-dropped(101)+own+looted-upkeep(101); got != want {
		t.Errorf("victor silver = %d, want %d (own %d, looted %d of %d)", got, want, own, looted, loot)
	}
	if got, want := s.Entities[102].Unit.Silver, start[102][1]-dropped(102)-upkeep(102); got != want {
		t.Errorf("victor's follower silver = %d, want %d", got, want)
	}
	if got, want := s.Entities[202].Unit.Silver, start[202][1]-dropped(202)-upkeep(202); got != want {
		t.Errorf("loser silver = %d, want %d", got, want)
	}
	if got, want := s.Entities[3].Place.PeasantSilver, afterSpend(loot-looted); got != want {
		t.Errorf("Hills peasant silver = %d, want %d", got, want)
	}
	if !strings.Contains(res.PlayerReports[101], fmt.Sprintf("Booty at Hills [3]: collected %d silver (%d recovered, %d looted)", own+looted, own, looted)) {
		t.Errorf("victor report missing booty line:\n%s", res.PlayerReports[101])
	}
	split := fmt.Sprintf("Booty at Hills [3]: dropped %d (attacker side) + %d (defender side), victor looted %d, peasants %d",
		own, loot, looted, loot-looted)
	if !strings.Contains(res.EngineLog, split) {
		t.Errorf("engine log missing booty split %q:\n%s", split, res.EngineLog)
	}
}

func TestTaxAndPillageCollectPeasantSilver(t *testing.T) {
	s := makeTestWorld()
	s.Entities[1].Lord = 101
	s.Entities[1].Place.PeasantSilver = 1000
	s.Entities[3].Place.PeasantSilver = 1000
	addUnit(s, 101, 0, 1, "Governor", model.AttitudeNeutral, nil)
	addUnit(s, 102, 101, 3, "Raiders", model.AttitudeNeutral, nil)
	res := runOrders(t, s, 101, "Entity 101, Governor\nOrders: 1\ntax 1 5\n\nEntity 102, Raiders\nOrders: 1\npillage 3 7\n")

	for _, c := range []struct {
		id       model.EntityID
		place    model.EntityID
		severity int
	}{{101, 1, 5}, {102, 3, 7}} {
		taken := 1000 * c.severity / 10
		if !strings.Contains(res.PlayerReports[101], fmt.Sprintf("Collected %d silver of battle loot from the peasants", taken)) {
			t.Errorf("entity %d did not collect %d peasant silver:\n%s", c.id, taken, res.PlayerReports[101])
		}
		if got, want := s.Entities[c.place].Place.PeasantSilver, afterSpend(1000-taken); got != want {
			t.Errorf("place %d peasant silver = %d, want %d", c.place, got, want)
		}
	}
}
