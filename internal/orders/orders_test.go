package orders

import (
	"math/rand/v2"
	"testing"

	"github.com/playbymail/tnyh/internal/model"
)

func TestParsePlayerFilename(t *testing.T) {
	id, ok := ParsePlayerFilename("orders/p101.txt")
	if !ok || id != 101 {
		t.Fatalf("got (%d, %v), want (101, true)", id, ok)
	}
	for _, bad := range []string{"101.txt", "p0.txt", "pabc.txt", "p101.json", "p.txt"} {
		if _, ok := ParsePlayerFilename(bad); ok {
			t.Errorf("expected %q to fail ParsePlayerFilename", bad)
		}
	}
}

func TestParseOrderFile_ExpansionCancelNamesAndWarnings(t *testing.T) {
	input := `
Entity 101, Conan the Copyright
Orders: 3
cancel
drop 102
move 1 2 3 2
23 2 5

Entity 102, Sendya
Orders: 2
garrison 1
tax 2 3

Names:
101 The Raptors
`
	pf, err := ParseOrderFile(101, input)
	if err != nil {
		t.Fatalf("ParseOrderFile error: %v", err)
	}
	if len(pf.Warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", pf.Warnings)
	}
	if len(pf.Blocks) != 2 {
		t.Fatalf("got %d blocks, want 2", len(pf.Blocks))
	}

	b0 := pf.Blocks[0]
	if b0.EntityID != 101 || !b0.Cancel {
		t.Fatalf("block 0 header mismatch: %+v", b0)
	}
	// drop 102 (1) + move 1 2 3 2 (expanded to 4) + 23 2 5 (1) = 6 orders
	if len(b0.Orders) != 6 {
		t.Fatalf("got %d orders in block 0, want 6: %+v", len(b0.Orders), b0.Orders)
	}
	wantDirs := []int{1, 2, 3, 2}
	for i, d := range wantDirs {
		ord := b0.Orders[1+i]
		if ord.Command != model.CmdMove || ord.Params[0] != d {
			t.Errorf("expanded move[%d] = %+v, want MOVE %d", i, ord, d)
		}
	}
	if b0.Orders[5].Command != model.CmdPillage || b0.Orders[5].Verb != "" {
		t.Errorf("numeric 23 order = %+v, want CmdPillage with empty verb for disambiguation", b0.Orders[5])
	}

	b1 := pf.Blocks[1]
	if len(b1.Orders) != 2 {
		t.Fatalf("got %d orders in block 1, want 2", len(b1.Orders))
	}
	if b1.Orders[0].Command != model.CmdGarrison || b1.Orders[0].Params[0] != 1 {
		t.Errorf("garrison order = %+v", b1.Orders[0])
	}
	if b1.Orders[1].Command != model.CmdPillage || b1.Orders[1].Verb != "TAX" {
		t.Errorf("tax order = %+v", b1.Orders[1])
	}

	if len(pf.Names) != 1 || pf.Names[0].CreatorID != 101 || pf.Names[0].Name != "The Raptors" {
		t.Errorf("names = %+v", pf.Names)
	}
}

func TestApplyCharacterDesign(t *testing.T) {
	state := model.NewState(model.Meta{
		Turn:         0,
		Year:         1,
		Lune:         1,
		NextEntityID: 100,
		CapitalID:    1,
	})
	state.Entities[1] = &model.Entity{
		ID:   1,
		Name: "Golden City",
		Kind: model.KindPlace,
		Place: &model.PlaceData{
			Terrain: model.TerrainCity,
		},
	}

	// No skill >= 9 -> 8000 silver bonus.
	ent, err := ApplyCharacterDesign(state, CharacterDesign{
		Name:  "Marcus",
		Armor: 2,
		Skills: map[model.SkillID]int{
			model.SkillTrading:     8,
			model.SkillCourtliness: 7,
			model.SkillOratory:     5,
			model.SkillLore:        5,
		},
	}, rand.New(rand.NewPCG(1, 2)))
	if err != nil {
		t.Fatalf("ApplyCharacterDesign failed: %v", err)
	}
	if ent.ID != 100 || ent.Silver() != BonusStartingSilver || ent.DefaultAttitude != model.AttitudeNeutral {
		t.Fatalf("unexpected created entity: id=%d silver=%d att=%v", ent.ID, ent.Silver(), ent.DefaultAttitude)
	}

	// Skill == 10 -> 4000 base silver.
	ent2, err := ApplyCharacterDesign(state, CharacterDesign{
		Name:     "Conan",
		Armor:    3,
		Attitude: model.AttitudeFriendly,
		Skills: map[model.SkillID]int{
			model.SkillMelee:   10,
			model.SkillCavalry: 8,
			model.SkillStealth: 7,
		},
	}, nil)
	if err != nil {
		t.Fatalf("ApplyCharacterDesign 2 failed: %v", err)
	}
	if ent2.ID != 101 || ent2.Silver() != BaseStartingSilver {
		t.Fatalf("unexpected entity 2: id=%d silver=%d", ent2.ID, ent2.Silver())
	}

	// Invalid: >25 points
	if _, err := ApplyCharacterDesign(state, CharacterDesign{
		Name:   "Bad",
		Armor:  3,
		Skills: map[model.SkillID]int{model.SkillMelee: 10, model.SkillArchery: 10, model.SkillStealth: 6},
	}, nil); err == nil {
		t.Fatalf("expected error for 26 skill points")
	}
}
