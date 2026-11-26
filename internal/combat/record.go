package combat

import (
	"math/rand"
	"slices"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// A fight as a screen acts it out (§6c): every step of it, the events it
// made and the fighters as they stood before and after. The animation is
// driven by these, never by the narration's words.

// Fighter is one combatant as a screen shows them: what can be seen of
// them, nothing of their bag or their mind.
type Fighter struct {
	Name  string      `json:"imie"`
	Side  Side        `json:"strona"`
	Kind  UnitKind    `json:"rodzaj"`
	Shape world.Shape `json:"ksztalt,omitempty"`
	Role  world.Role  `json:"rola,omitempty"`
	Boss  bool        `json:"boss,omitempty"`
	// Look names the figure of a hero (an avatar); the realm fills it in.
	Look    string `json:"wyglad,omitempty"`
	HP      int    `json:"hp"`
	MaxHP   int    `json:"max_hp"`
	Mana    int    `json:"mana,omitempty"`
	MaxMana int    `json:"max_mana,omitempty"`
	// Statuses are the names of the statuses on the fighter, sorted.
	Statuses    []string `json:"statusy,omitempty"`
	Stance      Stance   `json:"postawa,omitempty"`
	Telegraph   bool     `json:"zapowiedz,omitempty"`
	Surrendered bool     `json:"poddany,omitempty"`
	Gone        bool     `json:"odszedl,omitempty"`
}

// Fighters are the units of the state as a screen shows them, in order.
func (s *State) Fighters() []Fighter {
	out := make([]Fighter, 0, len(s.Units))

	for index := range s.Units {
		unit := &s.Units[index]
		fighter := Fighter{
			Name: unit.Ref.Name, Side: unit.Side, Kind: unit.Kind, Shape: unit.Shape, Role: unit.Role, Boss: unit.Boss,
			HP: max(unit.HP, 0), MaxHP: unit.MaxHP, Mana: unit.Mana, MaxMana: unit.MaxMana, Stance: unit.Stance,
			Telegraph: unit.Intent.Kind != IntentNone, Surrendered: unit.Surrendered, Gone: unit.Gone,
		}

		for name, rounds := range unit.Statuses {
			if rounds > 0 {
				fighter.Statuses = append(fighter.Statuses, name)
			}
		}

		slices.Sort(fighter.Statuses)
		out = append(out, fighter)
	}

	return out
}

// Passage is one step of a fight: what a turn (or the start of a round) did.
// Lines are the lines the players read for the events, one each, when
// they differ from the rules' own; Moment is a line of character a
// narrator added to the step, if any.
type Passage struct {
	Round  int       `json:"runda"`
	Events []Event   `json:"zdarzenia"`
	Lines  []string  `json:"linie,omitempty"`
	Moment string    `json:"chwila,omitempty"`
	Before []Fighter `json:"przed"`
	After  []Fighter `json:"po"`
}

// Recording is a whole fight, step by step, with the elements of its
// world for the colours.
type Recording struct {
	Title    string        `json:"tytul"`
	Terrain  world.Terrain `json:"teren,omitempty"`
	Elements []ElementSpec `json:"elementy,omitempty"`
	Steps    []Passage        `json:"kroki"`
}

// Record plays a fight to its end like Play and keeps every step. With a
// bank the lines are its templates and every step with a moment of
// character gets that moment's template as its Moment.
func Record(s *State, rng *rand.Rand, control Controller, limit int, bank Bank) Recording {
	recording := Recording{Terrain: s.Terrain}
	if s.Elements != nil {
		recording.Elements = slices.Clone(s.Elements.List)
	}

	used := map[string]bool{}
	keep := func(before []Fighter, events []Event) {
		if len(events) == 0 {
			return
		}

		step := Passage{Round: s.Round, Events: events, Before: before, After: s.Fighters()}

		if bank != nil {
			for _, event := range events {
				step.Lines = append(step.Lines, bank.Line(Moment{Actor: refIn(s, event.ActorID), Target: refIn(s, event.TargetID), Amount: event.Amount, Status: event.Status, Element: event.Element, Event: event, Used: used}))
			}

			if index, kind, ok := Trigger(events, func(id int) bool {
				unit := s.Unit(id)

				return unit != nil && (unit.Boss || unit.Kind == KindMonster && unit.Tier >= 3)
			}); ok {
				moment := MomentOf(events[index], refIn(s, events[index].ActorID), refIn(s, events[index].TargetID))
				moment.Kind = kind
				step.Moment = bank.Line(moment)
			}
		}

		recording.Steps = append(recording.Steps, step)
	}

	for {
		before := s.Fighters()
		unit, events := s.Next(rng)
		keep(before, events)

		if unit == nil || s.Round > limit {
			break
		}

		before = s.Fighters()
		action := control(unit).Choose(Observe(s, unit.Side), unit.ID)
		action.Actor = unit.ID
		keep(before, s.Apply(action, rng))
	}

	if s.Winner == Heroes {
		before := s.Fighters()
		keep(before, s.Settle(func(hero, _ *Unit) bool { return hero.Temper.Honor >= 0.5 || hero.Temper == (Temperament{}) }))
	}

	return recording
}

func refIn(s *State, id int) Ref {
	if unit := s.Unit(id); unit != nil {
		return unit.Ref
	}

	return Ref{}
}
