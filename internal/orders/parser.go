package orders

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/playbymail/tnyh/internal/model"
)

// ParsePlayerFilename extracts player_id from a normalized filename like "p101.txt".
func ParsePlayerFilename(path string) (model.EntityID, bool) {
	base := filepath.Base(path)
	if !strings.HasPrefix(base, "p") || !strings.HasSuffix(base, ".txt") {
		return 0, false
	}
	numStr := strings.TrimSuffix(strings.TrimPrefix(base, "p"), ".txt")
	if numStr == "" {
		return 0, false
	}
	id, err := strconv.Atoi(numStr)
	if err != nil || id <= 0 {
		return 0, false
	}
	return model.EntityID(id), true
}

// ParseOrderFile parses a normalized UTF-8 electronic order file (§7.2, §9.5).
// Input is assumed to be valid UTF-8, BOM-free, LF-delimited, with trailing spaces stripped.
func ParseOrderFile(playerID model.EntityID, content string) (*model.ParsedOrderFile, error) {
	res := &model.ParsedOrderFile{
		PlayerID: playerID,
	}

	lines := strings.Split(content, "\n")
	var current *model.OrderBlock
	expectedOrders := -1
	inNames := false

	flushCurrent := func() {
		if current == nil {
			return
		}
		if expectedOrders >= 0 && len(current.Orders) != expectedOrders {
			// Note: multi-direction MOVE/ATTACK expansion can produce more orders than lines,
			// so we track raw order lines separately below.
		}
		res.Blocks = append(res.Blocks, *current)
		current = nil
		expectedOrders = -1
	}

	rawOrderLines := 0

	for lineIdx, rawLine := range lines {
		lineNum := lineIdx + 1
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}

		lower := strings.ToLower(line)

		if lower == "names:" || strings.HasPrefix(lower, "names:") {
			if current != nil && expectedOrders >= 0 && rawOrderLines != expectedOrders {
				res.Warnings = append(res.Warnings, fmt.Sprintf("line %d: entity %d declared Orders: %d, parsed %d order lines", lineNum, current.EntityID, expectedOrders, rawOrderLines))
			}
			flushCurrent()
			inNames = true
			rest := strings.TrimSpace(line[len("names:"):])
			if rest != "" {
				if na, ok := parseNameLine(rest); ok {
					res.Names = append(res.Names, na)
				} else {
					res.Warnings = append(res.Warnings, fmt.Sprintf("line %d: invalid Names entry %q", lineNum, rest))
				}
			}
			continue
		}

		if strings.HasPrefix(lower, "entity ") {
			if current != nil && expectedOrders >= 0 && rawOrderLines != expectedOrders {
				res.Warnings = append(res.Warnings, fmt.Sprintf("line %d: entity %d declared Orders: %d, parsed %d order lines", lineNum, current.EntityID, expectedOrders, rawOrderLines))
			}
			flushCurrent()
			inNames = false
			rawOrderLines = 0

			id, name, err := parseEntityHeader(line)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", lineNum, err)
			}
			current = &model.OrderBlock{
				EntityID:   id,
				EntityName: name,
			}
			continue
		}

		if inNames {
			if na, ok := parseNameLine(line); ok {
				res.Names = append(res.Names, na)
			} else {
				res.Warnings = append(res.Warnings, fmt.Sprintf("line %d: invalid Names entry %q", lineNum, line))
			}
			continue
		}

		if current == nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("line %d: ignoring text outside Entity block: %q", lineNum, line))
			continue
		}

		if strings.HasPrefix(lower, "orders:") {
			countStr := strings.TrimSpace(line[len("orders:"):])
			if countStr != "" {
				n, err := strconv.Atoi(countStr)
				if err != nil || n < 0 {
					res.Warnings = append(res.Warnings, fmt.Sprintf("line %d: invalid Orders count %q", lineNum, countStr))
				} else {
					expectedOrders = n
				}
			}
			continue
		}

		if lower == "cancel" {
			if rawOrderLines == 0 {
				current.Cancel = true
			} else {
				res.Warnings = append(res.Warnings, fmt.Sprintf("line %d: CANCEL ignored (must appear before orders)", lineNum))
			}
			continue
		}

		expanded, err := parseOrderLine(line)
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("line %d: %v", lineNum, err))
			continue
		}
		rawOrderLines++
		current.Orders = append(current.Orders, expanded...)
	}

	if current != nil && expectedOrders >= 0 && rawOrderLines != expectedOrders {
		res.Warnings = append(res.Warnings, fmt.Sprintf("eof: entity %d declared Orders: %d, parsed %d order lines", current.EntityID, expectedOrders, rawOrderLines))
	}
	flushCurrent()

	return res, nil
}

func parseEntityHeader(line string) (model.EntityID, string, error) {
	rest := strings.TrimSpace(line[len("entity"):])
	var idPart, namePart string
	if comma := strings.Index(rest, ","); comma >= 0 {
		idPart = strings.TrimSpace(rest[:comma])
		namePart = strings.TrimSpace(rest[comma+1:])
	} else {
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			return 0, "", fmt.Errorf("missing entity id in %q", line)
		}
		idPart = fields[0]
		if len(fields) > 1 {
			namePart = strings.Join(fields[1:], " ")
		}
	}
	id, err := strconv.Atoi(idPart)
	if err != nil || id <= 0 {
		return 0, "", fmt.Errorf("invalid entity id %q in %q", idPart, line)
	}
	return model.EntityID(id), namePart, nil
}

func parseNameLine(line string) (model.NameAssignment, bool) {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return model.NameAssignment{}, false
	}
	id, err := strconv.Atoi(fields[0])
	if err != nil || id <= 0 {
		return model.NameAssignment{}, false
	}
	name := strings.TrimSpace(line[len(fields[0]):])
	return model.NameAssignment{
		CreatorID: model.EntityID(id),
		Name:      name,
	}, true
}

func parseOrderLine(line string) ([]model.Order, error) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return nil, fmt.Errorf("empty order line")
	}

	var cmdID model.CommandID
	var verb string

	if idNum, err := strconv.Atoi(fields[0]); err == nil {
		cmdID = model.CommandID(idNum)
		if !model.IsValidCommandID(cmdID) {
			return nil, fmt.Errorf("unknown command id %d in %q", idNum, line)
		}
		// Leave verb empty for numeric 23 so engine can disambiguate TAX vs PILLAGE by ownership (§9.5).
		if cmdID != model.CmdPillage {
			verb = model.CommandName(cmdID, "")
		}
	} else {
		var ok bool
		cmdID, verb, ok = model.LookupCommandByName(fields[0])
		if !ok {
			return nil, fmt.Errorf("unknown command %q in %q", fields[0], line)
		}
	}

	rawParams := fields[1:]
	if len(rawParams) > 4 {
		return nil, fmt.Errorf("too many parameters (%d > 4) in %q", len(rawParams), line)
	}

	var params [4]int
	parsedCount := len(rawParams)
	for i, tok := range rawParams {
		v, err := strconv.Atoi(tok)
		if err != nil {
			return nil, fmt.Errorf("non-numeric parameter %q in %q", tok, line)
		}
		params[i] = v
	}

	// §9.3: Multi-direction MOVE / ATTACK chaining expands at parse time into sequential single-direction orders.
	if (cmdID == model.CmdMove || cmdID == model.CmdAttack) && parsedCount > 1 {
		var expanded []model.Order
		for i := 0; i < parsedCount; i++ {
			if params[i] == 0 {
				continue
			}
			expanded = append(expanded, model.Order{
				Command: cmdID,
				Verb:    verb,
				Params:  [4]int{params[i]},
				Raw:     fmt.Sprintf("%s %d", model.CommandName(cmdID, verb), params[i]),
			})
		}
		if len(expanded) > 0 {
			return expanded, nil
		}
	}

	return []model.Order{{
		Command: cmdID,
		Verb:    verb,
		Params:  params,
		Raw:     line,
	}}, nil
}
