package engine

// ConcealWeights scales the skills that hide a unit.
type ConcealWeights struct {
	Stealth, Illusions, Intrigue float64
}

// DetectWeights scales the skills that spot other stacks.
type DetectWeights struct {
	Tracking, Scrying, Stealth, Intrigue, Lore float64
}

// SpottingRules holds every tunable number for spotting (G7.1).
// Playtest tuning edits SpottingTuning below (tests derive their expectations from it); spec/subroutines.md §7.1 lists the same names and defaults.
type SpottingRules struct {
	Conceal ConcealWeights // weight of each skill in a unit's concealment
	Detect  DetectWeights  // weight of each skill in a unit's detection

	SizePenalty  float64 // concealment lost each time the stack's figure count doubles
	BaseSpot     float64 // spot chance when detection equals concealment
	SpotPerLevel float64 // spot chance change per level of detection minus concealment
	MinSpot      float64 // lowest spot chance for a stack with positive concealment
	MaxSpot      float64 // highest spot chance

	ColorConcealLevel int // own Stealth + Intrigue at which a unit hides its colors
}

var SpottingTuning = SpottingRules{
	Conceal: ConcealWeights{Stealth: 1.0, Illusions: 1.5, Intrigue: 0.5},
	Detect:  DetectWeights{Tracking: 1.0, Scrying: 1.5, Stealth: 0.5, Intrigue: 0.5, Lore: 0.5},

	SizePenalty:  0.5,
	BaseSpot:     0.5,
	SpotPerLevel: 0.10,
	MinSpot:      0.05,
	MaxSpot:      0.95,

	ColorConcealLevel: 5,
}
