package model

const (
	MaxSubordinates     = 5
	MaxSkillLevel       = 10
	CommodityHorse      = 1
	MaxPlaceDamage      = 90
	PlaceDamageRecovery = 5
	DefaultNPCLoyalty   = 45 // Indifferent
	DefaultMorale       = 75 // 0..100
	DesertionMorale     = 20
	MaxTerrorLoyalty    = 79 // Very Loyal
	PersuadeFlipScore   = 15 // Limited
	TerrorFlipScore     = 10 // Minuscule
	DaysPerLune         = 28
	DaysPerWeek         = 7
	LunesPerYear        = 13
)

// LoyaltyGrade converts a numeric loyalty score (0..100) into its grade (spec/registries.md).
func LoyaltyGrade(score int, isPlayer bool) string {
	if isPlayer {
		return "Player"
	}
	switch {
	case score >= 93:
		return "Fanatic"
	case score >= 80:
		return "Extreme"
	case score >= 65:
		return "Very Loyal"
	case score >= 51:
		return "Loyal"
	case score >= 38:
		return "Indifferent"
	case score >= 25:
		return "Disgruntled"
	case score >= 13:
		return "Limited"
	case score >= 1:
		return "Minuscule"
	default:
		return "None"
	}
}

// ClampLoyalty bounds loyalty to [0, 100].
func ClampLoyalty(score int) int {
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}

// ClampMorale bounds morale to [0, 100].
func ClampMorale(score int) int {
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}
