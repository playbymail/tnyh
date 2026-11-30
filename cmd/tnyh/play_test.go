package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

// playScript runs a script through play on stdin and decodes every output line.
func playScript(t *testing.T, script string, args ...string) ([]playResult, string, error) {
	t.Helper()
	var stdout bytes.Buffer
	err := play(args, strings.NewReader(script), &stdout, io.Discard)
	var results []playResult
	for line := range strings.Lines(stdout.String()) {
		var res playResult
		if err := json.Unmarshal([]byte(line), &res); err != nil {
			t.Fatalf("output line %q: %v", line, err)
		}
		results = append(results, res)
	}
	return results, stdout.String(), err
}

// The scripts under scripts/ are examples and regression tests; each must pass and print the same output every run.
func TestPlayScripts(t *testing.T) {
	scripts, err := filepath.Glob("../../scripts/*.jsonl")
	if err != nil || len(scripts) == 0 {
		t.Fatalf("no scripts found: %v", err)
	}
	for _, path := range scripts {
		t.Run(filepath.Base(path), func(t *testing.T) {
			_, first, err := playScript(t, "", path)
			if err != nil {
				t.Fatalf("play %s: %v\n%s", path, err, first)
			}
			if _, second, _ := playScript(t, "", path); second != first {
				t.Errorf("second run differs:\n%s\nvs\n%s", first, second)
			}
		})
	}
}

const twoPlaces = `{"do":"world","seed":3}
{"do":"entity","entity":{"id":1,"name":"Field","kind":"place","place":{"terrain":2,"population":100}}}
{"do":"entity","entity":{"id":10,"name":"Scout","kind":"unit","location":1,"unit":{"count":5,"armor":2,"silver":1000,"morale":75,"is_player":true}}}
`

func TestPlayErrors(t *testing.T) {
	for _, tc := range []struct{ name, command, want string }{
		{"not JSON", `run`, "invalid character"},
		{"unknown do", `{"do":"dance"}`, `do "dance"`},
		{"unknown member", `{"do":"run","speed":3}`, `"speed"`},
		{"unknown nested member", `{"do":"entity","entity":{"id":11,"kind":"unit","unit":{"cnt":1}}}`, `"cnt"`},
		{"entity without kind", `{"do":"entity","entity":{"id":11}}`, "needs a kind"},
		{"unknown entity", `{"do":"show","id":99}`, "no entity 99"},
		{"unit field on a place", `{"do":"assert_entity","id":1,"count":1}`, "not a unit"},
		{"entity mismatch", `{"do":"assert_entity","id":10,"location":2,"count_min":6,"dead":true}`,
			"location is 1, want 2; count is 5, want at least 6; dead is false, want true"},
		{"attitude mismatch", `{"do":"assert_entity","id":10,"default_attitude":3,"garrison":true,"attitudes":{"1":1}}`,
			"default_attitude is Unset, want Hostile; garrison is false, want true; attitude toward 1 is Unset, want Friendly"},
		{"order mismatch", `{"do":"assert_entity","id":10,"pending_orders":2,"active_order":"WAIT","active_days_left":3}`,
			`pending_orders is 0, want 2; active_order is "", want "WAIT"; active_days_left is 0, want 3`},
		{"place mismatch", `{"do":"assert_place","id":1,"population":5}`, "population is 100, want 5"},
		{"report before run", `{"do":"assert_report","player":10,"contains":"x"}`, "run a turn first"},
		{"report after a failed run", `{"do":"run"}
{"do":"character","design":{"name":"scout","armor":1,"skills":{"13":10,"14":10,"15":5}}}
{"do":"run","expect_error":"already exists"}
{"do":"assert_report","player":10,"contains":"Turn Report"}`, "run a turn first"},
		{"report with two sources", `{"do":"run"}
{"do":"report","player":10,"engine_log":true}`, "exactly one of player or engine_log"},
		{"bad character", `{"do":"character","design":{"name":"Zed","armor":0,"skills":{}}}`, "armor 0"},
		{"invalid world", `{"do":"entity","entity":{"id":12,"name":"Lost","kind":"unit","location":77,"unit":{"count":1}}}
{"do":"run"}`, "world before the run"},
		{"expected error missing", `{"do":"seed","seed":1,"expect_error":"boom"}`, "got none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rs, out, err := playScript(t, twoPlaces+tc.command)
			if !errors.Is(err, errPlayFailed) {
				t.Fatalf("err = %v, want errPlayFailed\n%s", err, out)
			}
			last := rs[len(rs)-1]
			if last.OK || !strings.Contains(last.Error, tc.want) {
				t.Errorf("result = %+v, want an error containing %q", last, tc.want)
			}
		})
	}

	if _, out, err := playScript(t, `{"do":"run"}`); err == nil || !strings.Contains(out, "no world") {
		t.Errorf("run without a world: err = %v\n%s", err, out)
	}
}

func TestPlayExpectErrorAndKeepGoing(t *testing.T) {
	script := twoPlaces + `{"do":"show","id":99,"expect_error":"NO ENTITY"}
{"do":"assert_entity","id":10,"count":4}
{"do":"assert_entity","id":10,"count":5}
`
	rs, out, err := playScript(t, script, "-keep-going")
	if !errors.Is(err, errPlayFailed) || len(rs) != 6 {
		t.Fatalf("err = %v, %d results, want errPlayFailed after all 6:\n%s", err, len(rs), out)
	}
	if !rs[3].OK || !strings.Contains(rs[3].Outcome, "no entity 99") {
		t.Errorf("expect_error result = %+v", rs[3])
	}
	if rs[4].OK || !rs[5].OK || rs[5].Line != 6 {
		t.Errorf("keep-going results = %+v, %+v", rs[4], rs[5])
	}
}

func TestPlayRunSaveLoad(t *testing.T) {
	dir := t.TempDir()
	rs, out, err := playScript(t, `{"do":"sample"}
{"do":"orders","player":101,"lines":["Entity 101, Conan","Orders: 2","hold"]}
{"do":"run","times":2}
{"do":"assert_meta","turn":2,"lune":3}
{"do":"assert_report","player":101,"contains":"T'Nyc Turn Report"}
{"do":"report","player":101,"grep":"T'Nyc Turn Report"}
{"do":"save","dir":"`+dir+`"}
`)
	if err != nil {
		t.Fatalf("play: %v\n%s", err, out)
	}
	if len(rs[1].Warnings) == 0 {
		t.Errorf("orders with a wrong Orders: count should report a parser warning: %+v", rs[1])
	}
	if !strings.Contains(rs[4].Outcome, "Turn 1") {
		t.Errorf("assert_report after two runs should read the second turn's report, matched %q", rs[4].Outcome)
	}
	if len(rs[5].Lines) != 1 || !strings.HasPrefix(rs[5].Lines[0], "T'Nyc Turn Report — Turn 1,") || !strings.HasPrefix(rs[5].Outcome, "1 of ") {
		t.Errorf("report should print just the matching line of the second turn's report: %+v", rs[5])
	}

	// Load reads the saved snapshot back, from stdin named "-".
	rs, out, err = playScript(t, `{"do":"load","dir":"`+dir+`","turn":2}
{"do":"assert_meta","turn":2,"lune":3}
{"do":"assert_report","player":101,"contains":"x","expect_error":"run a turn first"}
`, "-")
	if err != nil || len(rs) != 3 {
		t.Fatalf("load: %v\n%s", err, out)
	}
}
