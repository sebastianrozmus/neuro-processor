package combat

import (
	"math/rand"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// The numbers of the rules, as the game has them.
const (
	PoisonRounds = 3
	PoisonDamage = 3
	// ShieldChance is one in this many blows that a humanoid blocks.
	ShieldChance = 3
	FleePercent  = 60

	BoardWidth  = 8
	BoardHeight = 3
	BoltRange   = 5
	BlastRadius = 1
	HeroCells   = 4
)

// ShapePace is how quick monsters of each shape are.
var ShapePace = map[world.Shape]int{
	"beast": 7, "spirit": 7, "serpent": 6, "insect": 6, "humanoid": 5, "machine": 4, "undead": 3, "blob": 2,
}

// BossPaceBonus is what a boss adds to the pace of its shape.
const BossPaceBonus = 2

// ShapeCells is how far monsters of each shape walk in a turn.
var ShapeCells = map[world.Shape]int{
	"beast": 4, "spirit": 4, "serpent": 3, "insect": 3, "humanoid": 3, "machine": 2, "undead": 1, "blob": 1,
}

// RoleCells is how far companions of each role walk in a turn.
var RoleCells = map[world.Role]int{world.RoleFighter: 3, world.RoleHealer: 2, world.RoleMage: 4}

// Modifier is the bonus of an ability score.
func Modifier(score int) int {
	if score >= 10 {
		return (score - 10) / 2
	}

	return -((11 - score) / 2)
}

// D rolls one die.
func D(rng *rand.Rand, sides int) int {
	return 1 + rng.Intn(sides)
}

// Roll is a blow of the imagination mode: the base and up to half again.
func Roll(rng *rand.Rand, base int) int {
	return base + rng.Intn(base/2+1)
}

// Proficiency is the bonus of a hero of the given level.
func Proficiency(level int) int {
	return 2 + (level-1)/4
}

// AttackRoll rolls a d20 against a class and reports whether it hits and
// whether it is a critical hit.
func AttackRoll(rng *rand.Rand, bonus, class int) (hit, crit bool, roll int) {
	roll = D(rng, 20)

	switch roll {
	case 1:
		return false, false, roll
	case 20:
		return true, true, roll
	}

	return roll+bonus >= class, false, roll
}

// Save rolls a saving throw against a difficulty.
func Save(rng *rand.Rand, bonus, difficulty int) bool {
	return D(rng, 20)+bonus >= difficulty
}

// ArmourClass is what an attack roll has to reach against a unit of the
// heroes' side: 10, nimbleness and whatever is worn.
func ArmourClass(u *Unit) int {
	return 10 + Modifier(u.Scores[Dexterity]) + u.Guard
}

// MonsterClass is the armour class of a monster.
func MonsterClass(u *Unit) int {
	class := 10 + 2*u.Tier

	switch u.Shape {
	case "machine":
		class += 2
	case "humanoid":
		class++
	case "blob":
		class -= 2
	}

	if u.Boss {
		class += 2
	}

	return class
}

// MonsterDice is what a monster's blow rolls: the dice and the bonus.
func MonsterDice(u *Unit) (count, sides, bonus int) {
	if u.Boss {
		return 2, 8, 6
	}

	dice := [world.MaxTier][3]int{{1, 6, 2}, {1, 8, 3}, {2, 6, 4}}[min(max(u.Tier, 1), world.MaxTier)-1]

	return dice[0], dice[1], dice[2]
}

// MonsterPace is the pace of a monster of a shape and tier.
func MonsterPace(shape world.Shape, tier int, boss bool) int {
	pace := ShapePace[shape] + tier - 1
	if boss {
		pace += BossPaceBonus
	}

	return pace
}

// classOf is the armour class of any unit.
func classOf(u *Unit) int {
	if u.Kind == KindMonster {
		return MonsterClass(u)
	}

	return ArmourClass(u)
}

// distance is the number of cells between two points, counting diagonals
// as one, as the tabletop game does.
func distance(a, b world.Point) int {
	return max(abs(a.X-b.X), abs(a.Y-b.Y))
}

func abs(value int) int {
	if value < 0 {
		return -value
	}

	return value
}
