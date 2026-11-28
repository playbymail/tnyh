package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/playbymail/tnyh/internal/model"
	"github.com/playbymail/tnyh/internal/orders"
)

type mapFile struct {
	Places []*model.Entity `json:"places"`
}

type entitiesFile struct {
	Entities []*model.Entity `json:"entities"`
}

// TurnDir returns the canonical turn directory path (<baseDir>/turn-NNNN).
func TurnDir(baseDir string, turn int) string {
	return filepath.Join(baseDir, fmt.Sprintf("turn-%04d", turn))
}

// LoadTurn reads meta.json, map.json, and entities.json from turnDir and validates the state.
func LoadTurn(turnDir string) (*model.State, error) {
	var meta model.Meta
	if err := readJSONFile(filepath.Join(turnDir, "meta.json"), &meta); err != nil {
		return nil, fmt.Errorf("read meta.json: %w", err)
	}

	var mf mapFile
	if err := readJSONFile(filepath.Join(turnDir, "map.json"), &mf); err != nil {
		return nil, fmt.Errorf("read map.json: %w", err)
	}

	var ef entitiesFile
	if err := readJSONFile(filepath.Join(turnDir, "entities.json"), &ef); err != nil {
		return nil, fmt.Errorf("read entities.json: %w", err)
	}

	state := model.NewState(meta)
	for _, p := range mf.Places {
		if p == nil {
			continue
		}
		if p.Kind == "" {
			p.Kind = model.KindPlace
		}
		if _, dup := state.Entities[p.ID]; dup {
			return nil, fmt.Errorf("duplicate entity id %d in map.json", p.ID)
		}
		state.Entities[p.ID] = p
	}
	for _, e := range ef.Entities {
		if e == nil {
			continue
		}
		if _, dup := state.Entities[e.ID]; dup {
			return nil, fmt.Errorf("duplicate entity id %d in entities.json", e.ID)
		}
		state.Entities[e.ID] = e
	}

	if err := ValidateState(state); err != nil {
		return nil, fmt.Errorf("validate state: %w", err)
	}
	return state, nil
}

// SaveTurn validates and writes meta.json, map.json, and entities.json into turnDir,
// ensuring orders/ and reports/ subdirectories exist.
func SaveTurn(turnDir string, state *model.State) error {
	if err := ValidateState(state); err != nil {
		return fmt.Errorf("validate state before save: %w", err)
	}

	for _, dir := range []string{
		turnDir,
		filepath.Join(turnDir, "orders"),
		filepath.Join(turnDir, "reports"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create dir %s: %w", dir, err)
		}
	}

	var places []*model.Entity
	var entities []*model.Entity
	for _, id := range state.SortedEntityIDs() {
		e := state.Entities[id]
		if e.Kind == model.KindPlace {
			places = append(places, e)
		} else {
			entities = append(entities, e)
		}
	}
	if places == nil {
		places = []*model.Entity{}
	}
	if entities == nil {
		entities = []*model.Entity{}
	}

	if err := writeJSONFile(filepath.Join(turnDir, "meta.json"), state.Meta); err != nil {
		return fmt.Errorf("write meta.json: %w", err)
	}
	if err := writeJSONFile(filepath.Join(turnDir, "map.json"), mapFile{Places: places}); err != nil {
		return fmt.Errorf("write map.json: %w", err)
	}
	if err := writeJSONFile(filepath.Join(turnDir, "entities.json"), entitiesFile{Entities: entities}); err != nil {
		return fmt.Errorf("write entities.json: %w", err)
	}
	return nil
}

// LoadCharacterDesigns reads all *.json character design files from <turnDir>/characters/, sorted by filename.
func LoadCharacterDesigns(turnDir string) ([]orders.CharacterDesign, error) {
	charDir := filepath.Join(turnDir, "characters")
	entries, err := os.ReadDir(charDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read characters dir: %w", err)
	}

	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		names = append(names, entry.Name())
	}
	slices.Sort(names)

	designs := make([]orders.CharacterDesign, 0, len(names))
	for _, name := range names {
		var d orders.CharacterDesign
		if err := readJSONFile(filepath.Join(charDir, name), &d); err != nil {
			return nil, fmt.Errorf("read character %s: %w", name, err)
		}
		designs = append(designs, d)
	}
	return designs, nil
}

// LoadOrderFiles reads and parses all orders/p<player_id>.txt files in turnDir, sorted by PlayerID.
func LoadOrderFiles(turnDir string) ([]*model.ParsedOrderFile, error) {
	ordersDir := filepath.Join(turnDir, "orders")
	entries, err := os.ReadDir(ordersDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read orders dir: %w", err)
	}

	type orderFileEntry struct {
		playerID model.EntityID
		path     string
	}
	var files []orderFileEntry
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".txt") {
			continue
		}
		playerID, ok := orders.ParsePlayerFilename(entry.Name())
		if !ok {
			return nil, fmt.Errorf("unexpected order filename %q (expected p<player_id>.txt)", entry.Name())
		}
		files = append(files, orderFileEntry{
			playerID: playerID,
			path:     filepath.Join(ordersDir, entry.Name()),
		})
	}
	slices.SortFunc(files, func(a, b orderFileEntry) int {
		return int(a.playerID - b.playerID)
	})

	parsed := make([]*model.ParsedOrderFile, 0, len(files))
	for _, f := range files {
		raw, err := os.ReadFile(f.path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", f.path, err)
		}
		pf, err := orders.ParseOrderFile(f.playerID, string(raw))
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", filepath.Base(f.path), err)
		}
		parsed = append(parsed, pf)
	}
	return parsed, nil
}

// WriteReports writes UTF-8 player turn reports (reports/p<player_id>.txt) and reports/engine.log.
func WriteReports(turnDir string, playerReports map[model.EntityID]string, engineLog string) error {
	reportsDir := filepath.Join(turnDir, "reports")
	if err := os.MkdirAll(reportsDir, 0o755); err != nil {
		return fmt.Errorf("create reports dir: %w", err)
	}

	playerIDs := make([]model.EntityID, 0, len(playerReports))
	for id := range playerReports {
		playerIDs = append(playerIDs, id)
	}
	slices.Sort(playerIDs)

	for _, id := range playerIDs {
		filename := filepath.Join(reportsDir, fmt.Sprintf("p%d.txt", id))
		if err := os.WriteFile(filename, []byte(playerReports[id]), 0o644); err != nil {
			return fmt.Errorf("write report %s: %w", filename, err)
		}
	}

	logPath := filepath.Join(reportsDir, "engine.log")
	if err := os.WriteFile(logPath, []byte(engineLog), 0o644); err != nil {
		return fmt.Errorf("write engine.log: %w", err)
	}
	return nil
}

func readJSONFile(path string, dst any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

func writeJSONFile(path string, src any) error {
	data, err := json.MarshalIndent(src, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
