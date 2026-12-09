package ui

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/sebastianrozmus/neuro-processor/internal/combat"
	"github.com/sebastianrozmus/neuro-processor/internal/pix"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

var update = flag.Bool("update", false, "nagraj od nowa walkę demo i złote klatki areny")

// demoPath is the recorded fight the demo plays (neuro -demo-fight).
var demoPath = filepath.Join("testdata", "walki", "pojedynek.json")

// demoFight is the fight of the demo: Ala, a mage of four
// elements, and Bogna against a bandit chief and his men in a swamp,
// where everybody is wet and lightning bites twice.
func demoFight() *combat.State {
	presets := combat.DefaultPresets()
	potion := world.ItemSpec{Name: "Napar z Tataraku", Kind: world.KindPotion, Effect: world.EffectHeal, Tier: 2}
	spells := []world.ItemSpec{
		{Name: "Kula ognia", Kind: world.KindSpell, Effect: world.EffectBolt, Tier: 2},
		{Name: "Sopel", Kind: world.KindSpell, Effect: world.EffectBolt, Tier: 2},
		{Name: "Piorun", Kind: world.KindSpell, Effect: world.EffectBolt, Tier: 2},
		{Name: "Głaz", Kind: world.KindSpell, Effect: world.EffectBolt, Tier: 2},
	}

	scores := [6]int{12, 14, 12, 16, 12, 10}
	hero := combat.Hero(1, "Ala", 3, scores, combat.Gear{Spells: spells, Bag: []world.ItemSpec{potion, potion}})
	hero.Temper = presets[combat.PresetKnight]

	for index, element := range []string{"ogien", "lod", "blyskawica", "ziemia"} {
		hero.Powers[index].Element = element
	}

	mate := combat.Companion(2, 1, world.CompanionSpec{Name: "Bogna Topór", Role: world.RoleFighter, Tier: 1}, 2, [6]int{16, 12, 14, 10, 10, 10}, combat.Gear{}, combat.Feminine)
	mate.Temper = presets[combat.PresetTactician]

	chief := combat.Monster(10, "Herszt", "humanoid", 3, false, presets)
	chief.Temper = presets[combat.PresetTactician]
	chief.Element = "ogien"

	// One bandit breaks and begs for mercy, the other runs.
	proud := combat.Monster(11, "Bandyta", "humanoid", 2, false, presets)
	proud.Temper = presets[combat.PresetKnight]
	proud.Temper.Fear = 0.9

	coward := combat.Monster(12, "Bandyta", "humanoid", 2, false, presets)
	coward.Temper = presets[combat.PresetCoward]

	units := []combat.Unit{hero, mate, chief, proud, coward}
	combat.NumberTwins(units)

	return &combat.State{Features: combat.All(), Units: units, Terrain: "swamp", Elements: combat.DefaultElements()}
}

// recordDemo records the demo's fight: of the first seeds, the one whose
// fight acts out the most kinds of beats, so that the demo shows them.
func recordDemo() combat.Recording {
	var best combat.Recording
	bestScore := -1

	for seed := int64(1); seed <= 300; seed++ {
		state := demoFight()
		recording := combat.Record(state, combat.NewRNG(seed), combat.Tactics(combat.Tactician{}), 30, combat.DefaultBank())

		kinds := map[beatKind]bool{}
		for _, step := range recording.Steps {
			for _, event := range step.Events {
				kinds[kindOf(event)] = true
			}
		}

		score := len(kinds) + min(len(recording.Steps), 40)/4
		for _, wanted := range []beatKind{beatTelegraph, beatSurrender, beatStatus, beatBolt, beatDrink, beatSpare, beatExecute} {
			if kinds[wanted] {
				score += 4
			}
		}

		if score > bestScore {
			best, bestScore = recording, score
			best.Title = fmt.Sprintf("Bagienna zasadzka (ziarno %d)", seed)
		}
	}

	return best
}

// TestDemoRecording keeps the recorded fight of the demo in step with the
// engine: recorded again, it is the same, byte for byte.
func TestDemoRecording(t *testing.T) {
	recorded, err := json.MarshalIndent(recordDemo(), "", " ")
	if err != nil {
		t.Fatal(err)
	}

	if *update {
		if err := os.MkdirAll(filepath.Dir(demoPath), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(demoPath, recorded, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	kept, err := os.ReadFile(demoPath)
	if err != nil {
		t.Fatalf("%v (go test ./internal/ui -run TestDemoRecording -update)", err)
	}

	if !bytes.Equal(bytes.ReplaceAll(kept, []byte("\r\n"), []byte("\n")), recorded) {
		t.Fatal("the demo's fight changed with the engine: record it again with -update")
	}

	recording, err := LoadRecording(demoPath)
	if err != nil {
		t.Fatal(err)
	}

	// Every step plays: the demo runs to its end without a key pressed.
	demo := NewDemo(recording)
	if !demo.arena.busy() || demo.Init() == nil {
		t.Fatal("the demo does not start playing")
	}

	var model tea.Model = demo
	for range 20000 {
		model, _ = model.Update(arenaTickMsg{id: model.(Demo).arena.run})
		if model.(Demo).done {
			break
		}
	}

	if !model.(Demo).done || !strings.Contains(model.View(), "koniec") {
		t.Fatal("the demo never ends")
	}
}

func hero(name string, hp int) combat.Fighter {
	return combat.Fighter{Name: name, Side: combat.Heroes, Kind: combat.KindHero, Look: "wojownik", HP: hp, MaxHP: 40, Mana: 10, MaxMana: 12}
}

func foe(name string, hp int) combat.Fighter {
	return combat.Fighter{Name: name, Side: combat.Foes, Kind: combat.KindMonster, Shape: "humanoid", HP: hp, MaxHP: 34}
}

// TestBeatsFollowTheEvents: a step becomes a beat for each event, in
// order, after the round's own; health moves as the events say, and the
// step's account settles the rest.
func TestBeatsFollowTheEvents(t *testing.T) {
	ala, bandit := hero("Ala", 40), foe("Bandyta", 34)
	after := []combat.Fighter{ala, foe("Bandyta", 0)}
	after[1].Statuses = nil

	step := combat.Passage{
		Round: 2,
		Events: []combat.Event{
			{Kind: combat.EvHit, How: combat.HitBolt, Actor: "Ala", Target: "Bandyta", Amount: 20, Element: "ogien", Power: "Kula ognia"},
			{Kind: combat.EvStatus, Target: "Bandyta", Status: "podpalenie"},
			{Kind: combat.EvHit, Actor: "Ala", Target: "Bandyta", Amount: 14},
			{Kind: combat.EvFalls, Target: "Bandyta"},
		},
		Lines:  []string{"Kula ognia trafia Bandytę.", "", "", ""},
		Before: []combat.Fighter{ala, bandit},
		After:  after,
	}

	colours := paletteOf(combat.DefaultElements().List)
	beats, field := beatsOf(nil, step, colours, 1)

	var kinds []beatKind
	for _, b := range beats {
		kinds = append(kinds, b.kind)
	}

	if want := []beatKind{beatRound, beatBolt, beatStatus, beatSwing, beatFall}; !slices.Equal(kinds, want) {
		t.Fatalf("kinds = %v, want %v", kinds, want)
	}

	if beats[1].colour != 202 || beats[2].colour != 202 {
		t.Errorf("fire is painted %d and its burning %d, want 202 from the elements' JSON", beats[1].colour, beats[2].colour)
	}

	if hp := beats[1].to[1].HP; hp != 14 {
		t.Errorf("after the bolt the bandit has %d, want 14", hp)
	}

	if !slices.Contains(beats[2].to[1].Statuses, "podpalenie") {
		t.Error("the burning is not on the bandit after its beat")
	}

	if beats[1].line != "Kula ognia trafia Bandytę." || beats[3].line != step.Events[2].Text() {
		t.Errorf("lines %q and %q: the template where given, the rules' line otherwise", beats[1].line, beats[3].line)
	}

	if field[1].HP != 0 || len(field[1].Statuses) != 0 {
		t.Errorf("the step ends with the bandit %+v, want the account's", field[1])
	}

	// A beat lasts as long as the longer of its animation and its line.
	for _, b := range beats {
		reading := (len([]rune(b.line)) + charsPerFrame - 1) / charsPerFrame
		if b.frames != max(b.anim, min(reading, maxTextFrames)) {
			t.Errorf("%v lasts %d frames, animation %d, line %d", b.kind, b.frames, b.anim, reading)
		}
	}

	long := strings.Repeat("długa linia ", 20)
	step.Lines[0] = long
	beats, _ = beatsOf(nil, step, colours, 2)

	if beats[0].frames != maxTextFrames || beats[0].kind != beatBolt {
		t.Errorf("a long line holds the beat %d frames, want %d", beats[0].frames, maxTextFrames)
	}
}

// TestKneelingStayUntilJudged: one who threw down their weapon stays on
// the field, kneeling, until spared or finished, though the next step no
// longer has them.
func TestKneelingStayUntilJudged(t *testing.T) {
	beggar := foe("Bandyta 2", 6)
	beggar.Surrendered = true

	field := merged([]combat.Fighter{hero("Ala", 30), beggar, foe("Bandyta 1", 0)}, []combat.Fighter{hero("Ala", 30)})
	if len(field) != 2 || field[1].Name != "Bandyta 2" {
		t.Fatalf("field = %+v, want Ala and the kneeling one", field)
	}

	spared := applied(field, combat.Event{Kind: combat.EvSpare, Actor: "Ala", Target: "Bandyta 2"})
	if !spared[1].Gone || len(merged(spared, []combat.Fighter{hero("Ala", 30)})) != 1 {
		t.Error("the spared one does not leave")
	}

	finished := applied(field, combat.Event{Kind: combat.EvExecute, Actor: "Ala", Target: "Bandyta 2"})
	if finished[1].HP != 0 {
		t.Error("the finished one still stands")
	}
}

// TestArenaPlaysOnTicks: the arena plays its beats on its own ticks, the
// template lines at once, a moment of character later and letter by
// letter, and stops when everything is played.
func TestArenaPlaysOnTicks(t *testing.T) {
	a := newArena()
	a.colours = paletteOf(combat.DefaultElements().List)
	a.add(combat.Passage{
		Round:  1,
		Events: []combat.Event{{Kind: combat.EvMaul, Actor: "Bandyta", Target: "Ala", Amount: 5}},
		Moment: "Bandyta śmieje się, widząc krew.",
		Before: []combat.Fighter{hero("Ala", 40), foe("Bandyta", 34)},
		After:  []combat.Fighter{hero("Ala", 35), foe("Bandyta", 34)},
	})

	if len(a.told) != 1 || a.told[0].text != "Runda 1" {
		t.Fatalf("told %+v, want the round at once", a.told)
	}

	start := a.kick()
	if start == nil || a.kick() != nil {
		t.Fatal("the ticks start once")
	}

	frames := 0
	for cmd := a.advance(arenaTickMsg{id: a.run}); cmd != nil; cmd = a.advance(arenaTickMsg{id: a.run}) {
		frames++

		if frames == 9 && (len(a.told) != 2 || a.told[1].master) {
			t.Fatalf("after the round's beat the blow's line shows at once: %+v", a.told)
		}
	}

	if a.advance(arenaTickMsg{id: a.run - 1}) != nil {
		t.Error("a stale tick moves the arena")
	}

	last := a.told[len(a.told)-1]
	if !last.master || last.shown != len([]rune(last.text)) {
		t.Fatalf("the moment of character %+v did not stream in whole", last)
	}

	if frames < momentDelay || a.busy() || a.ticking {
		t.Errorf("played %d frames, busy %v, ticking %v", frames, a.busy(), a.ticking)
	}

	if hp := a.field[0].HP; hp != 35 {
		t.Errorf("Ala ends with %d, want 35", hp)
	}
}

// ascii is a frame as text: one letter for each colour, in the order they
// appear, with their palette numbers under the picture.
func ascii(img pix.Image) string {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

	legend := map[uint8]byte{}
	var order []uint8

	var out strings.Builder

	for y := range img.H {
		for x := range img.W {
			colour := img.Pix[y*img.W+x]
			if colour == 0 {
				out.WriteByte('.')

				continue
			}

			letter, ok := legend[colour]
			if !ok {
				letter = letters[len(order)%len(letters)]
				legend[colour] = letter
				order = append(order, colour)
			}

			out.WriteByte(letter)
		}

		out.WriteByte('\n')
	}

	for _, colour := range order {
		fmt.Fprintf(&out, "%c=%d ", legend[colour], colour)
	}

	return strings.TrimSpace(out.String()) + "\n"
}

// TestGoldenFrames draws a few frames of the arena and keeps them as
// text: a blow landing, a fireball in flight, a telegraphed wind-up and a
// surrender.
func TestGoldenFrames(t *testing.T) {
	colours := paletteOf(combat.DefaultElements().List)
	ala, chief := hero("Ala", 40), foe("Herszt", 34)
	burning := chief
	burning.Statuses = []string{"mokry", "podpalenie"}

	cases := []struct {
		name  string
		event combat.Event
		frame int
		after []combat.Fighter
	}{
		{"cios-trafienie-k4", combat.Event{Kind: combat.EvHit, Actor: "Ala", Target: "Herszt", Amount: 7}, 4, []combat.Fighter{ala, foe("Herszt", 27)}},
		{"kula-ognia-k5", combat.Event{Kind: combat.EvHit, How: combat.HitBolt, Actor: "Ala", Target: "Herszt", Amount: 12, Element: "ogien"}, 5, []combat.Fighter{ala, burning}},
		{"zapowiedz-k2", combat.Event{Kind: combat.EvAnnounce, Actor: "Herszt", Target: "Ala"}, 2, nil},
		{"kapitulacja-k9", combat.Event{Kind: combat.EvSurrender, Actor: "Herszt"}, 9, nil},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			after := test.after
			if after == nil {
				after = applied([]combat.Fighter{ala, chief}, test.event)
			}

			beats, _ := beatsOf(nil, combat.Passage{Events: []combat.Event{test.event}, Before: []combat.Fighter{ala, chief}, After: after}, colours, 0)
			got := ascii(arenaImage(pix.Image{}, nil, &beats[0], test.frame, 0, colours))
			path := filepath.Join("testdata", "arena", test.name+".txt")

			if *update {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}

				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (-update)", err)
			}

			if strings.ReplaceAll(string(want), "\r\n", "\n") != got {
				t.Errorf("frame differs from %s:\n%s", path, got)
			}
		})
	}
}

// TestFrameEffects checks single frames by their values: the striker
// leans in, the struck flashes and recoils with the number over them; a
// miss slips aside; a runner leaves the field; the bars slide.
func TestFrameEffects(t *testing.T) {
	colours := paletteOf(combat.DefaultElements().List)
	before := []combat.Fighter{hero("Ala", 40), foe("Herszt", 34)}
	posts := arenaLayout(before)

	beatOf := func(event combat.Event, after []combat.Fighter) beat {
		beats, _ := beatsOf(nil, combat.Passage{Events: []combat.Event{event}, Before: before, After: after}, colours, 0)

		return beats[0]
	}

	hit := beatOf(combat.Event{Kind: combat.EvHit, Actor: "Ala", Target: "Herszt", Amount: 8}, []combat.Fighter{before[0], foe("Herszt", 26)})
	looks, marks := arenaFrame(&hit, 4, before, posts, 0, colours)

	if looks["Ala"].dx <= 0 || looks["Herszt"].tint != colourFlash || looks["Herszt"].dx <= 0 {
		t.Errorf("at the blow: Ala %+v, Herszt %+v", looks["Ala"], looks["Herszt"])
	}

	if !slices.ContainsFunc(marks, func(m mark) bool { return m.kind == markText && m.text == "-8" }) {
		t.Error("no floating number")
	}

	if looks["Herszt"].hp != 34 {
		t.Errorf("the bar moves before the blow lands: %d", looks["Herszt"].hp)
	}

	looks, _ = arenaFrame(&hit, 6, before, posts, 0, colours)
	if hp := looks["Herszt"].hp; hp <= 26 || hp >= 34 {
		t.Errorf("two frames after the blow the bar shows %d, want it sliding", hp)
	}

	looks, _ = arenaFrame(&hit, hit.frames-1, before, posts, 0, colours)
	if looks["Herszt"].hp != 26 || looks["Ala"].dx != 0 {
		t.Errorf("at the end: %+v", looks)
	}

	miss := beatOf(combat.Event{Kind: combat.EvMiss, Actor: "Ala", Target: "Herszt"}, before)
	looks, _ = arenaFrame(&miss, 5, before, posts, 0, colours)

	if looks["Herszt"].dy >= 0 || looks["Herszt"].dx <= 0 || looks["Herszt"].tint == colourFlash {
		t.Errorf("a miss: the target %+v should slip aside untouched", looks["Herszt"])
	}

	fled := applied(before, combat.Event{Kind: combat.EvFled, Actor: "Ala"})
	flight := beatOf(combat.Event{Kind: combat.EvFled, Actor: "Ala"}, fled)
	looks, _ = arenaFrame(&flight, flight.anim-1, before, posts, 0, colours)

	if looks["Ala"].hidden || posts["Ala"].x+looks["Ala"].dx > 0 {
		t.Errorf("the runner is at %d at the end of the flight", posts["Ala"].x+looks["Ala"].dx)
	}

	if looks, _ = arenaFrame(&flight, flight.frames, before, posts, 0, colours); !looks["Ala"].hidden {
		t.Error("the runner is still there after the flight")
	}
}

// TestArenaInTheGame: with the features of run29 on, a fight on the
// screen offers spells, potions and stances, and every action is acted
// out on the arena's ticks while the menu keeps working; with them off the
// screen is the game's as it was.
func TestArenaInTheGame(t *testing.T) {
	for _, size := range sizes {
		plain := walkIntoFight(t, newGame(t, newRealm(t, 0), "Ala", size, nil))
		if plain.(Game).view.Combat != nil || plain.(Game).arenaOn() || slices.Contains(plain.(Game).actions(), "Postawa") {
			t.Fatal("without the features of run29 the fight changed")
		}

		realm := newRealm(t, 0)
		realm.SetCombat(combat.All(), true)

		model := walkIntoFight(t, newGame(t, realm, "Ala", size, nil))
		screen := model.(Game)

		if screen.view.Combat == nil || !screen.arenaOn() {
			t.Fatalf("the arena is not on in a fight of run29: combat %v, field %d, queue %d, shown %d, board %v", screen.view.Combat != nil, len(screen.arena.field), len(screen.arena.queue), screen.arena.shown, screen.view.Fight.Board != nil)
		}

		for _, wanted := range []string{"Zaklęcie", "Mikstura", "Postawa", "Ucieczka"} {
			if !slices.Contains(screen.actions(), wanted) {
				t.Errorf("the menu %v misses %s", screen.actions(), wanted)
			}
		}

		// Attack until something is acted out; the ticks run the arena.
		var cmd tea.Cmd
		for range 10 {
			if model.(Game).view.Fight == nil || model.(Game).view.Fight.Actor != nil {
				break
			}

			model, cmd = model.Update(worldMsg{})
		}

		played := false
		for range 6 {
			if model.(Game).view.Fight == nil {
				break
			}

			model, cmd = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
			if model.(Game).view.Fight != nil && model.(Game).step == stepTarget {
				model, cmd = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
			}

			if model.(Game).arena.busy() {
				played = true

				break
			}
		}

		if !played || cmd == nil {
			t.Fatal("an attack was not acted out")
		}

		assertFits(t, model, size, "arena")

		for range 5 {
			model, _ = model.Update(arenaTickMsg{id: model.(Game).arena.run})
		}

		if model.(Game).arena.tick != 5 {
			t.Errorf("five ticks moved the arena to %d", model.(Game).arena.tick)
		}

		assertFits(t, model, size, "arena mid-beat")
	}
}
