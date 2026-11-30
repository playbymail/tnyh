package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/playbymail/tnyh/internal/engine"
	"github.com/playbymail/tnyh/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "init-sample":
		err = cmdInitSample(os.Args[2:])
	case "run":
		err = cmdRun(os.Args[2:])
	case "validate":
		err = cmdValidate(os.Args[2:])
	case "play":
		err = cmdPlay(os.Args[2:])
	case "-h", "--help", "help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `Usage: tnyh <command> [flags]

Commands:
  init-sample  Create a runnable sample scenario in <dir>/turn-0000
  run          Process a turn from <dir>/turn-NNNN and write reports + turn-(NNNN+1)
  validate     Validate JSON state and invariants in <dir>/turn-NNNN
  play         Run a JSONL script that builds a world, runs turns, and checks the results
`)
}

func cmdInitSample(args []string) error {
	fs := flag.NewFlagSet("init-sample", flag.ContinueOnError)
	dir := fs.String("dir", "sample-game", "target game directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := WriteSampleScenario(*dir); err != nil {
		return err
	}
	fmt.Printf("Initialized sample scenario in %s\n", store.TurnDir(*dir, 0))
	fmt.Printf("Run turn 0 with: tnyh run --dir %s --turn 0\n", *dir)
	return nil
}

func cmdValidate(args []string) error {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	dir := fs.String("dir", "sample-game", "game directory")
	turn := fs.Int("turn", 0, "turn number to validate")
	if err := fs.Parse(args); err != nil {
		return err
	}
	turnDir := store.TurnDir(*dir, *turn)
	state, err := store.LoadTurn(turnDir)
	if err != nil {
		return err
	}
	fmt.Printf("Valid: %s (Turn %d, Year %d, Lune %d, %d entities)\n",
		turnDir, state.Meta.Turn, state.Meta.Year, state.Meta.Lune, len(state.Entities))
	return nil
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	dir := fs.String("dir", "sample-game", "game directory")
	turn := fs.Int("turn", 0, "turn number to process")
	if err := fs.Parse(args); err != nil {
		return err
	}

	turnDir := store.TurnDir(*dir, *turn)
	nextTurnDir := store.TurnDir(*dir, *turn+1)

	state, err := store.LoadTurn(turnDir)
	if err != nil {
		return fmt.Errorf("load %s: %w", turnDir, err)
	}
	chars, err := store.LoadCharacterDesigns(turnDir)
	if err != nil {
		return fmt.Errorf("load characters: %w", err)
	}
	orderFiles, err := store.LoadOrderFiles(turnDir)
	if err != nil {
		return fmt.Errorf("load orders: %w", err)
	}

	res, err := engine.RunTurn(state, chars, orderFiles)
	if err != nil {
		return fmt.Errorf("run turn %d: %w", *turn, err)
	}

	if err := store.WriteReports(turnDir, res.PlayerReports, res.EngineLog); err != nil {
		return fmt.Errorf("write reports: %w", err)
	}
	if err := store.SaveTurn(nextTurnDir, res.State); err != nil {
		return fmt.Errorf("save next turn: %w", err)
	}

	fmt.Printf("Processed turn %d -> wrote %d player report(s) + engine.log to %s/reports and state to %s\n",
		*turn, len(res.PlayerReports), turnDir, nextTurnDir)
	return nil
}
