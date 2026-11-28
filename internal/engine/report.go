package engine

import (
	"fmt"
	"strings"

	"github.com/playbymail/tnyh/internal/model"
)

// ReportBook buffers per-entity report lines and the global engine log for a turn.
type ReportBook struct {
	entityLines map[model.EntityID][]string
	engineLines []string
}

func NewReportBook() *ReportBook {
	return &ReportBook{
		entityLines: make(map[model.EntityID][]string),
	}
}

func (rb *ReportBook) LogEntity(id model.EntityID, format string, args ...any) {
	if id == 0 {
		return
	}
	rb.entityLines[id] = append(rb.entityLines[id], fmt.Sprintf(format, args...))
}

func (rb *ReportBook) LogEngine(format string, args ...any) {
	rb.engineLines = append(rb.engineLines, fmt.Sprintf(format, args...))
}

func (rb *ReportBook) EngineLog() string {
	if len(rb.engineLines) == 0 {
		return ""
	}
	return strings.Join(rb.engineLines, "\n") + "\n"
}

// BuildPlayerReports renders one UTF-8 text report per player covering the PC
// and every entity in the player's Telepathy control subtree (§7.2, §9.5).
func (rb *ReportBook) BuildPlayerReports(state *model.State) map[model.EntityID]string {
	reports := make(map[model.EntityID]string)
	for _, playerID := range state.Players() {
		pc := state.Entities[playerID]
		var b strings.Builder

		fmt.Fprintf(&b, "T'Nyc Turn Report — Turn %d, Year %d, Lune %d\n", state.Meta.Turn, state.Meta.Year, state.Meta.Lune)
		fmt.Fprintf(&b, "Player: %s [%d]\n\n", pc.Name, pc.ID)

		subtree := state.ControlSubtree(playerID)
		for idx, id := range subtree {
			ent := state.Entities[id]
			if ent == nil {
				continue
			}
			if idx > 0 {
				b.WriteString("\n")
			}
			writeEntityHeader(&b, state, ent)
			for _, line := range rb.entityLines[id] {
				if line == "" {
					fmt.Fprintf(&b, "%d:\n", id)
				} else {
					fmt.Fprintf(&b, "%d: %s\n", id, line)
				}
			}
		}

		reports[playerID] = b.String()
	}
	return reports
}

func writeEntityHeader(b *strings.Builder, state *model.State, e *model.Entity) {
	fmt.Fprintf(b, "%d: === %s [%d] (%s) ===\n", e.ID, e.Name, e.ID, e.Kind)
	if e.Kind != model.KindPlace {
		locName := fmt.Sprintf("Place %d", e.Location)
		if loc, ok := state.Entities[e.Location]; ok {
			locName = fmt.Sprintf("%s [%d]", loc.Name, loc.ID)
		}
		fmt.Fprintf(b, "%d: Location: %s\n", e.ID, locName)
	}
	if e.Unit != nil {
		fmt.Fprintf(b, "%d: Unit: %d %s, Armor %d, Silver %d, Morale %d, Attitude %s\n",
			e.ID, e.Unit.Count, e.Unit.Species, e.Unit.Armor, e.Unit.Silver, e.Unit.Morale, e.DefaultAttitude)
	}
	if e.Lord != 0 {
		fmt.Fprintf(b, "%d: Lord: %d, Loyalty: %s (%d)\n", e.ID, e.Lord, model.LoyaltyGrade(e.Loyalty, e.IsPlayer()), e.Loyalty)
	} else if e.IsPlayer() {
		fmt.Fprintf(b, "%d: Loyalty: Player\n", e.ID)
	}
	if e.StackParent != 0 {
		fmt.Fprintf(b, "%d: Stacked under: %d\n", e.ID, e.StackParent)
	}
	if children := state.StackChildren(e.ID); len(children) > 0 {
		fmt.Fprintf(b, "%d: Stacked above: %v\n", e.ID, children)
	}
	if e.Garrison {
		fmt.Fprintf(b, "%d: Garrison: ON\n", e.ID)
	}
	if e.ActiveOrder != nil {
		fmt.Fprintf(b, "%d: In progress: %s (%d days remaining)\n", e.ID, e.ActiveOrder.Order.DisplayVerb(), e.ActiveOrder.RemainingDays)
	}
}
