package engine

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/playbymail/tnyh/internal/model"
)

// scriptedSource is a rand.Source that makes each Float64 call return the next scripted roll.
// Float64 consumes exactly one Uint64 and returns float64(x<<11>>11) / 2^53, so x = f * 2^53 inverts it.
// A script is tied to the exact number and order of draws: it fails the test when it runs out,
// and assertAllUsed fails it when draws were removed.
type scriptedSource struct {
	t     *testing.T
	rolls []float64
}

func (s *scriptedSource) Uint64() uint64 {
	s.t.Helper()
	if len(s.rolls) == 0 {
		s.t.Fatal("scripted rolls exhausted: the code under test draws more than the script expects")
	}
	f := s.rolls[0]
	s.rolls = s.rolls[1:]
	return uint64(f * (1 << 53))
}

func (s *scriptedSource) assertAllUsed() {
	s.t.Helper()
	if len(s.rolls) > 0 {
		s.t.Fatalf("%d scripted rolls unused: the code under test draws fewer than the script expects", len(s.rolls))
	}
}

const (
	rollLow  = 0.0    // minimum hits; kills round down
	rollMid  = 0.5    // average hits
	rollHigh = 0.9999 // kills round up: any positive share of hits on a killable unit kills one figure
)

// battleFixture returns a Runner that rolls the script and a place of the given terrain.
func battleFixture(t *testing.T, terrain model.TerrainID, rolls ...float64) (*Runner, *scriptedSource, *model.Entity) {
	s := model.NewState(model.Meta{NextEntityID: 500})
	place := &model.Entity{ID: 1, Name: "Field", Kind: model.KindPlace, Place: &model.PlaceData{Terrain: terrain, Population: 100}}
	s.Entities[1] = place
	src := &scriptedSource{t: t, rolls: rolls}
	r := &Runner{state: s, rng: rand.New(src), reports: NewReportBook(), throttle: map[throttleKey]bool{}}
	return r, src, place
}

// addFighter adds an unskilled unit with 1000 silver and loyalty 100 at place 1, stacked under parent.
func addFighter(r *Runner, id, parent model.EntityID, count, armor int) *model.Entity {
	e := &model.Entity{ID: id, Name: "U", Kind: model.KindUnit, Location: 1, StackParent: parent, Loyalty: 100,
		Unit: &model.UnitData{Count: count, Armor: armor, Silver: 1000, Morale: 75, IsPlayer: parent == 0}}
	r.state.Entities[id] = e
	return e
}

func TestBattleBootyGoesToHeirWhenDefendingRootDies(t *testing.T) {
	immune := CombatTuning.ArmorImmune
	r, src, place := battleFixture(t, model.TerrainSteppe,
		// Round 1: hits (att, def); kills on def 201, 202; kills on att 101, 102.
		rollMid, rollMid, rollHigh, rollLow, rollLow, rollHigh,
		// Rounds 2 and 3: no kills. 201 is dead, so the defender has one unit left.
		rollLow, rollLow, rollLow, rollLow, rollLow,
		rollLow, rollLow, rollLow, rollLow, rollLow,
	)
	att := addFighter(r, 101, 0, 1, immune)
	attFollower := addFighter(r, 102, 101, 2, 0)
	root := addFighter(r, 201, 0, 1, 0)
	heir := addFighter(r, 202, 201, 10, immune)

	if r.resolveCombat(att, root, place, false) {
		t.Fatal("attacker won; scenario expects the defender to hold (attacker lost 1/3, defender 1/11)")
	}
	src.assertAllUsed()
	if !root.IsDead() || heir.IsDead() || attFollower.Unit.Count != 1 {
		t.Fatalf("scripted kills not applied: root dead %v, heir dead %v, attacker follower count %d",
			root.IsDead(), heir.IsDead(), attFollower.Unit.Count)
	}

	looted := int(500 * CombatTuning.BootyShare[model.TerrainSteppe]) // follower dropped 1000*1/2; loyalty factor 1
	if got, want := heir.Unit.Silver, 1000+1000+looted; got != want {
		t.Errorf("heir silver = %d, want %d (root's 1000 recovered + %d looted)", got, want, looted)
	}
	if root.Unit.Silver != 0 || place.Place.PeasantSilver != 500-looted {
		t.Errorf("root silver = %d, peasants = %d; want 0, %d", root.Unit.Silver, place.Place.PeasantSilver, 500-looted)
	}
}

func TestBattleBootyAllToPeasantsWhenBothSidesWipedOut(t *testing.T) {
	r, src, place := battleFixture(t, model.TerrainForest,
		// Round 1: hits (att, def); kill on def 201; kill on att 101. Both die, so the battle ends.
		rollMid, rollMid, rollHigh, rollHigh,
	)
	att := addFighter(r, 101, 0, 1, 0)
	def := addFighter(r, 201, 0, 1, 0)

	if r.resolveCombat(att, def, place, false) {
		t.Fatal("a dead attacker won")
	}
	src.assertAllUsed()
	if !att.IsDead() || !def.IsDead() {
		t.Fatalf("scenario expects both sides wiped out: attacker dead %v, defender dead %v", att.IsDead(), def.IsDead())
	}
	if place.Place.PeasantSilver != 2000 {
		t.Errorf("peasants = %d, want all 2000 when the winning side is wiped out", place.Place.PeasantSilver)
	}
}

func TestNavalBattleBootyRemainderLostAtSea(t *testing.T) {
	immune := CombatTuning.ArmorImmune
	r, src, sea := battleFixture(t, model.TerrainOcean,
		// Round 1: hits (att, def); kill on def 201; kill on att 101 (immune). 201 loses half and routs.
		rollMid, rollMid, rollHigh, rollLow,
		// Pursuit: hits, kills on 201.
		rollLow, rollLow,
	)
	att := addFighter(r, 101, 0, 10, immune)
	def := addFighter(r, 201, 0, 2, 0)

	if !r.resolveCombat(att, def, sea, false) {
		t.Fatal("scenario expects the attacker to win when the defender routs")
	}
	src.assertAllUsed()
	if def.Unit.Count != 1 {
		t.Fatalf("defender count = %d, want 1 (one scripted kill, none in pursuit)", def.Unit.Count)
	}

	looted := int(500 * CombatTuning.BootyShare[model.TerrainOcean])
	if want := 1000 + looted; att.Unit.Silver != want || sea.Place.PeasantSilver != 0 {
		t.Errorf("at sea: victor %d (want %d), peasants %d (want 0, rest sinks)", att.Unit.Silver, want, sea.Place.PeasantSilver)
	}
	if !strings.Contains(r.reports.EngineLog(), "lost at sea 200") {
		t.Errorf("engine log missing the sunk remainder:\n%s", r.reports.EngineLog())
	}
}
