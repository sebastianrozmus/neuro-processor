package combat

import (
	"maps"
	"slices"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// Side is one of the two sides of a fight.
type Side int

const (
	// Heroes are the players' heroes and their companions.
	Heroes Side = iota
	// Foes are the monsters.
	Foes
)

// Other is the opposing side.
func (s Side) Other() Side {
	return 1 - s
}

// UnitKind is what a combatant is.
type UnitKind int

const (
	KindHero UnitKind = iota
	KindCompanion
	KindMonster
)

// The ability scores, in the order the game keeps them.
const (
	Strength = iota
	Dexterity
	Constitution
	Intelligence
	Wisdom
	Charisma
)

// Gender is the grammatical gender of a name, for the lines that need it.
type Gender int

const (
	Masculine Gender = iota
	Feminine
	Neuter
	Plural
)

// Cases are the forms of a name; empty ones are not known.
type Cases struct {
	Gen, Dat, Acc, Ins, Loc, Voc string
}

// Ref is how a combatant is named: the name the rules use (with a twin's
// number), its forms and gender.
type Ref struct {
	Name   string
	Forms  Cases
	Gender Gender
	Twin   int
}

// Power is something a unit can cast.
type Power struct {
	Name   string
	Effect world.Effect
	Power  int
	Cost   int
	Innate bool
	// Element is what the power is made of; empty is physical.
	Element string
}

// Item is a potion a unit carries.
type Item struct {
	Name   string
	Effect world.Effect
	Power  int
}

// Intent is a move announced a turn ahead: it lands on the unit's next
// turn unless something breaks it.
type Intent struct {
	Kind   IntentKind
	Target int
}

// IntentKind is what kind of move is announced.
type IntentKind int

const (
	IntentNone IntentKind = iota
	// IntentHeavy is a full-strength blow: twice the damage, one target.
	IntentHeavy
)

// Unit is one combatant, as a value.
type Unit struct {
	ID   int
	Ref  Ref
	Side Side
	Kind UnitKind
	// Leader is the ID of the hero a companion follows (a hero leads
	// themselves); monsters have 0.
	Leader int

	Shape world.Shape
	Tier  int
	Boss  bool
	Role  world.Role
	Level int

	HP, MaxHP     int
	Mana, MaxMana int
	// Might is the damage of a plain blow (imagination), Guard what is
	// taken off a blow received, Pace what orders the turns.
	Might  int
	Guard  int
	Pace   int
	Scores [6]int
	// WeaponDie is the die of the unit's blow in the D&D mode; Cells how
	// far it walks in a turn.
	WeaponDie int
	Cells     int

	Powers []Power
	Bag    []Item

	// Element is what the unit's plain blow is made of; Resist multiplies
	// the damage of each element taken (1 when not listed).
	Element string
	Resist  map[string]float64
	// Statuses are the rounds left of each status; "jad" is the venom of
	// the game as it was.
	Statuses map[string]int

	Pos        world.Point
	Initiative int

	// Temper is how the unit chooses; Preset the name it came from.
	Temper Temperament
	Preset string
	Intent Intent
	Stance Stance
	Morale float64
	// Loyalty is a companion's (0..1): how far they follow orders that
	// put them in danger.
	Loyalty float64

	// Gone marks a unit out of the fight: fled, or with a leader who left;
	// Surrendered a monster that threw down its weapon.
	Gone        bool
	Surrendered bool
	Seated      bool
}

// Alive reports whether the unit is still on its feet in the fight.
func (u *Unit) Alive() bool {
	return u.HP > 0 && !u.Gone
}

// Active reports whether the unit still fights: alive and not surrendered.
func (u *Unit) Active() bool {
	return u.Alive() && !u.Surrendered
}

// Venom is how many rounds of poison are left in the unit.
func (u *Unit) Venom() int {
	return u.Statuses[StatusVenom]
}

// Has reports whether a status is on the unit.
func (u *Unit) Has(status string) bool {
	return u.Statuses[status] > 0
}

func (u *Unit) setStatus(status string, rounds int) {
	if u.Statuses == nil {
		u.Statuses = map[string]int{}
	}

	if rounds <= 0 {
		delete(u.Statuses, status)

		return
	}

	u.Statuses[status] = rounds
}

// Mode is which rules decide the dice.
type Mode int

const (
	// Imagination: damage is the base plus up to half of it again.
	Imagination Mode = iota
	// DnD: a d20 against an armour class, dice, saves and a board.
	DnD
)

// Features switch on what run29 adds to the fight. All off is the game as
// it was, line for line.
type Features struct {
	Elements bool
	Statuses bool
	Intents  bool
	Stances  bool
	Terrain  bool
	Morale   bool
	// Loyalty lets a companion refuse an order that puts them in danger.
	Loyalty bool
}

// All are every feature of run29.
func All() Features {
	return Features{Elements: true, Statuses: true, Intents: true, Stances: true, Terrain: true, Morale: true, Loyalty: true}
}

// State is a whole fight as a value.
type State struct {
	Mode     Mode
	Features Features
	Units    []Unit
	Round    int
	// Terrain is where the fight is; Rain whether it rains there.
	Terrain world.Terrain
	Rain    bool
	// Elements is the world's dictionary of elements; nil means none.
	Elements *Elements
	// Terrains are the modifiers of terrain; nil means the defaults.
	Terrains map[world.Terrain]TerrainRule
	// Queue is the order of the round's turns, by unit ID; Turn points at
	// the current one.
	Queue []int
	Turn  int
	// Moves is how many cells the actor whose turn it is may still walk;
	// Struck how many monsters struck this round (a cramped place).
	Moves  int
	Struck int
	// Over reports the fight ended; Winner who won it.
	Over   bool
	Winner Side
	// Seen counts, per unit ID, the potions and spells the other side
	// has seen it use: what a fair policy may know of its bag and mana.
	Seen map[int]Seen
}

// Seen is what the other side saw a unit spend.
type Seen struct {
	Potions int
	Mana    int
}

// Clone is an independent copy of the state.
func (s State) Clone() State {
	s.Units = slices.Clone(s.Units)
	for index := range s.Units {
		unit := &s.Units[index]
		unit.Powers = slices.Clone(unit.Powers)
		unit.Bag = slices.Clone(unit.Bag)
		unit.Resist = maps.Clone(unit.Resist)
		unit.Statuses = maps.Clone(unit.Statuses)
	}

	s.Queue = slices.Clone(s.Queue)
	s.Seen = maps.Clone(s.Seen)

	return s
}

// Unit is the unit of an ID, or nil.
func (s *State) Unit(id int) *Unit {
	for index := range s.Units {
		if s.Units[index].ID == id {
			return &s.Units[index]
		}
	}

	return nil
}

// Living lists the units of a side still fighting, in order.
func (s *State) Living(side Side) []*Unit {
	var living []*Unit

	for index := range s.Units {
		if unit := &s.Units[index]; unit.Side == side && unit.Active() {
			living = append(living, unit)
		}
	}

	return living
}

// Current is the unit whose turn it is, or nil between rounds.
func (s *State) Current() *Unit {
	if s.Turn < 0 || s.Turn >= len(s.Queue) {
		return nil
	}

	return s.Unit(s.Queue[s.Turn])
}
