package combat

import (
	"fmt"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// Dictionaries are what a world says of fighting: its elements (nil when
// it has none, and then it fights as before) and its presets of
// temperament on top of the default ones.
func Dictionaries(spec *world.Spec) (*Elements, Presets, error) {
	presets := DefaultPresets()

	if len(spec.Temperaments) > 0 {
		own, err := ParsePresets(spec.Temperaments)
		if err != nil {
			return nil, nil, err
		}

		presets = presets.Merged(own)
	}

	if len(spec.Elements) == 0 {
		return nil, presets, nil
	}

	elements, err := ParseElements(spec.Elements)
	if err != nil {
		return nil, nil, err
	}

	for _, monster := range spec.Monsters {
		if _, ok := elements.Element(monster.Element); monster.Element != "" && !ok {
			return nil, nil, fmt.Errorf("%s: nieznany element %q", monster.Name, monster.Element)
		}
	}

	return elements, presets, nil
}

// withTemper gives a monster the temperament its world names, if the
// world knows it.
func withTemper(unit Unit, name string, presets Presets) Unit {
	if temper, ok := presets[name]; ok {
		unit.Preset, unit.Temper = name, temper
	}

	return unit
}

// MonsterOf is a monster of a world's kind.
func MonsterOf(id int, spec world.MonsterSpec, presets Presets) Unit {
	unit := Monster(id, spec.Name, spec.Shape, spec.Tier, false, presets)
	unit.Element = spec.Element

	return withTemper(unit, spec.Temperament, presets)
}

// BossOf is a world's boss.
func BossOf(id int, spec world.BossSpec, presets Presets) Unit {
	unit := Monster(id, spec.Name, spec.Shape, world.MaxTier, true, presets)
	unit.Element = spec.Element

	return withTemper(unit, spec.Temperament, presets)
}
