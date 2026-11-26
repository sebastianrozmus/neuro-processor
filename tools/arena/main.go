// Command arena plays fights headless, with internal/combat alone: no
// realm, no clocks, no language models. It measures the old AI as the
// reference for run29 and pits the presets of temperament against each
// other.
//
//	go run ./tools/arena -n 100000 -party lvl3+fighter1 -foes t1x2
//	go run ./tools/arena -table -n 2000 -features all -out arena.csv
package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"hash/fnv"
	"math/rand"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sebastianrozmus/neuro-processor/internal/combat"
	"github.com/sebastianrozmus/neuro-processor/internal/speech"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// legacy is the name of the old AI among the presets.
const legacy = "legacy"

type config struct {
	spec     world.Spec
	elements *combat.Elements
	presets  combat.Presets
	n        int
	seed     int64
	party    party
	foes     foes
	mode     combat.Mode
	features combat.Features
	workers  int
	terrain  world.Terrain
}

// party is the heroes' side: a hero of a level and companions of roles
// and tiers.
type party struct {
	level      int
	companions []world.CompanionSpec
}

// foes are the monsters: so many of a tier, or the boss.
type foes struct {
	tier  int
	count int
	boss  bool
}

func main() {
	worldName := flag.String("world", "", "świat: nazwa presetu albo plik JSON (domyślnie pierwszy preset)")
	n := flag.Int("n", 10000, "liczba walk (na komórkę tabeli z -table)")
	seed := flag.Int64("seed", 1, "ziarno scenariuszy i walk")
	partyFlag := flag.String("party", "lvl3+fighter1", "drużyna, np. lvl3+fighter2+mage1")
	foesFlag := flag.String("foes", "t1x2", "wrogowie: t1, t2x3, boss")
	mode := flag.String("mode", "imagination", "reguły: imagination albo dnd")
	policy := flag.String("policy", legacy, "AI: legacy albo preset temperamentu (obie strony)")
	features := flag.String("features", "", "cechy run29: all albo lista elements,statuses,intents,stances,terrain,morale")
	terrain := flag.String("terrain", "plains", "teren walki")
	workers := flag.Int("workers", runtime.GOMAXPROCS(0), "wątki")
	table := flag.Bool("table", false, "tabela: preset drużyny przeciw presetowi potworów (z legacy)")
	out := flag.String("out", "", "plik CSV na wyniki")
	flag.Parse()

	cfg, err := setup(*worldName, *partyFlag, *foesFlag, *mode, *features)
	if err != nil {
		fmt.Fprintln(os.Stderr, "arena:", err)
		os.Exit(2)
	}

	cfg.n, cfg.seed, cfg.workers, cfg.terrain = *n, *seed, max(*workers, 1), world.Terrain(*terrain)

	started := time.Now()

	var rows []row
	if *table {
		names := append([]string{legacy}, cfg.presets.Names()...)
		for _, heroes := range names {
			for _, monsters := range names {
				rows = append(rows, run(cfg, heroes, monsters))
			}
		}

		printTable(names, rows)
	} else {
		rows = append(rows, run(cfg, *policy, *policy))
		fmt.Println(rows[0].summary())
	}

	fmt.Fprintf(os.Stderr, "%d walk w %s (%d wątków)\n", len(rows)*cfg.n, time.Since(started).Round(time.Millisecond), cfg.workers)

	if *out != "" {
		if err := writeCSV(*out, cfg, rows); err != nil {
			fmt.Fprintln(os.Stderr, "arena:", err)
			os.Exit(1)
		}
	}
}

func setup(worldName, partyFlag, foesFlag, mode, features string) (config, error) {
	var cfg config

	spec, err := loadWorld(worldName)
	if err != nil {
		return cfg, err
	}

	cfg.spec = spec

	if cfg.elements, cfg.presets, err = combat.Dictionaries(&spec); err != nil {
		return cfg, err
	}

	if cfg.party, err = parseParty(partyFlag, spec); err != nil {
		return cfg, err
	}

	if cfg.foes, err = parseFoes(foesFlag); err != nil {
		return cfg, err
	}

	switch mode {
	case "imagination":
	case "dnd":
		cfg.mode = combat.DnD
	default:
		return cfg, fmt.Errorf("nieznany tryb %q", mode)
	}

	for _, name := range strings.Split(features, ",") {
		switch strings.TrimSpace(name) {
		case "":
		case "all":
			cfg.features = combat.All()
		case "elements":
			cfg.features.Elements = true
		case "statuses":
			cfg.features.Statuses = true
		case "intents":
			cfg.features.Intents = true
		case "stances":
			cfg.features.Stances = true
		case "terrain":
			cfg.features.Terrain = true
		case "morale":
			cfg.features.Morale = true
		default:
			return cfg, fmt.Errorf("nieznana cecha %q", name)
		}
	}

	if cfg.features.Elements && cfg.elements == nil {
		cfg.elements = combat.DefaultElements()
	}

	return cfg, nil
}

func loadWorld(name string) (world.Spec, error) {
	if strings.HasSuffix(name, ".json") {
		data, err := os.ReadFile(name)
		if err != nil {
			return world.Spec{}, err
		}

		var spec world.Spec
		if err := json.Unmarshal(data, &spec); err != nil {
			return spec, err
		}

		return spec, spec.Normalize()
	}

	presets, err := world.Presets()
	if err != nil || len(presets) == 0 {
		return world.Spec{}, fmt.Errorf("presety światów: %v", err)
	}

	if name == "" {
		return presets[0], nil
	}

	for _, spec := range presets {
		if world.Slug(spec.Name) == world.Slug(name) || strings.Contains(strings.ToLower(spec.Name), strings.ToLower(name)) {
			return spec, nil
		}
	}

	return world.Spec{}, fmt.Errorf("nie ma świata %q", name)
}

func parseParty(text string, spec world.Spec) (party, error) {
	result := party{level: 1}

	for _, part := range strings.Split(text, "+") {
		switch {
		case strings.HasPrefix(part, "lvl"):
			level, err := strconv.Atoi(strings.TrimPrefix(part, "lvl"))
			if err != nil || level < 1 || level > 10 {
				return result, fmt.Errorf("zły poziom %q", part)
			}

			result.level = level
		default:
			role, tier := strings.TrimRight(part, "0123456789"), 1
			if digits := strings.TrimPrefix(part, role); digits != "" {
				tier, _ = strconv.Atoi(digits)
			}

			mate := world.CompanionSpec{Name: companionName(spec, world.Role(role), len(result.companions)), Role: world.Role(role), Tier: min(max(tier, 1), world.MaxTier)}
			if mate.Role != world.RoleFighter && mate.Role != world.RoleHealer && mate.Role != world.RoleMage {
				return result, fmt.Errorf("zła rola %q (fighter, healer, mage)", role)
			}

			result.companions = append(result.companions, mate)
		}
	}

	return result, nil
}

// companionName is a companion of the role from the world, or a name.
func companionName(spec world.Spec, role world.Role, index int) string {
	for _, mate := range spec.Companions {
		if mate.Role == role && !mate.Legend {
			return mate.Name
		}
	}

	return fmt.Sprintf("Towarzysz %d", index+1)
}

func parseFoes(text string) (foes, error) {
	if text == "boss" {
		return foes{boss: true, count: 1}, nil
	}

	var result foes
	if _, err := fmt.Sscanf(strings.Replace(text, "x", " ", 1), "t%d %d", &result.tier, &result.count); err != nil {
		if _, err := fmt.Sscanf(text, "t%d", &result.tier); err != nil {
			return result, fmt.Errorf("zli wrogowie %q (t1, t2x3, boss)", text)
		}

		result.count = 1
	}

	if result.tier < 1 || result.tier > world.MaxTier || result.count < 1 || result.count > 6 {
		return result, fmt.Errorf("zli wrogowie %q", text)
	}

	return result, nil
}

// scenario is fight number index: the party geared for its level, foes of
// the tier drawn from the world.
func (cfg config) scenario(index int, heroes, monsters string) *combat.State {
	rng := rand.New(rand.NewSource(cfg.seed*1_000_003 + int64(index)))
	tier := min(world.MaxTier, 1+(cfg.party.level-1)/4)

	best := func(kind world.Kind, effect world.Effect) *world.ItemSpec {
		var found *world.ItemSpec
		for index, item := range cfg.spec.Items {
			if item.Kind == kind && (effect == "" || item.Effect == effect) && item.Tier <= tier && !item.Artifact && (found == nil || item.Tier > found.Tier) {
				found = &cfg.spec.Items[index]
			}
		}

		return found
	}

	gear := combat.Gear{Weapon: best(world.KindWeapon, ""), Armor: best(world.KindArmor, "")}
	if bolt := best(world.KindSpell, world.EffectBolt); bolt != nil {
		gear.Spells = append(gear.Spells, *bolt)
	}

	if potion := best(world.KindPotion, world.EffectHeal); potion != nil {
		gear.Bag = []world.ItemSpec{*potion, *potion}
	}

	flat := [6]int{10, 10, 10, 10, 10, 10}
	hero := combat.Hero(1, "Bohater", cfg.party.level, flat, gear)
	units := []combat.Unit{hero}

	for index, spec := range cfg.party.companions {
		gender := combat.Masculine
		if speech.Feminine(spec.Name) {
			gender = combat.Feminine
		}

		units = append(units, combat.Companion(2+index, 1, spec, max(1, cfg.party.level-1), flat, combat.Gear{}, gender))
	}

	if cfg.foes.boss {
		units = append(units, combat.BossOf(10, cfg.spec.Boss, cfg.presets))
	} else {
		var kinds []world.MonsterSpec
		for _, monster := range cfg.spec.Monsters {
			if monster.Tier == cfg.foes.tier {
				kinds = append(kinds, monster)
			}
		}

		if len(kinds) == 0 {
			kinds = cfg.spec.Monsters
		}

		for index := range cfg.foes.count {
			units = append(units, combat.MonsterOf(10+index, kinds[rng.Intn(len(kinds))], cfg.presets))
		}
	}

	combat.NumberTwins(units)

	for index := range units {
		unit := &units[index]

		preset := heroes
		if unit.Side == combat.Foes {
			preset = monsters
		}

		if temper, ok := cfg.presets[preset]; ok {
			unit.Temper, unit.Preset = temper, preset
		}

		if cfg.features.Elements && cfg.elements != nil {
			ids := cfg.elements.IDs()
			if unit.Kind == combat.KindMonster && unit.Element == "" {
				unit.Element = ids[hash(unit.Ref.Name)%uint64(len(ids))]
			}

			for power := range unit.Powers {
				if unit.Powers[power].Effect != world.EffectHeal {
					unit.Powers[power].Element = ids[rng.Intn(len(ids))]
				}
			}
		}
	}

	state := &combat.State{Mode: cfg.mode, Features: cfg.features, Units: units, Terrain: cfg.terrain}
	if cfg.features.Elements {
		state.Elements = cfg.elements
	}

	return state
}

func hash(text string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(text))

	return h.Sum64()
}

// controller steers each side by its preset, or the old way.
func (cfg config) controller(heroes, monsters string) combat.Controller {
	tactician := combat.Tactician{}

	return func(unit *combat.Unit) combat.Policy {
		switch {
		case unit.Side == combat.Foes && monsters == legacy:
			return combat.LegacyMonster
		case unit.Side == combat.Heroes && heroes == legacy && unit.Kind == combat.KindCompanion:
			return combat.LegacyCompanion
		case unit.Side == combat.Heroes && heroes == legacy:
			return combat.Greedy
		}

		return tactician
	}
}

// row is the outcome of n fights of one pairing.
type row struct {
	heroes, monsters string
	fights, won      int
	rounds           int
	hpLeft, hpMax    int64
	potions          int
	fled, capped     int
	surrendered      int
	routed           int
	damage           map[string]int
}

func (r row) rate() float64 { return 100 * float64(r.won) / float64(max(r.fights, 1)) }

func (r row) summary() string {
	elements := make([]string, 0, len(r.damage))
	total := 0
	for _, amount := range r.damage {
		total += amount
	}

	for _, name := range sortedKeys(r.damage) {
		label := name
		if label == "" {
			label = "moc"
		}

		elements = append(elements, fmt.Sprintf("%s %.0f%%", label, 100*float64(r.damage[name])/float64(max(total, 1))))
	}

	return fmt.Sprintf("drużyna %s vs potwory %s: wygrane %.1f%%, rundy %.2f, HP na koniec %.0f%%, mikstury %.2f, ucieczki %d, kapitulacje %d, rozbici %d, ucięte %d; obrażenia: %s",
		r.heroes, r.monsters, r.rate(), float64(r.rounds)/float64(max(r.fights, 1)), 100*float64(r.hpLeft)/float64(max(r.hpMax, 1)),
		float64(r.potions)/float64(max(r.fights, 1)), r.fled, r.surrendered, r.routed, r.capped, strings.Join(elements, ", "))
}

func sortedKeys(values map[string]int) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	return keys
}

// run plays n fights of a pairing on the workers. Every fight is seeded by
// its number, so the outcome does not depend on how many workers there are.
func run(cfg config, heroes, monsters string) row {
	results := make([]combat.Result, cfg.n)
	control := cfg.controller(heroes, monsters)

	var wait sync.WaitGroup
	for worker := range cfg.workers {
		wait.Add(1)

		go func() {
			defer wait.Done()

			for index := worker; index < cfg.n; index += cfg.workers {
				state := cfg.scenario(index, heroes, monsters)
				rng := combat.NewRNG(combat.FightSeed(cfg.seed, world.Point{}, index))
				results[index] = combat.Play(state, rng, control, 50, false)
			}
		}()
	}

	wait.Wait()

	total := row{heroes: heroes, monsters: monsters, fights: cfg.n, damage: map[string]int{}}
	for _, result := range results {
		if result.Winner == combat.Heroes {
			total.won++
		}

		total.rounds += result.Rounds
		total.hpLeft += int64(result.HeroHP)
		total.hpMax += int64(result.MaxHP)
		total.potions += result.Potions
		total.surrendered += result.Surrendered
		total.routed += result.Routed

		if result.Fled {
			total.fled++
		}

		if result.Capped {
			total.capped++
		}

		for element, amount := range result.Damage {
			total.damage[element] += amount
		}
	}

	return total
}

func printTable(names []string, rows []row) {
	fmt.Printf("%-10s", "drużyna\\wróg")
	for _, name := range names {
		fmt.Printf(" %9s", name)
	}

	fmt.Println()

	for index, name := range names {
		fmt.Printf("%-12s", name)
		for column := range names {
			fmt.Printf(" %8.1f%%", rows[index*len(names)+column].rate())
		}

		fmt.Println()
	}
}

func writeCSV(path string, cfg config, rows []row) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	out := csv.NewWriter(file)
	_ = out.Write([]string{"swiat", "tryb", "druzyna", "wrogowie", "ai_druzyny", "ai_potworow", "walki", "wygrane_proc", "srednie_rundy", "hp_koniec_proc", "mikstury_na_walke", "ucieczki", "kapitulacje", "rozbici", "uciete"})

	foes := fmt.Sprintf("t%dx%d", cfg.foes.tier, cfg.foes.count)
	if cfg.foes.boss {
		foes = "boss"
	}

	mates := []string{fmt.Sprintf("lvl%d", cfg.party.level)}
	for _, mate := range cfg.party.companions {
		mates = append(mates, fmt.Sprintf("%s%d", mate.Role, mate.Tier))
	}

	for _, r := range rows {
		_ = out.Write([]string{
			cfg.spec.Name, map[combat.Mode]string{combat.Imagination: "imagination", combat.DnD: "dnd"}[cfg.mode], strings.Join(mates, "+"), foes,
			r.heroes, r.monsters, strconv.Itoa(r.fights), fmt.Sprintf("%.2f", r.rate()), fmt.Sprintf("%.2f", float64(r.rounds)/float64(max(r.fights, 1))),
			fmt.Sprintf("%.1f", 100*float64(r.hpLeft)/float64(max(r.hpMax, 1))), fmt.Sprintf("%.3f", float64(r.potions)/float64(max(r.fights, 1))),
			strconv.Itoa(r.fled), strconv.Itoa(r.surrendered), strconv.Itoa(r.routed), strconv.Itoa(r.capped),
		})
	}

	out.Flush()

	return out.Error()
}
