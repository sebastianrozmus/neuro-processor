package game

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sebastianrozmus/neuro-processor/internal/plural"
	"github.com/sebastianrozmus/neuro-processor/internal/speech"
	"github.com/sebastianrozmus/neuro-processor/internal/trace"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// Format is the convention a talk model was trained in.
//
// In v27 (run23 and earlier) the brief gives amounts in digits, the model
// writes them in digits and opens every line with a mood tag, and lines
// are cut to a fixed number of sentences.
//
// In v28 the brief gives named slots instead of amounts ("{cena}"), the
// model writes the slots and the game puts the amounts in with the right
// Polish forms; the model writes no mood tag (one it writes anyway is
// dropped) and the game voices the line in the mood its rules decided; and
// every speaker has a length budget (world.Sentences) the game asks for
// instead of cutting. Rounds of a fight are told the same in both.
type Format string

const (
	FormatV27 Format = "v27"
	FormatV28 Format = "v28"
)

// ParseFormat reads a format setting: "v28" (or "28") is v28, anything
// else the default v27.
func ParseFormat(value string) Format {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "v28", "28":
		return FormatV28
	}

	return FormatV27
}

// v28 reports a decision worded in the v28 format; rounds of a fight never
// are.
func (d Decision) v28() bool {
	return d.Format == FormatV28 && d.Outcome != OutcomeScene
}

// SetFormat stamps the talk requests of the realm with a format; a Director,
// when given, voices v28 lines.
func (r *Realm) SetFormat(format Format, director speech.Director) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.format, r.director = format, director
}

// SetSlotCases makes the realm fill the amounts of v28 lines in the case
// the words before them ask for ("do 142 pławików", not "do 142
// pławiki"); off, every amount stays in the accusative, as before.
func (r *Realm) SetSlotCases(on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.slotCases = on
}

// caseForms are the oblique forms of the world's currency when the realm
// fills slots by case: as the world lists them (currency_case_forms), or
// as the table knows them; nil when off or unknown.
func (r *Realm) caseForms() *plural.Cases {
	if !r.slotCases {
		return nil
	}

	if cases, ok := plural.CasesFromMap(r.world.CurrencyCaseForms); ok {
		return &cases
	}

	if cases, ok := plural.LookupCases(r.world.Currency); ok {
		return &cases
	}

	return nil
}

// slotted reports a realm whose text for the talk model (lore, hints)
// names amounts by their slots: the model never sees a bare amount it
// could copy. Numbers that are no amounts (a day, a count of wolves) stay.
func (r *Realm) slotted() bool {
	return r.format == FormatV28
}

// priceOf words a ware's price for the talk model: in digits, or by its
// slot in v28.
func (r *Realm) priceOf(ware Ware) string {
	if r.slotted() {
		return "{" + wareSlot(ware.Name) + "}"
	}

	return strconv.Itoa(ware.Price)
}

// wareWithPrice is a ware on a keeper's price list: "«Bosak» 40", or
// "«Bosak» {cena:bosak}" in v28.
func (r *Realm) wareWithPrice(ware Ware) string {
	return "«" + ware.Name + "» " + r.priceOf(ware)
}

// rewardSlot names the slot of a job's reward: "nagroda:wilk".
func rewardSlot(job *quest) string {
	return "nagroda:" + strings.Join(strings.Fields(Fold(job.subject)), "_")
}

// sentencesOf is the length budget of the keeper of a talk: a shopkeeper's,
// the caravan's, a companion's or a witness's; nil means the default.
func (r *Realm) sentencesOf(index int) world.Sentences {
	switch {
	case index < 0:
		return nil
	case r.investigation():
		if index < len(r.world.People) {
			return r.world.People[index].Sentences
		}

		return nil
	case r.caravan != nil && index == r.caravanShop():
		return caravanSpec.Sentences
	}

	if kind, ok := r.mateOf(index); ok {
		return r.world.Companions[kind].Sentences
	}

	if index < len(r.world.Shops) {
		return r.world.Shops[index].Sentences
	}

	return nil
}

// Slot is an amount the v28 narrator writes by name: "{cena}" in the line,
// Text in its place once the game has checked it.
type Slot struct {
	// Name is what stands in the braces: "cena", "cena:bosak_strazacki".
	Name string
	// About tells the narrator what the slot is.
	About string
	// Text is what the game puts in: "36 korków", "3 sztuki".
	Text string
	// Money marks an amount of money, which a line that was to name no
	// price must not hold.
	Money bool
	// Amount and Forms, when Forms know the oblique cases, let Fill put the
	// amount in the case the words before the slot ask for; otherwise Text
	// goes in.
	Amount int
	Forms  plural.Forms
}

// Names of the slots a decision gives.
const (
	slotPrice    = "cena"
	slotWage     = "dniowka"
	slotOffer    = "oferta"
	slotGold     = "zloto"
	slotPieces   = "sztuki"
	slotPiece    = "cena_szt"
	slotDiscount = "rabat"
	slotHealth   = "zdrowie"
	// slotWarePrefix opens the slot of the price of one ware.
	slotWarePrefix = "cena:"
)

// priceAbout says what the price of a decision is, by outcome.
var priceAbout = map[Outcome]string{
	OutcomeSold:       "cena, na którą się zgodziliście",
	OutcomeCounter:    "twoja nowa cena",
	OutcomeInsulted:   "twoja cena, przy której zostajesz",
	OutcomeWalkedAway: "twoja ostatnia cena",
	OutcomeNoGold:     "twoja cena",
	OutcomeShort:      "twoja cena za tę jedną sztukę",
	OutcomeInfo:       "twoja aktualna cena",
	OutcomeBought:     "kwota, którą płacisz graczowi",
	OutcomeBid:        "kwota, którą oferujesz graczowi",
}

// forms are the forms of the decision's currency after a number.
func (d Decision) forms() plural.Forms {
	return currencyForms(d.Currency, d.CurrencyForms).WithCases(d.CurrencyCases)
}

// guessed are the currencies whose forms had to be guessed, logged once.
var guessed sync.Map

// currencyForms are the forms of a currency: as the world lists them, as
// the table knows them, or, as a last resort, guessed, which is logged.
func currencyForms(currency string, listed []string) plural.Forms {
	if forms, ok := plural.FromList(listed); ok {
		return forms
	}

	if forms, ok := plural.Lookup(currency); ok {
		return forms
	}

	if _, logged := guessed.LoadOrStore(currency, true); !logged {
		trace.Default.AddEvent(trace.Event{Kind: "currency-guess", Text: "odmiana waluty zgadnięta (brak currency_forms): " + currency})
	}

	return plural.Of(currency)
}

// priceSlot is the name of the slot of the decision's price: a legend's
// wage is paid by the day.
func (d Decision) priceSlot() string {
	if d.Item.Name == WageName {
		return slotWage
	}

	return slotPrice
}

// Slots lists the amounts the narrator may write for this decision, the
// same ones Numbers allows in v27, each by name.
func (d Decision) Slots() []Slot {
	money := func(name, about string, value int) Slot {
		return countSlot(name, about, d.forms(), value, true)
	}

	var slots []Slot

	if about, ok := priceAbout[d.Outcome]; ok && d.Price > 0 {
		if d.Item.Name == WageName {
			about = "twoja dniówka, płatna o świcie za każdy dzień"
		}

		if d.Quantity > 1 && d.Outcome != OutcomeShort {
			about += ", za wszystkie sztuki razem"
		}

		slots = append(slots, money(d.priceSlot(), about, d.Price))
	}

	if d.Offer > 0 && d.Outcome != OutcomeShort && d.Outcome != OutcomeInfo && priceAbout[d.Outcome] != "" {
		about := "kwota, którą proponuje gracz"
		if d.Outcome == OutcomeBid || d.Outcome == OutcomeBought {
			about = "kwota, której żąda gracz"
		}

		slots = append(slots, money(slotOffer, about, d.Offer))
	}

	switch d.Outcome {
	case OutcomeNoGold, OutcomeBought, OutcomeBid:
		slots = append(slots, money(slotGold, "tyle pieniędzy ma przy sobie gracz", d.Gold))
	case OutcomeWares:
		for _, ware := range d.Wares {
			slots = append(slots, money(wareSlot(ware.Name), "cena «"+ware.Name+"» za sztukę", ware.Price))
		}
	}

	if d.Quantity > 1 && len(slots) > 0 {
		about := "liczba sztuk"
		if d.Outcome == OutcomeShort {
			about = "ile sztuk chce gracz"
		}

		pieces := plural.Piece
		if d.CurrencyCases != nil {
			pieces = pieces.WithCases(&plural.PieceCases)
		}

		slots = append(slots, countSlot(slotPieces, about, pieces, d.Quantity, false))

		if d.Outcome != OutcomeShort {
			slots = append(slots, money(slotPiece, "cena jednej sztuki u ciebie (hurtem taniej)", d.Item.Price))
			if discount := d.Item.Price*d.Quantity - d.Price; discount > 0 {
				slots = append(slots, money(slotDiscount, "o tyle taniej wychodzi hurtem", discount))
			}
		}
	}

	return slots
}

// countSlot is a slot of an amount counted in forms: its text is the
// accusative one, and Fill may put it in another case when the forms know
// it.
func countSlot(name, about string, forms plural.Forms, n int, money bool) Slot {
	return Slot{Name: name, About: about, Text: forms.Count(n), Money: money, Amount: n, Forms: forms}
}

// wareSlot names the slot of the price of a ware: "cena:bosak_strazacki".
func wareSlot(name string) string {
	return slotWarePrefix + strings.Join(strings.Fields(Fold(name)), "_")
}

// WareSlots are the prices of a keeper's wares as slots, for a v28 line
// that may recommend or compare them.
func WareSlots(wares []Ware, forms plural.Forms) []Slot {
	slots := make([]Slot, 0, len(wares))
	for _, ware := range wares {
		slots = append(slots, countSlot(wareSlot(ware.Name), "cena «"+ware.Name+"» za sztukę", forms, ware.Price, true))
	}

	return slots
}

// HealthSlot is the hero's health as a slot, for a v28 line about wounds.
func HealthSlot(hp, most int) Slot {
	return Slot{Name: slotHealth, About: "zdrowie gracza: obecne z największego", Text: fmt.Sprintf("%d z %d", hp, most)}
}

// slots are every slot a request can fill: the decision's and those the
// realm added; the decision's win when both name one.
func (r NarrateRequest) slots() []Slot {
	slots := r.Decision.Slots()
	for _, extra := range r.Slots {
		if !slices.ContainsFunc(slots, func(slot Slot) bool { return slot.Name == extra.Name }) {
			slots = append(slots, extra)
		}
	}

	return slots
}

// offered are the slots the brief lists: none for a line that is to name
// no amount at all, and none of money for one that is to name no price
// unasked (a mercenary's small talk), though the lore may name his fee by
// its slot.
func (r NarrateRequest) offered() []Slot {
	brief := r.Decision.BriefFor(r.Role)
	if r.Quiet || strings.Contains(brief, "Nie podawaj żadnych kwot") {
		return nil
	}

	slots := r.slots()
	if unasked(brief+" "+r.Hint, false) {
		slots = slices.DeleteFunc(slots, func(slot Slot) bool { return slot.Money })
	}

	return slots
}

// SlotLine is the part of a v28 brief that lists the slots, or "" when
// there are none or the format is v27.
func (r NarrateRequest) SlotLine() string {
	offered := r.offered()
	if !r.Decision.v28() || len(offered) == 0 {
		return ""
	}

	parts := make([]string, 0, len(offered))
	for _, slot := range offered {
		parts = append(parts, "{"+slot.Name+"} to "+slot.About)
	}

	return "Kwoty wstawiasz tylko jako sloty, dosłownie, w nawiasach klamrowych: " + strings.Join(parts, "; ") + "."
}

// slotPattern finds a slot in a line, spaces in the braces forgiven.
var slotPattern = regexp.MustCompile(`\{\s*([^{}]*?)\s*\}`)

// slotKey is a slot's name as written, made comparable: lowercase, without
// Polish letters, spaces as underscores ("{Cena: Bosak}" is cena:bosak).
func slotKey(name string) string {
	name = folding.Replace(strings.ToLower(strings.TrimSpace(name)))
	name = strings.Join(strings.Fields(strings.ReplaceAll(name, ": ", ":")), "_")

	return name
}

// usedSlots lists the slots a line writes, by key, and reports braces that
// open or close no slot.
func usedSlots(text string) ([]string, bool) {
	var used []string
	for _, match := range slotPattern.FindAllStringSubmatch(text, -1) {
		used = append(used, slotKey(match[1]))
	}

	rest := slotPattern.ReplaceAllString(text, "")

	return used, strings.ContainsAny(rest, "{}")
}

// unknownSlots lists the slots of a line that are none of the given ones;
// a stray brace counts as one.
func unknownSlots(text string, slots []Slot) []string {
	used, stray := usedSlots(text)

	var unknown []string
	for _, name := range used {
		if !slices.ContainsFunc(slots, func(slot Slot) bool { return slot.Name == name }) && !slices.Contains(unknown, name) {
			unknown = append(unknown, name)
		}
	}

	if stray {
		unknown = append(unknown, "{")
	}

	return unknown
}

// usesMoney reports a line that writes a slot of money.
func usesMoney(text string, slots []Slot) bool {
	used, _ := usedSlots(text)

	return slices.ContainsFunc(slots, func(slot Slot) bool { return slot.Money && slices.Contains(used, slot.Name) })
}

// withoutSlots is a line with its slots taken out, for the check of the
// numbers the model wrote itself: a ware named "Pancerz Mk 2" has a digit
// in its slot.
func withoutSlots(text string) string {
	return slotPattern.ReplaceAllString(text, " ")
}

// Fill puts the slots' text in place of the slots of a line. Slots it does
// not know stay as they are. An amount whose forms know the oblique cases
// goes in the case the words before its slot ask for (caseBefore).
func Fill(text string, slots []Slot) string {
	var out strings.Builder

	last := 0
	for _, match := range slotPattern.FindAllStringSubmatchIndex(text, -1) {
		out.WriteString(text[last:match[0]])

		filled := text[match[0]:match[1]]
		key := slotKey(text[match[2]:match[3]])

		for _, slot := range slots {
			if slot.Name == key {
				filled = slot.fill(text[:match[0]])

				break
			}
		}

		out.WriteString(filled)
		last = match[1]
	}

	out.WriteString(text[last:])

	return out.String()
}

// fill is the text of a slot written after the given words.
func (s Slot) fill(before string) string {
	if s.Forms.Cases == nil {
		return s.Text
	}

	return s.Forms.CountIn(caseBefore(before), s.Amount)
}

// quotesSlot reports whether a v28 line writes the price its decision has
// to quote, as quotes does for the digits of v27.
func (d Decision) quotesSlot(text string) bool {
	switch d.Outcome {
	case OutcomeSold, OutcomeCounter, OutcomeInsulted, OutcomeShort, OutcomeInfo, OutcomeBought, OutcomeBid:
	default:
		return true
	}

	if d.Price <= 0 {
		return true
	}

	used, _ := usedSlots(text)

	return slices.Contains(used, d.priceSlot()) || d.Quantity > 1 && slices.Contains(used, slotPiece)
}

// voiced puts the voice tag in front of a v28 line: the one the speaker's
// mood calls for, or the Director's when it has one that does not
// contradict the mood. The rules' mood always wins.
func (r NarrateRequest) voiced(ctx context.Context, line string) string {
	tag := r.Decision.Mood.Tag()
	if r.Director != nil {
		if direction, ok := r.Director.Direct(ctx, r.Merchant.Name, line, speech.Emotion(tag)); ok && direction.Emotion != "" {
			tag = r.Decision.Mood.FitTag(string(direction.Emotion))
		}
	}

	return "[" + tag + "] " + line
}

// capFactor is how many times its budget a v28 line may run before the
// game cuts it: the model is asked for a length, not cut to it, but a
// runaway reply still has to end.
const capFactor = 3

// tidy28 is tidy for v28: a mood tag the model wrote anyway is dropped,
// and the line is cut only when it runs past capFactor times the
// speaker's budget, which is logged.
func tidy28(text, speaker string, budget world.Sentences) string {
	_, text = speech.SplitMood(text)
	text = clean(text, speaker)

	_, most := budget.Range()
	if cut := cut(text, capFactor*most); cut != text {
		trace.Default.AddEvent(trace.Event{At: time.Now(), Kind: "cut", Who: speaker, Text: text})

		return cut
	}

	return text
}

// v28Correction is what a v28 narrator hears after writing an amount
// itself: in digits, in words, or one the brief does not have.
func v28Correction(offered []Slot) string {
	return "Twoja poprzednia odpowiedź była zła: podała kwotę cyframi albo słownie zamiast slotu albo liczbę, której nie ma w bloku [GRA]. " +
		"Napisz ją jeszcze raz" + slotsAllowed(offered)
}

// slotsCorrection is what a v28 narrator hears after writing a slot the
// brief does not have.
func slotsCorrection(unknown []string, offered []Slot) string {
	named := make([]string, 0, len(unknown))
	for _, name := range unknown {
		if name != "{" {
			named = append(named, "{"+name+"}")
		}
	}

	what := "nawias klamrowy, który nie jest slotem"
	if len(named) > 0 {
		what = "slot, którego nie ma w bloku [GRA]: " + join(named)
	}

	return "Twoja poprzednia odpowiedź była zła: użyła " + what + ". Napisz ją jeszcze raz" + slotsAllowed(offered)
}

// slotsAllowed ends a v28 correction with the slots the line may use.
func slotsAllowed(offered []Slot) string {
	if len(offered) == 0 {
		return " bez żadnych kwot i bez slotów."
	}

	names := make([]string, 0, len(offered))
	for _, slot := range offered {
		names = append(names, "{"+slot.Name+"}")
	}

	return ". Kwoty wstawiaj tylko jako sloty z bloku [GRA]: " + join(names) + "."
}

// v28PriceCorrection is what a v28 narrator hears after leaving out the
// price it was told to quote.
func v28PriceCorrection(d Decision) string {
	return "Twoja poprzednia odpowiedź była zła: nie podała ceny, którą kazano ci podać. Napisz ją jeszcze raz i wstaw w zdanie slot {" + d.priceSlot() + "}."
}

// v28UnaskedCorrection is unaskedCorrection for v28.
const v28UnaskedCorrection = "Twoja poprzednia odpowiedź była zła: podała cenę albo kwotę, choć gracz o nią nie pytał i w bloku [GRA] jej nie ma. Napisz ją jeszcze raz bez żadnej kwoty i bez slotów."

// slotStream hands a v28 line over piece by piece as it is written, the
// way the game will speak it: the voice tag of the mood first, a tag the
// model wrote dropped, and every slot already filled. A slot still being
// written waits for its closing brace.
type slotStream struct {
	deliver func(string)
	tag     string
	slots   []Slot
	raw     string
	sent    int
}

func (s *slotStream) write(piece string) {
	s.raw += piece

	body := strings.TrimLeftFunc(s.raw, func(char rune) bool { return char == ' ' || char == '\n' || char == '\t' })
	if body == "" {
		return
	}

	if strings.HasPrefix(body, "[") {
		end := strings.Index(body, "]")
		if end < 0 {
			return
		}

		body = strings.TrimLeft(body[end+1:], " ")
		if body == "" {
			return
		}
	}

	if open := strings.LastIndex(body, "{"); open >= 0 && !strings.Contains(body[open:], "}") {
		body = body[:open]
	}

	out := "[" + s.tag + "] " + Fill(body, s.slots)
	if len(out) > s.sent {
		s.deliver(out[s.sent:])
		s.sent = len(out)
	}
}

// Brief and canned lines of the v28 format: the same as v27, with slots in
// place of the amounts.

// what28 names the goods of a decision for a v28 brief: "{sztuki} «Bosak»".
func (d Decision) what28() string {
	if d.Quantity > 1 {
		return "{" + slotPieces + "} «" + d.Item.Name + "»"
	}

	return "«" + d.Item.Name + "»"
}

func (d Decision) briefFor28(role string) string {
	mood := " Nastrój twojej postaci: " + string(d.Mood) + "."

	if brief, ok := chatBriefs[role]; ok && d.Outcome == OutcomeChat {
		return brief + mood
	}

	if role == RoleMercenary && d.Outcome == OutcomeSold {
		brief := fmt.Sprintf("Gracz płaci ci {%s} za %s. Umowa stoi: potwierdź, że dołączasz do drużyny. Pieniądze bierzesz ty, nie dajesz.", slotPrice, d.what28())
		if d.Item.Name == WageName {
			brief = fmt.Sprintf("Gracz przyjmuje twoją stawkę %s: {%s} za każdy dzień, płatne o świcie; nic z góry. Umowa stoi: potwierdź, że dołączasz do drużyny. Teraz nie bierzesz pieniędzy.", d.what28(), slotWage)
		}

		return brief + mood
	}

	if role == RoleMercenary {
		if brief := d.hireBrief28(); brief != "" {
			return brief + mood
		}
	}

	if role == RoleCompanion && d.Outcome == OutcomeFarewell {
		return "Gracz kończy rozmowę i ruszacie dalej. Odpowiedz jednym krótkim zdaniem jak ktoś, kto idzie z nim w drogę. Nie podawaj żadnych kwot." + mood
	}

	return d.brief28()
}

func (d Decision) hireBrief28() string {
	service, rate := "twoją służbę", "{"+slotPrice+"}"
	if d.Item.Name == WageName {
		service, rate = "twój dzienny żołd", "{"+slotWage+"} za każdy dzień, płatne o świcie, nic z góry"
	}

	price := "{" + d.priceSlot() + "}"

	switch d.Outcome {
	case OutcomeInfo:
		return fmt.Sprintf("Gracz pyta o cenę twojej służby. Twoja aktualna cena: %s. Podaj ją po swojemu i powiedz krótko, co za nią dostanie.", rate)
	case OutcomeCounter:
		return fmt.Sprintf("Gracz proponuje {%s} za %s. To za mało. Odrzuć ofertę i podaj swoją nową cenę: %s.", slotOffer, service, price)
	case OutcomeInsulted:
		return fmt.Sprintf("Gracz proponuje śmiesznie niską kwotę {%s} za %s. To cię uraża. Nie schodzisz z ceny, nadal żądasz %s.", slotOffer, service, price)
	case OutcomeNoGold:
		return fmt.Sprintf("Gracz chce cię wynająć (twoja cena: %s), ale ma przy sobie tylko {%s}. Wytknij mu, że go nie stać. Nie dołączasz.", price, slotGold)
	}

	return ""
}

func (d Decision) brief28() string {
	var brief string

	price, offer, what := "{"+d.priceSlot()+"}", "{"+slotOffer+"}", d.what28()

	switch outcome := d.Outcome; {
	case outcome == OutcomeSold:
		brief = fmt.Sprintf("Gracz kupuje %s za %s. Transakcja zawarta, potwierdź sprzedaż.", what, price)
	case outcome == OutcomeCounter:
		brief = fmt.Sprintf("Gracz zaproponował %s za %s. To za mało. Odrzuć ofertę i podaj swoją nową cenę: %s.", offer, what, price)
	case outcome == OutcomeInsulted:
		brief = fmt.Sprintf("Gracz zaproponował śmiesznie niską kwotę %s za %s. To cię uraża. Nie obniżasz ceny, nadal żądasz %s.", offer, what, price)
	case outcome == OutcomeNoGold:
		brief = fmt.Sprintf("Gracz chce kupić %s (twoja cena: %s), ale ma przy sobie tylko {%s}. Wytknij mu, że go nie stać. Niczego nie sprzedajesz.", what, price, slotGold)
	case outcome == OutcomeShort:
		brief = fmt.Sprintf("Gracz chce kupić %s, ale masz tylko jedną sztukę. Powiedz mu to. Za tę jedną chcesz %s.", what, price)
	case outcome == OutcomeUnclear:
		brief = "Nie jest jasne, co i za ile gracz chce kupić. Poproś, żeby powiedział wprost, o który przedmiot chodzi i ile oferuje. Nie podawaj żadnych kwot."
	case outcome == OutcomeInfo:
		brief = fmt.Sprintf("Gracz pyta o %s. Opis: %s Twoja aktualna cena: %s. Opowiedz krótko o przedmiocie i podaj cenę.", what, d.Item.Description, price)
	case outcome == OutcomeWares:
		brief = "Gracz pyta, co masz na sprzedaż. " + d.waresBrief28()
	case outcome == OutcomeChat && d.Aside:
		brief = "Gracz nie składa oferty, tylko rozmawia albo o coś pyta. Odpowiedz w swojej roli na to, co powiedział. W tej kwestii niczego nie sprzedajesz."
	case outcome == OutcomeChat:
		brief = "Gracz nie składa oferty, tylko rozmawia albo o coś pyta. Odpowiedz ciekawie, w swojej roli, na to, co powiedział. " +
			"Jeśli pyta o towar, możesz polecić coś ze swojego towaru i podać jego cenę slotem z listy. W tej kwestii niczego nie sprzedajesz."
	case outcome == OutcomeFarewell:
		brief = "Gracz się żegna. Pożegnaj go. Nie podawaj żadnych kwot."
	case outcome == OutcomeWalkedAway:
		brief = "Masz dość tej rozmowy. Kończysz ją i odprawiasz gracza. Niczego mu już nie sprzedasz. Nie podawaj żadnych kwot."
	case outcome == OutcomeBought:
		brief = fmt.Sprintf("Gracz sprzedaje ci %s za %s. Transakcja zawarta: płacisz i potwierdzasz.", what, price)
	case outcome == OutcomeBid && d.Offer > 0:
		brief = fmt.Sprintf("Gracz chce ci sprzedać %s i żąda %s. To za dużo. Odmów i zaoferuj swoją cenę: %s.", what, offer, price)
	case outcome == OutcomeBid:
		brief = fmt.Sprintf("Gracz chce ci sprzedać %s. Obejrzyj rzecz i zaoferuj za nią %s; więcej nie dasz.", what, price)
	case outcome == OutcomeUnwanted:
		brief = fmt.Sprintf("Gracz chce ci sprzedać «%s», ale ty takimi rzeczami nie handlujesz. Odmów i powiedz, czym handlujesz. Nie podawaj żadnych kwot.", d.Item.Name)
	}

	if d.Quantity > 1 && d.Outcome != OutcomeShort && slices.ContainsFunc(d.Slots(), func(slot Slot) bool { return slot.Name == slotPiece }) {
		brief += fmt.Sprintf(" Kwoty dotyczą wszystkich sztuk razem ({%s}); pojedyncza sztuka kosztuje u ciebie {%s}, hurtem jest taniej.", slotPieces, slotPiece)
	}

	return brief + " Nastrój twojej postaci: " + string(d.Mood) + "."
}

func (d Decision) waresBrief28() string {
	if len(d.Wares) == 0 {
		return "Nie masz już nic na sprzedaż."
	}

	wares := make([]string, 0, len(d.Wares))
	for _, ware := range d.Wares {
		wares = append(wares, fmt.Sprintf("«%s» za {%s}", ware.Name, wareSlot(ware.Name)))
	}

	return "Na sprzedaż: " + strings.Join(wares, ", ") + "."
}

// fallback28 is the canned line of a v28 decision with its slots, as the
// model would write it; Fallback fills it in.
func (d Decision) fallback28() string {
	price, offer, what := "{"+d.priceSlot()+"}", "{"+slotOffer+"}", d.what28()

	switch d.Outcome {
	case OutcomeSold:
		return fmt.Sprintf("Niech będzie. %s za %s i jesteśmy kwita.", what, price)
	case OutcomeCounter:
		return fmt.Sprintf("%s? Za mało. Mogę zejść do %s za %s i ani trochę niżej.", offer, price, what)
	case OutcomeInsulted:
		return fmt.Sprintf("%s? Nie obrażaj mnie. Cena to nadal %s.", offer, price)
	case OutcomeNoGold:
		return fmt.Sprintf("Masz przy sobie {%s}, a za %s chcę %s. Wróć, gdy będzie cię stać.", slotGold, what, price)
	case OutcomeShort:
		return fmt.Sprintf("Mam tylko jedną sztukę «%s». Za nią chcę %s.", d.Item.Name, price)
	case OutcomeInfo:
		return strings.Join(strings.Fields(fmt.Sprintf("%s. %s Chcę za to %s.", what, d.Item.Description, price)), " ")
	case OutcomeUnwanted:
		return fmt.Sprintf("Takich rzeczy jak «%s» nie skupuję. Poszukaj kogoś, kto się na tym zna.", d.Item.Name)
	case OutcomeWares:
		return d.waresBrief28()
	case OutcomeBought:
		return fmt.Sprintf("Zgoda. %s za %s, masz tu swoje pieniądze.", what, price)
	case OutcomeBid:
		if d.Offer > 0 {
			return fmt.Sprintf("%s? Nie te czasy. Za %s dam %s i to moje ostatnie słowo.", offer, what, price)
		}

		return fmt.Sprintf("Pokaż. Hm, za %s mogę dać %s.", what, price)
	}

	return d.fallback27()
}

// FallbackSlots is the canned line as the narrator of the decision's format
// would write it: with slots in v28, the same as Fallback in v27. An
// offline narrator answers with it, so that its line passes the checks.
func (d Decision) FallbackSlots() string {
	if d.v28() {
		return d.fallback28()
	}

	return d.Fallback()
}

// countsOf and counts are the counts of sentences of a length budget, in
// the genitive ("od jednego do trzech zdań") and said alone ("dwa zdania").
var (
	countsOf = []string{"", "jednego", "dwóch", "trzech", "czterech", "pięciu", "sześciu", "siedmiu", "ośmiu", "dziewięciu", "dziesięciu"}
	counts   = []string{"", "jedno zdanie", "dwa zdania", "trzy zdania", "cztery zdania", "pięć zdań", "sześć zdań", "siedem zdań", "osiem zdań", "dziewięć zdań", "dziesięć zdań"}
)

// lengthLimit closes a v28 brief: how long the answer is to be, by the
// speaker's budget.
func (d Decision) lengthLimit() string {
	least, most := d.Sentences.Range()
	if least == most {
		return "Długość odpowiedzi: " + counts[most] + "."
	}

	return "Długość odpowiedzi: od " + countsOf[least] + " do " + countsOf[most] + " zdań."
}
