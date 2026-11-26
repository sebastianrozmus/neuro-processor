package game

import "github.com/sebastianrozmus/neuro-processor/internal/combat"

// combatDeeds are the deeds of a fight (internal/combat) as the realm's
// events on the bus of deeds (3b).
var combatDeeds = map[combat.Deed]Event{
	combat.DeedSpared:    EventSpared,
	combat.DeedExecuted:  EventExecuted,
	combat.DeedFled:      EventFled,
	combat.DeedShielded:  EventShielded,
	combat.DeedAbandoned: EventAbandoned,
}

// witnessFight lets the hero's companions take to heart the deeds of a
// fight's events: they were there and saw them. A hero who ran leaving a
// companion knocked out also ran, and both deeds are known.
func (r *Realm) witnessFight(hero *player, events []combat.Event) {
	for _, event := range events {
		deed, ok := combatDeeds[event.Deed]
		if !ok {
			continue
		}

		if deed == EventAbandoned {
			r.witness(hero, EventFled, KnownSeen, partyNames(hero)...)
		}

		r.witness(hero, deed, KnownSeen, partyNames(hero)...)
	}
}
