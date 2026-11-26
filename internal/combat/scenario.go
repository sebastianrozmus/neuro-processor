package combat

import (
	"fmt"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// The numbers of heroes and companions, as the game has them (realm.go,
// party.go): the builders here make units the way the realm does, for
// fights played without one.
const (
	baseHP       = 40
	baseMana     = 12
	baseAttack   = 3
	hpPerLevel   = 6
	manaPerLevel = 2
	heroPace     = 6

	companionBaseMana   = 6
	companionHPPerLevel = 4
	companionLevelsPer  = 2
	legendPace          = 2
)

var rolePace = map[world.Role]int{world.RoleFighter: 5, world.RoleHealer: 4, world.RoleMage: 6}

// Gear is what a hero or companion wears and carries.
type Gear struct {
	Weapon, Armor, Charm *world.ItemSpec
	Spells               []world.ItemSpec
	Bag                  []world.ItemSpec
}

func charm(gear Gear, effect world.Effect) int {
	if gear.Charm != nil && gear.Charm.Effect == effect {
		return gear.Charm.Power()
	}

	return 0
}

func weaponDie(gear Gear, fallback int) int {
	if gear.Weapon != nil {
		return [world.MaxTier]int{6, 8, 10}[min(max(gear.Weapon.Tier, 1), world.MaxTier)-1]
	}

	return fallback
}

func powersOf(spells []world.ItemSpec) []Power {
	powers := make([]Power, 0, len(spells))
	for _, spell := range spells {
		powers = append(powers, Power{Name: spell.Name, Effect: spell.Effect, Power: spell.Power(), Cost: spell.Cost()})
	}

	return powers
}

func itemsOf(bag []world.ItemSpec) []Item {
	items := make([]Item, 0, len(bag))
	for _, item := range bag {
		if item.Kind == world.KindPotion {
			items = append(items, Item{Name: item.Name, Effect: item.Effect, Power: item.Power()})
		}
	}

	return items
}

// Hero is a hero of a level with scores and gear, as the realm makes one.
func Hero(id int, name string, level int, scores [6]int, gear Gear) Unit {
	unit := Unit{
		ID: id, Ref: Ref{Name: name}, Side: Heroes, Kind: KindHero, Leader: id, Level: level, Scores: scores,
		Powers: powersOf(gear.Spells), Bag: itemsOf(gear.Bag), Cells: HeroCells, Morale: 1,
	}

	unit.MaxHP = max(1, baseHP+(level-1)*hpPerLevel+Modifier(scores[Constitution])*level+charm(gear, world.EffectVigor))
	unit.MaxMana = max(0, baseMana+(level-1)*manaPerLevel+Modifier(scores[Intelligence])*2+charm(gear, world.EffectFocus))
	unit.Might = baseAttack + (level - 1) + Modifier(scores[Strength]) + charm(gear, world.EffectPower)
	unit.Guard = charm(gear, world.EffectWard)
	unit.Pace = heroPace + (level-1)/2 + Modifier(scores[Dexterity])
	unit.WeaponDie = weaponDie(gear, 4)

	if gear.Weapon != nil {
		unit.Might += gear.Weapon.Power()
	}

	if gear.Armor != nil {
		unit.Guard += gear.Armor.Power()
		unit.Pace -= gear.Armor.Tier
	}

	unit.Pace = max(unit.Pace, 1)
	unit.HP, unit.Mana = unit.MaxHP, unit.MaxMana

	return unit
}

// Companion is a companion of a level following a hero, as the realm
// makes one, with the inborn powers of their role.
func Companion(id, leader int, spec world.CompanionSpec, level int, scores [6]int, gear Gear, gender Gender) Unit {
	stats := spec.Stats()
	unit := Unit{
		ID: id, Ref: Ref{Name: spec.Name, Gender: gender}, Side: Heroes, Kind: KindCompanion, Leader: leader,
		Role: spec.Role, Tier: spec.Tier, Level: level, Scores: scores, Bag: itemsOf(gear.Bag), Morale: 1,
		Cells: RoleCells[spec.Role],
	}

	unit.MaxHP = max(1, stats.HP+(level-1)*companionHPPerLevel+Modifier(scores[Constitution])*level+charm(gear, world.EffectVigor))
	unit.MaxMana = max(0, companionBaseMana+level+Modifier(scores[Intelligence])*2+charm(gear, world.EffectFocus))
	unit.Might = stats.Attack + (level-1)/companionLevelsPer + Modifier(scores[Strength]) + charm(gear, world.EffectPower)
	unit.Guard = charm(gear, world.EffectWard)
	unit.Pace = rolePace[spec.Role] + spec.Tier - 1 + Modifier(scores[Dexterity])
	unit.WeaponDie = weaponDie(gear, map[world.Role]int{world.RoleFighter: 8, world.RoleHealer: 4, world.RoleMage: 6}[spec.Role])

	if spec.Legend {
		unit.Pace += legendPace
	}

	if gear.Weapon != nil {
		unit.Might += gear.Weapon.Power()
	}

	if gear.Armor != nil {
		unit.Guard += gear.Armor.Power()
		unit.Pace -= gear.Armor.Tier
	}

	unit.Pace = max(unit.Pace, 1)

	heal := world.ItemSpec{Name: "Opatrunek", Kind: world.KindSpell, Effect: world.EffectHeal, Tier: spec.Tier}
	blast := world.ItemSpec{Name: "Podmuch", Kind: world.KindSpell, Effect: world.EffectBlast, Tier: spec.Tier}

	var innate []world.ItemSpec

	switch {
	case spec.Legend:
		innate = []world.ItemSpec{blast, heal}
	case spec.Role == world.RoleHealer:
		innate = []world.ItemSpec{heal}
	case spec.Role == world.RoleMage:
		innate = []world.ItemSpec{blast}
	}

	for _, power := range powersOf(innate) {
		power.Innate = true
		unit.Powers = append(unit.Powers, power)
	}

	unit.Powers = append(unit.Powers, powersOf(gear.Spells)...)
	unit.HP, unit.Mana = unit.MaxHP, unit.MaxMana

	return unit
}

// Monster is a monster of a world's kind, or its boss, with the
// temperament its world names or its shape gives.
func Monster(id int, name string, shape world.Shape, tier int, boss bool, presets Presets) Unit {
	stats := world.StatsFor(tier, boss)
	if boss {
		tier = world.MaxTier
	}

	unit := Unit{
		ID: id, Ref: Ref{Name: name}, Side: Foes, Kind: KindMonster, Shape: shape, Tier: tier, Boss: boss,
		HP: stats.HP, MaxHP: stats.HP, Might: stats.Attack, Pace: MonsterPace(shape, tier, boss),
		Cells: ShapeCells[shape], Morale: 1,
	}

	if presets != nil {
		unit.Preset, unit.Temper = presets.PresetFor(shape, tier, boss)
	}

	return unit
}

// NumberTwins gives monsters of one name numbers ("Szczur 1", "Szczur 2"),
// as the realm does on a tile.
func NumberTwins(units []Unit) {
	count := map[string]int{}
	for _, unit := range units {
		if unit.Kind == KindMonster {
			count[unit.Ref.Name]++
		}
	}

	seen := map[string]int{}
	for index := range units {
		unit := &units[index]
		if unit.Kind != KindMonster || count[unit.Ref.Name] < 2 {
			continue
		}

		seen[unit.Ref.Name]++
		unit.Ref.Twin = seen[unit.Ref.Name]
		unit.Ref.Name = fmt.Sprintf("%s %d", unit.Ref.Name, unit.Ref.Twin)
	}
}
