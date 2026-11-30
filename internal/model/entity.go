package model

// Exit connects a Place to another Place along a numbered direction.
type Exit struct {
	Direction     DirectionID `json:"direction"`
	Name          string      `json:"name"`
	Terrain       TerrainID   `json:"terrain"`
	DestID        EntityID    `json:"dest_id"`
	IsSublocation bool        `json:"is_sublocation,omitempty"`
	BaseDays      int         `json:"base_days,omitempty"`
}

// MarketEntry describes a commodity produced or consumed at a Place.
type MarketEntry struct {
	CommodityID int    `json:"commodity_id"`
	Name        string `json:"name"`
	Side        string `json:"side"` // "produces" or "consumes"
	Price       int    `json:"price"`
	StartDay    int    `json:"start_day,omitempty"`
	EndDay      int    `json:"end_day,omitempty"`
}

// PlaceData holds fields specific to Place entities (serialized in map.json).
type PlaceData struct {
	Terrain       TerrainID     `json:"terrain"`
	Population    int           `json:"population"`
	Walls         int           `json:"walls,omitempty"`
	Damage        int           `json:"damage,omitempty"`
	PeasantSilver int           `json:"peasant_silver,omitempty"` // battle loot held by local peasants (spec/subroutines.md §3.5)
	Exits         []Exit        `json:"exits,omitempty"`
	Market        []MarketEntry `json:"market,omitempty"`
}

// HealthPct returns the effective economic health percentage (10..100) for a Place.
func (p *PlaceData) HealthPct() int {
	if p == nil {
		return 100
	}
	dmg := p.Damage
	if dmg < 0 {
		dmg = 0
	}
	if dmg > MaxPlaceDamage {
		dmg = MaxPlaceDamage
	}
	return 100 - dmg
}

// UnitData holds fields specific to Character/Unit entities.
type UnitData struct {
	Species         SpeciesID       `json:"species"`
	Count           int             `json:"count"`
	Armor           int             `json:"armor"`
	Silver          int             `json:"silver"`
	Skills          map[SkillID]int `json:"skills,omitempty"`
	Morale          int             `json:"morale"`
	Wounds          int             `json:"wounds,omitempty"`
	CaptiveOf       EntityID        `json:"captive_of,omitempty"`
	IsPlayer        bool            `json:"is_player,omitempty"`
	IsMercenary     bool            `json:"is_mercenary,omitempty"`
	MercenarySalary int             `json:"mercenary_salary,omitempty"`
	ContractLunes   int             `json:"contract_lunes,omitempty"`
	IsIllusion      bool            `json:"is_illusion,omitempty"`
	Dead            bool            `json:"dead,omitempty"`
}

// VehicleData holds fields specific to Vehicle (Ship) entities.
type VehicleData struct {
	TravelDays int `json:"travel_days"`
	Capacity   int `json:"capacity,omitempty"`
	Silver     int `json:"silver,omitempty"`
}

// ThingData holds fields specific to Thing (goods, horses, artifacts) entities.
type ThingData struct {
	CommodityID int  `json:"commodity_id,omitempty"`
	Count       int  `json:"count,omitempty"`
	TravelDays  int  `json:"travel_days"`
	Portable    bool `json:"portable,omitempty"`
	Silver      int  `json:"silver,omitempty"`
}

// Quantity returns the effective item count for a Thing (omitted/0 defaults to 1).
func (t *ThingData) Quantity() int {
	if t == nil {
		return 0
	}
	if t.Count > 0 {
		return t.Count
	}
	return 1
}

// EventData holds fields specific to Persistent Event entities.
type EventData struct {
	EventType      string   `json:"event_type"`
	RemainingLunes int      `json:"remaining_lunes,omitempty"`
	TargetID       EntityID `json:"target_id,omitempty"`
}

// Entity is the unified representation of all game objects (§2.1).
type Entity struct {
	ID              EntityID              `json:"id"`
	Name            string                `json:"name"`
	Kind            EntityKind            `json:"kind"`
	Location        EntityID              `json:"location,omitempty"`
	Lord            EntityID              `json:"lord,omitempty"`
	Loyalty         int                   `json:"loyalty,omitempty"`
	DefaultAttitude Attitude              `json:"default_attitude,omitempty"`
	Attitudes       map[EntityID]Attitude `json:"attitudes,omitempty"`
	Garrison        bool                  `json:"garrison,omitempty"`
	StackParent     EntityID              `json:"stack_parent_id,omitempty"`
	PendingOrders   []Order               `json:"pending_orders,omitempty"`
	ActiveOrder     *ActiveOrder          `json:"active_order,omitempty"`
	VisitedPlaces   map[EntityID]bool     `json:"visited_places,omitempty"`

	Place   *PlaceData   `json:"place,omitempty"`
	Unit    *UnitData    `json:"unit,omitempty"`
	Vehicle *VehicleData `json:"vehicle,omitempty"`
	Thing   *ThingData   `json:"thing,omitempty"`
	Event   *EventData   `json:"event,omitempty"`
}

func (e *Entity) IsPlayer() bool {
	return e != nil && e.Unit != nil && e.Unit.IsPlayer
}

func (e *Entity) IsDead() bool {
	return e != nil && e.Unit != nil && e.Unit.Dead
}

func (e *Entity) SkillLevel(s SkillID) int {
	if e == nil || e.Unit == nil || e.Unit.Skills == nil {
		return 0
	}
	return e.Unit.Skills[s]
}

func (e *Entity) Silver() int {
	if e == nil {
		return 0
	}
	switch {
	case e.Unit != nil:
		return e.Unit.Silver
	case e.Vehicle != nil:
		return e.Vehicle.Silver
	case e.Thing != nil:
		return e.Thing.Silver
	default:
		return 0
	}
}

func (e *Entity) AddSilver(delta int) {
	if e == nil {
		return
	}
	switch {
	case e.Unit != nil:
		e.Unit.Silver += delta
	case e.Vehicle != nil:
		e.Vehicle.Silver += delta
	case e.Thing != nil:
		e.Thing.Silver += delta
	}
}

func (e *Entity) CanHaveSubordinates() bool {
	return e != nil && e.Kind != KindThing && !e.IsDead()
}

func (e *Entity) MarkVisited(placeID EntityID) bool {
	if e.VisitedPlaces == nil {
		e.VisitedPlaces = make(map[EntityID]bool)
	}
	first := !e.VisitedPlaces[placeID]
	e.VisitedPlaces[placeID] = true
	return first
}

func (e *Entity) SetAttitude(target EntityID, att Attitude) {
	if target == 0 {
		e.DefaultAttitude = att
		return
	}
	if e.Attitudes == nil {
		e.Attitudes = make(map[EntityID]Attitude)
	}
	e.Attitudes[target] = att
}
