package game

import (
	"fmt"
	"hash/fnv"
	"strings"

	"github.com/sebastianrozmus/neuro-processor/internal/speech"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// Companions for hire sit in the inn and can be talked to like keepers:
// the talk is a haggle over one ware, their service, and ends with them
// joining the party. A companion already in the party talks for free.

const (
	// hireFloorPercent is how far under the asking price a companion can
	// be talked; wageFloorPercent the same for a legend's daily wage.
	hireFloorPercent = 70
	wageFloorPercent = 80

	hirePrefix = "najem:"
	wagePrefix = "zold:"
)

// mateTalk is the index a talk with a companion is kept under, past the
// shops and the caravan.
func (r *Realm) mateTalk(kind int) int {
	return len(r.world.Shops) + 1 + kind
}

// mateOf tells which companion a talk index means, if any.
func (r *Realm) mateOf(index int) (int, bool) {
	kind := index - len(r.world.Shops) - 1
	if index < 0 || kind < 0 || kind >= len(r.world.Companions) {
		return 0, false
	}

	return kind, true
}

// mateSpec is a companion as the keeper of a talk: at the inn, with their
// own character.
func (r *Realm) mateSpec(kind int) world.ShopSpec {
	spec := r.world.Companions[kind]
	// Every mercenary opening with the same line taught the model one
	// mercenary; each picks one of a few by their trade.
	lines := mateGreetings[spec.Role]
	if spec.Legend || len(lines) == 0 {
		lines = legendGreetings
	}

	hash := fnv.New32a()
	_, _ = hash.Write([]byte(spec.Name))
	greeting := lines[hash.Sum32()%uint32(len(lines))]
	if r.hired[kind] != "" {
		greeting = "Słucham. Co robimy dalej?"
	}

	return world.ShopSpec{
		Name:      "Karczma",
		Keeper:    spec.Name,
		Persona:   fmt.Sprintf("%s, %s. %s O swojej służbie i jej cenie mówisz wprost, o walce ze znawstwem, a poza tym tak, jak każe twój charakter.", spec.Name, roleName(spec.Role), spec.Description),
		Greeting:  greeting,
		Sentences: spec.Sentences,
	}
}

// mateGround is the places a companion has been to: the first dangerous
// ones on the map, as many as a keeper has leads.
func (r *Realm) mateGround() []int {
	var ground []int

	for index, place := range r.places {
		if place.Danger == 0 || len(ground) >= referrals {
			continue
		}

		if _, ok := r.placeTile(index); ok {
			ground = append(ground, index)
		}
	}

	return ground
}

// mateKnows reports whether a companion knows a fact from their own road:
// a place they have been to or a creature they have fought, which they
// talk about themselves instead of sending the hero to a shop.
func (r *Realm) mateKnows(mate world.CompanionSpec, fact *Fact) bool {
	for _, index := range r.mateGround() {
		if r.places[index].Name == fact.Subject {
			return true
		}
	}

	// A creature above their own tier they know by hearsay only: the
	// seventeen-year-old smuggler has not fought the deep eel.
	for _, monster := range r.world.Monsters {
		if monster.Name == fact.Subject {
			return monster.Tier <= mate.Tier
		}
	}

	return false
}

// gendered picks the form of a word for a woman or for a man.
func gendered(she bool, his, hers string) string {
	if she {
		return hers
	}

	return his
}

// ForHero picks the hero's forms in a text of the world: "{byłeś|byłaś}"
// is the first for a man and the second for a woman, as the hero's name
// tells. Written worlds address the player in these, so that Halina does not
// hire "pana" when the detective is Mira.
func ForHero(text string, she bool) string {
	for {
		open := strings.Index(text, "{")
		if open < 0 {
			return text
		}

		length := strings.Index(text[open:], "}")
		if length < 0 {
			return text
		}

		his, hers, found := strings.Cut(text[open+1:open+length], "|")
		if !found {
			return text
		}

		text = text[:open] + gendered(she, his, hers) + text[open+length+1:]
	}
}

// mateGreetings open a talk with a companion for hire, by their trade;
// legendGreetings with a legend, who works for a daily wage.
var (
	mateGreetings = map[world.Role][]string{
		world.RoleFighter: {
			"Siadaj. Jeśli szukasz kogoś do roboty, to dobrze trafić; o cenie pogadamy.",
			"Mów, z czym przychodzisz. Jeśli z robotą, przy której trzeba przyłożyć, to słucham.",
			"Siadaj, ławka wolna. Szukasz kogoś, kto stanie w pierwszym szeregu?",
			"No i co się tak przyglądasz? Bić się umiem, a za darmo nie chodzę.",
			"Jak trzeba kogoś, kto przyjmie pierwszy cios, to dobrze trafić. Mów.",
			"Siadaj, tylko szybko. Robota, cena, droga: od czego zaczniemy?",
		},
		world.RoleHealer: {
			"Siadaj, tylko nie krwaw mi na stół. Szukasz kogoś, kto będzie łatał rany?",
			"Witaj. Jeśli drużynie brakuje kogoś od opatrunków, to porozmawiajmy.",
			"Siadaj. Rany, gorączki, złamania: od tego jestem, o cenie pogadamy.",
			"Pokaż ręce. Nie krwawisz? To mów, po co przychodzisz.",
			"Szukasz kogoś, kto cię pozszywa po każdej bitce? Dobrze trafić.",
			"Siadaj spokojnie. Kto idzie w złe miejsca, potrzebuje kogoś od leczenia.",
		},
		world.RoleMage: {
			"Siadaj. Jeśli potrzebujesz czarów w drużynie, to jesteś pod dobrym stołem.",
			"Mów śmiało, czego chcesz. Moja wiedza kosztuje, ale jest warta swojej ceny.",
			"Siadaj. Szukasz kogoś, kto zna się na mocach? O cenie pogadamy.",
			"Ach, ktoś zainteresowany. Mów, tylko bez przesądów o mojej sztuce.",
			"Nie gap się tak. Jeśli potrzebujesz kogoś od mocy, to słucham.",
			"Siadaj. Wiedza nie leży na drodze, ale może iść z tobą, jeśli się dogadamy.",
		},
	}
	legendGreetings = []string{
		"Siadaj. Ze mną nie chodzi się za darmo: żołd co dzień o świcie.",
		"Mów krótko, z czym przychodzisz. Za moją służbę płaci się co dzień, bez wyjątków.",
		"Siadaj. Wiesz, kim jestem, i wiesz, że żołd płaci się co rano.",
	}
)

// WageName and HireName are the wares a companion for hire talks over: a
// legend's daily wage, or the price of joining.
const (
	WageName = "Żołd dzienny"
	HireName = "Umowa najmu"
)

// hireWare is a companion's service as a thing to haggle over: the price
// of joining, or for a legend the daily wage.
func hireWare(kind int, spec world.CompanionSpec) Item {
	if spec.Legend {
		// "Nie targuje się" in the card holds the wage: told to counter 61,
		// the model broke the card.
		floor := max(1, spec.Wage()*wageFloorPercent/100)
		if strings.Contains(Fold(spec.Description), "nie targuje") {
			floor = spec.Wage()
		}

		return Item{
			ID: fmt.Sprintf("%s%d", wagePrefix, kind), Name: WageName,
			Description: fmt.Sprintf("%s idzie z tobą za dzienny żołd, płatny o świcie.", spec.Name),
			Aliases:     []string{"zold", "dzien", "umow", "najem", "sluzb"},
			ListPrice:   spec.Wage(), MinPrice: floor,
		}
	}

	return Item{
		ID: fmt.Sprintf("%s%d", hirePrefix, kind), Name: HireName,
		Description: fmt.Sprintf("%s dołącza do drużyny jako %s.", spec.Name, roleName(spec.Role)),
		Aliases:     []string{"umow", "najem", "sluzb", "wynaj"},
		ListPrice:   spec.Stats().Price, MinPrice: max(1, spec.Stats().Price*hireFloorPercent/100),
	}
}

// hireOf tells which companion a ware is the service of, if any.
func hireOf(id string) (int, bool) {
	var kind int

	for _, prefix := range []string{hirePrefix, wagePrefix} {
		if _, err := fmt.Sscanf(strings.TrimPrefix(id, prefix), "%d", &kind); err == nil && strings.HasPrefix(id, prefix) {
			return kind, true
		}
	}

	return 0, false
}

// mateMerchant is a companion as a talking partner, with their service on
// the table while they are free and the party has room.
func (r *Realm) mateMerchant(leader *player, kind int) Merchant {
	spec := r.mateSpec(kind)
	merchant := Merchant{Name: spec.Keeper, Persona: spec.Persona, Greeting: spec.Greeting, Patience: merchantPatience, Currency: r.world.Currency}

	if r.recruitable(leader, kind) {
		merchant.Items = []Item{hireWare(kind, r.world.Companions[kind])}
	}

	return merchant
}

// recruitable reports whether a hero could take a companion on right now.
func (r *Realm) recruitable(leader *player, kind int) bool {
	return r.hired[kind] == "" && len(leader.party) < MaxParty
}

// findMate finds the companion a hero names among those waiting in the inn
// here and those already following them.
func (r *Realm) findMate(leader *player, what string) (int, bool) {
	if kind, ok := r.findMateBy(leader, what, MatchesWhole); ok {
		return kind, true
	}

	return r.findMateBy(leader, what, Matches)
}

// findMateBy is findMate with a way to match a name: by whole words
// first, so that a name said whole wins over one that begins like it.
func (r *Realm) findMateBy(leader *player, what string, match func(name, query string) bool) (int, bool) {
	if what == "" {
		return 0, false
	}

	if town := r.townOf(leader); town >= 0 {
		for _, kind := range r.forHire(town) {
			if match(r.world.Companions[kind].Name, what) {
				return kind, true
			}
		}
	}

	for _, member := range leader.party {
		if match(member.spec().Name, what) {
			return member.kind, true
		}
	}

	return 0, false
}

// talkToMate sits a hero down with a companion: a haggle over their
// service when they are for hire, a plain talk when they already follow.
// It returns the talk's index, or -1 when the companion will not talk.
func (r *Realm) talkToMate(leader *player, kind int) int {
	spec := r.world.Companions[kind]
	town := r.townOf(leader)

	if r.hired[kind] == "" {
		switch standing := r.standingOf(leader, town); {
		case standing < 0:
			r.tell(leader, fmt.Sprintf("%s: «Z kimś, kogo tu mają za %s? Nie.» Popraw sławę w osadzie.", spec.Name, standingLabel(standing)))

			return -1
		case spec.Legend && standing < legendNeeds:
			r.tell(leader, fmt.Sprintf("%s: «Legendy nie chodzą z byle kim. Zrób coś dla tej osady, to pogadamy.»", spec.Name))

			return -1
		}
	}

	if leader.talks == nil {
		leader.talks = map[int]*talk{}
	}

	index := r.mateTalk(kind)
	ware := hireWare(kind, spec)
	current := leader.talks[index]

	if current == nil {
		r.talks++
		merchant := r.mateMerchant(leader, kind)
		current = &talk{session: NewSession(merchant, leader.gold), serial: r.talks}
		current.session.Favor(Modifier(leader.abilities[Charisma]))
		current.session.Remember(false, ForHero(merchant.Greeting, speech.Feminine(leader.name)))
		leader.talks[index] = current
	} else {
		// The service goes back on the table, or comes off it, as the
		// party has changed since the last talk.
		switch onSale := current.session.resolve(ware.ID) != nil; {
		case r.recruitable(leader, kind) && !onSale:
			current.session.Stock(ware)
		case !r.recruitable(leader, kind) && onSale:
			current.session.Unstock(ware.ID)
		}
	}

	// With one thing to talk about, a bare sum is an offer for it.
	if current.session.resolve(ware.ID) != nil && current.session.focus == "" {
		current.session.focus = ware.ID
	}

	leader.shop, leader.inn = index, false

	switch {
	case r.hired[kind] != "":
		r.tell(leader, fmt.Sprintf("Rozmawiasz z: %s, twój towarzysz. %s", spec.Name, spec.Description))
	case len(leader.party) >= MaxParty:
		r.tell(leader, fmt.Sprintf("Przysiadasz się do: %s. %s Drużyna jest pełna: pogadać możesz, ale najpierw kogoś odpraw.", spec.Name, spec.Description))
	case spec.Legend:
		r.tell(leader, fmt.Sprintf("Przysiadasz się do: %s. %s Żołd: %d %s dziennie; targuj się albo powiedz «zgoda».", spec.Name, spec.Description, ware.ListPrice, r.world.Currency))
	default:
		r.tell(leader, fmt.Sprintf("Przysiadasz się do: %s. %s Cena: %d %s; targuj się albo powiedz «zgoda».", spec.Name, spec.Description, ware.ListPrice, r.world.Currency))
	}

	return index
}

// recruit takes a companion into a hero's party, for the given daily wage
// (zero for all but legends), and says so.
func (r *Realm) recruit(leader *player, kind, wage int) {
	spec := r.world.Companions[kind]
	member := r.newCompanion(kind, leader)
	member.wage = wage

	leader.party = append(leader.party, member)
	r.hired[kind] = leader.name
	r.tell(leader, fmt.Sprintf("%s dołącza do drużyny. %s Rzeczy dasz poleceniem «daj X %s», kartę zobaczysz pod F%d.",
		spec.Name, spec.Description, spec.Name, len(leader.party)+1))

	if wage > 0 {
		r.tell(leader, fmt.Sprintf("Umowa: %d %s za każdy dzień, płatne o świcie. Gdy zabraknie, %s odchodzi.", wage, r.world.Currency, spec.Name))
	}

	r.tellOthers(leader, fmt.Sprintf("%s najmuje towarzysza: %s.", leader.name, spec.Name))
}

// settle carries out a deal struck in a talk with a companion: the sum
// agreed buys their service, or for a legend sets their wage and costs
// nothing up front. It reports whether the ware was a companion's service.
func (r *Realm) settle(customer *player, session *Session, decision Decision) bool {
	kind, ok := hireOf(decision.Item.ID)
	if !ok {
		return false
	}

	spec := r.world.Companions[kind]
	customer.gold = session.Gold

	switch {
	case !r.recruitable(customer, kind):
		customer.gold += decision.Price
		r.tell(customer, fmt.Sprintf("%s: «Nie masz dla mnie miejsca.» Pieniądze wracają do sakwy.", spec.Name))
	case spec.Legend:
		customer.gold += decision.Price
		r.recruit(customer, kind, decision.Price)
	default:
		r.recruit(customer, kind, 0)
	}

	return true
}

// wageWords ask a companion in the party about their pay, besides "ile"
// with a word of paying: "jaki masz żołd?", "ile ci jestem winien?".
var wageWords = []string{
	"zold", "zoldu", "zoldzie", "zaplata", "zaplate", "zaplaty", "wyplata", "wyplate", "wyplaty", "stawka", "stawke", "stawki",
	"twoja cena", "ile kosztujesz", "ile ci jestem winien", "ile ci winien", "ile ci jestem winna", "ile ci winna", "ile ci wisze", "ile ci sie nalezy", "za ile",
}

// giveWords offer money along with a question of pay: "dam ci podwyżkę,
// ile chcesz?" offers, "ile ci płacę?" only asks.
var giveWords = []string{"dam", "daje", "dalbym", "dalabym", "dorzuce", "doplace", "zaplace", "oferuje", "proponuje", "moge dac", "niech bedzie", "masz tu", "bierz", "trzymaj", "wez", "lap"}

// wageAsked reports a folded question about a companion's pay, with no
// sum and no offer in it: "ile chcesz za dzień?", "ile ci płacę?". "ile
// mamy bandaży?" and "ile masz lat?" ask something else.
func wageAsked(folded string) bool {
	if strings.ContainsAny(folded, "0123456789") || hasPhrase(folded, giveWords) {
		return false
	}

	padded := " " + folded + " "
	for _, phrase := range notTradeWords {
		if strings.Contains(padded, " "+phrase) {
			return false
		}
	}

	return priceAsked(strings.Fields(folded)) || hasPhrase(folded, wageWords)
}

// feeWords ask what a mercenary's service costs, besides wageWords and
// "ile" with a word of paying: "co chcesz za wyprawę?", "jaka cena?".
var feeWords = []string{"co chcesz za", "czego chcesz za", "co bierzesz za", "co bierzecie za", "jaka cena", "jaka jest cena", "jaka twoja cena", "ile chcesz", "ile kosztuje", "ile kosztujesz", "ile bierzesz", "ile bierzecie", "ile liczysz", "ile liczycie", "ile sobie liczysz", "ile sobie liczycie", "ile sobie zyczysz"}

// feeAsked reports a player line that asks the price of the speaker's
// service, with no sum and no offer in it: "jaka stawka?", "Ileż to
// bierzecie za dzień służby?", "za ile poszłabyś ze mną?". It is what
// lets a mercenary in small talk name his fee, which his brief allows
// only when asked.
func feeAsked(text string) bool {
	words := strings.Fields(Fold(text))
	for index, word := range words {
		if word == "ilez" {
			words[index] = "ile"
		}
	}

	folded := strings.Join(words, " ")
	if wageAsked(folded) {
		return true
	}

	return hasPhrase(folded, feeWords) && !strings.ContainsAny(folded, "0123456789") && !hasPhrase(folded, giveWords)
}

// wageHint answers a companion in the party asked about their pay: the
// deal stands, paid once at the hire, or for a legend at every dawn. No
// sum, no haggling, and no shrug: the pay is settled, not nothing to them.
func (r *Realm) wageHint(customer *player) string {
	kind, _ := r.mateOf(customer.shop)
	spec := r.world.Companions[kind]
	paid := "zapłatę " + gendered(mateFeminine(spec), "wziąłeś", "wzięłaś") + " raz, przy dołączeniu, i nic więcej ci się nie należy"

	for _, member := range customer.party {
		if member.kind == kind && member.wage > 0 {
			paid = "swój żołd dostajesz co świt, póki bohater płaci"
		}
	}

	return "Gracz pyta o twoją zapłatę, ale już jesteś w drużynie i umowa dawno stoi: " + paid + ". Nie podajesz kwot i się nie targujesz: powiedz krótko po swojemu, że sprawa jest załatwiona."
}

// mateRole opens the narrator's instructions for a companion instead of a
// shopkeeper.
func (r *Realm) mateRole(kind int) string {
	if r.hired[kind] != "" {
		return RoleCompanion
	}

	return RoleMercenary
}

// mateLore words what a companion knows and wants, for the model.
func (r *Realm) mateLore(leader *player, kind int, wares []Ware) string {
	built := r.world
	spec := built.Companions[kind]
	here := leader.pos

	var lore strings.Builder

	fmt.Fprintf(&lore, "Nie prowadzisz sklepu. Jesteś: %s, %s. %s\n", spec.Name, roleName(spec.Role), spec.Description)

	switch {
	case len(wares) > 0 && r.slotted():
		fee := "płatne raz, przy dołączeniu"
		if spec.Legend {
			fee = "za każdy dzień, płatne o świcie; nic z góry"
		}

		fmt.Fprintf(&lore, "Twoja służba kosztuje: %s, %s. Poniżej tej kwoty nie zejdziesz bez powodu.\n", r.wareWithPrice(wares[0]), fee)
	case len(wares) > 0 && spec.Legend:
		fmt.Fprintf(&lore, "Twoja służba kosztuje: «%s» %d %s za każdy dzień, płatne o świcie; nic z góry. Poniżej tej kwoty nie zejdziesz bez powodu.\n", wares[0].Name, wares[0].Price, built.Currency)
	case len(wares) > 0:
		fmt.Fprintf(&lore, "Twoja służba kosztuje: «%s» %d %s, płatne raz, przy dołączeniu. Poniżej tej kwoty nie zejdziesz bez powodu.\n", wares[0].Name, wares[0].Price, built.Currency)
	case r.hired[kind] == leader.name:
		lore.WriteString("Jesteś już w drużynie bohatera: nie targujesz się, tylko radzisz, narzekasz albo opowiadasz.\n")

		// Asked "who else is with us?", a companion named strangers.
		var others []string
		for _, member := range leader.party {
			if member.kind != kind {
				others = append(others, member.spec().Name+", "+roleName(member.spec().Role))
			}
		}

		if len(others) > 0 {
			fmt.Fprintf(&lore, "W drużynie idą z tobą też: %s. Nikogo więcej nie ma.\n", strings.Join(others, "; "))
		} else {
			lore.WriteString("Poza bohaterem nikogo więcej w drużynie nie ma.\n")
		}
	default:
		lore.WriteString("Bohater ma pełną drużynę: nie możesz dołączyć, póki kogoś nie odprawi. Możecie pogadać.\n")
	}

	fmt.Fprintf(&lore, "Twoje rzemiosło: %s.\n", craft(spec))
	fmt.Fprintf(&lore, "Świat: %s. %s\n", built.Name, built.Intro)
	fmt.Fprintf(&lore, "Siedzisz w karczmie osady: %s. %s\n", built.PlaceAt(here).Name, built.PlaceAt(here).Description)
	fmt.Fprintln(&lore, strings.TrimSpace(fmt.Sprintf("Dzień %d. %s", r.day, r.sky())))

	she := mateFeminine(spec)

	// What they made up about themselves before is canon now: a brother
	// named once stays the same brother after a save.
	if told := r.bioTexts(spec.Name); len(told) > 0 {
		fmt.Fprintf(&lore, "Co już o sobie %s (to prawda, trzymaj się tego): %s\n", gendered(she, "mówiłeś", "mówiłaś"), strings.Join(told, " "))
	}

	var dangers []string

	for _, index := range r.mateGround() {
		point, _ := r.placeTile(index)
		place := r.places[index]
		dangers = append(dangers, fmt.Sprintf("%s (%s, zagrożenie %d)", place.Name, bearing(here, point), place.Danger))
	}

	if len(dangers) > 0 {
		fmt.Fprintf(&lore, "Strony, w których %s: %s. Najgroźniejsze (zagrożenie %d) omijasz, póki nie nabierzesz sił.\n", gendered(she, "bywałeś", "bywałaś"), join(dangers), world.MaxTier)
	}

	// The card says what the hints say: a creature above their tier they
	// know from tales only, or the model is told both.
	var monsters, tales []string
	for _, monster := range built.Monsters {
		if monster.Tier <= spec.Tier {
			monsters = append(monsters, monster.Name)
		} else {
			tales = append(tales, monster.Name)
		}
	}

	if len(monsters) > 0 {
		fmt.Fprintf(&lore, "Potwory, z którymi %s do czynienia: %s.\n", gendered(she, "miałeś", "miałaś"), join(monsters))
	}

	if len(tales) > 0 {
		fmt.Fprintf(&lore, "Znasz tylko z opowieści, sam%s nie %s: %s.\n", gendered(she, "", "a"), gendered(she, "walczyłeś", "walczyłaś"), join(tales))
	}

	fmt.Fprintf(&lore, "Największe zagrożenie: %s. %s Jego siedziba: %s.\n", built.Boss.Name, built.Boss.Description, bearing(here, built.Lair))

	if member := r.mateByKind(leader, kind); member != nil {
		fmt.Fprintf(&lore, "Masz poziom %d, zdrowie %d/%d. ", member.level, member.hp, member.maxHealth())
	}

	fmt.Fprintf(&lore, "Twój rozmówca: %s, poziom %d, %s. Broń: %s. Pancerz: %s.",
		leader.name, leader.level, condition(leader), orNothing(leader.weapon), orNothing(leader.armor))

	if town := r.townOf(leader); town >= 0 {
		score := r.standingOf(leader, town)
		fmt.Fprintf(&lore, " %s", opinion(leader, score))
	}

	return lore.String()
}

// craft words what a companion of a role does in a fight.
func craft(spec world.CompanionSpec) string {
	switch {
	case spec.Legend:
		return "legenda; walczysz, leczysz drużynę i rażesz wszystkich wrogów naraz"
	case spec.Role == world.RoleHealer:
		return "opatrujesz rannych w drużynie w środku walki"
	case spec.Role == world.RoleMage:
		return "rażesz podmuchem wszystkich wrogów naraz"
	}

	return "walczysz wręcz w pierwszym szeregu"
}

// placeTile finds a tile of a place, to tell where it lies from here.
func (r *Realm) placeTile(place int) (world.Point, bool) {
	for y := range world.Height {
		for x := range world.Width {
			if point := (world.Point{X: x, Y: y}); r.world.At(point).Place == place {
				return point, true
			}
		}
	}

	return world.Point{}, false
}

// mateByKind finds a companion of a kind in a hero's party.
func (r *Realm) mateByKind(leader *player, kind int) *companion {
	for _, member := range leader.party {
		if member.kind == kind {
			return member
		}
	}

	return nil
}
