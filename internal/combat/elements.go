package combat

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// Physical is the element of a plain blow with nothing else in it; it is
// always neutral in the circle of elements.
const Physical = "fizyczny"

// StatusVenom is the venom the game always had.
const StatusVenom = "jad"

// ElementSpec is one element of a world: its id and how it is named.
type ElementSpec struct {
	ID   string `json:"id"`
	Name string `json:"nazwa"`
	// Instrumental and Accusative are the forms the lines need ("ogniem",
	// "na wodę").
	Instrumental string `json:"narzednik"`
	Accusative   string `json:"biernik"`
	// Status is what a hit of the element leaves on its target.
	Status string `json:"status,omitempty"`
	// Colour is how a screen paints the element (a spell's projectile, the
	// icon of its status), as an index of the terminal's 256 colours; zero
	// leaves it to the screen.
	Colour uint8 `json:"kolor,omitempty"`
}

// Combo is what an element does to a target with a status on it.
type Combo struct {
	Status  string  `json:"status"`
	Element string  `json:"element"`
	Factor  float64 `json:"mnoznik,omitempty"`
	Gives   string  `json:"nadaje,omitempty"`
	Removes bool    `json:"zdejmuje,omitempty"`
	Text    string  `json:"opis,omitempty"`
}

// StatusRule is what a status does.
type StatusRule struct {
	Name string `json:"nazwa"`
	// State words the status taking hold, after the name of who it holds
	// ("jest mokry").
	State string `json:"stan"`
	// StateFeminine, StateNeuter and StatePlural are the same words for
	// who is of another gender ("jest mokra"); empty ones fall back to State.
	StateFeminine string `json:"stan_z,omitempty"`
	StateNeuter   string `json:"stan_n,omitempty"`
	StatePlural   string `json:"stan_mn,omitempty"`
	Rounds        int    `json:"rundy"`
	// Damage is the range of what it takes every round.
	Damage [2]int `json:"obrazenia,omitempty"`
	// SkipTurn loses the whole turn; FailPercent is the chance to lose
	// the action; HitPenalty what it takes off an attack roll; Root
	// keeps the unit from moving and fleeing.
	SkipTurn    bool `json:"traci_ture,omitempty"`
	FailPercent int  `json:"utrata_akcji,omitempty"`
	HitPenalty  int  `json:"kara_trafienia,omitempty"`
	Root        bool `json:"unieruchamia,omitempty"`
	// NotLethal leaves its victim at a point of health, as venom does.
	NotLethal bool `json:"nie_zabija,omitempty"`
}

// For is the words of the status taking hold of one of a gender.
func (rule StatusRule) For(gender Gender) string {
	words := map[Gender]string{Feminine: rule.StateFeminine, Neuter: rule.StateNeuter, Plural: rule.StatePlural}[gender]
	if words == "" {
		return rule.State
	}

	return words
}

// Factors are the multipliers of the circle of elements.
type Factors struct {
	Advantage float64 `json:"przewaga"`
	Weakness  float64 `json:"slabosc"`
}

// Elements is a world's dictionary of elements: which there are, which
// beats which, what they combine into and the statuses they leave. It is
// data: a world of science fiction renames everything (plazma, kriogen)
// and keeps the rules.
type Elements struct {
	List        []ElementSpec                      `json:"lista"`
	Beats       map[string][]string                `json:"przewagi"`
	Factors     Factors                            `json:"mnozniki"`
	Combos      []Combo                            `json:"kombinacje,omitempty"`
	Statuses    map[string]StatusRule              `json:"statusy,omitempty"`
	ShapeResist map[world.Shape]map[string]float64 `json:"odpornosci_ksztaltow,omitempty"`
}

//go:embed data/elements.json
var defaultElements []byte

// DefaultElements is the dictionary of the fantasy worlds.
func DefaultElements() *Elements {
	elements, err := ParseElements(defaultElements)
	if err != nil {
		panic(err)
	}

	return elements
}

// ParseElements reads and checks a dictionary of elements, filling in the
// statuses and factors it leaves out from the defaults.
func ParseElements(data []byte) (*Elements, error) {
	var elements Elements
	if err := json.Unmarshal(data, &elements); err != nil {
		return nil, err
	}

	if err := elements.normalize(); err != nil {
		return nil, err
	}

	return &elements, nil
}

// normalize checks that every name the dictionary uses is one it knows.
func (e *Elements) normalize() error {
	if len(e.List) == 0 {
		return fmt.Errorf("elementy: pusta lista")
	}

	if e.Factors.Advantage <= 0 {
		e.Factors.Advantage = 1.5
	}

	if e.Factors.Weakness <= 0 {
		e.Factors.Weakness = 0.5
	}

	if e.Statuses == nil {
		e.Statuses = map[string]StatusRule{}
	}

	if _, ok := e.Statuses[StatusVenom]; !ok {
		e.Statuses[StatusVenom] = StatusRule{Name: "jad", State: "jest zatruty", Rounds: PoisonRounds, Damage: [2]int{PoisonDamage, PoisonDamage}, NotLethal: true}
	}

	known := map[string]bool{Physical: true}
	for _, element := range e.List {
		if element.ID == "" || known[element.ID] {
			return fmt.Errorf("elementy: brak albo powtórzone id %q", element.ID)
		}

		known[element.ID] = true
	}

	for _, element := range e.List {
		if _, ok := e.Statuses[element.Status]; element.Status != "" && !ok {
			return fmt.Errorf("elementy: %s nadaje nieznany status %q", element.ID, element.Status)
		}
	}

	for from, beaten := range e.Beats {
		for _, to := range append([]string{from}, beaten...) {
			if !known[to] || to == Physical {
				return fmt.Errorf("elementy: przewaga z nieznanym elementem %q", to)
			}
		}
	}

	for _, combo := range e.Combos {
		_, status := e.Statuses[combo.Status]
		_, gives := e.Statuses[combo.Gives]

		if !status || !known[combo.Element] || (combo.Gives != "" && !gives) {
			return fmt.Errorf("elementy: kombinacja %s+%s z nieznanym statusem albo elementem", combo.Status, combo.Element)
		}
	}

	return nil
}

// Element is the element of an id, if the dictionary has it.
func (e *Elements) Element(id string) (ElementSpec, bool) {
	for _, element := range e.List {
		if element.ID == id {
			return element, true
		}
	}

	return ElementSpec{}, false
}

// IDs are the ids of the elements, in order.
func (e *Elements) IDs() []string {
	ids := make([]string, 0, len(e.List))
	for _, element := range e.List {
		ids = append(ids, element.ID)
	}

	return ids
}

// Edge is what the circle gives an element against a target of another:
// the advantage, the weakness or 1.
func (e *Elements) Edge(attack, defence string) float64 {
	switch {
	case attack == "" || defence == "" || attack == Physical || defence == Physical:
		return 1
	case slices.Contains(e.Beats[attack], defence):
		return e.Factors.Advantage
	case slices.Contains(e.Beats[defence], attack):
		return e.Factors.Weakness
	}

	return 1
}

// Resistance is what a unit takes of an element: its own resistance or
// the default of its shape.
func (e *Elements) Resistance(u *Unit, element string) float64 {
	if element == "" {
		return 1
	}

	if value, ok := u.Resist[element]; ok {
		return value
	}

	if value, ok := e.ShapeResist[u.Shape][element]; ok && u.Kind == KindMonster {
		return value
	}

	return 1
}

// Combo is what an element does to a target with its statuses, if any.
func (e *Elements) Combo(u *Unit, element string) (Combo, bool) {
	for _, combo := range e.Combos {
		if combo.Element == element && u.Has(combo.Status) {
			return combo, true
		}
	}

	return Combo{}, false
}

// statusOrder is the order statuses work in at the start of a round:
// venom first, as it always did, then the rest by name.
func (e *Elements) statusOrder() []string {
	order := []string{StatusVenom}
	for name := range e.Statuses {
		if name != StatusVenom {
			order = append(order, name)
		}
	}

	slices.Sort(order[1:])

	return order
}

// legacyStatuses are the only status the game had, for a fight without
// a dictionary of elements.
var legacyStatuses = &Elements{
	Statuses: map[string]StatusRule{
		StatusVenom: {Name: "jad", State: "jest zatruty", Rounds: PoisonRounds, Damage: [2]int{PoisonDamage, PoisonDamage}, NotLethal: true},
	},
}

// elements is the fight's dictionary, or the one of venom alone.
func (s *State) elements() *Elements {
	if s.Elements == nil {
		return legacyStatuses
	}

	return s.Elements
}
