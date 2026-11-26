package combat

import "math/rand"

// Controller gives the policy that steers a unit.
type Controller func(unit *Unit) Policy

// Result is how a fight played headless went.
type Result struct {
	Winner Side
	Rounds int
	// HeroHP is the health the heroes' side ended with, MaxHP its most.
	HeroHP, MaxHP int
	Potions       int
	// Damage is the damage dealt, by element ("" for powers of none).
	Damage map[string]int
	// Decisions counts the choices made, Repeated the most common one.
	Decisions   int
	Fled        bool
	Surrendered int
	Routed      int
	Deeds       []Deed
	Events      []Event
	// Capped reports a fight cut short at the limit of rounds.
	Capped bool
}

// Play plays a fight to its end, every unit steered by its policy, at
// most limit rounds. With keep the events are kept in the result.
func Play(s *State, rng *rand.Rand, control Controller, limit int, keep bool) Result {
	result := Result{Damage: map[string]int{}}

	note := func(events []Event) {
		for _, event := range events {
			switch event.Kind {
			case EvHit, EvMaul, EvStatusTick, EvVenom:
				result.Damage[event.Element] += event.Amount
			case EvDrinkHeal, EvDrinkMana:
				result.Potions++
			case EvFled:
				result.Fled = true
			case EvSurrender:
				result.Surrendered++
			case EvRout:
				result.Routed++
			}

			if event.Deed != DeedNone {
				result.Deeds = append(result.Deeds, event.Deed)
			}
		}

		if keep {
			result.Events = append(result.Events, events...)
		}
	}

	for {
		unit, events := s.Next(rng)
		note(events)

		if unit == nil {
			break
		}

		if s.Round > limit {
			s.Over, s.Winner, result.Capped = true, Foes, true

			break
		}

		action := control(unit).Choose(Observe(s, unit.Side), unit.ID)
		action.Actor = unit.ID
		result.Decisions++
		note(s.Apply(action, rng))
	}

	if s.Winner == Heroes {
		note(s.Settle(func(hero, _ *Unit) bool { return hero.Temper.Honor >= 0.5 || hero.Temper == (Temperament{}) }))
	}

	result.Winner, result.Rounds = s.Winner, s.Round

	for index := range s.Units {
		if unit := &s.Units[index]; unit.Side == Heroes {
			result.MaxHP += unit.MaxHP
			if unit.Alive() {
				result.HeroHP += max(unit.HP, 0)
			}
		}
	}

	return result
}

// Legacy steers every unit the way the game always did: monsters at
// random, companions by their fixed priorities, heroes by the given bot.
func Legacy(hero Policy) Controller {
	return func(unit *Unit) Policy {
		switch unit.Kind {
		case KindMonster:
			return LegacyMonster
		case KindCompanion:
			return LegacyCompanion
		}

		return hero
	}
}

// Tactics steers every unit by the utility AI, by its own temperament.
func Tactics(tactician Tactician) Controller {
	return func(*Unit) Policy {
		return tactician
	}
}
