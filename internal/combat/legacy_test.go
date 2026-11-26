package combat

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastianrozmus/neuro-processor/internal/speech"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

var flat = [6]int{10, 10, 10, 10, 10, 10}

// goldenTile is where the golden fights of the realm are fought: east of
// the middle of the map, the first fight of a world of seed 1.
var goldenTile = world.Point{X: world.Width/2 + 1, Y: world.Height / 2}

func companionOf(id int, spec world.CompanionSpec) Unit {
	gender := Masculine
	if speech.Feminine(spec.Name) {
		gender = Feminine
	}

	return Companion(id, 1, spec, 1, flat, Gear{}, gender)
}

var (
	bogna  = world.CompanionSpec{Name: "Bogna Topór", Role: world.RoleFighter, Tier: 1}
	wiesza = world.CompanionSpec{Name: "Wiesza", Role: world.RoleMage, Tier: 1}
)

// legacyFight builds one of the realm's golden fights as a state.
func legacyFight(mode Mode, hero Unit, party []Unit, foes ...Unit) *State {
	units := append([]Unit{hero}, party...)
	units = append(units, foes...)
	NumberTwins(units)

	return &State{Mode: mode, Units: units}
}

func rats(count int) []Unit {
	var units []Unit
	for index := range count {
		units = append(units, Monster(10+index, "Szczur Polny", "beast", 1, false, nil))
	}

	return units
}

// TestLegacyFightsMatchTheRealm plays fights of the realm's golden logs
// (testdata/fights-v2 of the game) in the package alone, with the legacy
// policies and the same fight seed: every line must be the realm's.
func TestLegacyFightsMatchTheRealm(t *testing.T) {
	ala := func(level int, gear Gear) Unit { return Hero(1, "Ala", level, flat, gear) }
	kaftan := world.ItemSpec{Name: "Kaftan", Kind: world.KindArmor, Effect: world.EffectNone, Tier: 1}

	cases := []struct {
		file  string
		state func(mode Mode) *State
	}{
		{"solo-szczur", func(mode Mode) *State { return legacyFight(mode, ala(1, Gear{}), nil, rats(1)...) }},
		{"dwa-szczury", func(mode Mode) *State { return legacyFight(mode, ala(1, Gear{}), nil, rats(2)...) }},
		{"druzyna-automat", func(mode Mode) *State {
			return legacyFight(mode, ala(1, Gear{}), []Unit{companionOf(2, bogna), companionOf(3, wiesza)}, rats(3)...)
		}},
		{"nieumarly", func(mode Mode) *State {
			return legacyFight(mode, ala(1, Gear{}), nil, Monster(10, "Okaz", "undead", 2, false, nil))
		}},
		{"tarcza", func(mode Mode) *State {
			return legacyFight(mode, ala(3, Gear{}), nil, Monster(10, "Okaz", "humanoid", 2, false, nil))
		}},
		{"maszyna", func(mode Mode) *State {
			return legacyFight(mode, ala(4, Gear{}), nil, Monster(10, "Okaz", "machine", 2, false, nil))
		}},
		{"porazka", func(mode Mode) *State {
			return legacyFight(mode, ala(1, Gear{}), nil, Monster(10, "Okaz", "beast", 3, false, nil))
		}},
		{"kwas-w-kaftanie", func(mode Mode) *State {
			return legacyFight(mode, ala(1, Gear{Armor: &kaftan}), nil, Monster(10, "Okaz", "blob", 1, false, nil))
		}},
		{"roj", func(mode Mode) *State {
			return legacyFight(mode, ala(1, Gear{}), []Unit{companionOf(2, bogna)}, Monster(10, "Okaz", "insect", 2, false, nil))
		}},
	}

	for _, mode := range []Mode{Imagination, DnD} {
		prefix := map[Mode]string{Imagination: "wyobraznia", DnD: "dnd"}[mode]

		for _, test := range cases {
			name := prefix + "-" + test.file
			t.Run(name, func(t *testing.T) {
				data, err := os.ReadFile(filepath.Join("..", "game", "testdata", "fights-v2", name+".txt"))
				if err != nil {
					t.Fatal(err)
				}

				var want []string
				for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
					if strings.HasPrefix(line, "Zwycięstwo!") || strings.HasPrefix(line, "== koniec") || line == "" {
						break
					}

					want = append(want, strings.Replace(line, "Czas na decyzję minął: ", "", 1))
				}

				state := test.state(mode)
				result := Play(state, NewRNG(FightSeed(1, goldenTile, 1)), Legacy(FirstFoe), 200, true)
				got := Lines(result.Events)

				for index := range max(len(want), len(got)) {
					line := func(lines []string) string {
						if index < len(lines) {
							return lines[index]
						}

						return "<koniec>"
					}

					if line(want) != line(got) {
						t.Fatalf("line %d:\n want %q\n got  %q", index+1, line(want), line(got))
					}
				}
			})
		}
	}
}
