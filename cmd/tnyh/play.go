package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/playbymail/tnyh/internal/engine"
	"github.com/playbymail/tnyh/internal/model"
	"github.com/playbymail/tnyh/internal/orders"
	"github.com/playbymail/tnyh/internal/store"
)

var (
	// errPlayFailed is returned by play when a command of the script failed; its JSON result says why.
	errPlayFailed = errors.New("play: a command failed")
	// errBad marks a malformed command: bad JSON, a missing or unknown member, or a missing world or entity.
	errBad = errors.New("bad command")
	// errExpect marks a command that ran but did not satisfy an assertion.
	errExpect = errors.New("not as expected")
)

// playResult is what play prints for one command, as one line of JSON.
type playResult struct {
	Line  int    `json:"line"`
	Do    string `json:"do,omitempty"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	// Outcome summarizes what the command did, or the report line an assert_report matched.
	Outcome string `json:"outcome,omitempty"`
	// Turn, Year, and Lune are the world's calendar after the command; Turn is the next turn to run.
	Turn int `json:"turn"`
	Year int `json:"year,omitzero"`
	Lune int `json:"lune,omitzero"`
	// Warnings are non-fatal order parser warnings.
	Warnings []string `json:"warnings,omitempty"`
	// Reports lists the players that received a report from a run.
	Reports []model.EntityID `json:"reports,omitempty"`
	// Lines are the report lines a report command printed.
	Lines []string `json:"lines,omitempty"`
	// Entity is the entity a show command printed.
	Entity *model.Entity `json:"entity,omitempty"`
}

// player runs script commands in order against one in-memory world.
type player struct {
	state    *model.State
	chars    []orders.CharacterDesign
	orders   []*model.ParsedOrderFile
	last     *engine.TurnResult // result of the most recent turn run
	lastTurn int                // turn number the most recent run processed
}

var playCommands = map[string]func(p *player, raw []byte, res *playResult) error{
	"world":         (*player).world,
	"sample":        (*player).sample,
	"load":          (*player).load,
	"save":          (*player).save,
	"seed":          (*player).seed,
	"entity":        (*player).entity,
	"character":     (*player).character,
	"orders":        (*player).ordersCmd,
	"run":           (*player).run,
	"show":          (*player).show,
	"assert_meta":   (*player).assertMeta,
	"assert_entity": (*player).assertEntity,
	"assert_place":  (*player).assertPlace,
	"assert_report": (*player).assertReport,
	"report":        (*player).report,
}

// cmdPlay runs JSONL play scripts against os.Stdin and os.Stdout.
func cmdPlay(args []string) error {
	return play(args, os.Stdin, os.Stdout, os.Stderr)
}

// play builds a world, queues orders, runs turns, and checks state and reports from a script
// with one JSON command per line, printing one deterministic JSON result per command.
// It stops at the first failing command unless -keep-going is set.
func play(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("play", flag.ContinueOnError)
	fs.SetOutput(stderr)
	keepGoing := fs.Bool("keep-going", false, "continue running the script after a command fails")
	fs.Usage = func() {
		fmt.Fprint(stderr, `Usage: tnyh play [flags] [script.jsonl ...]

Reads commands, one JSON object to a line, from script files (or stdin when none
are named, or "-"), and prints one JSON object for each. Blank lines and lines
starting with # or // are skipped. See cmd/tnyh/README.md for every command.

Commands:
  {"do":"world","seed":7,"capital":1}                start an empty world (also year, lune, turn)
  {"do":"sample"}                                    start from the init-sample world
  {"do":"load","dir":"games/x","turn":3}             start from a saved snapshot
  {"do":"entity","entity":{"id":2,"name":"Plains","kind":"place","place":{...}}}
  {"do":"character","design":{"name":"Marcus","armor":2,"skills":{"8":25}}}
  {"do":"orders","player":101,"lines":["Entity 101, Warlord","move 3"]}
  {"do":"seed","seed":42}                            {"do":"run"} or {"do":"run","times":3}
  {"do":"show","id":101}                             {"do":"save","dir":"/tmp/game"}
  {"do":"assert_meta","turn":1,"lune":2}
  {"do":"assert_entity","id":101,"location":3,"count_min":1,"dead":false}
  {"do":"assert_place","id":3,"lord":101,"peasant_silver_min":1}
  {"do":"assert_report","player":101,"contains":"Battle outcome","lacks":"Killed"}
  {"do":"assert_report","engine_log":true,"contains":"Naval battle"}
  {"do":"report","player":101,"grep":"105: Day"}      print matching report lines (no check)
Every command also accepts "comment" and "expect_error".

Flags:
`)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}

	inputs := []io.Reader{stdin}
	if fs.NArg() > 0 {
		inputs = nil
		for _, name := range fs.Args() {
			if name == "-" {
				inputs = append(inputs, stdin)
				continue
			}
			f, err := os.Open(name)
			if err != nil {
				return fmt.Errorf("play: %w", err)
			}
			defer f.Close()
			inputs = append(inputs, f)
		}
	}

	p := &player{}
	failed, line := false, 0
	for _, in := range inputs {
		lines := bufio.NewScanner(in)
		lines.Buffer(nil, 4<<20)
		for lines.Scan() {
			line++
			raw := strings.TrimSpace(lines.Text())
			if raw == "" || strings.HasPrefix(raw, "#") || strings.HasPrefix(raw, "//") {
				continue
			}
			res := p.exec(line, []byte(raw))
			out, err := json.Marshal(res)
			if err != nil {
				return err
			}
			if _, err := stdout.Write(append(out, '\n')); err != nil {
				return err
			}
			if !res.OK {
				failed = true
				if !*keepGoing {
					return errPlayFailed
				}
			}
		}
		if err := lines.Err(); err != nil {
			return fmt.Errorf("play: %w", err)
		}
	}
	if failed {
		return errPlayFailed
	}
	return nil
}

// exec runs one command and checks its expect_error.
func (p *player) exec(line int, raw []byte) *playResult {
	res := &playResult{Line: line}
	var head struct {
		Do          string `json:"do"`
		ExpectError string `json:"expect_error"`
	}
	err := json.Unmarshal(raw, &head)
	if err != nil {
		err = fmt.Errorf("%w: %w", errBad, err)
	} else {
		res.Do = head.Do
		if do, ok := playCommands[head.Do]; ok {
			err = do(p, raw, res)
		} else {
			err = fmt.Errorf("%w: do %q: want one of %s", errBad, head.Do,
				strings.Join(slices.Sorted(maps.Keys(playCommands)), ", "))
		}
	}
	if p.state != nil {
		res.Turn, res.Year, res.Lune = p.state.Meta.Turn, p.state.Meta.Year, p.state.Meta.Lune
	}

	if head.ExpectError != "" {
		switch {
		case err == nil:
			err = fmt.Errorf("%w: expected an error containing %q, got none", errExpect, head.ExpectError)
		case !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(head.ExpectError)):
			err = fmt.Errorf("%w: error %q does not contain %q", errExpect, err, head.ExpectError)
		default:
			res.OK, res.Outcome = true, err.Error()
			return res
		}
	}
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.OK = true
	return res
}

// decode decodes one command, rejecting unknown members at every level.
func decode[T any](raw []byte) (*T, error) {
	cmd := new(T)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(cmd); err != nil {
		return nil, fmt.Errorf("%w: %w", errBad, err)
	}
	return cmd, nil
}

// common holds the members every command accepts; run handles expect_error.
type common struct {
	Do          string `json:"do"`
	Comment     string `json:"comment,omitempty"`
	ExpectError string `json:"expect_error,omitempty"`
}

func (p *player) needWorld() error {
	if p.state == nil {
		return fmt.Errorf("%w: no world: start the script with world, sample, or load", errBad)
	}
	return nil
}

// reset replaces the world and forgets queued input and the last run.
func (p *player) reset(s *model.State) {
	*p = player{state: s}
}

// --- World setup ---

func (p *player) world(raw []byte, res *playResult) error {
	cmd, err := decode[struct {
		common
		Seed    int64          `json:"seed"`
		Turn    int            `json:"turn"`
		Year    int            `json:"year"`
		Lune    int            `json:"lune"`
		Capital model.EntityID `json:"capital"`
	}](raw)
	if err != nil {
		return err
	}
	meta := model.Meta{Turn: cmd.Turn, Year: max(1, cmd.Year), Lune: max(1, cmd.Lune), RNGSeed: cmd.Seed, NextEntityID: 1, CapitalID: cmd.Capital}
	p.reset(model.NewState(meta))
	res.Outcome = "started an empty world"
	return nil
}

func (p *player) sample(raw []byte, res *playResult) error {
	if _, err := decode[common](raw); err != nil {
		return err
	}
	p.reset(BuildSampleState())
	res.Outcome = fmt.Sprintf("loaded the sample world (%d entities)", len(p.state.Entities))
	return nil
}

func (p *player) load(raw []byte, res *playResult) error {
	cmd, err := decode[struct {
		common
		Dir  string `json:"dir"`
		Turn int    `json:"turn"`
	}](raw)
	if err != nil {
		return err
	}
	if cmd.Dir == "" {
		return fmt.Errorf("%w: load needs dir", errBad)
	}
	turnDir := store.TurnDir(cmd.Dir, cmd.Turn)
	s, err := store.LoadTurn(turnDir)
	if err != nil {
		return err
	}
	chars, err := store.LoadCharacterDesigns(turnDir)
	if err != nil {
		return err
	}
	files, err := store.LoadOrderFiles(turnDir)
	if err != nil {
		return err
	}
	p.reset(s)
	p.chars, p.orders = chars, files
	res.Outcome = fmt.Sprintf("loaded %s (%d entities, %d characters, %d order files)", turnDir, len(s.Entities), len(chars), len(files))
	return nil
}

// save writes the world as <dir>/turn-NNNN, and the last run's reports into the turn it processed.
func (p *player) save(raw []byte, res *playResult) error {
	cmd, err := decode[struct {
		common
		Dir string `json:"dir"`
	}](raw)
	if err != nil {
		return err
	}
	if err := p.needWorld(); err != nil {
		return err
	}
	if cmd.Dir == "" {
		return fmt.Errorf("%w: save needs dir", errBad)
	}
	turnDir := store.TurnDir(cmd.Dir, p.state.Meta.Turn)
	if err := store.SaveTurn(turnDir, p.state); err != nil {
		return err
	}
	res.Outcome = "saved " + turnDir
	if p.last != nil {
		reportDir := store.TurnDir(cmd.Dir, p.lastTurn)
		if err := store.WriteReports(reportDir, p.last.PlayerReports, p.last.EngineLog); err != nil {
			return err
		}
		res.Outcome += " and the reports of " + reportDir
	}
	return nil
}

func (p *player) seed(raw []byte, res *playResult) error {
	cmd, err := decode[struct {
		common
		Seed int64 `json:"seed"`
	}](raw)
	if err != nil {
		return err
	}
	if err := p.needWorld(); err != nil {
		return err
	}
	p.state.Meta.RNGSeed = cmd.Seed
	res.Outcome = fmt.Sprintf("seed %d", cmd.Seed)
	return nil
}

// entity adds an entity, or replaces the one with the same ID, using the map.json/entities.json schema.
func (p *player) entity(raw []byte, res *playResult) error {
	cmd, err := decode[struct {
		common
		Entity *model.Entity `json:"entity"`
	}](raw)
	if err != nil {
		return err
	}
	if err := p.needWorld(); err != nil {
		return err
	}
	e := cmd.Entity
	if e == nil || e.ID <= 0 {
		return fmt.Errorf("%w: entity needs a positive id", errBad)
	}
	if e.Kind == "" {
		return fmt.Errorf("%w: entity %d needs a kind", errBad, e.ID)
	}
	verb := "added"
	if _, ok := p.state.Entities[e.ID]; ok {
		verb = "replaced"
	}
	p.state.Entities[e.ID] = e
	p.state.Meta.NextEntityID = max(p.state.Meta.NextEntityID, e.ID+1)
	res.Outcome = fmt.Sprintf("%s %s %s [%d]", verb, e.Kind, e.Name, e.ID)
	return nil
}

// --- Turn input and running ---

func (p *player) character(raw []byte, res *playResult) error {
	cmd, err := decode[struct {
		common
		Design *orders.CharacterDesign `json:"design"`
	}](raw)
	if err != nil {
		return err
	}
	if err := p.needWorld(); err != nil {
		return err
	}
	if cmd.Design == nil {
		return fmt.Errorf("%w: character needs a design", errBad)
	}
	if err := orders.ValidateCharacterDesign(*cmd.Design); err != nil {
		return err
	}
	p.chars = append(p.chars, *cmd.Design)
	res.Outcome = fmt.Sprintf("queued character %q for the next run", cmd.Design.Name)
	return nil
}

// ordersCmd queues one player's order file (spec/io.md §3) for the next run, one element per line.
func (p *player) ordersCmd(raw []byte, res *playResult) error {
	cmd, err := decode[struct {
		common
		Player model.EntityID `json:"player"`
		Lines  []string       `json:"lines"`
	}](raw)
	if err != nil {
		return err
	}
	if err := p.needWorld(); err != nil {
		return err
	}
	if cmd.Player <= 0 || len(cmd.Lines) == 0 {
		return fmt.Errorf("%w: orders needs player and lines", errBad)
	}
	pf, err := orders.ParseOrderFile(cmd.Player, strings.Join(cmd.Lines, "\n")+"\n")
	if err != nil {
		return err
	}
	p.orders = append(p.orders, pf)
	res.Warnings = pf.Warnings
	res.Outcome = fmt.Sprintf("queued orders for %d entities of player %d for the next run", len(pf.Blocks), cmd.Player)
	return nil
}

// run processes turns. Queued characters and orders go into the first; later turns get none.
func (p *player) run(raw []byte, res *playResult) error {
	cmd, err := decode[struct {
		common
		Times int `json:"times"`
	}](raw)
	if err != nil {
		return err
	}
	if err := p.needWorld(); err != nil {
		return err
	}
	if cmd.Times < 0 || cmd.Times > 100 {
		return fmt.Errorf("%w: times %d: want 1 to 100", errBad, cmd.Times)
	}
	if err := store.ValidateState(p.state); err != nil {
		return fmt.Errorf("%w: world before the run: %w", errBad, err)
	}
	for range max(1, cmd.Times) {
		turn := p.state.Meta.Turn
		before, err := cloneState(p.state)
		if err != nil {
			return err
		}
		// RunTurn mutates the world in place; a failed turn leaves it as it was, as tnyh run does by not saving.
		result, err := engine.RunTurn(p.state, p.chars, p.orders)
		p.chars, p.orders = nil, nil
		// After a failed turn, assert_report must not read an earlier turn's reports.
		if err != nil {
			p.state, p.last = before, nil
			return fmt.Errorf("run turn %d: %w", turn, err)
		}
		if err := store.ValidateState(result.State); err != nil {
			p.state, p.last = before, nil
			return fmt.Errorf("turn %d produced an invalid state: %w", turn, err)
		}
		p.state, p.last, p.lastTurn = result.State, result, turn
	}
	res.Reports = slices.Sorted(maps.Keys(p.last.PlayerReports))
	res.Outcome = fmt.Sprintf("ran turn %d", p.lastTurn)
	return nil
}

// cloneState deep-copies s through the snapshot JSON schema.
func cloneState(s *model.State) (*model.State, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	c := new(model.State)
	if err := json.Unmarshal(raw, c); err != nil {
		return nil, err
	}
	return c, nil
}

// --- Inspection ---

func (p *player) lookup(id model.EntityID) (*model.Entity, error) {
	if err := p.needWorld(); err != nil {
		return nil, err
	}
	e, ok := p.state.Entities[id]
	if !ok {
		return nil, fmt.Errorf("%w: no entity %d", errBad, id)
	}
	return e, nil
}

func (p *player) show(raw []byte, res *playResult) error {
	cmd, err := decode[struct {
		common
		ID model.EntityID `json:"id"`
	}](raw)
	if err != nil {
		return err
	}
	res.Entity, err = p.lookup(cmd.ID)
	return err
}

// checks collects assertion mismatches so one failed command reports all of them.
type checks []string

func (c *checks) eq(name string, want *int, got int) {
	if want != nil && *want != got {
		*c = append(*c, fmt.Sprintf("%s is %d, want %d", name, got, *want))
	}
}

func (c *checks) min(name string, want *int, got int) {
	if want != nil && got < *want {
		*c = append(*c, fmt.Sprintf("%s is %d, want at least %d", name, got, *want))
	}
}

func (c *checks) max(name string, want *int, got int) {
	if want != nil && got > *want {
		*c = append(*c, fmt.Sprintf("%s is %d, want at most %d", name, got, *want))
	}
}

func (c checks) err(what string) error {
	if len(c) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %s: %s", errExpect, what, strings.Join(c, "; "))
}

// id converts an optional entity ID to an optional int for checks.
func id(v *model.EntityID) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}

func (p *player) assertMeta(raw []byte, res *playResult) error {
	cmd, err := decode[struct {
		common
		Turn *int `json:"turn"`
		Year *int `json:"year"`
		Lune *int `json:"lune"`
	}](raw)
	if err != nil {
		return err
	}
	if err := p.needWorld(); err != nil {
		return err
	}
	var c checks
	c.eq("turn", cmd.Turn, p.state.Meta.Turn)
	c.eq("year", cmd.Year, p.state.Meta.Year)
	c.eq("lune", cmd.Lune, p.state.Meta.Lune)
	return c.err("meta")
}

func (p *player) assertEntity(raw []byte, res *playResult) error {
	cmd, err := decode[struct {
		common
		ID          model.EntityID                    `json:"id"`
		Location    *model.EntityID                   `json:"location"`
		Lord        *model.EntityID                   `json:"lord"`
		StackParent *model.EntityID                   `json:"stack_parent_id"`
		Loyalty     *int                              `json:"loyalty"`
		Default     *model.Attitude                   `json:"default_attitude"`
		Attitudes   map[model.EntityID]model.Attitude `json:"attitudes"`
		Garrison    *bool                             `json:"garrison"`
		Pending     *int                              `json:"pending_orders"`
		Active      *string                           `json:"active_order"`
		ActiveLeft  *int                              `json:"active_days_left"`
		Count       *int                              `json:"count"`
		CountMin    *int                              `json:"count_min"`
		CountMax    *int                              `json:"count_max"`
		Silver      *int                              `json:"silver"`
		SilverMin   *int                              `json:"silver_min"`
		SilverMax   *int                              `json:"silver_max"`
		Morale      *int                              `json:"morale"`
		MoraleMin   *int                              `json:"morale_min"`
		MoraleMax   *int                              `json:"morale_max"`
		Armor       *int                              `json:"armor"`
		Dead        *bool                             `json:"dead"`
		Skills      map[model.SkillID]int             `json:"skills"`
	}](raw)
	if err != nil {
		return err
	}
	e, err := p.lookup(cmd.ID)
	if err != nil {
		return err
	}
	var c checks
	c.eq("location", id(cmd.Location), int(e.Location))
	c.eq("lord", id(cmd.Lord), int(e.Lord))
	c.eq("stack_parent_id", id(cmd.StackParent), int(e.StackParent))
	c.eq("loyalty", cmd.Loyalty, e.Loyalty)
	if cmd.Default != nil && *cmd.Default != e.DefaultAttitude {
		c = append(c, fmt.Sprintf("default_attitude is %s, want %s", e.DefaultAttitude, *cmd.Default))
	}
	if cmd.Garrison != nil && *cmd.Garrison != e.Garrison {
		c = append(c, fmt.Sprintf("garrison is %v, want %v", e.Garrison, *cmd.Garrison))
	}
	for _, target := range slices.Sorted(maps.Keys(cmd.Attitudes)) {
		if want, got := cmd.Attitudes[target], e.Attitudes[target]; want != got {
			c = append(c, fmt.Sprintf("attitude toward %d is %s, want %s", target, got, want))
		}
	}
	c.eq("pending_orders", cmd.Pending, len(e.PendingOrders))
	active, left := "", 0
	if e.ActiveOrder != nil {
		active, left = e.ActiveOrder.Order.DisplayVerb(), e.ActiveOrder.RemainingDays
	}
	if cmd.Active != nil && *cmd.Active != active {
		c = append(c, fmt.Sprintf("active_order is %q, want %q", active, *cmd.Active))
	}
	c.eq("active_days_left", cmd.ActiveLeft, left)
	c.eq("silver", cmd.Silver, e.Silver())
	c.min("silver", cmd.SilverMin, e.Silver())
	c.max("silver", cmd.SilverMax, e.Silver())
	unitFields := cmd.Count != nil || cmd.CountMin != nil || cmd.CountMax != nil || cmd.Morale != nil ||
		cmd.MoraleMin != nil || cmd.MoraleMax != nil || cmd.Armor != nil || cmd.Dead != nil || cmd.Skills != nil
	if unitFields && e.Unit == nil {
		return fmt.Errorf("%w: entity %d is a %s, not a unit", errBad, e.ID, e.Kind)
	}
	if e.Unit != nil {
		u := e.Unit
		c.eq("count", cmd.Count, u.Count)
		c.min("count", cmd.CountMin, u.Count)
		c.max("count", cmd.CountMax, u.Count)
		c.eq("morale", cmd.Morale, u.Morale)
		c.min("morale", cmd.MoraleMin, u.Morale)
		c.max("morale", cmd.MoraleMax, u.Morale)
		c.eq("armor", cmd.Armor, u.Armor)
		if cmd.Dead != nil && *cmd.Dead != u.Dead {
			c = append(c, fmt.Sprintf("dead is %v, want %v", u.Dead, *cmd.Dead))
		}
		for _, skill := range slices.Sorted(maps.Keys(cmd.Skills)) {
			want := cmd.Skills[skill]
			c.eq(fmt.Sprintf("skill %s", skill), &want, e.SkillLevel(skill))
		}
	}
	return c.err(fmt.Sprintf("%s [%d]", e.Name, e.ID))
}

func (p *player) assertPlace(raw []byte, res *playResult) error {
	cmd, err := decode[struct {
		common
		ID               model.EntityID  `json:"id"`
		Lord             *model.EntityID `json:"lord"`
		Loyalty          *int            `json:"loyalty"`
		Population       *int            `json:"population"`
		Walls            *int            `json:"walls"`
		Damage           *int            `json:"damage"`
		PeasantSilver    *int            `json:"peasant_silver"`
		PeasantSilverMin *int            `json:"peasant_silver_min"`
		PeasantSilverMax *int            `json:"peasant_silver_max"`
	}](raw)
	if err != nil {
		return err
	}
	e, err := p.lookup(cmd.ID)
	if err != nil {
		return err
	}
	if e.Place == nil {
		return fmt.Errorf("%w: entity %d is a %s, not a place", errBad, e.ID, e.Kind)
	}
	pl := e.Place
	var c checks
	c.eq("lord", id(cmd.Lord), int(e.Lord))
	c.eq("loyalty", cmd.Loyalty, e.Loyalty)
	c.eq("population", cmd.Population, pl.Population)
	c.eq("walls", cmd.Walls, pl.Walls)
	c.eq("damage", cmd.Damage, pl.Damage)
	c.eq("peasant_silver", cmd.PeasantSilver, pl.PeasantSilver)
	c.min("peasant_silver", cmd.PeasantSilverMin, pl.PeasantSilver)
	c.max("peasant_silver", cmd.PeasantSilverMax, pl.PeasantSilver)
	return c.err(fmt.Sprintf("%s [%d]", e.Name, e.ID))
}

// assertReport checks the last run's report for a player, or its engine log.
// Outcome is the first report line containing the expected text.
func (p *player) assertReport(raw []byte, res *playResult) error {
	cmd, err := decode[struct {
		common
		Player    model.EntityID `json:"player"`
		EngineLog bool           `json:"engine_log"`
		Contains  string         `json:"contains"`
		Lacks     string         `json:"lacks"`
	}](raw)
	if err != nil {
		return err
	}
	if cmd.Contains == "" && cmd.Lacks == "" {
		return fmt.Errorf("%w: assert_report needs contains or lacks", errBad)
	}
	text, what, err := p.reportText(cmd.Player, cmd.EngineLog)
	if err != nil {
		return err
	}
	if cmd.Contains != "" {
		for line := range strings.Lines(text) {
			if strings.Contains(line, cmd.Contains) {
				res.Outcome = strings.TrimSpace(line)
				break
			}
		}
		if res.Outcome == "" {
			return fmt.Errorf("%w: %s of turn %d lacks %q", errExpect, what, p.lastTurn, cmd.Contains)
		}
	}
	if cmd.Lacks != "" && strings.Contains(text, cmd.Lacks) {
		return fmt.Errorf("%w: %s of turn %d contains %q", errExpect, what, p.lastTurn, cmd.Lacks)
	}
	return nil
}

// reportText returns the last run's report for a player, or its engine log, and a name for it in messages.
func (p *player) reportText(player model.EntityID, engineLog bool) (text, what string, err error) {
	if p.last == nil {
		return "", "", fmt.Errorf("%w: no reports yet: run a turn first", errBad)
	}
	if (player == 0) == !engineLog {
		return "", "", fmt.Errorf("%w: needs exactly one of player or engine_log", errBad)
	}
	if engineLog {
		return p.last.EngineLog, "engine log", nil
	}
	text, ok := p.last.PlayerReports[player]
	if !ok {
		return "", "", fmt.Errorf("%w: player %d got no report in turn %d", errExpect, player, p.lastTurn)
	}
	return text, fmt.Sprintf("report of player %d", player), nil
}

// report prints the lines of the last run's report, or engine log, that contain grep (every line when grep is empty).
// It is for writing and debugging scripts; it checks nothing.
func (p *player) report(raw []byte, res *playResult) error {
	cmd, err := decode[struct {
		common
		Player    model.EntityID `json:"player"`
		EngineLog bool           `json:"engine_log"`
		Grep      string         `json:"grep"`
	}](raw)
	if err != nil {
		return err
	}
	text, what, err := p.reportText(cmd.Player, cmd.EngineLog)
	if err != nil {
		return err
	}
	total := 0
	for line := range strings.Lines(text) {
		total++
		if line = strings.TrimRight(line, "\n"); strings.Contains(line, cmd.Grep) {
			res.Lines = append(res.Lines, line)
		}
	}
	res.Outcome = fmt.Sprintf("%d of %d lines of the %s of turn %d", len(res.Lines), total, what, p.lastTurn)
	return nil
}
