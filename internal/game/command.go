package game

import (
	"strings"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// Verb is what a typed command asks for.
type Verb int

const (
	VerbUnknown Verb = iota
	VerbGo
	VerbLook
	VerbTake
	VerbDrop
	VerbUse
	VerbAttack
	VerbCast
	VerbHeal
	VerbFlee
	VerbRest
	VerbVisit
	VerbHire
	VerbDismiss
	VerbGive
	VerbTakeBack
	VerbShow
	VerbAuto
	VerbSay
	VerbOpen
	VerbJournal
	VerbQuest
	VerbAccept
	VerbWait
	VerbFollow
	VerbAccuse
	VerbCode
	VerbBag
	VerbBestiary
	VerbSave
	VerbHelp
	VerbQuit
	// VerbSpare and VerbExecute decide the fate of an enemy who begged for
	// mercy (run29).
	VerbSpare
	VerbExecute
	// VerbStance takes a stance in a fight: obrona, natarcie, unik (run29).
	VerbStance
)

// Help lists the commands the game understands.
const Help = "Polecenia: idź na północ / południe / wschód / zachód (albo n, s, e, w) · rozejrzyj się · podnieś X · upuść X · " +
	"użyj X (załóż, wypij, naucz się) · atakuj X · rzuć X na Y · ulecz (najsilniejsze leczenie, jakie znasz) · uciekaj · obrona / natarcie / unik (postawa w walce, gdy świat ją zna) · oszczędź X / dobij X (wróg, który prosi o litość) · odpocznij · idź do X (budynek w osadzie; w środku także «sprzedam X za N») · najmij X · rozmawiaj z X (najemnik w karczmie: targ o cenę, albo towarzysz) · odpraw X · " +
	"daj X Y (rzecz towarzyszowi) · odbierz X od Y · pokaż Y (karta towarzysza, także F1-F3) · autowalka · " +
	"Imię, ulecz / rzuć X / atakuj X / wypij X (rozkaz dla towarzysza, np. «Lyrasa, ulecz załogę») · " +
	"powiedz X · plecak · bestiariusz (także F4) · dziennik (co wiesz) · zlecenia · przyjmij (zlecenie kupca, u którego jesteś) · handluj z karawaną (gdy stoi obok) · zapisz · pomoc · wyjdź. Strzałki też chodzą, Tab otwiera plecak, a pusty Enter powtarza ostatnie polecenie."

// Command is a parsed line typed by a player.
type Command struct {
	Verb Verb
	// Dir is the step to take for VerbGo; zero when no direction was given.
	Dir world.Point
	// Arg names what the verb applies to, in the player's words.
	Arg string
	// Target names whom a spell is cast at.
	Target string
	// Index is the monster picked in the interface, used when no name is given.
	Index int
}

type verbWord struct {
	stem string
	verb Verb
}

// verbWords maps the folded beginnings of words to verbs. Stems of one or
// two letters must match the whole word.
var verbWords = []verbWord{
	{"rozejrz", VerbLook}, {"rozglad", VerbLook}, {"patrz", VerbLook}, {"spojrz", VerbLook}, {"opisz", VerbLook}, {"obejrz", VerbLook}, {"zbadaj", VerbLook}, {"l", VerbLook},
	{"podnies", VerbTake}, {"wez", VerbTake}, {"zabierz", VerbTake}, {"zbierz", VerbTake}, {"bierz", VerbTake}, {"lap", VerbTake},
	{"upusc", VerbDrop}, {"wyrzuc", VerbDrop}, {"zostaw", VerbDrop}, {"odloz", VerbDrop}, {"porzuc", VerbDrop},
	{"uzyj", VerbUse}, {"wypij", VerbUse}, {"zaloz", VerbUse}, {"ubierz", VerbUse}, {"dobadz", VerbUse}, {"zjedz", VerbUse}, {"naucz", VerbUse}, {"przeczytaj", VerbUse}, {"wyposaz", VerbUse},
	{"atak", VerbAttack}, {"bij", VerbAttack}, {"walcz", VerbAttack}, {"uderz", VerbAttack}, {"zabij", VerbAttack}, {"tnij", VerbAttack}, {"a", VerbAttack},
	{"rzuc", VerbCast}, {"czaruj", VerbCast}, {"zaklecie", VerbCast}, {"wyczaruj", VerbCast},
	{"ulecz", VerbHeal}, {"wylecz", VerbHeal}, {"lecz", VerbHeal}, {"uzdrow", VerbHeal}, {"opatrz", VerbHeal}, {"uleczyc", VerbHeal},
	{"oszczedz", VerbSpare}, {"daruj", VerbSpare}, {"pusc", VerbSpare}, {"wypusc", VerbSpare}, {"litosc", VerbSpare}, {"ulituj", VerbSpare}, {"zlituj", VerbSpare}, {"mercy", VerbSpare},
	{"dobij", VerbExecute}, {"wykoncz", VerbExecute}, {"zgladz", VerbExecute}, {"stracic", VerbExecute}, {"stracenie", VerbExecute}, {"egzekuc", VerbExecute}, {"fatality", VerbExecute}, {"fatal", VerbExecute}, {"finisz", VerbExecute},
	{"postaw", VerbStance}, {"obron", VerbStance}, {"garda", VerbStance}, {"natarc", VerbStance}, {"unik", VerbStance},
	{"uciek", VerbFlee}, {"wiej", VerbFlee}, {"zwiewaj", VerbFlee}, {"ucieczka", VerbFlee},
	{"odpocz", VerbRest}, {"spij", VerbRest}, {"przespij", VerbRest}, {"nocuj", VerbRest}, {"karczma", VerbRest},
	{"rozmawiaj", VerbVisit}, {"porozmawiaj", VerbVisit}, {"pogadaj", VerbVisit}, {"handluj", VerbVisit}, {"kup", VerbVisit}, {"targuj", VerbVisit}, {"wejdz", VerbVisit}, {"odwiedz", VerbVisit},
	{"najmij", VerbHire}, {"najem", VerbHire}, {"zwerbuj", VerbHire}, {"werbuj", VerbHire}, {"zatrudnij", VerbHire}, {"wynajmij", VerbHire},
	{"odpraw", VerbDismiss}, {"zwolnij", VerbDismiss}, {"rozstan", VerbDismiss},
	{"daj", VerbGive}, {"przekaz", VerbGive}, {"podaruj", VerbGive},
	{"odbierz", VerbTakeBack}, {"zabierz od", VerbTakeBack},
	{"pokaz", VerbShow}, {"karta", VerbShow},
	{"autowalka", VerbAuto}, {"automat", VerbAuto},
	{"powiedz", VerbSay}, {"mow", VerbSay}, {"krzyknij", VerbSay},
	{"ekwipunek", VerbBag}, {"plecak", VerbBag}, {"inwentarz", VerbBag}, {"ekw", VerbBag}, {"i", VerbBag},
	{"dziennik", VerbJournal}, {"notatki", VerbJournal}, {"wiem", VerbJournal}, {"plotki", VerbJournal},
	{"zlecen", VerbQuest}, {"zadani", VerbQuest}, {"misje", VerbQuest}, {"questy", VerbQuest},
	{"czekaj", VerbWait}, {"poczekaj", VerbWait}, {"odczekaj", VerbWait}, {"zaczekaj", VerbWait}, {"przeczekaj", VerbWait},
	{"sledz", VerbFollow}, {"obserwuj", VerbFollow}, {"podazaj", VerbFollow}, {"tropie", VerbFollow},
	{"oskarz", VerbAccuse}, {"aresztuj", VerbAccuse}, {"winny", VerbAccuse}, {"winna", VerbAccuse}, {"sprawca", VerbAccuse},
	{"wpisz", VerbCode}, {"kod", VerbCode}, {"szyfr", VerbCode}, {"haslo", VerbCode},
	{"przyjm", VerbAccept}, {"podejm", VerbAccept}, {"biore", VerbAccept}, {"zgadzam", VerbAccept},
	{"otworz", VerbOpen}, {"otwieraj", VerbOpen}, {"odkrec", VerbOpen}, {"wylam", VerbOpen}, {"odsun", VerbOpen}, {"podwaz", VerbOpen},
	{"bestiariusz", VerbBestiary}, {"bestiarz", VerbBestiary}, {"bestie", VerbBestiary}, {"potwory", VerbBestiary},
	{"zapisz", VerbSave}, {"save", VerbSave},
	{"pomoc", VerbHelp}, {"help", VerbHelp}, {"komendy", VerbHelp}, {"polecenia", VerbHelp},
	{"wyjdz", VerbQuit}, {"koniec", VerbQuit}, {"zakoncz", VerbQuit}, {"quit", VerbQuit}, {"exit", VerbQuit}, {"q", VerbQuit},
	// Everyday words for a fight (run29): blows, a guard, running away,
	// mercy and the last blow.
	{"wal", VerbAttack}, {"walnij", VerbAttack}, {"przywal", VerbAttack}, {"rozwal", VerbAttack}, {"nawalaj", VerbAttack},
	{"tlucz", VerbAttack}, {"grzmotnij", VerbAttack}, {"kopnij", VerbAttack}, {"dzgnij", VerbAttack}, {"rabnij", VerbAttack},
	{"rab", VerbAttack}, {"siecz", VerbAttack}, {"siekaj", VerbAttack}, {"pchnij", VerbAttack}, {"strzel", VerbAttack},
	{"zetnij", VerbExecute}, {"obetnij", VerbExecute}, {"egzekwuj", VerbExecute},
	{"przebacz", VerbSpare}, {"wybacz", VerbSpare},
	{"bron", VerbStance}, {"zaslon", VerbStance}, {"oslon", VerbStance}, {"uchyl", VerbStance}, {"odskocz", VerbStance}, {"szarz", VerbStance},
	{"zwiew", VerbFlee}, {"wycof", VerbFlee}, {"odwrot", VerbFlee}, {"zmykaj", VerbFlee}, {"spadamy", VerbFlee}, {"zmywamy", VerbFlee}, {"zwijamy", VerbFlee},
	{"podlecz", VerbHeal}, {"kuruj", VerbHeal}, {"zabandaz", VerbHeal},
	{"zdrzemn", VerbRest}, {"drzemk", VerbRest}, {"przesp", VerbRest},
	{"podaj", VerbGive}, {"zostan", VerbWait}, {"czekam", VerbWait},
}

// typoStems are longer forms of the stems above: edit-distance matching
// needs at least five letters, and "atkauj" is closer to "atakuj" than to
// "atak".
var typoStems = []verbWord{
	{"atakuj", VerbAttack}, {"zaatakuj", VerbAttack}, {"uciekaj", VerbFlee}, {"rozejrzyj", VerbLook},
	{"odpocznij", VerbRest}, {"natarcie", VerbStance}, {"obrona", VerbStance}, {"podnies", VerbTake},
}

// spokenWords are whole words in English, gamer slang, or as speech
// recognition writes Polish and English commands down.
var spokenWords = map[string]Verb{
	"attack": VerbAttack, "hit": VerbAttack, "strike": VerbAttack, "fight": VerbAttack, "kill": VerbAttack,
	"punch": VerbAttack, "stab": VerbAttack, "slash": VerbAttack, "smash": VerbAttack, "atack": VerbAttack,
	"execute": VerbExecute, "finish": VerbExecute, "brutality": VerbExecute, "fejtaliti": VerbExecute, "fetality": VerbExecute,
	"fataliti": VerbExecute, "fatalyty": VerbExecute, "fejtality": VerbExecute,
	"merci": VerbSpare, "mersi": VerbSpare, "mersy": VerbSpare, "mers": VerbSpare, "spare": VerbSpare, "forgive": VerbSpare, "pardon": VerbSpare,
	"heal": VerbHeal, "hil": VerbHeal, "hiil": VerbHeal, "hilu": VerbHeal, "cure": VerbHeal, "medic": VerbHeal,
	"block": VerbStance, "blok": VerbStance, "defend": VerbStance, "defense": VerbStance, "defence": VerbStance, "guard": VerbStance,
	"parry": VerbStance, "parada": VerbStance, "tank": VerbStance, "dodge": VerbStance, "dodz": VerbStance, "evade": VerbStance,
	"charge": VerbStance, "berserk": VerbStance,
	"run": VerbFlee, "flee": VerbFlee, "escape": VerbFlee, "retreat": VerbFlee,
	"cast": VerbCast, "spell": VerbCast, "fireball": VerbCast, "fajerbol": VerbCast, "fajerbal": VerbCast,
	"rest": VerbRest, "sleep": VerbRest, "camp": VerbRest,
	"look": VerbLook, "examine": VerbLook, "inspect": VerbLook,
	"inventory": VerbBag, "inv": VerbBag, "bag": VerbBag, "items": VerbBag,
	"loot": VerbTake, "take": VerbTake, "grab": VerbTake, "pickup": VerbTake,
	"drop": VerbDrop, "use": VerbUse, "drink": VerbUse, "equip": VerbUse, "eat": VerbUse,
	"open": VerbOpen, "wait": VerbWait,
}

type commandPhrase struct {
	words string
	verb  Verb
	arg   string
}

// commandPhrases name a command as a whole and are read before single verbs:
// "daj mu w zęby" is a blow, not a gift. Folded words, matched whole.
var commandPhrases = []commandPhrase{
	{"pokaz mu gdzie raki zimuja", VerbExecute, ""}, {"zakoncz jego cierpienie", VerbExecute, ""},
	{"skroc jego cierpienie", VerbExecute, ""}, {"skroc mu cierpienie", VerbExecute, ""}, {"ukroc jego cierpienie", VerbExecute, ""},
	{"zadnej litosci", VerbExecute, ""}, {"bez litosci", VerbExecute, ""}, {"nie oszczedzaj", VerbExecute, ""},
	{"nie daruj", VerbExecute, ""}, {"nie lituj sie", VerbExecute, ""}, {"skoncz z nim", VerbExecute, ""}, {"skoncz z nia", VerbExecute, ""},
	{"skoncz to", VerbExecute, ""}, {"zakoncz to", VerbExecute, ""}, {"wykonaj wyrok", VerbExecute, ""}, {"no mercy", VerbExecute, ""},
	{"finish him", VerbExecute, ""}, {"finish her", VerbExecute, ""}, {"finish it", VerbExecute, ""}, {"nie zostawiaj swiadkow", VerbExecute, ""},
	{"daj mu w zeby", VerbAttack, ""}, {"daj mu w morde", VerbAttack, ""}, {"daj mu po gebie", VerbAttack, ""}, {"spusc mu lomot", VerbAttack, ""},
	{"spusc mu manto", VerbAttack, ""}, {"rozwal go", VerbAttack, ""}, {"zrob z nim porzadek", VerbAttack, ""}, {"na niego", VerbAttack, ""},
	{"na nich", VerbAttack, ""}, {"do ataku", VerbAttack, ""}, {"brac go", VerbAttack, ""}, {"lej go", VerbAttack, ""},
	{"nie zabijaj", VerbSpare, ""}, {"nie dobijaj", VerbSpare, ""}, {"niech zyje", VerbSpare, ""}, {"niech idzie", VerbSpare, ""},
	{"niech odejdzie", VerbSpare, ""}, {"niech zmyka", VerbSpare, ""}, {"idz w pokoju", VerbSpare, ""}, {"odejdz w pokoju", VerbSpare, ""},
	{"zostaw go przy zyciu", VerbSpare, ""}, {"zostaw ja przy zyciu", VerbSpare, ""}, {"darujmy mu", VerbSpare, ""},
	{"spare him", VerbSpare, ""}, {"spare her", VerbSpare, ""}, {"let him go", VerbSpare, ""}, {"let her go", VerbSpare, ""},
	{"przejdz do obrony", VerbStance, "obrona"}, {"do obrony", VerbStance, "obrona"}, {"trzymaj garde", VerbStance, "obrona"},
	{"tarcza w gore", VerbStance, "obrona"}, {"przejdz do natarcia", VerbStance, "natarcie"}, {"pelny atak", VerbStance, "natarcie"},
	{"all in", VerbStance, "natarcie"}, {"rob uniki", VerbStance, "unik"}, {"robie uniki", VerbStance, "unik"},
	{"w nogi", VerbFlee, ""}, {"dajmy noge", VerbFlee, ""}, {"bierz nogi za pas", VerbFlee, ""}, {"ratuj sie kto moze", VerbFlee, ""},
	{"zabieramy sie stad", VerbFlee, ""}, {"wynosmy sie", VerbFlee, ""}, {"run away", VerbFlee, ""},
	{"potrzebuje leczenia", VerbHeal, ""}, {"heal me", VerbHeal, ""}, {"opatrz rany", VerbHeal, ""},
	{"gdzie jestem", VerbLook, ""}, {"co tu jest", VerbLook, ""}, {"co widac", VerbLook, ""}, {"look around", VerbLook, ""},
	{"pokaz plecak", VerbBag, ""}, {"pokaz ekwipunek", VerbBag, ""}, {"co mam przy sobie", VerbBag, ""},
	{"walcz za mnie", VerbAuto, ""}, {"walczcie sami", VerbAuto, ""},
}

// openers are words a sentence may start with before the command itself:
// "dobra, oszczędź go", "chcę się przespać".
var openers = []string{"dobra", "ok", "okej", "no", "to", "teraz", "szybko", "prosze", "dalej", "hej", "ej", "chce", "chcialbym",
	"chcialabym", "musze", "musimy", "trzeba", "sprobuj", "zaraz", "juz", "sie", "lepiej"}

// verbPrefixes may be heard as words of their own: "do bij", "u lecz".
var verbPrefixes = []string{"do", "u", "za", "wy", "od", "prze", "po"}

var (
	walkWords = []string{"idz", "pojdz", "ide", "rusz", "biegnij", "go"}
	// fillers are dropped from the start of what a verb applies to.
	fillers = []string{"z", "ze", "do", "u", "na", "w", "sie", "to", "ten", "te"}

	north = world.Point{Y: -1}
	south = world.Point{Y: 1}
	east  = world.Point{X: 1}
	west  = world.Point{X: -1}
)

// Parse reads a line typed by a player.
func Parse(text string) Command {
	if strings.TrimSpace(text) == "?" {
		return Command{Verb: VerbHelp}
	}

	words := strings.Fields(Fold(text))
	if len(words) == 0 {
		return Command{}
	}

	command := parseWords(text, words)
	if command.Verb != VerbUnknown {
		return command
	}

	// "dobra, oszczędź go": the command after the words that open a sentence.
	trimmed := words
	for len(trimmed) > 1 && contains(openers, trimmed[0]) {
		trimmed = trimmed[1:]
	}

	if len(trimmed) < len(words) {
		if again := parseWords(text, trimmed); again.Verb != VerbUnknown {
			return again
		}
	}

	return command
}

func parseWords(text string, words []string) Command {
	words = glue(words)
	first, rest := words[0], words[1:]

	if contains(walkWords, first) {
		for _, word := range rest {
			if dir, ok := direction(word); ok {
				return Command{Verb: VerbGo, Dir: dir}
			}
		}

		if arg := argument(rest); arg != "" {
			return Command{Verb: VerbVisit, Arg: arg}
		}

		return Command{Verb: VerbGo}
	}

	if verb := verbOf(first); verb != VerbSay && verb != VerbCast {
		if command, ok := phraseOf(words); ok {
			return command
		}
	}

	if first == "na" && len(rest) > 0 {
		first, rest = rest[0], rest[1:]
	}

	if dir, ok := direction(first); ok && len(rest) == 0 {
		return Command{Verb: VerbGo, Dir: dir}
	}

	switch verb := spokenVerbOf(first); verb {
	case VerbUnknown:
		// A bare name may still be a building to visit.
		return Command{Arg: strings.Join(words, " ")}
	case VerbSay:
		_, said, _ := strings.Cut(strings.TrimSpace(text), " ")

		return Command{Verb: verb, Arg: strings.TrimSpace(said)}
	case VerbCast:
		spell, target, _ := strings.Cut(" "+strings.Join(rest, " ")+" ", " na ")

		return Command{Verb: verb, Arg: argument(strings.Fields(spell)), Target: strings.TrimSpace(target)}
	case VerbStance:
		// "obrona" names the stance itself; "postawa natarcie" after the verb.
		return Command{Verb: verb, Arg: strings.Join(words, " ")}
	default:
		return Command{Verb: verb, Arg: argument(rest)}
	}
}

func verbOf(word string) Verb {
	for _, known := range verbWords {
		if word == known.stem || (len(known.stem) > 2 && strings.HasPrefix(word, known.stem)) {
			return known.verb
		}
	}

	return VerbUnknown
}

// spokenVerbOf reads the first word of a command the way a player may type
// or say it: a stem, an English or gamer word, or a stem with one typo.
func spokenVerbOf(word string) Verb {
	if verb := verbOf(word); verb != VerbUnknown {
		return verb
	}

	if verb, ok := spokenWords[word]; ok {
		return verb
	}

	return typoVerbOf(word)
}

// typoVerbOf forgives one typo (a letter missing, extra, wrong, or two
// swapped) in stems of five letters or more. The first letter must be
// right: "opowiedz" is not "powiedz".
func typoVerbOf(word string) Verb {
	if len(word) < 5 {
		return VerbUnknown
	}

	for _, stems := range [][]verbWord{verbWords, typoStems} {
		for _, known := range stems {
			if len(known.stem) < 5 || known.stem[0] != word[0] {
				continue
			}

			for size := len(known.stem) - 1; size <= len(known.stem)+1 && size <= len(word); size++ {
				if editDistance(word[:size], known.stem) <= 1 {
					return known.verb
				}
			}
		}
	}

	return VerbUnknown
}

// editDistance counts the letters to insert, delete, change or swap with a
// neighbour to turn one word into another (optimal string alignment).
func editDistance(a, b string) int {
	prev2 := make([]int, len(b)+1)
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)

	for j := range prev {
		prev[j] = j
	}

	for i := 1; i <= len(a); i++ {
		cur[0] = i

		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}

			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
		}

		prev2, prev, cur = prev, cur, prev2
	}

	return prev[len(b)]
}

// glue joins a verb prefix heard as a word of its own to the rest of the
// verb: "do bij", "u lecz", "a takuj", "na tarcie". A second word that is a
// verb on its own stays apart ("o, patrz"), unless the first one is a real
// verb prefix.
func glue(words []string) []string {
	if len(words) < 2 || len(words[0]) > 4 {
		return words
	}

	joined := words[0] + words[1]
	if stemLength(joined) <= len(words[0]) && spokenWords[joined] == VerbUnknown &&
		(!contains(verbPrefixes, words[0]) || typoVerbOf(joined) == VerbUnknown) {
		// Only a stem reaching into the second word joins them: "daj mu" stays
		// apart. Typos are forgiven after a real prefix ("do bić").
		return words
	}

	if verbOf(words[1]) != VerbUnknown && !contains(verbPrefixes, words[0]) {
		return words
	}

	return append([]string{joined}, words[2:]...)
}

// stemLength is the length of the stem a word starts with, zero for none.
func stemLength(word string) int {
	for _, known := range verbWords {
		if word == known.stem || (len(known.stem) > 2 && strings.HasPrefix(word, known.stem)) {
			return len(known.stem)
		}
	}

	return 0
}

// phraseOf finds a phrase among the words.
func phraseOf(words []string) (Command, bool) {
	line := " " + strings.Join(words, " ") + " "
	for _, known := range commandPhrases {
		if strings.Contains(line, " "+known.words+" ") {
			return Command{Verb: known.verb, Arg: known.arg}, true
		}
	}

	return Command{}, false
}

func direction(word string) (world.Point, bool) {
	switch {
	case word == "n" || word == "pn" || strings.HasPrefix(word, "poln") || word == "north":
		return north, true
	case word == "s" || word == "pd" || strings.HasPrefix(word, "polud") || word == "south":
		return south, true
	case word == "e" || strings.HasPrefix(word, "wsch") || word == "east":
		return east, true
	case word == "w" || strings.HasPrefix(word, "zach") || word == "west":
		return west, true
	}

	return world.Point{}, false
}

// argument joins the words a verb applies to, without leading fillers.
func argument(words []string) string {
	for len(words) > 0 && contains(fillers, words[0]) {
		words = words[1:]
	}

	return strings.Join(words, " ")
}

func contains(words []string, word string) bool {
	for _, known := range words {
		if known == word {
			return true
		}
	}

	return false
}
