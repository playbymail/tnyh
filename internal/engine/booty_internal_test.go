package engine

import (
	"math/rand/v2"
	"testing"

	"github.com/playbymail/tnyh/internal/model"
)

// These edge cases of distributeBooty are hard to reach reliably through a full battle.

func bootyFixture(terrain model.TerrainID) (*Runner, *model.Entity) {
	s := model.NewState(model.Meta{NextEntityID: 100})
	place := &model.Entity{ID: 1, Name: "Field", Kind: model.KindPlace, Place: &model.PlaceData{Terrain: terrain, Population: 100}}
	s.Entities[1] = place
	return &Runner{state: s, rng: rand.New(rand.NewPCG(1, 1)), reports: NewReportBook()}, place
}

// side builds a combat side whose units started with startCount figures and 1000 silver each.
func side(label string, startCount int, units ...*model.Entity) *combatSide {
	cs := &combatSide{label: label, root: units[0], units: units, startCount: map[model.EntityID]int{}}
	for _, u := range units {
		cs.startCount[u.ID] = startCount
	}
	return cs
}

func unit(id model.EntityID, count int, dead bool) *model.Entity {
	return &model.Entity{ID: id, Name: "U", Kind: model.KindUnit, Loyalty: 100,
		Unit: &model.UnitData{Count: count, Silver: 1000, Dead: dead, IsPlayer: true}}
}

func TestBootyGoesToHeirWhenRootDies(t *testing.T) {
	r, place := bootyFixture(model.TerrainSteppe)
	root, heir := unit(10, 0, true), unit(11, 10, false)
	loser := unit(20, 0, true)
	r.distributeBooty(side("winner", 10, root, heir), side("loser", 10, loser), place)

	share := CombatTuning.BootyShare[model.TerrainSteppe] // all-player side: loyalty factor 1
	looted := int(1000 * share)
	if got, want := heir.Unit.Silver, 1000+1000+looted; got != want {
		t.Errorf("heir silver = %d, want %d (root's 1000 recovered + %d looted)", got, want, looted)
	}
	if root.Unit.Silver != 0 || place.Place.PeasantSilver != 1000-looted {
		t.Errorf("root silver = %d, peasants = %d; want 0, %d", root.Unit.Silver, place.Place.PeasantSilver, 1000-looted)
	}
}

func TestBootyAllToPeasantsWhenWinnerWipedOutAndLostAtSea(t *testing.T) {
	r, place := bootyFixture(model.TerrainForest)
	r.distributeBooty(side("winner", 10, unit(10, 0, true)), side("loser", 10, unit(20, 0, true)), place)
	if place.Place.PeasantSilver != 2000 {
		t.Errorf("peasants = %d, want all 2000 when the winning side is wiped out", place.Place.PeasantSilver)
	}

	r, sea := bootyFixture(model.TerrainOcean)
	victor := unit(10, 10, false)
	r.distributeBooty(side("winner", 10, victor), side("loser", 10, unit(20, 0, true)), sea)
	if want := 1000 + int(1000*CombatTuning.BootyShare[model.TerrainOcean]); victor.Unit.Silver != want || sea.Place.PeasantSilver != 0 {
		t.Errorf("at sea: victor %d (want %d), peasants %d (want 0, rest sinks)", victor.Unit.Silver, want, sea.Place.PeasantSilver)
	}
}
