package combat

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// Temperament is how a combatant chooses, every trait from 0 to 1. It
// never changes what a unit can do, only what it prefers.
type Temperament struct {
	// Aggression weighs damage dealt against the risk; Caution raises the
	// worth of defence, healing and flight when hurt; Cunning picks the
	// target (0 the nearest or any, 1 the weakest, the healer, the one
	// weak to its element); Honor spares the beaten and gives up rather
	// than run; Fear is how fast morale drops.
	Aggression float64 `json:"agresja"`
	Caution    float64 `json:"ostroznosc"`
	Cunning    float64 `json:"przebieglosc"`
	Honor      float64 `json:"honor"`
	Fear       float64 `json:"lek"`
	// Temperature, above 0, makes the choice a softmax instead of the
	// best: readable, human mistakes.
	Temperature float64 `json:"temperatura,omitempty"`
	// NoSurrender runs instead of giving up; NoMorale never breaks.
	NoSurrender bool `json:"bez_kapitulacji,omitempty"`
	NoMorale    bool `json:"bez_morale,omitempty"`
}

// The presets of temperament.
const (
	PresetBerserker = "berserker"
	PresetCoward    = "tchorz"
	PresetTactician = "taktyk"
	PresetKnight    = "rycerz"
	PresetAnimal    = "zwierze"
)

//go:embed data/presets.json
var defaultPresets []byte

// Presets are the temperaments a world may name, by name.
type Presets map[string]Temperament

// DefaultPresets are the five presets of run29.
func DefaultPresets() Presets {
	presets, err := ParsePresets(defaultPresets)
	if err != nil {
		panic(err)
	}

	return presets
}

// ParsePresets reads presets; a world's override every trait in 0..1.
func ParsePresets(data []byte) (Presets, error) {
	var presets Presets
	if err := json.Unmarshal(data, &presets); err != nil {
		return nil, err
	}

	for name, temper := range presets {
		for _, value := range []float64{temper.Aggression, temper.Caution, temper.Cunning, temper.Honor, temper.Fear} {
			if value < 0 || value > 1 {
				return nil, fmt.Errorf("temperament %s: cecha poza 0..1", name)
			}
		}
	}

	return presets, nil
}

// Merged is the presets with a world's on top.
func (p Presets) Merged(over Presets) Presets {
	merged := maps.Clone(p)
	maps.Copy(merged, over)

	return merged
}

// Names are the presets' names, sorted.
func (p Presets) Names() []string {
	return slices.Sorted(maps.Keys(p))
}

// PresetFor is the preset a monster of a shape gets when its world names
// none, with the changes the shape makes to it.
func (p Presets) PresetFor(shape world.Shape, tier int, boss bool) (string, Temperament) {
	name := PresetAnimal

	switch {
	case boss:
		name = PresetTactician
	case shape == "humanoid" && tier >= 2:
		name = PresetTactician
	case shape == "humanoid":
		name = PresetCoward
	case shape == "undead":
		name = PresetBerserker
	case shape == "machine", shape == "spirit":
		name = PresetTactician
	}

	temper := p[name]

	switch shape {
	case "undead":
		temper.Fear = 0
	case "machine":
		temper.Fear, temper.NoSurrender = 0, true
	case "insect", "blob":
		temper.NoMorale = true
	}

	return name, temper
}

// FromTraits is the temperament of a character of the world (run28 3a):
// the traits it has for fighting when given, the rest from its manner.
func FromTraits(traits world.Traits) Temperament {
	irritable, pride, fear := traits.Of(world.TraitIrritable), traits.Of(world.TraitPride), traits.Of(world.TraitFear)

	temper := Temperament{
		Aggression: 0.4*irritable + 0.3*pride + 0.3*(1-fear),
		Caution:    0.7*fear + 0.3*(1-pride),
		Cunning:    traits.Of(TraitCunning),
		Honor:      traits.Of(world.TraitHonor),
		Fear:       fear,
	}

	if value, ok := traits[TraitAggression]; ok {
		temper.Aggression = min(max(value, 0), 1)
	}

	return temper
}

// The traits a character may have for fighting alone.
const (
	TraitAggression = "agresja"
	TraitCunning    = "przebieglosc"
)

// Loyalty is how far a companion follows the hero (0..1): their honour,
// trust and respect (from -1 to 1).
func Loyalty(honor, trust, respect float64) float64 {
	return min(max(0.3*honor+0.35*(trust+1)/2+0.35*(respect+1)/2, 0), 1)
}

// threshold is the health share below which caution starts to count.
func (t Temperament) threshold() float64 {
	return 0.2 + 0.4*t.Caution
}

// Refuses reports whether a companion of a loyalty, at a share of their
// health, refuses an order to attack: the less loyal, the sooner danger
// wins. One loyal past two thirds never refuses.
func Refuses(loyalty, health float64) bool {
	return 1-health > 0.6+0.6*loyalty
}

// RefusalLine is what the rules say of a refused order.
func RefusalLine(name string) string {
	return name + " odmawia: za duże ryzyko."
}
