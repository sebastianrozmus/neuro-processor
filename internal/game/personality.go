package game

import (
	"hash/fnv"
	"math"
	"strconv"
	"strings"

	"github.com/sebastianrozmus/neuro-processor/internal/speech"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// Personality and relations (v28): every character has traits
// (world.Traits) and remembers what they think of each player (Relation).
// What the player says to them and what they see the player do are events;
// how an event moves the relation, and the character's mood, is a function
// of the traits and of the relation so far, not a fixed table: a gibe makes
// one who loves banter laugh and fond of the player, and a proud, touchy
// one cold and dearer. The rules then price, refuse or hire by a utility
// of traits, relation and the event, deterministically, with a small noise
// seeded by who, whom and when. The talk model is told 1–2 sentences of
// what the character feels and knows (Decision.Feeling); it computes
// nothing. All of it is on in the v28 format only.

// temper is a character's traits, resolved.
type temper struct {
	irritable, banter, pride, greed, trusting, talkative, humor, honor, fear float64
}

func temperFrom(spec world.Traits) temper {
	return temper{
		irritable: spec.Of(world.TraitIrritable), banter: spec.Of(world.TraitBanter), pride: spec.Of(world.TraitPride),
		greed: spec.Of(world.TraitGreed), trusting: spec.Of(world.TraitTrusting), talkative: spec.Of(world.TraitTalkative),
		humor: spec.Of(world.TraitHumor), honor: spec.Of(world.TraitHonor), fear: spec.Of(world.TraitFear),
	}
}

// caravanTraits are the merchant on the road's: talkative, greedy, easy.
var caravanTraits = world.Traits{world.TraitIrritable: 0.3, world.TraitGreed: 0.8, world.TraitTalkative: 0.9, world.TraitHumor: 0.6, world.TraitHonor: 0.4, world.TraitFear: 0.4}

// temperOf is the temper of a character by name: a keeper, a companion,
// a person of a case or the caravan's merchant. Anyone else is neutral.
func (r *Realm) temperOf(name string) temper {
	for _, shop := range r.world.Shops {
		if shop.Keeper == name {
			return temperFrom(shop.Traits)
		}
	}

	for _, mate := range r.world.Companions {
		if mate.Name == name {
			return temperFrom(mate.Traits)
		}
	}

	for _, person := range r.world.People {
		if person.Name == name {
			return temperFrom(person.Traits)
		}
	}

	if name == caravanKeeper {
		return temperFrom(caravanTraits)
	}

	return temperFrom(nil)
}

// Relation is what a character thinks of a player, each from -1 to 1.
type Relation struct {
	Sympathy float64 `json:"sympathy"`
	Respect  float64 `json:"respect"`
	Trust    float64 `json:"trust"`
}

// Event is something a player said or did that a character may take to
// heart.
type Event string

// What a player says.
const (
	EventInsult     Event = "obelga"
	EventThreat     Event = "grozba"
	EventApology    Event = "przeprosiny"
	EventCompliment Event = "komplement"
	EventJoke       Event = "zart"
	EventHaggle     Event = "targowanie"
)

// What a player does in the world.
const (
	// EventFightWon: a companion fought by the player's side and won.
	EventFightWon Event = "wygrana_walka"
	// EventFled: a companion saw the player run from a fight.
	EventFled Event = "ucieczka"
	// EventCleared: the keepers of a settlement saw the traces of the
	// player beating monsters close to it.
	EventCleared Event = "przegnane_potwory"
	// EventQuestDone: the player did a keeper's job.
	EventQuestDone Event = "zlecenie"
	// EventWagePaid and EventWageUnpaid: a legend got their wage at dawn,
	// or did not and left.
	EventWagePaid   Event = "zold"
	EventWageUnpaid Event = "dlug"
	// EventGenerous: the player paid the price asked, without haggling.
	EventGenerous Event = "hojna_zaplata"
	// EventSpared and EventExecuted: the player spared a beaten enemy who
	// begged for mercy, or finished them (run29). EventShielded: the
	// player covered a companion; EventAbandoned: ran, leaving one
	// knocked out.
	EventSpared    Event = "oszczedzenie"
	EventExecuted  Event = "dobicie"
	EventShielded  Event = "oslona"
	EventAbandoned Event = "porzucenie"
)

// Knowledge is how a character knows of a deed.
type Knowledge string

const (
	// KnownSeen: they saw it, or it was done to them.
	KnownSeen Knowledge = "widzial"
	// KnownTraces: they saw what it left (bodies by the road, the player's
	// wounds).
	KnownTraces Knowledge = "slady"
	// KnownGossip is reserved for rumours, which travel with a delay,
	// change on the way and fade; nothing spreads them yet. So is the
	// reputation of a group (a village, a faction) that a newcomer would
	// start from.
	KnownGossip Knowledge = "plotka"
)

// deed is a deed a character knows of and has not yet brought up.
type deed struct {
	event Event
	how   Knowledge
	day   int
	told  bool
}

// relation is a character's relation to a player with the deeds they know.
type relation struct {
	Relation
	deeds []deed
	// events counts what moved the relation, which seeds the noise.
	events int
}

// maxDeeds is how many deeds a character keeps in mind.
const maxDeeds = 4

// stance is how a character takes an event: the mood of their answer.
type stance string

const (
	stanceNone     stance = ""
	stanceAmused   stance = "amused"   // laughs it off, pays back in kind
	stanceOffended stance = "offended" // hurt pride: cold, dearer
	stanceAfraid   stance = "afraid"   // gives way
	stancePleased  stance = "pleased"
	stanceCold     stance = "cold" // not moved, a little put off
)

// response is what an event does to a relation and the mood it leaves.
type response struct {
	delta  Relation
	stance stance
}

// react is how a character with this temper, thinking this of the
// player, takes an event. Every effect is weighed by the traits and the
// relation; no event has a fixed outcome.
func react(t temper, rel Relation, event Event) response {
	var out response

	switch event {
	case EventInsult:
		// A gibe is a game to one who loves banter, the more if they like
		// the player; it hurts the proud and touchy; it frightens the
		// fearful.
		playful := t.banter * (0.5 + t.humor/2) * 0.75 * (1 + rel.Sympathy)
		hurt := (t.pride + t.irritable) / 2
		scared := t.fear * (1 - t.pride/2)

		switch {
		case scared > playful && scared > hurt:
			out = response{Relation{-0.05 * t.fear, 0, -0.1 * t.fear}, stanceAfraid}
		case playful > hurt:
			out = response{Relation{0.15 * playful, 0.05 * t.banter, 0}, stanceAmused}
		default:
			out = response{Relation{-0.1 * hurt, -0.2 * hurt, -0.05 * hurt}, stanceOffended}
		}
	case EventThreat:
		if t.fear > max(t.pride, t.honor) {
			out = response{Relation{-0.05, 0, -0.2 * t.fear}, stanceAfraid}
		} else {
			out = response{Relation{-0.1 * t.irritable, -0.15 * max(t.pride, t.honor), -0.2}, stanceOffended}
		}
	case EventApology:
		// The touchy and proud forgive slowly; the honourable value the
		// gesture.
		forgiving := 1 - (t.irritable+t.pride)/2
		out = response{Relation{0.12 * forgiving, 0.05 * t.honor, 0.05 * forgiving}, stanceNone}
		if forgiving < 0.35 && rel.Sympathy < 0 {
			out.stance = stanceCold
		}
	case EventCompliment:
		// Flattery warms the trusting and makes the suspicious wary.
		if t.trusting < 0.3 {
			out = response{Relation{0.02, 0, -0.05}, stanceCold}
		} else {
			out = response{Relation{0.1 * (0.5 + t.trusting/2), 0, 0.03}, stancePleased}
		}
	case EventJoke:
		if t.humor >= 0.5 {
			out = response{Relation{0.15 * t.humor, 0, 0}, stanceAmused}
		} else {
			out = response{Relation{-0.05 * t.irritable, -0.03, 0}, stanceCold}
		}
	case EventHaggle:
		// The greedy respect a hard bargainer; the proud take it as a slight
		// on their goods.
		out = response{Relation{-0.04 * t.pride, 0.05*t.greed - 0.05*t.pride, 0}, stanceNone}
		if t.pride > 0.7 && t.irritable > 0.5 {
			out.stance = stanceCold
		}
	case EventFightWon:
		out = response{Relation{0.05, 0.15 * (0.5 + t.honor/2), 0.1 * (0.5 + t.fear/2)}, stancePleased}
	case EventFled:
		// The honourable despise a runner; the fearful understand.
		out = response{Relation{0.05*t.fear - 0.05*t.honor, -0.2 * t.honor, -0.05}, stanceNone}
	case EventCleared:
		// Gratitude, the more for the fearful, and a little fear of one
		// who kills that easily.
		out = response{Relation{0.05, 0.1, 0.1 + 0.1*t.fear}, stanceNone}
	case EventQuestDone:
		out = response{Relation{0.15, 0.1 * (0.5 + t.honor/2), 0.2}, stancePleased}
	case EventWagePaid:
		out = response{Relation{0.03 * t.greed, 0, 0.05 + 0.05*t.greed}, stanceNone}
	case EventWageUnpaid:
		out = response{Relation{-0.1 * t.greed, -0.1, -0.3}, stanceOffended}
	case EventGenerous:
		out = response{Relation{0.1 * t.greed, 0.02, 0.03}, stancePleased}
	case EventSpared:
		// The honourable respect mercy; the cruel think it weak.
		out = response{Relation{0.05 * t.honor, 0.2*t.honor - 0.1*(1-t.honor), 0.05}, stanceNone}
	case EventExecuted:
		// Killing one who begged shakes the honourable's trust; the hard
		// respect it.
		out = response{Relation{-0.1 * t.honor, 0.15*(1-t.honor) - 0.1*t.honor, -0.35 * t.honor}, stanceNone}
	case EventShielded:
		out = response{Relation{0.15, 0.15, 0.25}, stancePleased}
	case EventAbandoned:
		out = response{Relation{-0.2, -0.2 - 0.1*t.honor, -0.4}, stanceOffended}
	}

	return out
}

// moved is a relation after a response, every value kept within -1..1.
func moved(rel, delta Relation) Relation {
	clip := func(value float64) float64 { return math.Max(-1, math.Min(1, value)) }

	return Relation{clip(rel.Sympathy + delta.Sympathy), clip(rel.Respect + delta.Respect), clip(rel.Trust + delta.Trust)}
}

// relationOf is what a character thinks of a hero, made when first needed.
func (r *Realm) relationOf(hero *player, name string) *relation {
	if hero.relations == nil {
		hero.relations = map[string]*relation{}
	}

	rel := hero.relations[name]
	if rel == nil {
		rel = &relation{}
		hero.relations[name] = rel
	}

	return rel
}

// witness lets characters who saw a deed of a hero, or its traces, take it
// to heart. Only those who know of a deed react to it (v28).
func (r *Realm) witness(hero *player, event Event, how Knowledge, names ...string) {
	if r.format != FormatV28 || hero == nil {
		return
	}

	for _, name := range names {
		if name == "" {
			continue
		}

		rel := r.relationOf(hero, name)
		rel.Relation = moved(rel.Relation, react(r.temperOf(name), rel.Relation, event).delta)
		rel.events++
		rel.deeds = append(rel.deeds, deed{event: event, how: how, day: r.day})

		if len(rel.deeds) > maxDeeds {
			rel.deeds = rel.deeds[len(rel.deeds)-maxDeeds:]
		}
	}
}

// partyNames are the companions who follow a hero: they see what the hero
// does.
func partyNames(hero *player) []string {
	names := make([]string, 0, len(hero.party))
	for _, member := range hero.party {
		names = append(names, member.spec().Name)
	}

	return names
}

// nearSettlement is how close to a settlement a fight leaves traces its
// keepers see.
const nearSettlement = 3

// townKeepers are the keepers who would see what happened at a point: those
// of the settlements within nearSettlement steps.
func (r *Realm) townKeepers(at world.Point) []string {
	for _, town := range r.world.Towns {
		if abs(town.X-at.X)+abs(town.Y-at.Y) <= nearSettlement {
			names := make([]string, 0, len(r.world.Shops))
			for _, shop := range r.world.Shops {
				names = append(names, shop.Keeper)
			}

			return names
		}
	}

	return nil
}

// talkEvent is what a player's words are to the one they talk to: an
// insult, a threat, an apology, a compliment, a joke or a haggle, or
// nothing that touches them.
func talkEvent(folded string, intent Intent, threat, insult bool, asked int) Event {
	words := strings.Fields(folded)

	switch {
	case threat:
		return EventThreat
	case insult:
		return EventInsult
	case hasPhrase(folded, sorryWords):
		return EventApology
	case praised(words) || hasPhrase(folded, complimentWords):
		return EventCompliment
	case hasPhrase(folded, jestWords):
		return EventJoke
	case intent.Action == ActionOffer && intent.Amount > 0 && asked > 0 && intent.Amount < asked:
		return EventHaggle
	}

	return ""
}

// complimentWords and jestWords are folded phrases of praise and of a joke.
var (
	complimentWords = []string{"swietna robota", "dobra robota", "piekny towar", "swietny towar", "masz klase", "jestes najlepszy", "jestes najlepsza", "szacunek", "podziwiam", "znasz sie na rzeczy", "mistrz", "mistrzyni"}
	jestWords       = []string{"haha", "hehe", "xd", "zart", "dowcip", "kawal", "wchodzi baba", "przychodzi baba", "smieszne", "lol"}
)

// noise is the small, seeded chance in a decision: the same player, keeper,
// day and count of events always give the same, from -1 to 1.
func noise(hero, keeper string, day, events int) float64 {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(hero + "|" + keeper + "|" + strconv.Itoa(day) + "|" + strconv.Itoa(events)))

	return float64(hash.Sum32()%2001)/1000 - 1
}

// Utility: how the relation and this turn's mood move a keeper's prices,
// and whether they deal at all.
const (
	maxLeanDown = -15
	maxLeanUp   = 25
	noiseLean   = 0.02
)

// priceLean is how much dearer, in percent, a keeper prices for a player
// (negative is cheaper): the greedy ask more, a liked, respected, trusted
// player pays less, a gibe that hurt costs, one that amused or a keeper
// afraid of the player gives way.
func priceLean(t temper, rel Relation, mood stance, chance float64) int {
	u := 0.1*t.greed - 0.05 - 0.12*rel.Sympathy - 0.06*rel.Respect - 0.04*rel.Trust

	switch mood {
	case stanceOffended:
		u += 0.05 + 0.1*t.pride
	case stanceAmused:
		u -= 0.05
	case stanceAfraid:
		u -= 0.1 * t.fear
	}

	u += noiseLean * chance

	return int(math.Max(maxLeanDown, math.Min(maxLeanUp, math.Round(u*100))))
}

// refuses reports a keeper who will not deal with a player at all: neither
// sell, buy nor join. Disliked, distrusted and just insulted, the proud
// turn the player away; the greedy hold out longest.
func refuses(t temper, rel Relation, mood stance) bool {
	u := 0.5 + 0.4*rel.Sympathy + 0.3*rel.Trust + 0.2*rel.Respect + 0.3*t.greed
	// One who has lost all respect for the player is past a deal, the more
	// so the prouder.
	u -= 0.2 * t.pride * max(-rel.Respect, 0)

	if mood == stanceOffended {
		u -= 0.4 * t.pride
	}

	if mood == stanceAfraid {
		u += 0.2
	}

	return u < 0
}

// personalTurn is how the keeper of a talk takes one line of the player.
type personalTurn struct {
	event   Event
	stance  stance
	refused bool
	feeling string
}

// personal lets the keeper of a hero's talk take the hero's words to
// heart: the relation moves by the event they are, the keeper's prices
// lean by the utility of traits and relation, and the brief gets what the
// keeper feels and knows.
//
// A word the keeper's card says stings them (stung) never amuses them:
// "szarlatan" to Pąk, whom it offends, made him "rozbawiona" by his
// temper alone (run39 review, 59).
func (r *Realm) personal(hero *player, session *Session, intent Intent, folded string, threat, insult, stung bool) personalTurn {
	name := r.keeperName(hero.shop)
	t := r.temperOf(name)
	rel := r.relationOf(hero, name)

	asked := 0
	for _, ware := range session.Wares() {
		if ware.ID == intent.ItemID || intent.ItemID == "" && ware.ID == session.Focus() {
			asked = ware.Price
		}
	}

	turn := personalTurn{event: talkEvent(folded, intent, threat, insult, asked)}
	if turn.event != "" {
		taken := react(t, rel.Relation, turn.event)
		rel.Relation = moved(rel.Relation, taken.delta)
		rel.events++
		turn.stance = taken.stance

		if stung && turn.stance == stanceAmused {
			turn.stance = stanceOffended
		}
	}

	turn.refused = refuses(t, rel.Relation, turn.stance)
	session.Lean(priceLean(t, rel.Relation, turn.stance, noise(hero.name, name, r.day, rel.events)))
	turn.feeling = feeling(rel, turn.event, turn.stance, t, turn.refused, speech.Feminine(name))

	return turn
}

// KnownDeed is a deed of the player a character knows of, and how.
type KnownDeed struct {
	Event Event     `json:"event"`
	How   Knowledge `json:"how"`
}

// Reaction is how a character takes a turn, as the rules decide it.
type Reaction struct {
	Mood    Mood   `json:"mood"`
	Feeling string `json:"feeling"`
	Refused bool   `json:"refused"`
	// Lean is how much dearer, in percent, the character prices now.
	Lean   int    `json:"lean"`
	Stance string `json:"stance"`
}

// React is the rules' reaction of a character with these traits, thinking
// this of the player and knowing these deeds, to an event of the player's
// words (or none): what a realm does on a turn of talk, for tools that set
// up a situation without playing it (tools/conv28). The deeds move the
// relation as witnessing them did; had is the mood before the turn.
func React(traits world.Traits, rel Relation, event Event, deeds []KnownDeed, feminine bool, had Mood) Reaction {
	t := temperFrom(traits)
	known := &relation{Relation: rel}

	for _, d := range deeds {
		known.Relation = moved(known.Relation, react(t, known.Relation, d.Event).delta)
		known.deeds = append(known.deeds, deed{event: d.Event, how: d.How})
	}

	var mood stance
	if event != "" {
		taken := react(t, known.Relation, event)
		known.Relation = moved(known.Relation, taken.delta)
		mood = taken.stance
	}

	refused := refuses(t, known.Relation, mood)

	return Reaction{
		Mood:    moodOf(mood, had),
		Feeling: feeling(known, event, mood, t, refused, feminine),
		Refused: refused,
		Lean:    priceLean(t, known.Relation, mood, 0),
		Stance:  string(mood),
	}
}

// moodOf is the rules' mood for a stance, or the mood they had.
func moodOf(mood stance, had Mood) Mood {
	switch mood {
	case stanceAmused:
		return MoodAmused
	case stanceOffended:
		return MoodOffended
	case stanceAfraid:
		return MoodAfraid
	case stancePleased:
		if had == MoodCalm || had == MoodPleased {
			return MoodPleased
		}
	case stanceCold:
		if had == MoodCalm || had == MoodPleased {
			return MoodImpatient
		}
	}

	return had
}

// stanceLines say, for the brief, how the character takes this turn.
var stanceLines = map[Event]map[stance]string{
	EventInsult: {
		stanceAmused:   "Lubisz, gdy ktoś ci odpyskuje — odpłać się tym samym, ze śmiechem.",
		stanceOffended: "Ta obelga uraziła twoją dumę — odpowiedz chłodno i nie ustępuj.",
		stanceAfraid:   "Boisz się go — nie zadzieraj i raczej ustąp, ale niczego, czego gra nie rozstrzygnęła, nie obiecuj.",
	},
	// "Ustąp" alone had a threatened mercenary join with no deal (run39
	// review, 34): the game settles a sale or a hire, not the brief.
	EventThreat: {
		stanceOffended: "Groźba cię nie rusza, tylko złości — odpowiedz twardo.",
		stanceAfraid:   "Groźba cię przestraszyła — ustąp w słowach, ale niczego, czego gra nie rozstrzygnęła, nie obiecuj: ani zgody na najem, ani towaru.",
	},
	EventApology: {
		stanceNone: "Przyjmujesz przeprosiny.",
		stanceCold: "Przeprosiny nie wystarczą — jeszcze się gniewasz.",
	},
	EventCompliment: {
		stancePleased: "Komplement ci schlebia.",
		stanceCold:    "Komplementy budzą twoją nieufność.",
	},
	EventJoke: {
		stanceAmused: "Żart cię bawi — możesz odpowiedzieć żartem.",
		stanceCold:   "Nie bawią cię takie żarty.",
	},
	EventHaggle: {
		// Said at the first offer too: "natarczywe" made the model scold a
		// haggling that never happened ("znowu?", run39 review, 23).
		stanceCold: "Zbijanie ceny twojego towaru cię drażni.",
	},
}

// deedLine says, for the brief, what the character knows of a deed and how
// they feel about it, in their grammatical gender.
func deedLine(event Event, how Knowledge, t temper, feminine bool) string {
	saw, grateful := gendered(feminine, "Widziałeś", "Widziałaś"), gendered(feminine, "wdzięczny", "wdzięczna")
	// seen words a deed as seen, or as known by the traces it left.
	seen := func(deed, traces string) string {
		if how == KnownTraces {
			return saw + " ślady: " + traces
		}

		return saw + ", jak " + deed
	}

	switch event {
	case EventFightWon:
		return seen("gracz walczył u twego boku", "gracz stoczył walkę") + " — szanujesz go."
	case EventFled:
		if t.honor >= 0.6 {
			return seen("gracz uciekł z walki", "gracz uciekł z walki") + " — masz go za tchórza."
		}

		return seen("gracz uciekł z walki", "gracz uciekł z walki") + " — rozumiesz go, życie jest jedno."
	case EventCleared:
		line := seen("gracz przegonił potwory spod osady", "gracz przegonił potwory spod osady") + " — jesteś mu " + grateful
		if t.fear >= 0.6 {
			line += ", ale trochę się go boisz"
		}

		return line + "."
	// Deeds from before this talk are told as such: "Gracz nie zapłacił ci
	// żołdu" to a mercenary not yet hired had the model claim arrears, and
	// a plain "zapłacił bez targowania" a purchase in this very talk (run39
	// review, 13, 33, 50).
	case EventQuestDone:
		return "Gracz wykonał już kiedyś twoje zlecenie — jesteś mu " + grateful + "."
	case EventWageUnpaid:
		return "Gracz nie zapłacił ci kiedyś żołdu, więc " + gendered(feminine, "odszedłeś", "odeszłaś") + " z jego drużyny — nie ufasz mu."
	case EventGenerous:
		if t.greed >= 0.6 {
			return "Gracz kupił już kiedyś u ciebie bez targowania — lubisz takich klientów."
		}
	case EventSpared:
		if t.honor >= 0.6 {
			return seen("gracz oszczędził pokonanego, który prosił o litość", "gracz puścił wolno pokonanego") + " — szanujesz go za to."
		}

		return seen("gracz oszczędził pokonanego, który prosił o litość", "gracz puścił wolno pokonanego") + " — masz to za słabość."
	case EventExecuted:
		if t.honor >= 0.6 {
			return seen("gracz dobił bezbronnego, który prosił o litość", "gracz dobił bezbronnego") + " — nie ufasz mu."
		}

		return seen("gracz dobił pokonanego", "gracz dobił pokonanego") + " — twardy, to się ceni."
	case EventShielded:
		return seen("gracz osłonił cię w walce własnym ciałem", "gracz osłaniał towarzyszy") + " — jesteś mu " + grateful + "."
	case EventAbandoned:
		return seen("gracz uciekł i zostawił cię "+gendered(feminine, "nieprzytomnego", "nieprzytomną"), "gracz porzucił towarzysza w walce") + " — nie wybaczysz mu tego łatwo."
	}

	return ""
}

// feeling is what the brief tells of what a character feels and knows: how
// they take this turn, and one deed they know of and have not yet brought
// up, or what they think of the player when it is strong. Two sentences
// at most; the deed is marked told.
func feeling(rel *relation, event Event, mood stance, t temper, refused, feminine bool) string {
	var parts []string

	if refused {
		parts = append(parts, "Nie chcesz z nim handlować ani mieć z nim nic wspólnego — odmów.")
	} else if line := stanceLines[event][mood]; line != "" {
		parts = append(parts, line)
	}

	for index := len(rel.deeds) - 1; index >= 0 && len(parts) < 2; index-- {
		if told := &rel.deeds[index]; !told.told {
			if line := deedLine(told.event, told.how, t, feminine); line != "" {
				parts = append(parts, line)
				told.told = true

				break
			}
		}
	}

	if len(parts) == 0 {
		switch {
		case rel.Sympathy >= 0.4:
			parts = append(parts, "Lubisz gracza.")
		case rel.Sympathy <= -0.4:
			parts = append(parts, "Nie lubisz gracza.")
		case rel.Trust <= -0.4:
			parts = append(parts, "Nie ufasz graczowi.")
		}
	}

	return strings.Join(parts, " ")
}
