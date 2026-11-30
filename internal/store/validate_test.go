package store

import (
	"strings"
	"testing"

	"github.com/playbymail/tnyh/internal/model"
)

func validBaseState() *model.State {
	s := model.NewState(model.Meta{
		Turn:         0,
		Year:         1,
		Lune:         1,
		RNGSeed:      1,
		NextEntityID: 200,
		CapitalID:    1,
	})
	s.Entities[1] = &model.Entity{
		ID: 1, Name: "City", Kind: model.KindPlace,
		Place: &model.PlaceData{Terrain: model.TerrainCity},
	}
	s.Entities[2] = &model.Entity{
		ID: 2, Name: "Plains", Kind: model.KindPlace,
		Place: &model.PlaceData{Terrain: model.TerrainSteppe},
	}
	s.Entities[100] = &model.Entity{
		ID: 100, Name: "Lord", Kind: model.KindUnit, Location: 1,
		Unit: &model.UnitData{Count: 1, Armor: 3, IsPlayer: true},
	}
	return s
}

func TestValidateState_Invariants(t *testing.T) {
	if err := ValidateState(validBaseState()); err != nil {
		t.Fatalf("expected valid base state, got %v", err)
	}

	// Subordinate limit (>5)
	s := validBaseState()
	for i := 1; i <= 6; i++ {
		id := model.EntityID(100 + i)
		s.Entities[id] = &model.Entity{
			ID: id, Name: "Sub" + string(rune('A'+i)), Kind: model.KindUnit, Location: 1, Lord: 100,
			Unit: &model.UnitData{Count: 1, Armor: 2},
		}
	}
	if err := ValidateState(s); err == nil || !strings.Contains(err.Error(), "direct subordinates") {
		t.Fatalf("expected subordinate limit error, got %v", err)
	}

	// Stack location mismatch
	s2 := validBaseState()
	s2.Entities[101] = &model.Entity{
		ID: 101, Name: "Follower", Kind: model.KindUnit, Location: 2, StackParent: 100,
		Unit: &model.UnitData{Count: 1, Armor: 2},
	}
	if err := ValidateState(s2); err == nil || !strings.Contains(err.Error(), "does not match stack parent") {
		t.Fatalf("expected stack location mismatch error, got %v", err)
	}

	// Lord cycle
	s3 := validBaseState()
	s3.Entities[101] = &model.Entity{
		ID: 101, Name: "A", Kind: model.KindUnit, Location: 1, Lord: 102,
		Unit: &model.UnitData{Count: 1, Armor: 2},
	}
	s3.Entities[102] = &model.Entity{
		ID: 102, Name: "B", Kind: model.KindUnit, Location: 1, Lord: 101,
		Unit: &model.UnitData{Count: 1, Armor: 2},
	}
	if err := ValidateState(s3); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("expected lord cycle error, got %v", err)
	}

	// Negative Thing.Count
	s4 := validBaseState()
	s4.Entities[105] = &model.Entity{
		ID: 105, Name: "BadHorses", Kind: model.KindThing, Location: 1,
		Thing: &model.ThingData{CommodityID: model.CommodityHorse, Count: -1},
	}
	if err := ValidateState(s4); err == nil || !strings.Contains(err.Error(), "thing count") {
		t.Fatalf("expected negative thing count error, got %v", err)
	}

	// Out-of-range Place.Damage
	s5 := validBaseState()
	s5.Entities[1].Place.Damage = model.MaxPlaceDamage + 1
	if err := ValidateState(s5); err == nil || !strings.Contains(err.Error(), "place damage") {
		t.Fatalf("expected place damage error, got %v", err)
	}

	// Negative Place.PeasantSilver
	s5b := validBaseState()
	s5b.Entities[1].Place.PeasantSilver = -1
	if err := ValidateState(s5b); err == nil || !strings.Contains(err.Error(), "peasant silver") {
		t.Fatalf("expected peasant silver error, got %v", err)
	}

	// Negative Unit.MercenarySalary
	s6 := validBaseState()
	s6.Entities[100].Unit.MercenarySalary = -10
	if err := ValidateState(s6); err == nil || !strings.Contains(err.Error(), "mercenary salary") {
		t.Fatalf("expected mercenary salary error, got %v", err)
	}

	// Negative Unit.ContractLunes
	s7 := validBaseState()
	s7.Entities[100].Unit.ContractLunes = -1
	if err := ValidateState(s7); err == nil || !strings.Contains(err.Error(), "contract lunes") {
		t.Fatalf("expected contract lunes error, got %v", err)
	}
}
