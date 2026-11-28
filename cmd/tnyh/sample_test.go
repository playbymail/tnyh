package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/playbymail/tnyh/internal/store"
)

func TestSampleScenarioCLIWorkflow(t *testing.T) {
	dir := t.TempDir()
	if err := WriteSampleScenario(dir); err != nil {
		t.Fatalf("WriteSampleScenario: %v", err)
	}
	if err := cmdValidate([]string{"--dir", dir, "--turn", "0"}); err != nil {
		t.Fatalf("validate turn 0: %v", err)
	}
	if err := cmdRun([]string{"--dir", dir, "--turn", "0"}); err != nil {
		t.Fatalf("run turn 0: %v", err)
	}
	if err := cmdValidate([]string{"--dir", dir, "--turn", "1"}); err != nil {
		t.Fatalf("validate turn 1: %v", err)
	}

	for _, name := range []string{"p101.txt", "p201.txt", "p400.txt", "engine.log"} {
		p := filepath.Join(store.TurnDir(dir, 0), "reports", name)
		if info, err := os.Stat(p); err != nil || info.Size() == 0 {
			t.Errorf("expected non-empty report %s, err=%v", name, err)
		}
	}

	// Run turn 1 with no new orders to ensure multi-turn STUDY completes cleanly.
	if err := cmdRun([]string{"--dir", dir, "--turn", "1"}); err != nil {
		t.Fatalf("run turn 1: %v", err)
	}
	state2, err := store.LoadTurn(store.TurnDir(dir, 2))
	if err != nil {
		t.Fatalf("load turn 2: %v", err)
	}
	if state2.Meta.Turn != 2 || state2.Meta.Lune != 3 {
		t.Fatalf("expected turn 2 lune 3, got %+v", state2.Meta)
	}
	if state2.Entities[201].ActiveOrder != nil {
		t.Fatalf("expected Lady Vex STUDY to finish in turn 1, still active: %+v", state2.Entities[201].ActiveOrder)
	}
}
