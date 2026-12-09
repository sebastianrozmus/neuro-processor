package combat

import (
	"maps"
	"slices"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// UnitView is a combatant as one side sees it. Of its own side a unit
// sees everything; of the other only what shows: health bars, statuses,
// the gear worn, the stance, the blow announced, where it stands. Never
// the bag, the exact power left or the dice to come.
type UnitView struct {
	ID     int
	Name   string
	Side   Side
	Kind   UnitKind
	Leader int
	Shape  world.Shape
	Tier   int
	Boss   bool
	Role   world.Role
	Level  int

	HP, MaxHP int
	// Mana and MaxMana are -1 for the other side; SeenMana and
	// SeenPotions are what it was seen spending.
	Mana, MaxMana int
	SeenMana      int
	SeenPotions   int

	// Might and Guard come from the gear worn, which shows.
	Might     int
	Guard     int
	Pace      int
	Cells     int
	WeaponDie int
	// Scores are known of the own side only.
	Scores [6]int

	// Powers and Bag are the own side's only.
	Powers []Power
	Bag    []Item

	Element  string
	Statuses map[string]int
	Pos      world.Point
	Seated   bool
	Stance   Stance
	Intent   Intent
	// Morale is the own side's; Shaken is what shows of the other's.
	Morale      float64
	Shaken      bool
	Surrendered bool
	Alive       bool
	Temper      Temperament
}

// View is a fight as one side sees it: the only thing a policy or a
// search may decide on.
type View struct {
	Side     Side
	Mode     Mode
	Features Features
	Round    int
	Turn     int
	Moves    int
	Terrain  world.Terrain
	Rain     bool
	Elements *Elements
	Units    []UnitView
}

// Observe is the state as a side sees it.
func Observe(s *State, side Side) View {
	view := View{
		Side: side, Mode: s.Mode, Features: s.Features, Round: s.Round, Turn: s.Turn, Moves: s.Moves,
		Terrain: s.Terrain, Rain: s.Rain, Elements: s.Elements,
		Units: make([]UnitView, 0, len(s.Units)),
	}

	for index := range s.Units {
		unit := &s.Units[index]
		if unit.Gone {
			continue
		}

		seen := s.Seen[unit.ID]
		shown := UnitView{
			ID: unit.ID, Name: unit.Ref.Name, Side: unit.Side, Kind: unit.Kind, Leader: unit.Leader,
			Shape: unit.Shape, Tier: unit.Tier, Boss: unit.Boss, Role: unit.Role, Level: unit.Level,
			HP: unit.HP, MaxHP: unit.MaxHP, Mana: -1, MaxMana: -1, SeenMana: seen.Mana, SeenPotions: seen.Potions,
			Might: unit.Might, Guard: unit.Guard, Pace: unit.Pace, Cells: unit.Cells, WeaponDie: unit.WeaponDie,
			Element: unit.Element, Statuses: maps.Clone(unit.Statuses), Pos: unit.Pos, Seated: unit.Seated,
			Stance: unit.Stance, Intent: unit.Intent, Shaken: unit.Morale < 0.6, Surrendered: unit.Surrendered,
			Alive: unit.Alive(),
		}

		if unit.Side == side {
			shown.Mana, shown.MaxMana = unit.Mana, unit.MaxMana
			shown.Scores, shown.Morale, shown.Temper = unit.Scores, unit.Morale, unit.Temper
			shown.Powers, shown.Bag = slices.Clone(unit.Powers), slices.Clone(unit.Bag)
		}

		view.Units = append(view.Units, shown)
	}

	return view
}

// Unit is the unit of an ID in the view, or nil.
func (v *View) Unit(id int) *UnitView {
	for index := range v.Units {
		if v.Units[index].ID == id {
			return &v.Units[index]
		}
	}

	return nil
}

// Living lists the units of a side still fighting.
func (v *View) Living(side Side) []*UnitView {
	var living []*UnitView

	for index := range v.Units {
		if unit := &v.Units[index]; unit.Side == side && unit.Alive && !unit.Surrendered {
			living = append(living, unit)
		}
	}

	return living
}

// occupied reports whether somebody alive stands on a cell.
func (v *View) occupied(at world.Point) bool {
	for index := range v.Units {
		if unit := &v.Units[index]; unit.Seated && unit.Alive && !unit.Surrendered && unit.Pos == at {
			return true
		}
	}

	return false
}

// reach is where a unit would stand after walking up to a target this
// turn, and whether it is then within reach.
func (v *View) reach(who, target *UnitView) (world.Point, bool) {
	if v.Mode != DnD {
		return who.Pos, true
	}

	at, _ := Walk(who.Pos, target.Pos, v.Moves, v.occupied)

	return at, distance(at, target.Pos) <= 1
}
