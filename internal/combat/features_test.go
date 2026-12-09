package combat

import (
	"strings"
	"testing"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

func TestElementsCircle(t *testing.T) {
	elements := DefaultElements()

	cases := []struct {
		attack, defence string
		want            float64
	}{
		{"ogien", "lod", 1.5}, {"lod", "ogien", 0.5}, {"woda", "ogien", 1.5}, {"blyskawica", "woda", 1.5},
		{"ogien", "woda", 0.5}, {"ogien", "ogien", 1}, {Physical, "ogien", 1}, {"ziemia", "", 1},
	}

	for _, test := range cases {
		if got := elements.Edge(test.attack, test.defence); got != test.want {
			t.Errorf("%s against %s: %v, want %v", test.attack, test.defence, got, test.want)
		}
	}

	// Every element beats one or two and loses to one or two.
	for _, id := range elements.IDs() {
		beats, loses := len(elements.Beats[id]), 0
		for _, other := range elements.IDs() {
			if elements.Edge(other, id) > 1 {
				loses++
			}
		}

		if beats < 1 || beats > 2 || loses < 1 || loses > 2 {
			t.Errorf("%s beats %d and loses to %d", id, beats, loses)
		}
	}

	ghost := Monster(1, "Duch", "spirit", 1, false, nil)
	if elements.Resistance(&ghost, Physical) != 0.5 || elements.Resistance(&ghost, "ogien") != 1 {
		t.Error("a spirit shrugs off steel, not fire")
	}
}

func TestElementsAreData(t *testing.T) {
	// A world of science fiction renames everything and keeps the rules.
	scifi := `{
	  "lista": [
	    {"id": "plazma", "nazwa": "plazma", "narzednik": "plazmą", "biernik": "plazmę", "status": "przegrzanie"},
	    {"id": "kriogen", "nazwa": "kriogen", "narzednik": "kriogenem", "biernik": "kriogen"}
	  ],
	  "przewagi": {"plazma": ["kriogen"]},
	  "statusy": {"przegrzanie": {"nazwa": "przegrzanie", "stan": "się przegrzewa", "rundy": 2, "obrazenia": [2, 3]}}
	}`

	elements, err := ParseElements([]byte(scifi))
	if err != nil {
		t.Fatal(err)
	}

	if elements.Edge("plazma", "kriogen") != 1.5 || elements.Edge("kriogen", "plazma") != 0.5 || elements.Statuses[StatusVenom].Rounds != PoisonRounds {
		t.Errorf("sci-fi circle: %+v", elements)
	}

	for _, broken := range []string{
		`{"lista": []}`,
		`{"lista": [{"id": "a"}], "przewagi": {"a": ["b"]}}`,
		`{"lista": [{"id": "a", "status": "nic"}]}`,
		`{"lista": [{"id": "a"}, {"id": "a"}]}`,
		`{"lista": [{"id": "a"}], "kombinacje": [{"status": "nic", "element": "a"}]}`,
	} {
		if _, err := ParseElements([]byte(broken)); err == nil {
			t.Errorf("accepted %s", broken)
		}
	}
}

// elemental is a hero with a power of an element against one monster, all
// of run29 on.
func elemental(element string, shape world.Shape, foeElement string) *State {
	bolt := world.ItemSpec{Name: "Czar", Kind: world.KindSpell, Effect: world.EffectBolt, Tier: 1}
	hero := Hero(1, "Ala", 1, flat, Gear{Spells: []world.ItemSpec{bolt}})
	hero.Powers[0].Element, hero.Pace = element, 99

	foe := Monster(2, "Okaz", shape, 2, false, nil)
	foe.Element, foe.Might = foeElement, 0

	return &State{Units: []Unit{hero, foe}, Features: All(), Elements: DefaultElements()}
}

func TestWeaknessResistanceAndCombos(t *testing.T) {
	rng := NewRNG(5)

	s := elemental("ogien", "beast", "lod")
	turnOf(t, s, rng, 1)
	events := s.Apply(Action{Kind: Cast, Actor: 1, Target: 2}, rng)

	if !strings.Contains(events[0].Text(), "— słabość na ogień!") || events[0].Amount < 15 {
		t.Errorf("fire on ice: %v", Lines(events))
	}

	// The fire leaves a burn that works at the start of the next round.
	if !s.Unit(2).Has("podpalenie") || !strings.Contains(Lines(events)[1], "płonie") {
		t.Fatalf("no burn: %v", Lines(events))
	}

	s.Apply(Action{Kind: Wait, Actor: 2}, rng)
	turnOf(t, s, rng, 2)

	s = elemental("woda", "beast", "")
	turnOf(t, s, rng, 1)
	s.Apply(Action{Kind: Cast, Actor: 1, Target: 2}, rng)

	if !s.Unit(2).Has("mokry") {
		t.Fatal("water does not soak")
	}

	// Lightning on the wet: twice the damage, and the shock.
	s.Unit(1).Powers[0].Element = "blyskawica"
	s.Unit(1).Mana = 99
	before := s.Unit(2).HP
	turnOf(t, s, rng, 1)
	events = s.Apply(Action{Kind: Cast, Actor: 1, Target: 2}, rng)

	if lost := before - s.Unit(2).HP; lost < 20 || !strings.Contains(events[0].Text(), "porażenie na mokrym") || s.Unit(2).Has("mokry") || !s.Unit(2).Has("porazenie") {
		t.Errorf("lightning on the wet took %d: %v, statuses %v", lost, Lines(events), s.Unit(2).Statuses)
	}

	// A machine is weak to lightning by its shape.
	s = elemental("blyskawica", "machine", "")
	turnOf(t, s, rng, 1)
	if events = s.Apply(Action{Kind: Cast, Actor: 1, Target: 2}, rng); !strings.Contains(events[0].Text(), "słabość") {
		t.Errorf("lightning on a machine: %v", Lines(events))
	}
}

func TestFrozenLoseATurnAndAnnouncedBlowsBreak(t *testing.T) {
	rng := NewRNG(9)
	s := elemental("lod", "humanoid", "")
	s.Units[1].Boss, s.Units[1].Might = true, 10
	s.Units[0].Pace = 1

	turnOf(t, s, rng, 2)
	events := s.Apply(Action{Kind: Announce, Actor: 2, Target: 1}, rng)

	if s.Unit(2).Intent.Kind != IntentHeavy || !strings.Contains(Lines(events)[0], "bierze zamach na: Ala") {
		t.Fatalf("no announcement: %v", Lines(events))
	}

	turnOf(t, s, rng, 1)
	events = s.Apply(Action{Kind: Cast, Actor: 1, Target: 2}, rng)

	if s.Unit(2).Intent.Kind != IntentNone || !strings.Contains(strings.Join(Lines(events), " "), "traci zamach") {
		t.Fatalf("the frost did not break the blow: %v", Lines(events))
	}

	// The frozen monster loses its next turn.
	unit, events := s.Next(rng)
	if unit.ID != 1 || !strings.Contains(strings.Join(Lines(events), " "), "traci turę") {
		t.Errorf("the frozen acted: %v, next %s", Lines(events), unit.Ref.Name)
	}
}

func TestAnnouncedBlowLandsTwiceAsHardUnlessGuarded(t *testing.T) {
	land := func(guard bool) int {
		hero := Hero(1, "Ala", 1, flat, Gear{})
		hero.HP, hero.MaxHP, hero.Pace = 500, 500, 1
		boss := Monster(2, "Szef", "beast", 0, true, nil)
		s := &State{Units: []Unit{hero, boss}, Features: Features{Intents: true, Stances: true}}

		rng := NewRNG(2)
		turnOf(t, s, rng, 2)
		s.Apply(Action{Kind: Announce, Actor: 2, Target: 1}, rng)
		turnOf(t, s, rng, 1)

		stance := StanceNone
		if guard {
			stance = StanceDefend
		}

		s.Apply(Action{Kind: Wait, Actor: 1, Stance: stance}, rng)
		turnOf(t, s, rng, 2)

		events := s.Apply(Action{Kind: Strike, Actor: 2, Target: 1}, rng)

		return events[0].Amount
	}

	open, guarded := land(false), land(true)
	if open < 32 || guarded*2 > open+1 {
		t.Errorf("heavy blow %d open, %d on guard", open, guarded)
	}
}

func TestTacticianGuardsAgainstAnnouncedBlows(t *testing.T) {
	hero := Hero(1, "Ala", 3, flat, Gear{})
	hero.Temper = DefaultPresets()[PresetTactician]
	boss := Monster(2, "Szef", "humanoid", 0, true, nil)
	boss.Intent = Intent{Kind: IntentHeavy, Target: 1}

	s := &State{Units: []Unit{hero, boss}, Features: All()}
	if act := (Tactician{}).Choose(Observe(s, Heroes), 1); act.Stance != StanceDefend {
		t.Errorf("a tactician meets an announced blow with %v", act)
	}
}

func TestMoraleBreaksIntoSurrenderOrFlight(t *testing.T) {
	presets := DefaultPresets()

	for _, test := range []struct {
		preset string
		want   EventKind
	}{{PresetKnight, EvSurrender}, {PresetCoward, EvRout}} {
		hero := Hero(1, "Ala", 1, flat, Gear{})
		hero.Pace = 99
		foe := Monster(2, "Bandyta", "humanoid", 1, false, nil)
		foe.Temper, foe.Preset, foe.Morale, foe.HP = presets[test.preset], test.preset, 0.3, 4

		s := &State{Units: []Unit{hero, foe}, Features: Features{Morale: true}}
		rng := NewRNG(1)
		turnOf(t, s, rng, 1)
		s.Apply(Action{Kind: Wait, Actor: 1}, rng)

		unit, events := s.Next(rng)
		if len(events) != 1 || events[0].Kind != test.want {
			t.Fatalf("%s broke into %v", test.preset, Lines(events))
		}

		if unit != nil || !s.Over || s.Winner != Heroes {
			t.Errorf("%s: the fight goes on with nobody to fight", test.preset)
		}
	}

	// Who surrendered is spared by the honourable and finished by the rest,
	// and the deed goes to the bus of deeds.
	for _, honor := range []float64{0.9, 0.1} {
		hero := Hero(1, "Ala", 1, flat, Gear{})
		hero.Temper.Honor = honor
		foe := Monster(2, "Bandyta", "humanoid", 1, false, nil)
		foe.Surrendered = true

		s := &State{Units: []Unit{hero, foe}, Features: Features{Morale: true}}
		result := Play(s, NewRNG(1), Tactics(Tactician{}), 10, true)

		want, line := DeedSpared, "Ala oszczędza: Bandyta."
		if honor < 0.5 {
			want, line = DeedExecuted, "Ala dobija: Bandyta."
		}

		if len(result.Deeds) != 1 || result.Deeds[0] != want || Lines(result.Events)[0] != line {
			t.Errorf("honour %v: deeds %v, %v", honor, result.Deeds, Lines(result.Events))
		}
	}
}

func TestFleeingFromAKnockedOutCompanionIsAbandoning(t *testing.T) {
	hero := Hero(1, "Ala", 1, flat, Gear{})
	hero.Pace, hero.Scores[Dexterity] = 99, 30
	mate := companionOf(2, bogna)
	mate.HP = 0

	s := &State{Units: []Unit{hero, mate, Monster(3, "Wilk", "beast", 1, false, nil)}}

	for seed := range int64(20) {
		state := s.Clone()
		rng := NewRNG(seed)
		turnOf(t, &state, rng, 1)

		if events := state.Apply(Action{Kind: Flee, Actor: 1}, rng); events[0].Kind == EvFled {
			if events[0].Deed != DeedAbandoned {
				t.Errorf("deed %q", events[0].Deed)
			}

			return
		}
	}

	t.Error("never fled")
}

func TestTerrainAndRain(t *testing.T) {
	hero := Hero(1, "Ala", 1, flat, Gear{})
	s := &State{Units: []Unit{hero, Monster(2, "Wilk", "beast", 1, false, nil)}, Features: All(), Elements: DefaultElements(), Terrain: "swamp"}

	_, events := s.Next(NewRNG(1))
	if !s.Unit(1).Has("mokry") || !s.Unit(2).Has("mokry") || len(events) != 1 || !strings.Contains(events[0].Text(), "Bagno") {
		t.Errorf("a swamp does not soak: %v", Lines(events))
	}

	s = &State{Units: []Unit{hero, Monster(2, "Wilk", "beast", 1, false, nil)}, Features: All(), Elements: DefaultElements(), Terrain: "plains", Rain: true}
	if s.Next(NewRNG(1)); !s.Unit(1).Has("mokry") {
		t.Error("rain does not soak")
	}

	// Without the feature the place changes nothing.
	s = &State{Units: []Unit{hero, Monster(2, "Wilk", "beast", 1, false, nil)}, Terrain: "swamp"}
	if _, events = s.Next(NewRNG(1)); len(events) != 0 || s.Unit(1).Has("mokry") {
		t.Error("terrain works with the feature off")
	}

	// A cave lets two monsters strike in a round.
	units := []Unit{hero}
	for index := range 4 {
		units = append(units, Monster(10+index, "Szczur", "beast", 1, false, nil))
	}

	units[0].HP, units[0].MaxHP, units[0].Pace = 999, 999, 1
	s = &State{Units: units, Features: Features{Terrain: true}, Terrain: "cave"}
	rng := NewRNG(1)
	cramped := 0

	for range 4 {
		unit, _ := s.Next(rng)
		for _, event := range s.Apply(LegacyMonster.Choose(Observe(s, Foes), unit.ID), rng) {
			if event.Kind == EvCramped {
				cramped++
			}
		}
	}

	if cramped != 2 {
		t.Errorf("%d monsters could not get through the cave, want 2", cramped)
	}
}

func TestTemperaments(t *testing.T) {
	presets := DefaultPresets()
	if len(presets) != 5 || presets[PresetBerserker].Aggression != 0.95 || !presets[PresetAnimal].NoSurrender {
		t.Fatalf("presets: %+v", presets)
	}

	for _, test := range []struct {
		shape world.Shape
		tier  int
		boss  bool
		want  string
	}{{"beast", 1, false, PresetAnimal}, {"humanoid", 1, false, PresetCoward}, {"humanoid", 3, false, PresetTactician}, {"undead", 2, false, PresetBerserker}, {"blob", 1, true, PresetTactician}} {
		if name, _ := presets.PresetFor(test.shape, test.tier, test.boss); name != test.want {
			t.Errorf("%s tier %d boss %v: %s", test.shape, test.tier, test.boss, name)
		}
	}

	if _, machine := presets.PresetFor("machine", 2, false); machine.Fear != 0 || !machine.NoSurrender {
		t.Errorf("machine: %+v", machine)
	}

	// A proud, touchy smith fights boldly; a fearful one cautiously.
	proud := FromTraits(world.Traits{world.TraitPride: 1, world.TraitIrritable: 1, world.TraitFear: 0, world.TraitHonor: 0.9})
	fearful := FromTraits(world.Traits{world.TraitFear: 1})

	if proud.Aggression != 1 || proud.Honor != 0.9 || fearful.Caution <= proud.Caution || FromTraits(world.Traits{TraitAggression: 0.1}).Aggression != 0.1 {
		t.Errorf("proud %+v, fearful %+v", proud, fearful)
	}

	if Loyalty(1, 1, 1) < 0.999 || Loyalty(0, -1, -1) != 0 {
		t.Error("loyalty")
	}

	if _, err := ParsePresets([]byte(`{"x": {"agresja": 2}}`)); err == nil {
		t.Error("a trait beyond 1 accepted")
	}

	merged := presets.Merged(Presets{"herszt": {Aggression: 0.8}})
	if len(merged) != 6 || len(presets) != 5 {
		t.Error("a world's presets do not add up")
	}
}

func TestTacticianPicksTargetsByCharacter(t *testing.T) {
	presets := DefaultPresets()
	hero := Hero(1, "Ala", 5, flat, Gear{})
	healer := companionOf(2, world.CompanionSpec{Name: "Jaromir", Role: world.RoleHealer, Tier: 1})
	fighter := companionOf(3, bogna)
	fighter.HP = 4

	monster := func(preset string) Action {
		foe := Monster(10, "Okaz", "humanoid", 2, false, nil)
		foe.Temper = presets[preset]
		s := &State{Units: []Unit{hero, healer, fighter, foe}}

		return Tactician{}.Choose(Observe(s, Foes), 10)
	}

	if act := monster(PresetTactician); act.Target != 3 && act.Target != 2 {
		t.Errorf("a tactician aims at %d, not the weakest or the healer", act.Target)
	}

	if act := monster(PresetKnight); act.Target != 1 {
		t.Errorf("a knight aims at %d, not the strongest", act.Target)
	}
}

func TestWorldNamesItsElementsAndTemperaments(t *testing.T) {
	spec := &world.Spec{
		Monsters:     []world.MonsterSpec{{Name: "Herszt", Shape: "humanoid", Tier: 2, Temperament: "herszt", Element: "ogien"}},
		Elements:     defaultElements,
		Temperaments: []byte(`{"herszt": {"agresja": 0.8, "honor": 0.2}}`),
	}

	elements, presets, err := Dictionaries(spec)
	if err != nil || elements == nil {
		t.Fatal(err)
	}

	if unit := MonsterOf(1, spec.Monsters[0], presets); unit.Preset != "herszt" || unit.Temper.Aggression != 0.8 || unit.Element != "ogien" {
		t.Errorf("monster: %+v", unit)
	}

	// A world without a dictionary fights as before.
	if elements, _, err := Dictionaries(&world.Spec{}); elements != nil || err != nil {
		t.Errorf("elements of a world without them: %v %v", elements, err)
	}

	spec.Monsters[0].Element = "plazma"
	if _, _, err := Dictionaries(spec); err == nil {
		t.Error("an unknown element accepted")
	}
}

func TestStatusWordsFollowGender(t *testing.T) {
	rule := DefaultElements().Statuses["mokry"]
	if rule.For(Masculine) != "jest mokry" || rule.For(Feminine) != "jest mokra" || rule.For(Plural) != "są mokre" {
		t.Errorf("forms: %q %q %q", rule.For(Masculine), rule.For(Feminine), rule.For(Plural))
	}

	if fire := DefaultElements().Statuses["podpalenie"]; fire.For(Feminine) != "płonie" {
		t.Errorf("a form left out falls back: %q", fire.For(Feminine))
	}

	s := elemental("woda", "beast", "")
	s.Units[1].Ref = Ref{Name: "Wilczyca", Gender: Feminine}
	rng := NewRNG(1)
	turnOf(t, s, rng, 1)

	if lines := Lines(s.Apply(Action{Kind: Cast, Actor: 1, Target: 2}, rng)); len(lines) < 2 || lines[1] != "Wilczyca jest mokra." {
		t.Errorf("lines: %v", lines)
	}
}

func TestLoyaltyRefusesDanger(t *testing.T) {
	if !Refuses(0, 0.3) || Refuses(0, 0.5) || Refuses(0.5, 0.2) || !Refuses(0.5, 0.05) || Refuses(0.7, 0.01) {
		t.Error("refusal thresholds")
	}

	if RefusalLine("Bruno") != "Bruno odmawia: za duże ryzyko." {
		t.Error(RefusalLine("Bruno"))
	}
}
