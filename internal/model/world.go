package model

import "slices"

// Meta holds turn-level metadata persisted in meta.json.
type Meta struct {
	Turn         int      `json:"turn"`
	Year         int      `json:"year"`
	Lune         int      `json:"lune"`
	RNGSeed      int64    `json:"rng_seed"`
	NextEntityID EntityID `json:"next_entity_id"`
	CapitalID    EntityID `json:"capital_id"`
}

// AdvanceCalendar returns a copy of Meta incremented by one Lune (§9.1).
func (m Meta) AdvanceCalendar() Meta {
	next := m
	next.Turn++
	next.Lune++
	if next.Lune > LunesPerYear {
		next.Lune = 1
		next.Year++
	}
	return next
}

// State is the complete in-memory world state for a turn.
type State struct {
	Meta     Meta
	Entities map[EntityID]*Entity
}

func NewState(meta Meta) *State {
	return &State{
		Meta:     meta,
		Entities: make(map[EntityID]*Entity),
	}
}

func (s *State) SortedEntityIDs() []EntityID {
	ids := make([]EntityID, 0, len(s.Entities))
	for id := range s.Entities {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func (s *State) Players() []EntityID {
	var ids []EntityID
	for _, id := range s.SortedEntityIDs() {
		if s.Entities[id].IsPlayer() {
			ids = append(ids, id)
		}
	}
	return ids
}

// Subordinates returns all direct subordinates of lord, sorted by EntityID.
func (s *State) Subordinates(lord EntityID) []EntityID {
	if lord == 0 {
		return nil
	}
	var subs []EntityID
	for _, id := range s.SortedEntityIDs() {
		e := s.Entities[id]
		if e.Lord == lord && id != lord && !e.IsDead() {
			subs = append(subs, id)
		}
	}
	return subs
}

// ControlSubtree returns root and all entities controlled directly or indirectly by root, sorted by EntityID.
func (s *State) ControlSubtree(root EntityID) []EntityID {
	seen := make(map[EntityID]bool)
	queue := []EntityID{root}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		if seen[curr] {
			continue
		}
		if _, ok := s.Entities[curr]; !ok {
			continue
		}
		seen[curr] = true
		for _, sub := range s.Subordinates(curr) {
			if !seen[sub] {
				queue = append(queue, sub)
			}
		}
	}
	out := make([]EntityID, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

// UltimateLord walks the Lord chain to the root entity (with cycle protection).
func (s *State) UltimateLord(id EntityID) EntityID {
	curr := id
	seen := make(map[EntityID]bool)
	for curr != 0 {
		if seen[curr] {
			return curr
		}
		seen[curr] = true
		e, ok := s.Entities[curr]
		if !ok || e.Lord == 0 || e.Lord == curr {
			return curr
		}
		if _, exists := s.Entities[e.Lord]; !exists {
			return curr
		}
		curr = e.Lord
	}
	return 0
}

// StackRoot returns the top-most entity of id's stack (or id itself if unstacked).
func (s *State) StackRoot(id EntityID) EntityID {
	curr := id
	seen := make(map[EntityID]bool)
	for curr != 0 {
		if seen[curr] {
			return curr
		}
		seen[curr] = true
		e, ok := s.Entities[curr]
		if !ok || e.StackParent == 0 || e.StackParent == curr {
			return curr
		}
		if _, exists := s.Entities[e.StackParent]; !exists {
			return curr
		}
		curr = e.StackParent
	}
	return 0
}

// StackChildren returns direct stack children of parentID, sorted by EntityID.
func (s *State) StackChildren(parentID EntityID) []EntityID {
	if parentID == 0 {
		return nil
	}
	var children []EntityID
	for _, id := range s.SortedEntityIDs() {
		e := s.Entities[id]
		if e.StackParent == parentID && id != parentID && !e.IsDead() {
			children = append(children, id)
		}
	}
	return children
}

// StackSubtree returns root and all entities stacked beneath it in deterministic pre-order DFS.
func (s *State) StackSubtree(root EntityID) []EntityID {
	var out []EntityID
	seen := make(map[EntityID]bool)
	var walk func(EntityID)
	walk = func(id EntityID) {
		if seen[id] {
			return
		}
		if _, ok := s.Entities[id]; !ok {
			return
		}
		seen[id] = true
		out = append(out, id)
		for _, child := range s.StackChildren(id) {
			walk(child)
		}
	}
	walk(root)
	return out
}

// StackMembers returns all entities in the stack containing id, starting from StackRoot(id).
func (s *State) StackMembers(id EntityID) []EntityID {
	return s.StackSubtree(s.StackRoot(id))
}

// IsInSubstack reports whether candidate is root or stacked beneath root.
func (s *State) IsInSubstack(root, candidate EntityID) bool {
	return slices.Contains(s.StackSubtree(root), candidate)
}

// Occupants returns all living non-Place entities currently located in placeID, sorted by EntityID.
func (s *State) Occupants(placeID EntityID) []EntityID {
	var out []EntityID
	for _, id := range s.SortedEntityIDs() {
		e := s.Entities[id]
		if e.Kind == KindPlace || e.IsDead() {
			continue
		}
		if e.Location == placeID {
			out = append(out, id)
		}
	}
	return out
}

// PlaceExit looks up an exit from placeID by direction ID.
func (s *State) PlaceExit(placeID EntityID, dir DirectionID) (*Exit, bool) {
	place, ok := s.Entities[placeID]
	if !ok || place.Place == nil {
		return nil, false
	}
	for i := range place.Place.Exits {
		if place.Place.Exits[i].Direction == dir {
			return &place.Place.Exits[i], true
		}
	}
	return nil, false
}

// EffectiveAttitude determines observer's attitude toward target (§2.3).
// Checks stack top's explicit attitude, then ultimate lord's explicit attitude,
// then same-lord friendliness, then stack top's default attitude (default Neutral).
func (s *State) EffectiveAttitude(observerID, targetID EntityID) Attitude {
	obsRoot := s.StackRoot(observerID)
	tgtRoot := s.StackRoot(targetID)

	obs, ok := s.Entities[obsRoot]
	if !ok {
		return AttitudeNeutral
	}

	if obsRoot == tgtRoot {
		return AttitudeFriendly
	}

	// Explicit attitude on stack top toward target or target's stack top.
	if obs.Attitudes != nil {
		if att, ok := obs.Attitudes[targetID]; ok && att.IsValid() {
			return att
		}
		if att, ok := obs.Attitudes[tgtRoot]; ok && att.IsValid() {
			return att
		}
	}

	// Inherit from ultimate lord if observer has no explicit attitude.
	obsLordID := s.UltimateLord(obsRoot)
	tgtLordID := s.UltimateLord(tgtRoot)
	if obsLordID != 0 && obsLordID != obsRoot {
		if lord, ok := s.Entities[obsLordID]; ok && lord.Attitudes != nil {
			if att, ok := lord.Attitudes[targetID]; ok && att.IsValid() {
				return att
			}
			if att, ok := lord.Attitudes[tgtRoot]; ok && att.IsValid() {
				return att
			}
			if tgtLordID != 0 {
				if att, ok := lord.Attitudes[tgtLordID]; ok && att.IsValid() {
					return att
				}
			}
		}
	}

	// Entities sharing the same ultimate lord are Friendly unless overridden above.
	if obsLordID != 0 && obsLordID == tgtLordID {
		return AttitudeFriendly
	}

	if obs.DefaultAttitude.IsValid() {
		return obs.DefaultAttitude
	}
	if obsLordID != 0 && obsLordID != obsRoot {
		if lord, ok := s.Entities[obsLordID]; ok && lord.DefaultAttitude.IsValid() {
			return lord.DefaultAttitude
		}
	}
	return AttitudeNeutral
}
