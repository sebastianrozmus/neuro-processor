package combat

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// duel is a hero against one monster, the hero's turn first.
func duel(mode Mode, foe Unit) *State {
	hero := Hero(1, "Ala", 1, flat, Gear{})
	hero.Pace = 99

	return &State{Mode: mode, Units: []Unit{hero, foe}}
}

// turnOf plays the fight on to the given unit's turn.
func turnOf(t *testing.T, s *State, rng *rand.Rand, id int) {
	t.Helper()

	for range 50 {
		unit, _ := s.Next(rng)
		if unit == nil {
			t.Fatal("the fight ended")
		}

		if unit.ID == id {
			return
		}

		s.Apply(Action{Kind: Wait, Actor: unit.ID}, rng)
	}

	t.Fatal("never the turn of", id)
}

func TestShapeTraitsSoftenBlows(t *testing.T) {
	cases := []struct {
		shape world.Shape
		note  string
		check func(damage, might int) bool
	}{
		{"spirit", " (widmo)", func(damage, might int) bool { return damage <= (might+might/2)/2 }},
		{"machine", " (pancerz)", func(damage, might int) bool { return damage <= might+might/2-3 }},
		{"humanoid", " (tarcza)", func(damage, might int) bool { return damage <= (might+might/2)/2 }},
	}

	for _, test := range cases {
		seen := false

		for seed := range int64(40) {
			s := duel(Imagination, Monster(2, "Okaz", test.shape, 2, false, nil))
			rng := NewRNG(seed)
			turnOf(t, s, rng, 1)

			events := s.Apply(Action{Kind: Strike, Actor: 1, Target: 2}, rng)
			if len(events) == 0 || events[0].Kind != EvHit {
				t.Fatalf("%s: %+v", test.shape, events)
			}

			if events[0].Note == test.note {
				seen = true
				if !test.check(events[0].Amount, s.Unit(1).Might) {
					t.Errorf("%s: %d through the trait", test.shape, events[0].Amount)
				}
			}
		}

		if !seen {
			t.Errorf("%s never showed %q", test.shape, test.note)
		}
	}
}

func TestMonsterTraits(t *testing.T) {
	// A frenzied beast strikes twice.
	beast := Monster(2, "Wilk", "beast", 1, false, nil)
	beast.HP = 5
	s := duel(Imagination, beast)
	rng := NewRNG(1)
	turnOf(t, s, rng, 2)

	if events := s.Apply(LegacyMonster.Choose(Observe(s, Foes), 2), rng); len(events) != 2 {
		t.Errorf("frenzy: %v", Lines(events))
	}

	// A swarm bites two at once, each at half.
	s = &State{Units: []Unit{Hero(1, "Ala", 1, flat, Gear{}), companionOf(3, bogna), Monster(2, "Rój", "insect", 2, false, nil)}}
	s.Units[0].Pace, s.Units[1].Pace = 1, 1
	turnOf(t, s, rng, 2)

	events := s.Apply(LegacyMonster.Choose(Observe(s, Foes), 2), rng)
	if len(events) != 2 || events[0].TargetID == events[1].TargetID {
		t.Errorf("swarm: %v", Lines(events))
	}

	// A serpent's bite poisons; the venom never kills.
	s = duel(Imagination, Monster(2, "Wąż", "serpent", 1, false, nil))
	s.Units[0].Pace = 1
	turnOf(t, s, rng, 2)
	s.Apply(LegacyMonster.Choose(Observe(s, Foes), 2), rng)

	if hero := s.Unit(1); hero.Venom() != PoisonRounds {
		t.Fatalf("venom %d", hero.Venom())
	}

	s.Unit(1).HP = 2
	s.Unit(2).Might = 0
	turnOf(t, s, rng, 1)
	s.Apply(Action{Kind: Wait, Actor: 1}, rng)
	turnOf(t, s, rng, 2)

	if hero := s.Unit(1); hero.HP != 1 {
		t.Errorf("venom left %d health", hero.HP)
	}

	// A blob's acid ignores armour; the boss's fury hits half as hard again.
	armour := world.ItemSpec{Kind: world.KindArmor, Effect: world.EffectNone, Tier: 3}
	for _, shape := range []world.Shape{"blob", "beast"} {
		s = &State{Units: []Unit{Hero(1, "Ala", 1, flat, Gear{Armor: &armour}), Monster(2, "Okaz", shape, 1, false, nil)}}
		s.Units[0].Pace = 1
		s.Unit(2).Might = 10
		turnOf(t, s, NewRNG(3), 2)

		events := s.Apply(LegacyMonster.Choose(Observe(s, Foes), 2), NewRNG(3))
		blob := strings.Contains(events[0].Note, "Kwas")

		if (shape == "blob") != blob || (blob && events[0].Amount < 10) || (!blob && events[0].Amount > 10) {
			t.Errorf("%s through armour 5: %v", shape, Lines(events))
		}
	}

	boss := Monster(2, "Szef", "humanoid", 0, true, nil)
	boss.HP = boss.MaxHP / 4
	s = duel(Imagination, boss)
	s.Units[0].Pace = 1
	turnOf(t, s, NewRNG(4), 2)

	if events := s.Apply(LegacyMonster.Choose(Observe(s, Foes), 2), NewRNG(4)); events[0].Amount < 16*3/2 {
		t.Errorf("fury: %v", Lines(events))
	}

	// The undead knit at the start of a round.
	ghoul := Monster(2, "Ghul", "undead", 2, false, nil)
	ghoul.HP = 10
	s = duel(Imagination, ghoul)
	s.Unit(2).Might = 0

	turnOf(t, s, rng, 1)
	s.Apply(Action{Kind: Wait, Actor: 1}, rng)
	_, events = s.Next(rng)
	s.Apply(Action{Kind: Wait, Actor: 2}, rng)
	_, events = s.Next(rng)

	if len(events) != 1 || events[0].Kind != EvRegen || events[0].Amount != 4 {
		t.Errorf("regen: %v", Lines(events))
	}
}

func TestDnDDice(t *testing.T) {
	ones, twenties := false, false

	for seed := range int64(200) {
		hit, crit, roll := AttackRoll(NewRNG(seed), 100, 5)

		switch roll {
		case 1:
			ones = ones || !hit
		case 20:
			twenties = twenties || (hit && crit)
		default:
			if !hit || crit {
				t.Fatalf("roll %d with +100: hit %v crit %v", roll, hit, crit)
			}
		}
	}

	if !ones || !twenties {
		t.Error("a 1 must miss and a 20 crit")
	}

	foe := Monster(1, "Okaz", "machine", 2, false, nil)
	if MonsterClass(&foe) != 16 {
		t.Errorf("machine class %d", MonsterClass(&foe))
	}

	boss := Monster(1, "Szef", "blob", 0, true, nil)
	if count, sides, bonus := MonsterDice(&boss); MonsterClass(&boss) != 16 || count != 2 || sides != 8 || bonus != 6 {
		t.Errorf("boss: class %d dice %dk%d+%d", MonsterClass(&boss), count, sides, bonus)
	}

	if Proficiency(1) != 2 || Proficiency(5) != 3 || Modifier(8) != -1 || Modifier(15) != 2 {
		t.Error("proficiency or modifier")
	}
}

// randomFight is a fight of a hero, maybe a companion, and one to three
// monsters of any shape, with every feature of run29 when asked.
func randomFight(seed int64, mode Mode, features Features) *State {
	rng := rand.New(rand.NewSource(seed))
	presets := DefaultPresets()

	potion := world.ItemSpec{Name: "Napar", Kind: world.KindPotion, Effect: world.EffectHeal, Tier: 1}
	bolt := world.ItemSpec{Name: "Iskra", Kind: world.KindSpell, Effect: world.EffectBolt, Tier: 1}
	hero := Hero(1, "Ala", 1+rng.Intn(6), flat, Gear{Spells: []world.ItemSpec{bolt}, Bag: []world.ItemSpec{potion, potion}})
	hero.Temper = presets[PresetKnight]

	units := []Unit{hero}
	if rng.Intn(2) == 0 {
		mate := companionOf(2, []world.CompanionSpec{bogna, wiesza}[rng.Intn(2)])
		mate.Temper = presets[PresetTactician]
		units = append(units, mate)
	}

	for index := range 1 + rng.Intn(3) {
		shape := world.Shapes[rng.Intn(len(world.Shapes))]
		units = append(units, Monster(10+index, "Okaz", shape, 1+rng.Intn(3), false, presets))
	}

	if features.Elements {
		ids := DefaultElements().IDs()
		for index := range units {
			units[index].Element = ids[rng.Intn(len(ids))]
		}

		units[0].Powers[0].Element = ids[rng.Intn(len(ids))]
	}

	NumberTwins(units)

	state := &State{Mode: mode, Features: features, Units: units, Terrain: world.Terrains[rng.Intn(len(world.Terrains))]}
	if features.Elements {
		state.Elements = DefaultElements()
	}

	return state
}

// TestFightProperties plays many fights, old and new: health never goes
// over the most, venom never kills, the fallen never act and every fight
// ends: within 200 rounds, but for the rare stalemate (a hero who cannot
// outhit the undead knitting) that the harness cuts short.
func TestFightProperties(t *testing.T) {
	capped := 0

	for seed := range int64(300) {
		for _, setup := range []struct {
			features Features
			control  Controller
		}{{Features{}, Legacy(Greedy)}, {All(), Tactics(Tactician{})}} {
			for _, mode := range []Mode{Imagination, DnD} {
				s := randomFight(seed, mode, setup.features)
				rng := NewRNG(seed)

				for step := 0; ; step++ {
					unit, events := s.Next(rng)
					check(t, s, events)

					if unit == nil {
						break
					}

					if !unit.Active() {
						t.Fatalf("seed %d: the fallen %s has a turn", seed, unit.Ref.Name)
					}

					if s.Round > 200 {
						capped++

						break
					}

					action := setup.control(unit).Choose(Observe(s, unit.Side), unit.ID)
					action.Actor = unit.ID
					check(t, s, s.Apply(action, rng))
				}
			}
		}
	}

	if capped > 12 {
		t.Errorf("%d of 1200 fights never ended", capped)
	}
}

func check(t *testing.T, s *State, events []Event) {
	t.Helper()

	for _, unit := range s.Units {
		if unit.HP > unit.MaxHP {
			t.Fatalf("%s at %d/%d", unit.Ref.Name, unit.HP, unit.MaxHP)
		}
	}

	for index, event := range events {
		// Venom leaves a point of health; what burns after it may not.
		later := false
		for _, after := range events[index+1:] {
			later = later || (after.TargetID == event.TargetID && after.Amount > 0 && after.Kind != EvRegen)
		}

		if event.Kind == EvVenom && !later {
			if unit := s.Unit(event.TargetID); unit.HP < 1 && !unit.Gone {
				t.Fatalf("venom killed %s", unit.Ref.Name)
			}
		}
	}
}

func TestTheFallenDoNotAct(t *testing.T) {
	s := duel(Imagination, Monster(2, "Okaz", "beast", 1, false, nil))
	rng := NewRNG(1)
	turnOf(t, s, rng, 1)
	s.Unit(1).HP = 0

	if events := s.Apply(Action{Kind: Strike, Actor: 1, Target: 2}, rng); events != nil {
		t.Errorf("a fallen hero struck: %v", Lines(events))
	}

	if events := s.Apply(Action{Kind: Strike, Actor: 2, Target: 1}, rng); events != nil {
		t.Errorf("a monster acted out of turn: %v", Lines(events))
	}
}

func TestResolveLeavesTheStateAlone(t *testing.T) {
	s := randomFight(7, Imagination, All())
	rng := NewRNG(7)
	unit, _ := s.Next(rng)

	before := s.Clone()
	action := Tactician{}.Choose(Observe(s, unit.Side), unit.ID)
	after, _ := Resolve(*s, action, rng)

	if !reflect.DeepEqual(before, *s) {
		t.Error("Resolve changed the state it was given")
	}

	if reflect.DeepEqual(after, *s) {
		t.Error("Resolve changed nothing")
	}
}

// TestDecisionsIgnoreTheDice: a policy sees only the view, so whatever the
// dice to come, it decides the same.
func TestDecisionsIgnoreTheDice(t *testing.T) {
	for seed := range int64(50) {
		s := randomFight(seed, DnD, All())
		unit, _ := s.Next(NewRNG(seed))

		first := Tactician{}.Choose(Observe(s, unit.Side), unit.ID)
		rng := NewRNG(seed + 1000)
		rng.Int63()

		if again := (Tactician{}).Choose(Observe(s, unit.Side), unit.ID); !reflect.DeepEqual(first, again) {
			t.Fatalf("seed %d: %+v then %+v", seed, first, again)
		}
	}
}

func TestObserveShowsOnlyWhatShows(t *testing.T) {
	s := randomFight(3, Imagination, All())
	s.Seen = map[int]Seen{1: {Potions: 1, Mana: 4}}
	view := Observe(s, Foes)

	hero := view.Unit(1)
	if hero.Bag != nil || hero.Powers != nil || hero.Mana != -1 || hero.MaxMana != -1 || hero.Scores != ([6]int{}) || hero.Temper != (Temperament{}) {
		t.Errorf("the monsters see the hero's bag, power or mind: %+v", hero)
	}

	if hero.SeenPotions != 1 || hero.SeenMana != 4 || hero.HP != s.Unit(1).HP {
		t.Errorf("what shows is missing: %+v", hero)
	}

	own := Observe(s, Heroes)
	if own := own.Unit(1); own.Bag == nil || own.Mana < 0 {
		t.Errorf("the hero does not see their own bag: %+v", own)
	}
}

func TestFightSeedsDiffer(t *testing.T) {
	seeds := map[int64]bool{}
	for serial := range 100 {
		seeds[FightSeed(1, goldenTile, serial)] = true
	}

	seeds[FightSeed(2, goldenTile, 1)] = true
	seeds[FightSeed(1, world.Point{X: 3, Y: 3}, 1)] = true

	if len(seeds) != 102 || FightSeed(1, goldenTile, 1) != FightSeed(1, goldenTile, 1) {
		t.Errorf("%d distinct seeds of 102", len(seeds))
	}
}

// A monster's critical blow is its own, as a hero's is: a bare "Trafienie
// krytyczne!" after the damage was read as nobody's (run39 review, 65).
func TestCriticalMaulNamesTheAttacker(t *testing.T) {
	event := Event{Kind: EvMaul, Actor: "Okaz", Target: "Ala", Amount: 11, Note: " Jad działa!", Crit: true}

	if got, want := event.Text(), "Okaz atakuje (trafienie krytyczne!): Ala traci 11 zdrowia. Jad działa!"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}
