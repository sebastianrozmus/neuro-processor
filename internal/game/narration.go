package game

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sebastianrozmus/neuro-processor/internal/speech"
)

const (
	narrateAttempts = 2
	// knownPrefix is how much of a spelled-out number must appear in what
	// the speaker knows for it to pass as a quotation.
	knownPrefix    = 6
	tradeSentences = 3
	chatSentences  = 4
)

// VerdictMark opens the note that tells a narrator what the rules decided.
const VerdictMark = "[GRA]"

// nameCorrection is what a narrator hears after mangling a name it had
// to pass on.
const nameCorrection = "Twoja poprzednia odpowiedź była zła: przekręciła albo pominęła imię osoby, do której odsyłasz gracza. " +
	"Napisz je dokładnie tak, bez odmiany: "

// strangerCorrection is what a narrator hears after making up names in a
// line that had a fact to tell.
const strangerCorrection = "Twoja poprzednia odpowiedź była zła: wymyśliła nazwy, których nie ma w świecie: "

// lostCorrection is what the master hears after leaving out a blow the
// rules dealt or health won back; the numbers it skipped follow.
const lostCorrection = "Twoja poprzednia odpowiedź była zła: pominęła obrażenia albo odzyskane zdrowie z bloku [GRA]. " +
	"Opisz rundę jeszcze raz i podaj cyframi każdą stratę i każde odzyskanie zdrowia, także: "

// fallenCorrection is what the master hears after felling, killing or
// routing someone the rules left standing.
const fallenCorrection = "Twoja poprzednia odpowiedź była zła: ktoś w niej pada, ginie albo ucieka, a w bloku [GRA] tego nie ma. " +
	"Opisz rundę jeszcze raz: kto w bloku [GRA] nie pada, ten dalej walczy."

// flipCorrection is what the master hears after telling as a miss the
// attack of someone who hit, or who did not attack at all; the name follows.
const flipCorrection = "Twoja poprzednia odpowiedź była zła: pudłuje w niej ktoś, kto w bloku [GRA] trafia albo wcale nie atakuje. " +
	"Opisz rundę jeszcze raz: pudłuje tylko ten, po czyim ataku stoi „Pudło”. Nie pudłuje: "

// priceCorrection is what a narrator hears after leaving out the price the
// rules told it to quote; the price follows.
const priceCorrection = "Twoja poprzednia odpowiedź była zła: nie podała ceny, którą kazano ci podać. Napisz ją jeszcze raz i podaj cyframi: "

// asksCorrection is what a narrator hears after asking when told not to.
const asksCorrection = "Twoja poprzednia odpowiedź była zła: zadała pytanie, a miałeś o nic nie pytać. Napisz ją jeszcze raz bez żadnego pytania."

// unaskedCorrection is what a narrator hears after naming a price or a sum
// in a line that was to name none: small talk with a mercenary, a
// companion, or a brief that said so.
const unaskedCorrection = "Twoja poprzednia odpowiedź była zła: podała cenę albo kwotę, choć gracz o nią nie pytał i w bloku [GRA] jej nie ma. Napisz ją jeszcze raz bez żadnej kwoty."

// echoCorrection is what a narrator hears after repeating its own words;
// the phrase follows.
const echoCorrection = "Twoja poprzednia odpowiedź była zła: powtórzyła słowa z twojej wcześniejszej odpowiedzi. Powiedz to inaczej, bez frazy: "

// deniesCorrection is what a narrator hears after a line that denies,
// kills off, revives or renames the kin the speaker told of before.
func deniesCorrection(speaker, fact string) string {
	return "Twoja poprzednia odpowiedź była zła: przeczy temu, co już o sobie " + gendered(speech.Feminine(speaker), "mówiłeś", "mówiłaś") +
		": „" + fact + "”. Napisz ją jeszcze raz zgodnie z tym; nie zaprzeczaj sobie i nie zmieniaj imion."
}

// correction is what a narrator hears after quoting a number it should not.
const correction = "Twoja poprzednia odpowiedź była zła: podała liczbę słownie albo taką, której nie ma w bloku [GRA]. " +
	"Napisz ją jeszcze raz. Liczby wolno ci podać tylko te z bloku [GRA] i tylko cyframi."

var (
	digits = regexp.MustCompile(`\d+`)
	// lost finds the blows of a round: "Topielec traci 7 zdrowia".
	lost = regexp.MustCompile(`traci (\d+) zdrowia`)
	// regained finds health won back: a corpse knitting ("Topielec zrasta
	// się: odzyskuje 4 zdrowia") or a draught ("(+12 zdrowia)"). A party
	// healed "do 14" is told a cap, not a sum, and is not one.
	regained = regexp.MustCompile(`odzyskuje (\d+) zdrowia|\(\+(\d+) zdrowia\)`)
	// felled are folded words that end someone's part in a fight; only
	// the rules may say that, with "pada", "ucieka" or a victory.
	felled = regexp.MustCompile(`\b(ginie|zgin\w*|pada|padl\w*|zabit\w*|zabij\w*|pokonan\w*|nie zyje|dobij\w*|wykancz\w*|uciek\w*)\b`)
	markup = regexp.MustCompile(`<[^>]*>`)

	// spelledStems are folded pieces of Polish words for the numbers from
	// ten up, in any grammatical form ("szescdziesieciu", "dwunastu").
	spelledStems = []string{"dziesi", "dziest", "nasci", "nastu", "nasto", "tysia", "tysie"}
	spelledWords = []string{"sto", "stu", "setki", "setka", "dwiescie", "dwustu", "trzysta", "trzystu", "czterysta", "czterystu"}
)

// InterpretRequest is what is needed to read one player message.
type InterpretRequest struct {
	Text  string
	Wares []Ware
	// Owned are the player's own things, which they may want to sell.
	Owned   []Ware
	FocusID string
	History []Line
	// Currency is the phrase put after an amount, e.g. "kapsli".
	Currency string
}

// NarrateRequest is what a model needs to word the merchant's reply.
type NarrateRequest struct {
	Merchant Merchant
	Text     string
	Decision Decision
	History  []Line
	// Lore is what the merchant knows about the world and the customer,
	// so that there is something to talk about besides prices.
	Lore string
	// Hint is the piece of lore the player's words touch, or one worth
	// bringing up, so that a small model has something concrete to say.
	Hint string
	// Correction tells the narrator what was wrong with its last try.
	Correction string
	// Role, when set, replaces the opening line of the narrator's
	// instructions: who the speaker is instead of a shopkeeper.
	Role string
	// Forbidden are amounts the reply must not quote although the lore
	// holds them: a mercenary's fee in talk that is not about the hire.
	Forbidden []int
	// Required are names the reply must get right: whom the player is
	// sent to. A mangled name earns the model a second try.
	Required []string
	// Guarded are names that need not be mentioned but must be intact when
	// they are: the heroes of a fight the master describes.
	Guarded []string
	// Anchored is set when the reply was given a fact to tell or a line of
	// its own to explain. A name it then brings in that nothing it was
	// told holds is the fact getting lost ("Smocza Góra" for the dragon of
	// the mine) and earns a second try. Talk without a fact may make
	// things up: that is how the world grows.
	Anchored bool
	// Names are the names of the world, which an anchored reply may use
	// besides what it was told.
	Names []string
	// Quiet is set when the reply may quote no amount at all: money offered
	// to a companion whose deal stands long since.
	Quiet bool
	// Lead is the journal line of a referral in this reply ("Trop: …"),
	// for the screen to show; a reply with a lead teaches the world no
	// new fact.
	Lead string
	// Bio is what the speaker has said of themselves before: a reply that
	// denies the kin it tells of, or names them otherwise, earns a second
	// try.
	Bio []string
	// Slots are amounts a v28 reply may write besides the decision's: the
	// prices of the keeper's wares, the hero's health.
	Slots []Slot
	// Director, when set, gives a v28 line its voice direction.
	Director speech.Director
}

// Reply is a narrated line as the game speaks it (Text: amounts filled
// in, a voice tag in front) and as the narrator wrote it (Raw: in v28 with
// its slots and without a tag, the shape a v28 model is trained on; in v27
// the same as Text).
type Reply struct {
	Text string
	Raw  string
}

// Interpreter turns free player text into a structured Intent.
type Interpreter interface {
	Interpret(ctx context.Context, request InterpretRequest) (Intent, error)
}

// Narrator words the merchant's reply to a decision already made.
type Narrator interface {
	Narrate(ctx context.Context, request NarrateRequest) (string, error)
}

// Streamer is a narrator that can hand its reply over piece by piece while
// it is still being written.
type Streamer interface {
	Stream(ctx context.Context, request NarrateRequest, deliver func(piece string)) (string, error)
}

// Brain is a language backend able to both interpret and narrate.
type Brain interface {
	Interpreter
	Narrator
}

// InterpretRequest builds the request for reading the given player message.
func (s *Session) InterpretRequest(text string) InterpretRequest {
	return InterpretRequest{Text: text, Wares: s.Wares(), Owned: s.OwnedWares(), FocusID: s.focus, History: s.History(), Currency: s.Merchant.Currency}
}

// NarrateRequest builds the request for wording the reply to a decision.
func (s *Session) NarrateRequest(text string, decision Decision) NarrateRequest {
	return NarrateRequest{Merchant: s.Merchant, Text: text, Decision: decision, History: s.History()}
}

// Sanitize makes an intent safe to apply whatever the model returned:
// unknown actions become small talk and unknown items are dropped.
func (r InterpretRequest) Sanitize(intent Intent) Intent {
	known := false
	for _, action := range Actions {
		known = known || action == intent.Action
	}

	if !known {
		intent.Action = ActionChat
	}

	known = false
	for _, ware := range append(append([]Ware(nil), r.Wares...), r.Owned...) {
		known = known || ware.ID == intent.ItemID
	}

	if !known {
		intent.ItemID = ""
	}

	intent.Persuasion = clamp(intent.Persuasion, -2, 2)

	return intent
}

// ErrInconsistent reports that a narrator kept quoting amounts the rules
// never produced.
var ErrInconsistent = errors.New("narrator contradicted the rules")

// Attempt is one line a model offered and why it was refused.
type Attempt struct {
	Text   string `json:"text"`
	Reason string `json:"reason"`
	// repeats is how many runs of four words the line said before; of
	// lines refused for soft reasons alone, the one that repeats least is
	// spoken.
	repeats int
}

// Rejection is the error of a reply that was refused on every attempt:
// it says what the model wrote and what was wrong with it, so that the
// screen and the inspector can show why a canned line was spoken. It is
// an ErrInconsistent.
type Rejection struct {
	Attempts []Attempt
	// Kept is set when the first attempt was spoken anyway: a line that
	// only got a name wrong is still a better line than a canned one, and
	// the journal has the name right.
	Kept bool
}

func (r *Rejection) Error() string {
	reasons := make([]string, 0, len(r.Attempts))
	for _, attempt := range r.Attempts {
		reasons = append(reasons, attempt.Reason)
	}

	return "narrator contradicted the rules: " + strings.Join(reasons, "; ")
}

func (r *Rejection) Unwrap() error {
	return ErrInconsistent
}

// Reasons a line is refused for.
const (
	reasonEmpty     = "pusta odpowiedź"
	reasonLeak      = "cytuje notę gry"
	reasonNumbers   = "liczba spoza bloku [GRA] albo napisana słownie"
	reasonNames     = "imię przekręcone albo pominięte"
	reasonStrangers = "nazwa spoza świata"
	reasonLost      = "pominięte obrażenia albo leczenie z rundy"
	reasonFallen    = "ktoś pada albo ucieka poza protokołem"
	reasonFlipped   = "pudłuje ktoś, kto trafił"
	reasonPrice     = "brak ceny, którą kazano podać"
	reasonUnasked   = "cena albo kwota, o którą nikt nie pytał"
	reasonAsks      = "pytanie, choć kazano nie pytać"
	reasonEcho      = "powtarza własne słowa"
	reasonDenies    = "przeczy temu, co już o sobie mówił"
	reasonSlots     = "slot spoza bloku [GRA]"
	// reasonUnaskedSlot is reasonUnasked in v28, by a slot: unlike a price
	// in digits, it is no slip to keep but a deal the line must not offer.
	reasonUnaskedSlot = "slot kwoty, o którą nikt nie pytał"
)

// soft are the reasons a line is still spoken for when every try had one
// of them: a mangled or made-up name, a question too many, a price nobody
// asked for, a phrase said before or a slip about one's own kin spoil a
// line less than a canned one does.
var soft = []string{reasonNames, reasonStrangers, reasonUnasked, reasonAsks, reasonEcho, reasonDenies}

// unaskedPhrases are the words of a brief after which a line names no
// price and no sum: a mercenary or a witness in small talk, a companion
// in the party, a deal too unclear to price. A shopkeeper's small talk is
// none of them: the brief lets them recommend a ware with its price.
var unaskedPhrases = []string{"Nie podawaj żadnych kwot", askedPhrase, "nie proponujesz najmu ani zapłaty", "niczym nie handlujesz"}

// askedPhrase is the one of unaskedPhrases that holds only until the
// player asks: a mercenary asked his fee in small talk answers with it.
const askedPhrase = "O cenie służby mów tylko, gdy o nią pyta"

// unasked reports a brief after which a price is one nobody asked for. said
// is what the player said: a brief that lets the speaker name his fee when
// asked ("O cenie służby mów tylko, gdy o nią pyta") holds no ban for a
// line answering "jaka stawka?" or "ile bierzesz za dzień?".
func unasked(brief string, quiet bool, said string) bool {
	if quiet {
		return true
	}

	asked := feeAsked(said)

	return slices.ContainsFunc(unaskedPhrases, func(phrase string) bool {
		return strings.Contains(brief, phrase) && !(phrase == askedPhrase && asked)
	})
}

// priceIn reports whether a line names a sum of money: a number, in digits
// or spelled out, next to the currency ("12 korków", "pięćdziesiąt pięć
// kapsli") or after "za" ("za 70?"). A number alone is the day, a shelter
// or the wolves killed; the currency alone is a plain word.
func priceIn(text, currency string) bool {
	units := strings.Fields(Fold(currency))
	words := strings.Fields(Fold(text))
	unit := func(word string) bool {
		return slices.ContainsFunc(units, func(unit string) bool { return len(unit) >= minQueryWord && formOf(word, unit) })
	}

	for index, word := range words {
		if _, spelled := numberWords[word]; !isDigits(word) && !spelled {
			continue
		}

		if index > 0 && words[index-1] == "za" || index+1 < len(words) && words[index+1] == "za" {
			return true
		}

		// Past the other numbers of a sum spelled out ("pięćdziesiąt pięć
		// kapsli"), the currency comes within two words.
		for next := index + 1; next < len(words) && next <= index+2; next++ {
			if _, more := numberWords[words[next]]; more {
				continue
			}

			if unit(words[next]) {
				return true
			}

			break
		}
	}

	return false
}

// asks reports whether a line asks the player something: a sentence
// with a question mark that is more than an echo of the player's own
// words. "Na szczury? Bosak." to "masz coś na szczury?" and "Żonę? Ha!"
// to "masz żonę?" ask nothing; "Szukasz kogoś do drużyny?" does.
func asks(text, said string) bool {
	if _, rest, tagged := strings.Cut(text, "] "); tagged && strings.HasPrefix(text, "[") {
		text = rest
	}

	heard := strings.Fields(Fold(said))

	for _, sentence := range strings.FieldsFunc(text, func(char rune) bool { return strings.ContainsRune(".!?…", char) }) {
		end := strings.Index(text, sentence) + len(sentence)
		if end >= len(text) || text[end] != '?' {
			continue
		}

		words := strings.Fields(Fold(sentence))
		if len(words) > 3 {
			return true
		}

		for _, word := range words {
			if len(word) < minQueryWord {
				continue
			}

			if !slices.ContainsFunc(heard, func(other string) bool { return word == other || formOf(word, other) }) {
				return true
			}
		}
	}

	return false
}

// Narrate asks the narrator for a reply and checks it against the decision.
// The reply is cleaned up and, in v27, cut to a few sentences (v28 asks for
// a length instead and cuts only a runaway reply). If it quotes amounts
// the rules never produced, the narrator is told so and asked again; if
// that fails too, or the narrator cannot be reached, a canned line is
// returned together with the reason.
func Narrate(ctx context.Context, narrator Narrator, request NarrateRequest) (string, error) {
	return NarrateLive(ctx, narrator, request, nil)
}

// NarrateLive is Narrate that, with a narrator able to stream and a
// function to deliver to, hands the first attempt over piece by piece as it
// is written. The pieces are raw: only the returned text has been checked.
func NarrateLive(ctx context.Context, narrator Narrator, request NarrateRequest, deliver func(piece string)) (string, error) {
	reply, err := NarrateReply(ctx, narrator, request, deliver)

	return reply.Text, err
}

// NarrateReply is NarrateLive that also returns the line as the narrator
// wrote it. In the v28 format the narrator writes slots for amounts and no
// mood tag; the line it gets back has the amounts filled in with their
// Polish forms and the voice tag of the speaker's mood in front, and so do
// the pieces it delivers.
func NarrateReply(ctx context.Context, narrator Narrator, request NarrateRequest, deliver func(piece string)) (Reply, error) {
	v28 := request.Decision.v28()
	slots := request.slots()

	// What the merchant knows may hold numbers of its own ("Schron 7").
	known := request.Lore + " " + request.Merchant.Persona
	allowed := append(request.Decision.Numbers(), numbersIn(known)...)
	if v28 {
		// The amounts of the decision are slots now; numbers the speaker
		// knows, and those of a ware's description, stay numbers.
		allowed = numbersIn(known)
		if request.Decision.Outcome == OutcomeInfo {
			allowed = append(allowed, numbersIn(request.Decision.Item.Description)...)
		}

		if deliver != nil {
			stream := &slotStream{deliver: deliver, tag: request.Decision.Mood.Tag(), slots: slots}
			deliver = stream.write
		}
	}

	allowed = slices.DeleteFunc(allowed, func(number int) bool { return slices.Contains(request.Forbidden, number) })
	if request.Quiet {
		allowed = nil
	}

	brief := request.Decision.BriefFor(request.Role) + " " + request.Hint
	known = Fold(known)

	// A v28 line is compared with the keeper's past lines as written, slots
	// and all.
	history := request.History
	if v28 {
		history = RawHistory(request.History)
	}

	// Told to quote no amount at all ("Nie jest jasne, co i za ile…", a
	// farewell), the narrator may not echo the player's sum either: on
	// test18 the judges counted "Za 70? Najpierw powiedz wyraźnie" a heavy
	// error.
	if strings.Contains(brief, "Nie podawaj żadnych kwot") {
		allowed = nil
	}

	// In v28 the hint keeps the numbers that are no money, such as the hour
	// a witness saw something ("o 22:15"): the speaker may say them. Money
	// goes through slots all the same.
	if v28 {
		currency := request.Merchant.Currency + " " + request.Decision.Currency
		money := request.Decision.Numbers()
		for _, slot := range slots {
			if slot.Money {
				money = append(money, numbersIn(slot.Text)...)
			}
		}

		for _, number := range hintNumbers(request.Hint, currency, money) {
			if !slices.Contains(request.Forbidden, number) {
				allowed = append(allowed, number)
			}
		}
	}

	// An anchored reply may name what it was told and what the world has.
	var vocabulary []string
	if request.Anchored {
		told := []string{request.Lore, request.Merchant.Persona, request.Merchant.Name, request.Hint, request.Text}
		for _, line := range request.History {
			told = append(told, line.Text)
		}

		vocabulary = strings.Fields(Fold(strings.Join(append(append(told, request.Names...), commonCapitals...), " ")))
	}

	var (
		problem           error
		refused           []Attempt
		streamer, streams = narrator.(Streamer)
	)

	// The price guard (NEURO_STRAZNIK_URL) checks what passed the game's own
	// checks by the rules of the tests; a line it faults is written anew up
	// to Rerolls times, and then the best one is repaired where the repair
	// is unambiguous. Fights are no talk.
	guard := currentGuard()
	if request.Decision.Outcome == OutcomeScene {
		guard = nil
	}

	var (
		held    []guarded
		rerolls int
	)

	finish := func(line string) Reply {
		if v28 {
			return Reply{Text: request.voiced(ctx, Fill(line, slots)), Raw: line}
		}

		return Reply{Text: line, Raw: line}
	}

	for attempt := 0; attempt < narrateAttempts+rerolls; attempt++ {
		var (
			text string
			err  error
		)

		if streams && deliver != nil && attempt == 0 {
			text, err = streamer.Stream(ctx, request, deliver)
		} else {
			text, err = narrator.Narrate(ctx, request)
		}

		if err != nil {
			problem = err

			continue
		}

		// A reply that quotes the game's own note to the narrator is no line
		// of dialogue at all.
		leaked := strings.Contains(text, VerdictMark)

		// raw is the line as the narrator wrote it; text the line as it is
		// said, which in v28 has its slots filled. Numbers are checked in
		// what the narrator wrote itself.
		var raw, written string
		if v28 {
			raw = tidy28(text, request.Merchant.Name, request.Decision.Sentences)
			text, written = Fill(raw, slots), withoutSlots(raw)
		} else {
			text = tidy(text, request.Merchant.Name, request.Decision.sentences())
			raw, written = text, text
		}

		var made []string
		if request.Anchored {
			made = strangers(text, vocabulary)
		}

		var unknown []string
		if v28 {
			unknown = unknownSlots(raw, slots)
		}

		quoted := request.Decision.quotes(text)
		if v28 {
			quoted = request.Decision.quotesSlot(raw)
		}

		reason := ""
		switch {
		case text == "":
			reason = reasonEmpty
		case leaked:
			reason = reasonLeak
		case len(unknown) > 0:
			reason = reasonSlots
		case !numbersOK(written, allowed, known):
			reason = reasonNumbers
		case v28 && unasked(brief, request.Quiet, request.Text) && usesMoney(raw, slots):
			reason = reasonUnaskedSlot
		case unasked(brief, request.Quiet, request.Text) && priceIn(written, request.Merchant.Currency):
			reason = reasonUnasked
		case !namesOK(text, request.Required) || !namesIntact(text, request.Guarded):
			reason = reasonNames
		case len(made) > 0:
			reason = reasonStrangers
		case request.Decision.Outcome == OutcomeScene && len(skipped(text, request.Decision.Scene)) > 0:
			reason = reasonLost
		case request.Decision.Outcome == OutcomeScene && fells(text, request.Decision.Scene):
			reason = reasonFallen
		case request.Decision.Outcome == OutcomeScene && flipped(text, request.Decision.Scene) != "":
			reason = reasonFlipped
		case !request.Quiet && !quoted:
			reason = reasonPrice
		case strings.Contains(brief, "nie pytaj") && asks(text, request.Text):
			reason = reasonAsks
		case echo(raw, history) != "":
			reason = reasonEcho
		case contradicts(text, request.Bio, request.Merchant.Name) != "":
			reason = reasonDenies
		default:
			line := raw
			if !v28 {
				line = fitMood(text, request.Decision.Mood)
			}

			if guard != nil {
				checked, issues, ok := guardLine(ctx, guard, request, line)
				if !ok {
					held = append(held, guarded{line: line, issues: len(issues)})
					if rerolls < guard.Rerolls() {
						rerolls++

						continue
					}

					checked = repairBest(ctx, guard, request, held)
				}

				line = checked
			}

			return finish(line), nil
		}

		refused = append(refused, Attempt{Text: raw, Reason: reason, repeats: repeats(raw, history, 4)})
		request.Correction = correction
		if v28 {
			request.Correction = v28Correction(request.offered())
		}
		if reason == reasonNames {
			request.Correction = nameCorrection + join(append(append([]string(nil), request.Required...), request.Guarded...)) + "."
		}

		if reason == reasonLost {
			request.Correction = lostCorrection + join(skipped(text, request.Decision.Scene)) + "."
		}

		if reason == reasonFallen {
			request.Correction = fallenCorrection
		}

		if reason == reasonFlipped {
			request.Correction = flipCorrection + flipped(text, request.Decision.Scene) + "."
		}

		switch {
		case !v28:
		case reason == reasonPrice:
			request.Correction = v28PriceCorrection(request.Decision)
		case reason == reasonUnasked, reason == reasonUnaskedSlot:
			request.Correction = v28UnaskedCorrection
		case reason == reasonSlots:
			request.Correction = slotsCorrection(unknown, request.offered())
		}

		switch reason {
		case reasonPrice:
			if !v28 {
				request.Correction = priceCorrection + strconv.Itoa(request.Decision.Price) + "."
			}
		case reasonUnasked:
			if !v28 {
				request.Correction = unaskedCorrection
			}
		case reasonAsks:
			request.Correction = asksCorrection
		case reasonEcho:
			request.Correction = echoCorrection + "„" + echo(raw, history) + "”."
		case reasonDenies:
			request.Correction = deniesCorrection(request.Merchant.Name, contradicts(text, request.Bio, request.Merchant.Name))
		}

		if reason == reasonStrangers {
			request.Correction = strangerCorrection + join(made) + ". Trzymaj się tego, co wiesz z bloku [GRA], albo powiedz, że więcej nie wiesz."
		}
	}

	// A line the game's checks passed beats one they refused.
	if len(held) > 0 {
		return finish(repairBest(ctx, guard, request, held)), nil
	}

	if problem == nil || len(refused) > 0 && errors.Is(problem, context.DeadlineExceeded) {
		rejection := &Rejection{Attempts: refused}
		if line, ok := kept(refused); ok {
			rejection.Kept = true

			if v28 {
				return Reply{Text: request.voiced(ctx, Fill(line, slots)), Raw: line}, rejection
			}

			line = fitMood(line, request.Decision.Mood)

			return Reply{Text: line, Raw: line}, rejection
		}

		problem = rejection
	}

	canned := fallbackFor(request)
	if v28 {
		return Reply{Text: request.voiced(ctx, canned), Raw: fallbackRaw(request)}, problem
	}

	return Reply{Text: canned, Raw: canned}, problem
}

// skipped lists the blows of a round that a narration of it leaves out:
// a hit without its number reads as one that did not happen. The master
// may leave other numbers out, but not these, nor health won back: on
// test18 judges counted an unmentioned "zrasta się o 4" a heavy error.
func skipped(text, scene string) []string {
	said := numbersIn(text)

	var left []string

	for _, value := range roundNumbers(scene) {
		number, err := strconv.Atoi(value)
		if err == nil && !slices.Contains(said, number) && !slices.Contains(left, value) {
			left = append(left, value)
		}
	}

	return left
}

// roundNumbers are the numbers a narration of a round has to give: every
// loss of health, then every gain.
func roundNumbers(scene string) []string {
	var numbers []string

	for _, match := range lost.FindAllStringSubmatch(scene, -1) {
		numbers = append(numbers, match[1])
	}

	for _, match := range regained.FindAllStringSubmatch(scene, -1) {
		numbers = append(numbers, match[1]+match[2])
	}

	return numbers
}

// fells reports a narration that has someone fall, die or flee in a round
// where the rules had no one do so.
func fells(text, scene string) bool {
	if folded := Fold(scene); strings.Contains(folded, "pada") || strings.Contains(folded, "uciek") || strings.Contains(folded, "zwyciestwo") {
		return false
	}

	return felled.MatchString(Fold(text))
}

// quotes reports whether a line says the price its decision has to quote:
// the new price of a counter-offer, the price asked, paid or offered. A
// line about several pieces may give the price of one instead.
func (d Decision) quotes(text string) bool {
	switch d.Outcome {
	case OutcomeSold, OutcomeCounter, OutcomeInsulted, OutcomeShort, OutcomeInfo, OutcomeBought, OutcomeBid:
	default:
		return true
	}

	if d.Price <= 0 {
		return true
	}

	said := numbersIn(text)
	if slices.Contains(said, d.Price) {
		return true
	}

	return d.Quantity > 1 && (slices.Contains(said, d.Item.Price) || slices.Contains(said, d.Price/d.Quantity) || slices.Contains(said, (d.Price+d.Quantity-1)/d.Quantity))
}

// echo returns four words in a row that a line repeats from the speaker's
// own earlier lines, or "". Names are left out of it: "Borin Kamienna
// Pięść" said twice is no parroting.
func echo(text string, history []Line) string {
	return echoN(text, history, 4)
}

// echoN is echo with a run of n words.
func echoN(text string, history []Line, n int) string {
	said := map[string]bool{}

	for _, line := range history {
		if !line.Player {
			for _, phrase := range phrases(line.Text, n) {
				said[phrase] = true
			}
		}
	}

	for _, phrase := range phrases(text, n) {
		if said[phrase] {
			return phrase
		}
	}

	return ""
}

// phrases lists the runs of n words in a line, folded, with at most one
// capitalised word besides the first of the line. Slots are no words: a
// run stops at one, so "{cena:miecz}" said twice is no parroting.
func phrases(text string, n int) []string {
	if _, rest, tagged := strings.Cut(text, "] "); tagged && strings.HasPrefix(text, "[") {
		text = rest
	}

	var out []string

	offset := 0
	for _, piece := range slotPattern.Split(text, -1) {
		words := strings.FieldsFunc(piece, func(char rune) bool { return !unicode.IsLetter(char) })

		for start := 0; start+n <= len(words); start++ {
			capitals := 0

			for k, word := range words[start : start+n] {
				if offset+start+k > 0 && unicode.IsUpper([]rune(word)[0]) {
					capitals++
				}
			}

			if capitals < 2 {
				out = append(out, Fold(strings.Join(words[start:start+n], " ")))
			}
		}

		offset += len(words)
	}

	return out
}

// hintNumbers lists the numbers of a hint that are no money: the hour or
// the day a witness speaks of. A number next to the currency or after "za"
// or "po" is money, and so is one of the decision's sums.
func hintNumbers(hint, currency string, money []int) []int {
	units := strings.Fields(Fold(currency))
	words := strings.Fields(Fold(slotPattern.ReplaceAllString(hint, " ")))

	var numbers []int

	for index, word := range words {
		number, err := strconv.Atoi(word)
		if err != nil || !isDigits(word) || slices.Contains(money, number) {
			continue
		}

		if index > 0 && (words[index-1] == "za" || words[index-1] == "po") {
			continue
		}

		if index+1 < len(words) && slices.ContainsFunc(units, func(unit string) bool { return len(unit) >= minQueryWord && formOf(words[index+1], unit) }) {
			continue
		}

		numbers = append(numbers, number)
	}

	return numbers
}

// namesOnly reports attempts that were all refused for a name alone.
func namesOnly(attempts []Attempt) bool {
	for _, attempt := range attempts {
		if attempt.Reason != reasonNames {
			return false
		}
	}

	return true
}

// kept picks the refused line that is spoken anyway: one that only got a
// name wrong or made one up is still better than a canned line. A mangled
// name keeps the first try, since the journal has the name right; else the
// try that repeats the speaker least, the last one on a tie.
func kept(attempts []Attempt) (string, bool) {
	if len(attempts) == 0 {
		return "", false
	}

	for _, attempt := range attempts {
		if !slices.Contains(soft, attempt.Reason) {
			return "", false
		}
	}

	if namesOnly(attempts) {
		return attempts[0].Text, true
	}

	// A line said twice is what players notice most: of the tries, the
	// one that repeats fewest of the speaker's earlier words is spoken,
	// the last one when they repeat as much (it heard the correction).
	best := len(attempts) - 1
	for index, attempt := range attempts {
		if attempt.repeats < attempts[best].repeats {
			best = index
		}
	}

	return attempts[best].Text, true
}

// repeats counts the runs of n words of a line that the speaker's own
// earlier lines hold, as echo finds them.
func repeats(text string, history []Line, n int) int {
	said := map[string]bool{}

	for _, line := range history {
		if !line.Player {
			for _, phrase := range phrases(line.Text, n) {
				said[phrase] = true
			}
		}
	}

	count := 0
	for _, phrase := range phrases(text, n) {
		if said[phrase] {
			count++
		}
	}

	return count
}

// commonCapitals are folded words written with a capital letter in the
// middle of a sentence that are no names: the polite "Pan" and the gods.
var commonCapitals = []string{"pan", "pani", "panu", "panie", "panstwo", "bog", "boga", "bogu", "bogowie", "bogow", "bogom"}

// strangers lists the capitalised words of a line, not at the start of a
// sentence, that begin none of the known words and that none of them
// begins: names the speaker made up. Words shorter than four letters are
// too ambiguous to judge.
func strangers(text string, known []string) []string {
	if _, rest, tagged := strings.Cut(text, "] "); tagged && strings.HasPrefix(text, "[") {
		text = rest
	}

	var made []string
	start := true

	for _, word := range strings.Fields(text) {
		runes := []rune(strings.TrimLeft(word, "„«\"("))
		if len(runes) == 0 {
			continue
		}

		if len(runes) > 1 && unicode.IsUpper(runes[0]) && !start {
			for _, folded := range strings.Fields(Fold(string(runes))) {
				if len([]rune(folded)) >= 4 && !familiar(folded, known) {
					made = append(made, strings.TrimRight(string(runes), ".,!?;:”»\")"))

					break
				}
			}
		}

		start = strings.ContainsAny(string(runes[len(runes)-1:]), ".!?;:")
	}

	return made
}

// familiar reports whether a folded word shares its stem with a known one.
func familiar(word string, known []string) bool {
	stem := Stem(word)

	for _, candidate := range known {
		if strings.HasPrefix(candidate, stem) || strings.HasPrefix(fleeting(candidate), stem) {
			return true
		}
	}

	return false
}

// Noteworthy reports whether a keeper's line could hold a new fact worth
// asking the mind about: it names something, with a capital letter not
// at the start of a sentence. "Idę na pole z kolegami" names nothing,
// and a mind asked anyway tends to note it.
func Noteworthy(text string) bool {
	if _, rest, tagged := strings.Cut(text, "] "); tagged && strings.HasPrefix(text, "[") {
		text = rest
	}

	start := true

	for _, word := range strings.Fields(text) {
		runes := []rune(strings.TrimLeft(word, "„«\"("))
		if len(runes) > 1 && unicode.IsUpper(runes[0]) && !start {
			return true
		}

		start = strings.ContainsAny(string(runes[len(runes)-1:]), ".!?;:")
	}

	return false
}

// fallbackFor is the canned line when the model fails: the decision's, or
// for small talk one that fits who is speaking, since a mercenary does
// not "handluje".
func fallbackFor(request NarrateRequest) string {
	if request.Quiet {
		return "Schowaj to. Umowa stoi, więcej nie biorę."
	}

	if request.Decision.Outcome == OutcomeChat {
		switch request.Role {
		case RoleMercenary:
			return "Nie mój interes. Mów o robocie albo o drodze."
		case RoleCompanion:
			return "Może i tak. Idziemy dalej?"
		case RoleWitness:
			return "Nie wiem, co ci na to powiedzieć."
		}
	}

	return request.Decision.Fallback()
}

// fallbackRaw is fallbackFor as a v28 narrator would have written it, with
// slots, for the history the narrator is shown.
func fallbackRaw(request NarrateRequest) string {
	if canned := fallbackFor(request); request.Quiet || canned != request.Decision.Fallback() {
		return canned
	}

	return request.Decision.FallbackSlots()
}

// RawHistory is a history as a v28 narrator is shown it: the keeper's lines
// as it wrote them, with slots, where they were kept so.
func RawHistory(history []Line) []Line {
	out := make([]Line, 0, len(history))
	for _, line := range history {
		if line.Raw != "" {
			line.Text = line.Raw
		}

		out = append(out, line)
	}

	return out
}

// tidy strips what models like to wrap a line in (quotes, emphasis marks,
// markup, the speaker's name before or after it) and keeps its first
// sentences.
func tidy(text, speaker string, sentences int) string {
	return cut(clean(text, speaker), sentences)
}

// clean strips what models like to wrap a line in.
func clean(text, speaker string) string {
	text = markup.ReplaceAllString(text, " ")
	text = strings.Join(strings.Fields(strings.ReplaceAll(text, "*", "")), " ")
	text = strings.TrimPrefix(text, speaker+":")

	for _, dash := range []string{"-", "–", "—"} {
		text = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(strings.TrimSuffix(text, speaker)), dash))
	}

	return strings.Trim(text, " \"„”«»")
}

// cut keeps the first sentences of a line; 0 keeps them all.
func cut(text string, sentences int) string {
	kept := 0

	for index, char := range text {
		if !strings.ContainsRune(".!?…", char) {
			continue
		}

		rest := text[index+len(string(char)):]
		if rest != "" && !strings.HasPrefix(rest, " ") {
			continue
		}

		if kept++; kept == sentences {
			return text[:index+len(string(char))]
		}
	}

	return text
}

// sentences is how long the merchant may talk about this decision.
func (d Decision) sentences() int {
	if d.Outcome == OutcomeChat || d.Outcome == OutcomeScene {
		return chatSentences
	}

	return tradeSentences
}

// namesOK reports whether every required name is in the text: its first
// word (the given name) in some case, so that "u Wędrownego Kupca" and
// "idź do Thorina" pass and "u Wędronowego Kupuca" does not. The rest of
// a name ("Żelazna Broda") a small model may drop; the journal has it.
func namesOK(text string, required []string) bool {
	words := strings.Fields(Fold(text))

	for _, name := range required {
		parts := strings.Fields(Fold(name))
		if len(parts) == 0 {
			continue
		}

		if len(parts[0]) >= minQueryWord && !nameOK(words, parts[0]) {
			return false
		}

		// A one-letter or two-letter given name is told by the rest.
		if len(parts[0]) < minQueryWord && len(parts) > 1 && !nameOK(words, parts[1]) {
			return false
		}
	}

	return true
}

// namesIntact reports that no guarded name is mangled in the text: a word
// that begins like the name ("sebascianrzmusa" for "sebastianrozmus") but
// is not the name in some case gives it away. Names need not appear.
func namesIntact(text string, guarded []string) bool {
	words := strings.Fields(Fold(text))

	for _, name := range guarded {
		parts := strings.Fields(Fold(name))
		if len(parts) == 0 || len(parts[0]) < 5 {
			continue
		}

		part := parts[0]
		for _, word := range words {
			word = strings.Trim(word, ".,!?;:")
			if strings.HasPrefix(word, part[:4]) && len(word) >= len(part)-2 && !nameOK([]string{word}, part) {
				return false
			}
		}
	}

	return true
}

// nameOK reports whether one word of a name is among the words in some
// case: a word starts with the name less its ending, allowing for a
// fleeting e ("Kupiec" → "Kupca", "Kowalec" → "Kowalca").
func nameOK(words []string, part string) bool {
	// A long name loses two letters to its ending, a short one only one:
	// "Thorin" must not pass as "Thoraina".
	cut := 1
	if len(part) >= 7 {
		cut = 2
	}

	stems := []string{part[:max(minQueryWord, len(part)-cut)]}

	switch fled := fleeting(part); {
	case strings.HasSuffix(part, "iec"):
		stems = append(stems, part[:len(part)-3]+"c")
	case fled != part:
		stems = append(stems, fled)
	}

	for _, word := range words {
		for _, stem := range stems {
			if strings.HasPrefix(word, stem) {
				return true
			}
		}
	}

	return false
}

// NumbersOK reports whether every number written in text is one of
// allowed. Numbers from ten up must be written in digits: spelled out they
// cannot be checked, so they are not accepted at all.
func NumbersOK(text string, allowed []int) bool {
	return numbersOK(text, allowed, "")
}

// numbersOK is NumbersOK that lets through spelled-out numbers which are
// part of what the speaker knows, given as folded text ("czterdziesci dni").
func numbersOK(text string, allowed []int, known string) bool {
	for _, word := range strings.Fields(Fold(text)) {
		if spelled(word) && (known == "" || !strings.Contains(known, word[:min(len(word), knownPrefix)])) {
			return false
		}
	}

	for _, match := range digits.FindAllString(text, -1) {
		number, err := strconv.Atoi(match)
		if err != nil {
			return false
		}

		found := false
		for _, value := range allowed {
			found = found || value == number
		}

		if !found {
			return false
		}
	}

	return true
}

// spelled reports whether a folded word is a number from ten up, in any
// grammatical form.
func spelled(word string) bool {
	if contains(spelledWords, word) || numberWords[word] >= 10 {
		return true
	}

	for _, stem := range spelledStems {
		if strings.Contains(word, stem) {
			return true
		}
	}

	return false
}

// numbersIn returns the numbers written in a text.
func numbersIn(text string) []int {
	var numbers []int

	for _, match := range digits.FindAllString(text, -1) {
		if number, err := strconv.Atoi(match); err == nil {
			numbers = append(numbers, number)
		}
	}

	return numbers
}

// Numbers lists the numbers the merchant may mention for this decision:
// the sums, and for several pieces also their count and the price of one.
func (d Decision) Numbers() []int {
	var numbers []int

	switch d.Outcome {
	case OutcomeSold, OutcomeCounter, OutcomeInsulted, OutcomeWalkedAway:
		numbers = []int{d.Offer, d.Price}
	case OutcomeNoGold:
		numbers = []int{d.Offer, d.Price, d.Gold}
	case OutcomeShort:
		numbers = []int{d.Price, 1}
	case OutcomeBought, OutcomeBid:
		numbers = []int{d.Offer, d.Price, d.Gold}
	case OutcomeInfo:
		numbers = append([]int{d.Price, d.Item.Price}, numbersIn(d.Item.Description)...)
	case OutcomeWares:
		for _, ware := range d.Wares {
			numbers = append(numbers, ware.Price)
		}
	}

	if d.Outcome == OutcomeScene {
		return numbersIn(d.Scene)
	}

	if d.Quantity > 1 && len(numbers) > 0 {
		numbers = append(numbers, d.Quantity, d.Item.Price, d.Price/d.Quantity, (d.Price+d.Quantity-1)/d.Quantity)
	}

	return numbers
}

// what names the goods the decision is about, with their count when there
// are several.
func (d Decision) what() string {
	if d.Quantity > 1 {
		return fmt.Sprintf("%d × «%s»", d.Quantity, d.Item.Name)
	}

	return "«" + d.Item.Name + "»"
}

// Brief describes the decision to the narrating model, in Polish.
// The opening sentences of the narrator's instructions for those who are
// not shopkeepers; empty Role in a NarrateRequest means a shopkeeper.
const (
	RoleMercenary = "Jesteś najemnikiem w karczmie osady w grze tekstowej: bohater przysiadł się do ciebie, żeby pogadać albo wynająć cię do drużyny. Niczym nie handlujesz poza własną służbą, a o jej cenie rozstrzyga gra."
	RoleCompanion = "Jesteś towarzyszem bohatera w grze tekstowej: siedzicie razem i rozmawiacie o drodze, walce i świecie. Niczym nie handlujesz."
	RoleWitness   = "Odgrywasz mieszkańca miasteczka w grze detektywistycznej: rozmawiasz z detektywem, który cię zagadnął. Niczym nie handlujesz."
)

// chatBriefs are the briefs of plain talk for those who are not
// shopkeepers. The shopkeeper's brief invites them to recommend wares
// with prices, which sends a mercenary straight back to his wage when he
// was asked about his axe.
// paidMate is the hint for money offered to a companion already in the
// party: the deal was made at the hire, and nothing more is taken.
const paidMate = "Gracz proponuje ci pieniądze albo umowę, ale już jesteś w drużynie i umowa dawno stoi. Nie bierzesz żadnych pieniędzy, nie podajesz kwot i się nie targujesz: zbądź to krótko po swojemu."

var chatBriefs = map[string]string{
	RoleMercenary: "Gracz nie składa oferty, tylko rozmawia albo o coś pyta. Odpowiedz ciekawie, w swojej roli, na to, co powiedział: o swojej broni, rzemiośle, drodze albo świecie. " +
		"O cenie służby mów tylko, gdy o nią pyta. W tej kwestii niczego nie sprzedajesz.",
	RoleCompanion: "Gracz nie składa oferty, tylko rozmawia albo o coś pyta. Odpowiedz ciekawie, w swojej roli, na to, co powiedział. " +
		"Jesteś już w drużynie: nie proponujesz najmu ani zapłaty i nie opisujesz czynów, których nie było; tylko rozmawiasz.",
	RoleWitness: "Gracz nie składa oferty, tylko rozmawia albo o coś pyta. Odpowiedz w swojej roli na to, co powiedział. " +
		"O sprawie mówisz tylko to, co masz w CO WIESZ; niczego nie dopowiadasz i niczym nie handlujesz.",
}

// BriefFor is the brief for somebody in a role: the same as Brief, except
// that plain talk is briefed by the role.
func (d Decision) BriefFor(role string) string {
	if d.v28() {
		return d.briefFor28(role)
	}

	if brief, ok := chatBriefs[role]; ok && d.Outcome == OutcomeChat {
		return brief + " Nastrój twojej postaci: " + string(d.Mood) + "."
	}

	// A mercenary's deal is a hire, not a sale: told to "potwierdź
	// sprzedaż", models confirmed a sale and paid the player.
	if role == RoleMercenary && d.Outcome == OutcomeSold {
		brief := fmt.Sprintf("Gracz płaci ci %s za %s. Umowa stoi: potwierdź, że dołączasz do drużyny. Pieniądze bierzesz ty, nie dajesz.", d.amount(d.Price), d.what())
		if d.Item.Name == WageName {
			// A legend's wage is settled at dawn: nothing changes hands now.
			brief = fmt.Sprintf("Gracz przyjmuje twoją stawkę %s %s za każdy dzień, płatne o świcie; nic z góry. Umowa stoi: potwierdź, że dołączasz do drużyny. Teraz nie bierzesz pieniędzy.", d.what(), d.amount(d.Price))
		}

		return brief + " Nastrój twojej postaci: " + string(d.Mood) + "."
	}

	if role == RoleMercenary {
		if brief := d.hireBrief(); brief != "" {
			return brief + " Nastrój twojej postaci: " + string(d.Mood) + "."
		}
	}

	// A companion who hears "dobra, ruszamy" goes along: no goodbye.
	if role == RoleCompanion && d.Outcome == OutcomeFarewell {
		return "Gracz kończy rozmowę i ruszacie dalej. Odpowiedz jednym krótkim zdaniem jak ktoś, kto idzie z nim w drogę. Nie podawaj żadnych kwot. Nastrój twojej postaci: " + string(d.Mood) + "."
	}

	return d.Brief()
}

// hireBrief is the haggling over a mercenary's service told as such: told
// "Opowiedz krótko o przedmiocie" about «Umowa najmu», models described a
// contract on parchment.
func (d Decision) hireBrief() string {
	service, rate := "twoją służbę", d.amount(d.Price)
	if d.Item.Name == WageName {
		service, rate = "twój dzienny żołd", d.amount(d.Price)+" za każdy dzień, płatne o świcie, nic z góry"
	}

	switch d.Outcome {
	case OutcomeInfo:
		return fmt.Sprintf("Gracz pyta o cenę twojej służby. Twoja aktualna cena: %s. Podaj ją po swojemu i powiedz krótko, co za nią dostanie.", rate)
	case OutcomeCounter:
		return fmt.Sprintf("Gracz proponuje %s za %s. To za mało. Odrzuć ofertę i podaj swoją nową cenę: %s.", d.amount(d.Offer), service, d.amount(d.Price))
	case OutcomeInsulted:
		return fmt.Sprintf("Gracz proponuje śmiesznie niską kwotę %s za %s. To cię uraża. Nie schodzisz z ceny, nadal żądasz %s.", d.amount(d.Offer), service, d.amount(d.Price))
	case OutcomeNoGold:
		return fmt.Sprintf("Gracz chce cię wynająć (twoja cena: %s), ale ma przy sobie tylko %d. Wytknij mu, że go nie stać. Nie dołączasz.", d.amount(d.Price), d.Gold)
	}

	return ""
}

func (d Decision) Brief() string {
	if d.v28() {
		return d.brief28()
	}

	var brief string

	switch outcome := d.Outcome; {
	case outcome == OutcomeSold:
		brief = fmt.Sprintf("Gracz kupuje %s za %s. Transakcja zawarta, potwierdź sprzedaż.", d.what(), d.amount(d.Price))
	case outcome == OutcomeCounter:
		brief = fmt.Sprintf("Gracz zaproponował %s za %s. To za mało. Odrzuć ofertę i podaj swoją nową cenę: %s.", d.amount(d.Offer), d.what(), d.amount(d.Price))
	case outcome == OutcomeInsulted:
		brief = fmt.Sprintf("Gracz zaproponował śmiesznie niską kwotę %s za %s. To cię uraża. Nie obniżasz ceny, nadal żądasz %s.", d.amount(d.Offer), d.what(), d.amount(d.Price))
	case outcome == OutcomeNoGold:
		brief = fmt.Sprintf("Gracz chce kupić %s (twoja cena: %s), ale ma przy sobie tylko %d. Wytknij mu, że go nie stać. Niczego nie sprzedajesz.", d.what(), d.amount(d.Price), d.Gold)
	case outcome == OutcomeShort:
		brief = fmt.Sprintf("Gracz chce kupić %s, ale masz tylko 1 sztukę. Powiedz mu to. Za tę jedną chcesz %s.", d.what(), d.amount(d.Price))
	case outcome == OutcomeUnclear:
		brief = "Nie jest jasne, co i za ile gracz chce kupić. Poproś, żeby powiedział wprost, o który przedmiot chodzi i ile oferuje. Nie podawaj żadnych kwot."
	case outcome == OutcomeInfo:
		brief = fmt.Sprintf("Gracz pyta o %s. Opis: %s Twoja aktualna cena: %s. Opowiedz krótko o przedmiocie i podaj cenę.", d.what(), d.Item.Description, d.amount(d.Price))
	case outcome == OutcomeWares:
		brief = "Gracz pyta, co masz na sprzedaż. " + d.waresBrief()
	case outcome == OutcomeChat && d.Aside:
		brief = "Gracz nie składa oferty, tylko rozmawia albo o coś pyta. Odpowiedz w swojej roli na to, co powiedział. W tej kwestii niczego nie sprzedajesz."
	case outcome == OutcomeChat:
		brief = "Gracz nie składa oferty, tylko rozmawia albo o coś pyta. Odpowiedz ciekawie, w swojej roli, na to, co powiedział. " +
			"Jeśli pyta o towar, możesz polecić coś ze swojego towaru i podać jego cenę z listy. W tej kwestii niczego nie sprzedajesz."
	case outcome == OutcomeFarewell:
		brief = "Gracz się żegna. Pożegnaj go. Nie podawaj żadnych kwot."
	case outcome == OutcomeWalkedAway:
		brief = "Masz dość tej rozmowy. Kończysz ją i odprawiasz gracza. Niczego mu już nie sprzedasz. Nie podawaj żadnych kwot."
	case outcome == OutcomeBought:
		brief = fmt.Sprintf("Gracz sprzedaje ci %s za %s. Transakcja zawarta: płacisz i potwierdzasz.", d.what(), d.amount(d.Price))
	case outcome == OutcomeBid && d.Offer > 0:
		brief = fmt.Sprintf("Gracz chce ci sprzedać %s i żąda %s. To za dużo. Odmów i zaoferuj swoją cenę: %s.", d.what(), d.amount(d.Offer), d.amount(d.Price))
	case outcome == OutcomeBid:
		brief = fmt.Sprintf("Gracz chce ci sprzedać %s. Obejrzyj rzecz i zaoferuj za nią %s; więcej nie dasz.", d.what(), d.amount(d.Price))
	case outcome == OutcomeUnwanted:
		brief = fmt.Sprintf("Gracz chce ci sprzedać %s, ale ty takimi rzeczami nie handlujesz. Odmów i powiedz, czym handlujesz. Nie podawaj żadnych kwot.", d.what())
	case outcome == OutcomeScene:
		return RoundPrefix + withoutDice(d.Scene)
	}

	if d.Quantity > 1 && d.Outcome != OutcomeShort {
		brief += fmt.Sprintf(" Kwoty dotyczą wszystkich %d sztuk razem; pojedyncza sztuka kosztuje u ciebie %d, hurtem jest taniej.", d.Quantity, d.Item.Price)
	}

	return brief + " Nastrój twojej postaci: " + string(d.Mood) + "."
}

// dice are the rolls in a round's log: "(k20: 3 przeciw KP 13)", "(k20: 10)".
var dice = regexp.MustCompile(` ?\(k20: \d+(?: przeciw KP \d+)?\)| ?\(k20: 20, (trafienie krytyczne!)\)`)

// withoutDice drops the rolls from a round's log for the Game Master: the
// player sees them in the log, and the model copied them into the story.
func withoutDice(scene string) string {
	return dice.ReplaceAllStringFunc(scene, func(roll string) string {
		if strings.Contains(roll, "krytyczne") {
			return " (trafienie krytyczne!)"
		}

		return ""
	})
}

// Fallback is the merchant's reply used when no model can provide one. In
// v28 its amounts have their Polish forms ("3 sztuki", "22 złote").
func (d Decision) Fallback() string {
	if d.v28() {
		return Fill(d.fallback28(), d.Slots())
	}

	return d.fallback27()
}

// fallback27 is the canned line of v27, amounts after the currency as the
// world names it.
func (d Decision) fallback27() string {
	switch d.Outcome {
	case OutcomeSold:
		return fmt.Sprintf("Niech będzie. %s za %s i jesteśmy kwita.", d.what(), d.amount(d.Price))
	case OutcomeCounter:
		return fmt.Sprintf("%d? Za mało. Mogę zejść do %s za %s i ani trochę niżej.", d.Offer, d.amount(d.Price), d.what())
	case OutcomeInsulted:
		return fmt.Sprintf("%s? Nie obrażaj mnie. Cena to nadal %d.", d.amount(d.Offer), d.Price)
	case OutcomeNoGold:
		return fmt.Sprintf("Masz przy sobie %s, a %s kosztuje %d. Wróć, gdy będzie cię stać.", d.amount(d.Gold), d.what(), d.Price)
	case OutcomeShort:
		return fmt.Sprintf("«%s» mam tylko 1 sztukę. Za nią chcę %s.", d.Item.Name, d.amount(d.Price))
	case OutcomeUnclear:
		return "Mów jaśniej: który przedmiot i ile za niego dajesz?"
	case OutcomeInfo:
		return fmt.Sprintf("%s. %s Cena: %s.", d.what(), d.Item.Description, d.amount(d.Price))
	case OutcomeWares:
		return d.waresBrief()
	case OutcomeFarewell:
		return "Bywaj. Wiesz, gdzie mnie szukać."
	case OutcomeWalkedAway:
		return "Dość tego. Nie będę tracić na ciebie czasu, zabieraj się stąd."
	case OutcomeBought:
		return fmt.Sprintf("Zgoda. %s za %s, masz tu swoje pieniądze.", d.what(), d.amount(d.Price))
	case OutcomeBid:
		if d.Offer > 0 {
			return fmt.Sprintf("%d? Nie te czasy. Za %s dam %s i to moje ostatnie słowo.", d.Offer, d.what(), d.amount(d.Price))
		}

		return fmt.Sprintf("Pokaż. Hm, za %s mogę dać %s.", d.what(), d.amount(d.Price))
	case OutcomeUnwanted:
		return fmt.Sprintf("%s? Nie skupuję takich rzeczy. Poszukaj kogoś, kto się na tym zna.", d.what())
	case OutcomeScene:
		// A round needs no canned narration: the rules' own lines are shown anyway.
		return ""
	}

	return "Ciekawe rzeczy opowiadasz, ale ja tu handluję."
}

// amount words a sum in the world's currency.
func (d Decision) amount(value int) string {
	return fmt.Sprintf("%d %s", value, d.Currency)
}

func (d Decision) waresBrief() string {
	if len(d.Wares) == 0 {
		return "Nie masz już nic na sprzedaż."
	}

	wares := make([]string, 0, len(d.Wares))
	for _, ware := range d.Wares {
		wares = append(wares, fmt.Sprintf("«%s» za %s", ware.Name, d.amount(ware.Price)))
	}

	return "Na sprzedaż: " + strings.Join(wares, ", ") + "."
}
