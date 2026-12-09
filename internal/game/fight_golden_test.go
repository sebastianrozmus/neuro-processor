package game

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sebastianrozmus/neuro-processor/internal/combat"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// The golden fight logs: forty fights with fixed seeds, both modes, played
// by a scripted hero, every rules' line kept in testdata/fights. They pin
// the fight logic down, so that moving it into its own package changes no
// line. Run with -update-fights to record them anew.
var updateFights = flag.Bool("update-fights", false, "record the golden fight logs anew")

// heroMove is what the scripted hero does on their turn: it reports
// whether it chose something; the script falls back to a plain attack.
type heroMove func(realm *Realm, hero *player, current *fight) bool

// goldenFight is one scripted fight: how the world is set up and how the
// hero plays.
type goldenFight struct {
	name  string
	setup func(t *testing.T, realm *Realm, hero *player) world.Point
	move  heroMove
}

// goldenItem is the test world's item of the name.
func goldenItem(realm *Realm, name string) world.ItemSpec {
	for _, item := range realm.world.Items {
		if item.Name == name {
			return item
		}
	}

	panic("no item " + name)
}

// placeFoes puts fresh monsters of the given kinds east of the settlement.
func placeFoes(realm *Realm, kinds ...int) world.Point {
	var foes []*monster
	for _, kind := range kinds {
		foes = append(foes, realm.newMonster(kind))
	}

	realm.monsters[realm.world.Index(eastTile)] = foes

	return eastTile
}

// shaped adds a kind of monster of a shape and tier and returns its kind.
func shaped(realm *Realm, name string, shape world.Shape, tier int) int {
	realm.world.Monsters = append(realm.world.Monsters, world.MonsterSpec{Name: name, Shape: shape, Tier: tier})

	return len(realm.world.Monsters) - 1
}

// recruit gives the hero a companion of the test world's party realm.
func recruit(realm *Realm, hero *player, kind int) *companion {
	member := realm.newCompanion(kind, hero)
	member.abilities = Abilities{10, 10, 10, 10, 10, 10}
	member.hp, member.mana = member.maxHealth(), member.maxEnergy()
	hero.party = append(hero.party, member)
	realm.hired[kind] = hero.name

	return member
}

func drinkWhenHurt(percent int) heroMove {
	return func(realm *Realm, hero *player, _ *fight) bool {
		if hero.hp*100 >= hero.maxHP()*percent {
			return false
		}

		for index, item := range hero.bag {
			if item.Kind == world.KindPotion && item.Effect == world.EffectHeal {
				realm.Use(hero.name, index)

				return true
			}
		}

		return false
	}
}

func castFirst(realm *Realm, hero *player, _ *fight) bool {
	if len(hero.spells) == 0 || hero.mana < hero.spells[0].Cost() {
		return false
	}

	realm.Cast(hero.name, 0, 0)

	return true
}

func healWhenHurt(realm *Realm, hero *player, _ *fight) bool {
	if hero.hp*2 >= hero.maxHP() || hero.mana < hero.spells[0].Cost() {
		return false
	}

	realm.Cast(hero.name, 0, 0)

	return true
}

func alwaysFlee(realm *Realm, hero *player, _ *fight) bool {
	realm.Flee(hero.name)

	return true
}

func fleeFromRound(round int) heroMove {
	return func(realm *Realm, hero *player, current *fight) bool {
		if current.round < round {
			return false
		}

		realm.Flee(hero.name)

		return true
	}
}

func goldenFights() []goldenFight {
	shapedFight := func(shape world.Shape, tier int, extra func(*Realm, *player)) func(*testing.T, *Realm, *player) world.Point {
		return func(_ *testing.T, realm *Realm, hero *player) world.Point {
			kind := shaped(realm, "Okaz", shape, tier)
			if extra != nil {
				extra(realm, hero)
			}

			return placeFoes(realm, kind)
		}
	}

	return []goldenFight{
		{name: "solo-szczur", setup: func(_ *testing.T, realm *Realm, _ *player) world.Point { return placeFoes(realm, 0) }},
		{name: "dwa-szczury", setup: func(_ *testing.T, realm *Realm, _ *player) world.Point { return placeFoes(realm, 0, 0) }},
		{name: "druzyna-automat", setup: func(_ *testing.T, realm *Realm, hero *player) world.Point {
			recruit(realm, hero, 0)
			recruit(realm, hero, 2)
			hero.autoFight = true

			return placeFoes(realm, 0, 0, 0)
		}},
		{name: "druzyna-reczna", setup: func(_ *testing.T, realm *Realm, hero *player) world.Point {
			recruit(realm, hero, 1)
			recruit(realm, hero, 0)
			hero.hp = 20

			return placeFoes(realm, 0, 0)
		}},
		{name: "boss", setup: func(_ *testing.T, realm *Realm, hero *player) world.Point {
			hero.level = 10
			axe := goldenItem(realm, "Topór")
			hero.weapon = &axe
			hero.hp = hero.maxHP()
			recruit(realm, hero, 0)
			hero.autoFight = true

			return placeFoes(realm, -1)
		}},
		{name: "jad-i-napar", setup: shapedFight("serpent", 2, func(realm *Realm, hero *player) {
			hero.bag = append(hero.bag, goldenItem(realm, "Napar"), goldenItem(realm, "Napar"))
		}), move: drinkWhenHurt(60)},
		{name: "nieumarly", setup: shapedFight("undead", 2, nil)},
		{name: "roj", setup: shapedFight("insect", 2, func(realm *Realm, hero *player) {
			recruit(realm, hero, 0)
			hero.autoFight = true
		})},
		{name: "widmo-iskra", setup: shapedFight("spirit", 1, func(realm *Realm, hero *player) {
			hero.spells = append(hero.spells, goldenItem(realm, "Zwój Iskry"))
		}), move: castFirst},
		{name: "maszyna", setup: shapedFight("machine", 2, func(realm *Realm, hero *player) {
			hero.level = 4
			hero.hp = hero.maxHP()
		})},
		{name: "kwas-w-kaftanie", setup: shapedFight("blob", 1, func(realm *Realm, hero *player) {
			armor := goldenItem(realm, "Kaftan")
			hero.armor = &armor
		})},
		{name: "tarcza", setup: shapedFight("humanoid", 2, func(realm *Realm, hero *player) {
			hero.level = 3
			hero.hp = hero.maxHP()
		})},
		{name: "ucieczka", setup: func(_ *testing.T, realm *Realm, _ *player) world.Point { return placeFoes(realm, 0, 0) }, move: alwaysFlee},
		{name: "ucieczka-pozno", setup: shapedFight("beast", 2, nil), move: fleeFromRound(3)},
		{name: "fala-na-trzy", setup: func(_ *testing.T, realm *Realm, hero *player) world.Point {
			hero.spells = append(hero.spells, goldenItem(realm, "Księga Fali"))
			hero.bag = append(hero.bag, goldenItem(realm, "Wywar"))

			return placeFoes(realm, 0, 0, 0)
		}, move: castFirst},
		{name: "modlitwa", setup: shapedFight("beast", 2, func(realm *Realm, hero *player) {
			hero.spells = append(hero.spells, goldenItem(realm, "Modlitwa"))
		}), move: healWhenHurt},
		{name: "porazka", setup: shapedFight("beast", 3, nil)},
		{name: "legenda", setup: func(_ *testing.T, realm *Realm, hero *player) world.Point {
			realm.world.Companions = append(realm.world.Companions, world.CompanionSpec{Name: "Stara Wiedźma", Role: world.RoleMage, Tier: 3, Legend: true})
			recruit(realm, hero, len(realm.world.Companions)-1)
			hero.autoFight = true
			hero.hp = 15

			return placeFoes(realm, shaped(realm, "Okaz", "serpent", 3), shaped(realm, "Wilk", "beast", 2))
		}},
		{name: "swiat-1", setup: presetFoes(0)},
		{name: "swiat-2", setup: presetFoes(1)},
	}
}

// presetFoes copies the first three monsters of a shipped world into the
// test world and sets them east of the settlement, with a companion along.
func presetFoes(index int) func(*testing.T, *Realm, *player) world.Point {
	return func(t *testing.T, realm *Realm, hero *player) world.Point {
		t.Helper()

		specs, err := world.Presets()
		if err != nil || len(specs) <= index {
			t.Fatalf("presets: %v (%d)", err, len(specs))
		}

		var kinds []int
		for _, spec := range specs[index].Monsters[:min(3, len(specs[index].Monsters))] {
			kinds = append(kinds, shaped(realm, spec.Name, spec.Shape, spec.Tier))
		}

		hero.level = 5
		hero.hp = hero.maxHP()
		recruit(realm, hero, 0)
		hero.autoFight = true

		return placeFoes(realm, kinds...)
	}
}

// goldenRun is how a golden fight is played: on the world's dice, as
// before run29 (legacy), or on the fight's own; drain draws so many numbers
// from the world's dice before the fight, as the weather or the pulse would.
type goldenRun struct {
	legacy bool
	drain  int
	// features and tactics play the fight with run29 switched on.
	features combat.Features
	tactics  bool
}

// playGolden plays one scripted fight and returns its log.
func playGolden(t *testing.T, script goldenFight, mode world.Mode, run goldenRun) string {
	t.Helper()

	realm := partyRealm(t)
	realm.world.Mode = mode
	realm.SetRoundTimeout(time.Hour)
	realm.SetLegacyCombatRNG(run.legacy)
	realm.SetCombat(run.features, run.tactics)

	var log strings.Builder
	realm.fightTap = func(line string) { log.WriteString(line + "\n") }

	name := enlist(realm, "Ala")
	hero := realm.players[name]
	at := script.setup(t, realm, hero)

	for range run.drain {
		realm.rng.Int63()
	}

	hero.pos, hero.prev = home, home
	realm.Move(name, at.X-home.X, at.Y-home.Y)

	for step := 0; step < 400; step++ {
		current := realm.fightOf(hero)
		if current == nil {
			break
		}

		now := realm.current(current)
		if now == nil || now.unit == nil {
			t.Fatalf("%s: the fight waits on nobody", script.name)
		}

		if member, ok := now.unit.(*companion); ok {
			realm.Auto(member.owner.name)

			continue
		}

		before := [2]int{current.round, current.turn}
		if script.move != nil && script.move(realm, hero, current) && realm.fightOf(hero) != current || turnPassed(current, before) {
			continue
		}

		foe := realm.foes(current.pos)[0]
		if realm.dnd() {
			foe = realm.nearestFoe(current, unit(hero))
			realm.approach(current, unit(hero), foe)
		}

		if !realm.dnd() || realm.adjacent(current, unit(hero), foe) {
			realm.Attack(name, realm.indexOf(realm.foes(current.pos), foe))
		}

		if realm.fightOf(hero) == current && !turnPassed(current, before) {
			realm.timeUp(current)
		}
	}

	if realm.fightOf(hero) != nil {
		t.Fatalf("%s: the fight never ended", script.name)
	}

	fmt.Fprintf(&log, "== koniec: %s %d/%d", hero.label(), hero.hp, hero.maxHP())
	for _, member := range hero.party {
		fmt.Fprintf(&log, ", %s %d/%d", member.label(), member.hp, member.maxHealth())
	}

	log.WriteString("\n")

	return log.String()
}

// turnPassed reports whether the turn passed since it was noted.
func turnPassed(current *fight, before [2]int) bool {
	return [2]int{current.round, current.turn} != before
}

// goldenName names a golden fight of a mode.
func goldenName(mode world.Mode, script goldenFight) string {
	return fmt.Sprintf("%s-%s", map[world.Mode]string{world.ModeImagination: "wyobraznia", world.ModeDnD: "dnd"}[mode], script.name)
}

// TestGoldenFights checks both generations of the logs: testdata/fights,
// recorded before run29 and replayed on the world's dice (legacyRNG), and
// testdata/fights-v2, every fight on its own dice.
func TestGoldenFights(t *testing.T) {
	for _, generation := range []struct {
		dir    string
		legacy bool
	}{{"fights", true}, {"fights-v2", false}} {
		t.Run(generation.dir, func(t *testing.T) {
			checkGolden(t, filepath.Join("testdata", generation.dir), goldenRun{legacy: generation.legacy})
		})
	}
}

// TestFightDiceIgnoreTheWorld plays the golden fights after the world's
// dice were drawn from in between: on the fight's own dice nothing of the
// fight changes. Only the spoils, which the world's dice still decide, may.
func TestFightDiceIgnoreTheWorld(t *testing.T) {
	spoils := func(log string) string {
		if at := strings.Index(log, "Zwycięstwo!"); at >= 0 {
			return log[:at]
		}

		return log
	}

	for _, mode := range []world.Mode{world.ModeImagination, world.ModeDnD} {
		for _, script := range goldenFights() {
			plain := playGolden(t, script, mode, goldenRun{})
			drained := playGolden(t, script, mode, goldenRun{drain: 37})

			if spoils(plain) != spoils(drained) {
				t.Errorf("%s: the world's dice changed the fight:\n%s", goldenName(mode, script), firstDifference(spoils(plain), spoils(drained)))
			}
		}
	}
}

func checkGolden(t *testing.T, dir string, run goldenRun) {
	t.Helper()

	// The logs of before run29 are never recorded again: they are the
	// reference the legacy dice must replay.
	update := *updateFights && !run.legacy
	if update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	count := 0

	for _, mode := range []world.Mode{world.ModeImagination, world.ModeDnD} {
		for _, script := range goldenFights() {
			count++
			name := goldenName(mode, script)

			t.Run(name, func(t *testing.T) {
				got := playGolden(t, script, mode, run)
				path := filepath.Join(dir, name+".txt")

				if update {
					if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
						t.Fatal(err)
					}

					return
				}

				want, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("no golden log (run with -update-fights): %v", err)
				}

				if got != strings.ReplaceAll(string(want), "\r\n", "\n") {
					t.Errorf("the fight went otherwise than recorded in %s:\n%s", path, firstDifference(string(want), got))
				}
			})
		}
	}

	if count != 40 {
		t.Errorf("%d golden fights, want 40", count)
	}
}

// firstDifference shows where two logs part.
func firstDifference(want, got string) string {
	wanted, gotten := strings.Split(strings.ReplaceAll(want, "\r\n", "\n"), "\n"), strings.Split(got, "\n")
	for index := range max(len(wanted), len(gotten)) {
		line := func(lines []string) string {
			if index < len(lines) {
				return lines[index]
			}

			return "<koniec>"
		}

		if line(wanted) != line(gotten) {
			return fmt.Sprintf("line %d:\n want %q\n got  %q", index+1, line(wanted), line(gotten))
		}
	}

	return "(same lines)"
}

// TestFightSerialIsSaved keeps the count of fights across a save: a loaded
// world seeds its next fight anew instead of replaying the first.
func TestFightSerialIsSaved(t *testing.T) {
	realm := testRealm(t)
	hero := enlist(realm, "Ala")
	do(realm, hero, "e")

	current := realm.fightOf(realm.players[hero])
	if current == nil || current.serial != 1 || current.rng == nil {
		t.Fatalf("fight = %+v", current)
	}

	restored, err := Restore(realm.State(hero), 1)
	if err != nil {
		t.Fatal(err)
	}

	if restored.fightSerial != 1 {
		t.Errorf("fight serial after loading = %d", restored.fightSerial)
	}
}

// TestRun29FightsThroughTheRealm plays the golden fights with every
// feature of run29 and the utility AI on: each ends, and the new rules
// show in the lines (announced blows, stances, statuses).
func TestRun29FightsThroughTheRealm(t *testing.T) {
	seen := map[string]bool{}

	for _, mode := range []world.Mode{world.ModeImagination, world.ModeDnD} {
		for _, script := range goldenFights() {
			log := playGolden(t, script, mode, goldenRun{features: combat.All(), tactics: true})

			for _, mark := range []string{"bierze zamach", "przyjmuje gardę", "rusza do natarcia", "Jad działa"} {
				seen[mark] = seen[mark] || strings.Contains(log, mark)
			}
		}
	}

	for _, mark := range []string{"bierze zamach", "Jad działa"} {
		if !seen[mark] {
			t.Errorf("no fight showed %q: %v", mark, seen)
		}
	}
}
