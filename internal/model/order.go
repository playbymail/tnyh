package model

import (
	"fmt"
	"strings"
)

// CommandID identifies a game command from §5.
type CommandID int

const (
	CmdHold      CommandID = 0
	CmdMove      CommandID = 1
	CmdAttack    CommandID = 2
	CmdUse       CommandID = 3
	CmdTake      CommandID = 4
	CmdDrop      CommandID = 5
	CmdJoin      CommandID = 6
	CmdStudy     CommandID = 8
	CmdWork      CommandID = 9
	CmdBuy       CommandID = 10
	CmdSell      CommandID = 11
	CmdFollow    CommandID = 12
	CmdExplore   CommandID = 14
	CmdPersuade  CommandID = 15
	CmdSwear     CommandID = 16
	CmdPay       CommandID = 18
	CmdDeclare   CommandID = 19
	CmdRecruit   CommandID = 20
	CmdForm      CommandID = 21
	CmdPillage   CommandID = 23 // Shared ID with TAX; disambiguated by Verb or ownership
	CmdExecute   CommandID = 24
	CmdTerrorize CommandID = 25
	CmdWait      CommandID = 26
	CmdArmor     CommandID = 27
	CmdTell      CommandID = 28
	CmdGarrison  CommandID = 29
)

var commandNames = map[CommandID]string{
	CmdHold:      "HOLD",
	CmdMove:      "MOVE",
	CmdAttack:    "ATTACK",
	CmdUse:       "USE",
	CmdTake:      "TAKE",
	CmdDrop:      "DROP",
	CmdJoin:      "JOIN",
	CmdStudy:     "STUDY",
	CmdWork:      "WORK",
	CmdBuy:       "BUY",
	CmdSell:      "SELL",
	CmdFollow:    "FOLLOW",
	CmdExplore:   "EXPLORE",
	CmdPersuade:  "PERSUADE",
	CmdSwear:     "SWEAR",
	CmdPay:       "PAY",
	CmdDeclare:   "DECLARE",
	CmdRecruit:   "RECRUIT",
	CmdForm:      "FORM",
	CmdPillage:   "PILLAGE",
	CmdExecute:   "EXECUTE",
	CmdTerrorize: "TERRORIZE",
	CmdWait:      "WAIT",
	CmdArmor:     "ARMOR",
	CmdTell:      "TELL",
	CmdGarrison:  "GARRISON",
}

var nameToCommand = map[string]CommandID{
	"HOLD":      CmdHold,
	"MOVE":      CmdMove,
	"ATTACK":    CmdAttack,
	"USE":       CmdUse,
	"TAKE":      CmdTake,
	"DROP":      CmdDrop,
	"JOIN":      CmdJoin,
	"STUDY":     CmdStudy,
	"WORK":      CmdWork,
	"BUY":       CmdBuy,
	"SELL":      CmdSell,
	"FOLLOW":    CmdFollow,
	"EXPLORE":   CmdExplore,
	"PERSUADE":  CmdPersuade,
	"SWEAR":     CmdSwear,
	"PAY":       CmdPay,
	"DECLARE":   CmdDeclare,
	"RECRUIT":   CmdRecruit,
	"FORM":      CmdForm,
	"PILLAGE":   CmdPillage,
	"TAX":       CmdPillage,
	"EXECUTE":   CmdExecute,
	"TERRORIZE": CmdTerrorize,
	"WAIT":      CmdWait,
	"ARMOR":     CmdArmor,
	"TELL":      CmdTell,
	"GARRISON":  CmdGarrison,
}

// LookupCommandByName resolves a case-insensitive command name to its ID and canonical verb.
func LookupCommandByName(word string) (CommandID, string, bool) {
	upper := strings.ToUpper(strings.TrimSpace(word))
	id, ok := nameToCommand[upper]
	if !ok {
		return 0, "", false
	}
	return id, upper, true
}

// IsValidCommandID reports whether id is a defined command ID.
func IsValidCommandID(id CommandID) bool {
	_, ok := commandNames[id]
	return ok
}

// CommandName returns the display verb for a command ID (preserving TAX if explicitly specified).
func CommandName(id CommandID, verb string) string {
	if verb != "" {
		return strings.ToUpper(verb)
	}
	if name, ok := commandNames[id]; ok {
		return name
	}
	return fmt.Sprintf("CMD(%d)", int(id))
}

// IsZeroDayCommand reports whether a command executes in the 0-day round-robin phase.
func IsZeroDayCommand(id CommandID) bool {
	switch id {
	case CmdDrop, CmdJoin, CmdSwear, CmdPay, CmdDeclare, CmdForm, CmdGarrison, CmdTell:
		return true
	default:
		return false
	}
}

// DefaultCommandDuration returns the fixed or fallback duration in days for timed commands.
func DefaultCommandDuration(id CommandID, params [4]int) int {
	if IsZeroDayCommand(id) {
		return 0
	}
	switch id {
	case CmdHold, CmdTake, CmdWork, CmdBuy, CmdSell, CmdExplore, CmdPersuade, CmdPillage, CmdTerrorize:
		return DaysPerWeek
	case CmdRecruit:
		return 2 * DaysPerWeek
	case CmdExecute, CmdFollow, CmdUse:
		return DaysPerLune
	case CmdStudy:
		if params[1] > 0 {
			return params[1]
		}
		return DaysPerLune
	case CmdWait:
		if params[0] > 0 {
			return params[0]
		}
		return DaysPerWeek
	case CmdArmor:
		return DaysPerWeek
	default:
		return DaysPerWeek
	}
}

// Order represents a single queued command for an entity.
type Order struct {
	Command CommandID `json:"command"`
	Verb    string    `json:"verb,omitempty"`
	Params  [4]int    `json:"params"`
	Raw     string    `json:"raw,omitempty"`
}

func (o Order) DisplayVerb() string {
	return CommandName(o.Command, o.Verb)
}

// ActiveOrder tracks an in-progress timed order (capable of spanning turns).
type ActiveOrder struct {
	Order         Order `json:"order"`
	RemainingDays int   `json:"remaining_days"`
	TotalDays     int   `json:"total_days"`
	StartedTurn   int   `json:"started_turn"`
	StartedDay    int   `json:"started_day"`
}

// OrderBlock is a parsed per-entity block from a player's order file.
type OrderBlock struct {
	EntityID   EntityID
	EntityName string
	Cancel     bool
	Orders     []Order
}

// NameAssignment maps a newly formed unit's name to its creating entity.
type NameAssignment struct {
	CreatorID EntityID
	Name      string
}

// ParsedOrderFile is the result of parsing orders/p<player_id>.txt.
type ParsedOrderFile struct {
	PlayerID EntityID
	Blocks   []OrderBlock
	Names    []NameAssignment
	Warnings []string
}
