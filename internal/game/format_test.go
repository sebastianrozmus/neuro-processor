package game

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sebastianrozmus/neuro-processor/internal/plural"
	"github.com/sebastianrozmus/neuro-processor/internal/speech"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// counter28 is a counter-offer for three pieces in the v28 format.
func counter28() Decision {
	return Decision{
		Outcome: OutcomeCounter, Item: Ware{Name: "Bosak", Price: 40}, Quantity: 3, Offer: 22, Price: 112,
		Mood: MoodCalm, Currency: "złotych", Format: FormatV28,
	}
}

func slotNames(slots []Slot) []string {
	names := make([]string, 0, len(slots))
	for _, slot := range slots {
		names = append(names, slot.Name+"="+slot.Text)
	}

	return names
}

func TestSlotsOfADecision(t *testing.T) {
	got := strings.Join(slotNames(counter28().Slots()), " | ")
	want := "cena=112 złotych | oferta=22 złote | sztuki=3 sztuki | cena_szt=40 złotych | rabat=8 złotych"
	if got != want {
		t.Errorf("slots = %q, want %q", got, want)
	}

	wage := Decision{Outcome: OutcomeInfo, Item: Ware{Name: WageName, Price: 15}, Quantity: 1, Price: 15, Currency: "kapsli", Format: FormatV28}
	if got := slotNames(wage.Slots()); len(got) != 1 || got[0] != "dniowka=15 kapsli" {
		t.Errorf("a wage: %q", got)
	}

	wares := Decision{Outcome: OutcomeWares, Currency: "szt. złota", Format: FormatV28, Wares: []Ware{{Name: "Kurtka z Pontonu", Price: 22}, {Name: "Miecz", Price: 1}}}
	if got := strings.Join(slotNames(wares.Slots()), " | "); got != "cena:kurtka_z_pontonu=22 sztuki złota | cena:miecz=1 sztukę złota" {
		t.Errorf("wares: %q", got)
	}

	if slots := (Decision{Outcome: OutcomeChat, Format: FormatV28}).Slots(); len(slots) != 0 {
		t.Errorf("small talk has slots: %v", slots)
	}
}

func TestV28BriefHasSlotsAndNoAmounts(t *testing.T) {
	digit := regexp.MustCompile(`\d`)

	for _, outcome := range []Outcome{OutcomeSold, OutcomeCounter, OutcomeInsulted, OutcomeNoGold, OutcomeShort, OutcomeInfo, OutcomeWares, OutcomeBought, OutcomeBid} {
		decision := counter28()
		decision.Outcome, decision.Gold = outcome, 30
		decision.Wares = []Ware{{Name: "Bosak", Price: 40}}

		for _, role := range []string{"", RoleMercenary} {
			brief := decision.BriefFor(role)
			if digit.MatchString(brief) {
				t.Errorf("%s/%q: a number in the brief: %q", outcome, role, brief)
			}

			request := NarrateRequest{Decision: decision, Role: role}
			if unknown := unknownSlots(brief, request.slots()); len(unknown) > 0 {
				t.Errorf("%s/%q: the brief names slots it does not give: %v in %q", outcome, role, unknown, brief)
			}
		}
	}

	line := (NarrateRequest{Decision: counter28()}).SlotLine()
	if !strings.Contains(line, "{cena} to twoja nowa cena, za wszystkie sztuki razem") || !strings.Contains(line, "{oferta} to kwota, którą proponuje gracz") {
		t.Errorf("slot line = %q", line)
	}

	if line := (NarrateRequest{Decision: counter28(), Quiet: true}).SlotLine(); line != "" {
		t.Errorf("a quiet reply is offered slots: %q", line)
	}

	v27 := counter28()
	v27.Format = FormatV27
	if (NarrateRequest{Decision: v27}).SlotLine() != "" || !strings.Contains(v27.Brief(), "22 złotych") {
		t.Errorf("v27 got slots: %q", v27.Brief())
	}
}

func TestV28FallbacksAreInflected(t *testing.T) {
	if got, want := counter28().Fallback(), "22 złote? Za mało. Mogę zejść do 112 złotych za 3 sztuki «Bosak» i ani trochę niżej."; got != want {
		t.Errorf("fallback = %q, want %q", got, want)
	}

	short := Decision{Outcome: OutcomeShort, Item: Ware{Name: "Napar", Price: 24}, Quantity: 4, Price: 24, Currency: "koron", Format: FormatV28}
	if got, want := short.Fallback(), "Mam tylko jedną sztukę «Napar». Za nią chcę 24 korony."; got != want {
		t.Errorf("short = %q, want %q", got, want)
	}

	for _, outcome := range []Outcome{OutcomeSold, OutcomeCounter, OutcomeInsulted, OutcomeNoGold, OutcomeShort, OutcomeUnclear, OutcomeInfo, OutcomeWares,
		OutcomeChat, OutcomeFarewell, OutcomeWalkedAway, OutcomeBought, OutcomeBid, OutcomeUnwanted} {
		decision := counter28()
		decision.Outcome, decision.Gold, decision.Wares = outcome, 13, []Ware{{Name: "Bosak", Price: 40}}

		if line := decision.Fallback(); strings.ContainsAny(line, "{}") {
			t.Errorf("%s: unfilled slot in %q", outcome, line)
		}

		// The canned line with slots is one the checks let through, so an
		// offline narrator passes.
		reply, err := NarrateReply(context.Background(), &scriptedNarrator{replies: []string{decision.FallbackSlots()}}, NarrateRequest{Decision: decision}, nil)
		if err != nil || reply.Text != "[spokój] "+decision.Fallback() {
			t.Errorf("%s: canned line refused: %q, %v", outcome, reply.Text, err)
		}
	}
}

func TestV28ReplyIsFilledAndVoicedByTheRules(t *testing.T) {
	narrator := &scriptedNarrator{replies: []string{"[gniew] {oferta}? Za mało. Chcę {cena}, ani grosza mniej."}}

	reply, err := NarrateReply(context.Background(), narrator, NarrateRequest{Decision: counter28()}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if want := "[spokój] 22 złote? Za mało. Chcę 112 złotych, ani grosza mniej."; reply.Text != want {
		t.Errorf("text = %q, want %q", reply.Text, want)
	}

	if want := "{oferta}? Za mało. Chcę {cena}, ani grosza mniej."; reply.Raw != want {
		t.Errorf("raw = %q, want %q", reply.Raw, want)
	}

	// The price of one piece is the price quoted too, spaces in braces forgiven.
	narrator = &scriptedNarrator{replies: []string{"Sztuka po { Cena_Szt }, hurtem taniej."}}
	if reply, err := NarrateReply(context.Background(), narrator, NarrateRequest{Decision: counter28()}, nil); err != nil || reply.Text != "[spokój] Sztuka po 40 złotych, hurtem taniej." {
		t.Errorf("a piece's price: %q, %v", reply.Text, err)
	}
}

func TestV28RefusesNumbersAndUnknownSlots(t *testing.T) {
	for _, test := range []struct {
		name, line, reason, correction string
	}{
		{"digits", "Chcę 112 złotych.", reasonNumbers, "zamiast slotu"},
		{"unknown slot", "Chcę {kwota}.", reasonSlots, "{kwota}"},
		{"stray brace", "Chcę {cena.", reasonSlots, "nawias klamrowy"},
		{"no price", "Za mało, dorzuć coś.", reasonPrice, "slot {cena}"},
	} {
		narrator := &scriptedNarrator{replies: []string{test.line, "Za mało. Chcę {cena}."}}
		reply, err := NarrateReply(context.Background(), narrator, NarrateRequest{Decision: counter28()}, nil)

		var rejection *Rejection
		if err != nil || narrator.calls != 2 || reply.Text != "[spokój] Za mało. Chcę 112 złotych." {
			t.Errorf("%s: %q, %v after %d calls", test.name, reply.Text, err, narrator.calls)
		}

		if errors.As(err, &rejection) || !strings.Contains(narrator.corrections[1], test.correction) {
			t.Errorf("%s: correction %q", test.name, narrator.corrections[1])
		}

		// Refused twice, the canned line is said, inflected and voiced.
		narrator = &scriptedNarrator{replies: []string{test.line}}
		reply, err = NarrateReply(context.Background(), narrator, NarrateRequest{Decision: counter28()}, nil)
		if !errors.As(err, &rejection) || rejection.Attempts[0].Reason != test.reason || reply.Text != "[spokój] "+counter28().Fallback() {
			t.Errorf("%s: %q, %v", test.name, reply.Text, err)
		}
	}

	// Numbers the speaker knows stay numbers.
	known := NarrateRequest{Decision: counter28(), Lore: "Schron 7 stoi za rzeką."}
	if reply, err := NarrateReply(context.Background(), &scriptedNarrator{replies: []string{"Chcę {cena}, jak w Schronie 7."}}, known, nil); err != nil {
		t.Errorf("a number of the lore: %q, %v", reply.Text, err)
	}
}

func TestV28PriceNobodyAskedFor(t *testing.T) {
	// Sent away, the keeper names no amount; a slot of one is an unasked
	// price: the narrator is told so and tries again, and after the last
	// try the canned line is said.
	away := counter28()
	away.Outcome = OutcomeWalkedAway

	narrator := &scriptedNarrator{replies: []string{"Za {cena} to sobie szukaj frajera.", "Wynocha, frajerze."}}
	reply, err := NarrateReply(context.Background(), narrator, NarrateRequest{Decision: away}, nil)
	if err != nil || reply.Text != "[spokój] Wynocha, frajerze." || narrator.corrections[1] != v28UnaskedCorrection {
		t.Errorf("an unasked slot corrected: %q, %v, %q", reply.Text, err, narrator.corrections)
	}

	var rejection *Rejection
	reply, err = NarrateReply(context.Background(), &scriptedNarrator{replies: []string{"Za {cena} to sobie szukaj frajera."}}, NarrateRequest{Decision: away}, nil)
	if !errors.As(err, &rejection) || rejection.Kept || rejection.Attempts[0].Reason != reasonUnaskedSlot || reply.Text != "[spokój] "+away.Fallback() {
		t.Errorf("an unasked slot: %q, %v", reply.Text, err)
	}

	// A mercenary in small talk is not offered his fee, though his lore
	// names it by its slot: written anyway, it is corrected, then canned.
	fee := WareSlots([]Ware{{Name: HireName, Price: 85}}, plural.Of("koron"))
	chat := NarrateRequest{Decision: Decision{Outcome: OutcomeChat, Format: FormatV28, Currency: "koron"}, Role: RoleMercenary, Slots: fee}
	if line := chat.SlotLine(); strings.Contains(line, "umowa_najmu") {
		t.Errorf("the fee offered in small talk: %q", line)
	}

	narrator = &scriptedNarrator{replies: []string{"Za {cena:umowa_najmu} pójdę."}}
	if reply, err := NarrateReply(context.Background(), narrator, chat, nil); !errors.As(err, &rejection) || rejection.Kept || narrator.calls != 2 ||
		rejection.Attempts[0].Reason != reasonUnaskedSlot || reply.Text != "[spokój] Nie mój interes. Mów o robocie albo o drodze." {
		t.Errorf("the fee in small talk: %q, %v", reply.Text, err)
	}

	if _, err := NarrateReply(context.Background(), &scriptedNarrator{replies: []string{"Za {cena} pójdę."}}, chat, nil); !errors.As(err, &rejection) || rejection.Attempts[0].Reason != reasonSlots {
		t.Errorf("an unknown slot in small talk: %v", err)
	}
}

func TestV28ModelSeesNoAmounts(t *testing.T) {
	realm := testRealm(t)
	realm.SetFormat(FormatV28, nil)

	hero := enlist(realm, "Ala")
	do(realm, hero, "idź do zbrojowni")

	_, request, _ := realm.Haggle(hero, "jaką masz najlepszą zbroję?", Intent{Action: ActionChat})
	if !strings.Contains(request.Hint, "«Kaftan» {cena:kaftan}") || !strings.Contains(request.Lore, "«Kij» {cena:kij}") {
		t.Errorf("hint %q / lore %q", request.Hint, request.Lore)
	}

	amount := regexp.MustCompile(`» \d`)
	if amount.MatchString(request.Hint) || amount.MatchString(request.Lore) {
		t.Errorf("an amount for the model: %q / %q", request.Hint, request.Lore)
	}

	// The world's own forms of its currency fill the slots.
	realm.world.CurrencyForms = []string{"kapselek", "kapselek", "kapselki", "kapselków"}
	_, request, _ = realm.Haggle(hero, "co polecasz?", Intent{Action: ActionChat})
	for _, slot := range request.slots() {
		if slot.Money && !strings.Contains(slot.Text, "kapsel") {
			t.Errorf("slot %+v not in the world's forms", slot)
		}
	}

	// The keeper's past lines are kept as written, slots and all, for the
	// narrator; the rest sees them filled in.
	realm.HaggleRememberReply(hero, "ile?", Reply{Text: "[kpina] Kij za 12 kapselków.", Raw: "Kij za {cena:kij}."})
	history := realm.session(hero).History()
	if last := history[len(history)-1]; last.Text != "Kij za 12 kapselków." || last.Raw != "Kij za {cena:kij}." || RawHistory(history)[len(history)-1].Text != "Kij za {cena:kij}." {
		t.Errorf("history = %+v", last)
	}
}

func TestV28LengthBudget(t *testing.T) {
	decision := Decision{Outcome: OutcomeChat, Format: FormatV28}
	if got := decision.Limit(); got != "Długość odpowiedzi: od jednego do trzech zdań." {
		t.Errorf("default limit = %q", got)
	}

	decision.Sentences = world.Sentences{2, 6}
	if got := decision.Limit(); got != "Długość odpowiedzi: od dwóch do sześciu zdań." {
		t.Errorf("storyteller's limit = %q", got)
	}

	decision.Sentences = world.Sentences{2, 2}
	if got := decision.Limit(); got != "Długość odpowiedzi: dwa zdania." {
		t.Errorf("exact limit = %q", got)
	}

	decision.Sentences = world.Sentences{5, 1}
	if got := decision.Limit(); got != "Długość odpowiedzi: od jednego do trzech zdań." {
		t.Errorf("a broken budget = %q", got)
	}

	if (Decision{Outcome: OutcomeChat}).Limit() != ReplyLimit || (Decision{Outcome: OutcomeScene, Format: FormatV28}).Limit() != ReplyLimit {
		t.Error("v27 and fights keep their limit")
	}

	// Five sentences of a [1, 3] speaker pass whole; ten are cut to nine.
	five := "Raz. Dwa. Trzy. Cztery. Pięć."
	if got := tidy28("[kpina] "+five, "Kowal", nil); got != five {
		t.Errorf("tidy28 cut a line within the cap: %q", got)
	}

	ten := five + " Sześć. Siedem. Osiem. Dziewięć. Dziesięć."
	if got := tidy28(ten, "Kowal", nil); got != "Raz. Dwa. Trzy. Cztery. Pięć. Sześć. Siedem. Osiem. Dziewięć." {
		t.Errorf("tidy28 = %q", got)
	}
}

func TestV28SlotsAreNoRepeatedWords(t *testing.T) {
	// The same ware's price said twice is no parroting: slots are no words.
	wares := Decision{Outcome: OutcomeChat, Format: FormatV28, Currency: "złotych"}
	slots := WareSlots([]Ware{{Name: "Miecz", Price: 30}, {Name: "Tarcza", Price: 20}}, plural.Of("złotych"))
	history := []Line{{Player: true, Text: "co masz?"}, {Text: "Miecz po {cena:miecz}, dobra stal."}, {Player: true, Text: "a tarcza?"}}
	request := NarrateRequest{Decision: wares, History: history, Slots: slots, Text: "a tarcza?"}

	narrator := &scriptedNarrator{replies: []string{"Tarcza {cena:tarcza}, a miecz nadal {cena:miecz}."}}
	if reply, err := NarrateReply(context.Background(), narrator, request, nil); err != nil || narrator.calls != 1 {
		t.Errorf("a slot said again counted as a repeat: %q, %v after %d calls", reply.Raw, err, narrator.calls)
	}

	if got := phrases("Miecz po {cena:miecz} dobra stal", 4); len(got) != 0 {
		t.Errorf("a run of words through a slot: %q", got)
	}

	// Four words of the speaker's own around a slot still are.
	narrator = &scriptedNarrator{replies: []string{"Miecz po {cena:miecz}, dobra stal z kuźni.", "Tarcza {cena:tarcza}."}}
	history[1].Text = "Mówię ci, dobra stal z kuźni, miecz {cena:miecz}."
	if _, err := NarrateReply(context.Background(), narrator, request, nil); err != nil || narrator.calls != 2 || !strings.Contains(narrator.corrections[1], "dobra stal z kuzni") {
		t.Errorf("a real repeat let through: %v after %d calls, %q", err, narrator.calls, narrator.corrections)
	}
}

func TestV28HintNumbersThatAreNoMoney(t *testing.T) {
	// A witness may tell the hour the hint gives.
	witness := NarrateRequest{
		Decision: Decision{Outcome: OutcomeChat, Format: FormatV28, Currency: "talarów"}, Role: RoleWitness,
		Hint: "Widziałeś, jak ktoś wychodził o 22:15 tylnymi drzwiami.",
	}
	if reply, err := NarrateReply(context.Background(), &scriptedNarrator{replies: []string{"Około 22:15 ktoś wyszedł tyłem."}}, witness, nil); err != nil {
		t.Errorf("the hour of the hint refused: %q, %v", reply.Text, err)
	}

	// A number not in the hint is still refused.
	narrator := &scriptedNarrator{replies: []string{"Około 23:40 ktoś wyszedł.", "Ktoś wyszedł tyłem."}}
	if _, err := NarrateReply(context.Background(), narrator, witness, nil); err != nil || narrator.calls != 2 {
		t.Errorf("a made-up hour let through: %v after %d calls", err, narrator.calls)
	}

	// Money in a hint stays a slot: next to the currency, after "za", or a
	// sum of the decision.
	for hint, want := range map[string][]int{
		"Kowal wziął za to 40 talarów, o 7 rano.": {7},
		"Słyszałeś, że płacą po 15 za skórę.":     nil,
		"Ma 3 dzieci i dług 50 talarów.":          {3},
		"Cena {cena}, a sklep otwierają o 8.":     {8},
		"Gracz zaproponował 22.":                  nil,
	} {
		got := hintNumbers(hint, "talarów", []int{22, 112})
		if !slices.Equal(got, want) {
			t.Errorf("hintNumbers(%q) = %v, want %v", hint, got, want)
		}
	}

	// A ware's price in a hint is money too, though nothing marks it.
	chat := NarrateRequest{
		Decision: Decision{Outcome: OutcomeChat, Format: FormatV28, Currency: "kapsli"}, Hint: "Na zatrucie masz Wywar z Szaleju 15 (mocny).",
		Slots: WareSlots([]Ware{{Name: "Wywar z Szaleju", Price: 15}}, plural.Of("kapsli")),
	}
	narrator = &scriptedNarrator{replies: []string{"Wywar z Szaleju, 15 i twój.", "Wywar z Szaleju, {cena:wywar_z_szaleju} i twój."}}
	if _, err := NarrateReply(context.Background(), narrator, chat, nil); err != nil || narrator.calls != 2 {
		t.Errorf("a ware's price of the hint in digits let through: %v after %d calls", err, narrator.calls)
	}

	shop := NarrateRequest{Decision: counter28(), Hint: "Płacą tu po 40 za bosak."}
	narrator = &scriptedNarrator{replies: []string{"Za mało, po 40 to na targu. Chcę {cena}.", "Za mało. Chcę {cena}."}}
	if _, err := NarrateReply(context.Background(), narrator, shop, nil); err != nil || narrator.calls != 2 {
		t.Errorf("money of the hint in digits let through: %v after %d calls", err, narrator.calls)
	}
}

func TestSlotStream(t *testing.T) {
	var got strings.Builder

	stream := &slotStream{deliver: func(piece string) { got.WriteString(piece) }, tag: "gniew", slots: counter28().Slots()}
	for _, piece := range []string{" [kpi", "na] Za {ce", "na} i", " ani {ofer", "ta}! Basta."} {
		stream.write(piece)

		if strings.Contains(got.String(), "{") || strings.Contains(got.String(), "kpina") {
			t.Errorf("raw piece delivered: %q", got.String())
		}
	}

	if want := "[gniew] Za 112 złotych i ani 22 złote! Basta."; got.String() != want {
		t.Errorf("streamed %q, want %q", got.String(), want)
	}
}

// moodDirector directs every line in one emotion.
type moodDirector speech.Emotion

func (d moodDirector) Direct(_ context.Context, _, _ string, _ speech.Emotion) (speech.Direction, bool) {
	return speech.Direction{Emotion: speech.Emotion(d)}, true
}

func TestV28VoiceComesFromTheRules(t *testing.T) {
	for mood, want := range map[Mood]string{MoodPleased: "radość", MoodCalm: "spokój", MoodImpatient: "kpina", MoodAnnoyed: "gniew", MoodOffended: "gniew", "": "spokój"} {
		if got := mood.Tag(); got != want {
			t.Errorf("%q: tag %q, want %q", mood, got, want)
		}
	}

	offended := NarrateRequest{Decision: Decision{Outcome: OutcomeChat, Mood: MoodOffended, Format: FormatV28}}

	// A director may pick the voice, but not one the mood contradicts.
	offended.Director = moodDirector("kpina")
	if got := offended.voiced(context.Background(), "Wynocha."); got != "[kpina] Wynocha." {
		t.Errorf("directed = %q", got)
	}

	offended.Director = moodDirector("radość")
	if got := offended.voiced(context.Background(), "Wynocha."); got != "[gniew] Wynocha." {
		t.Errorf("contradicting direction = %q", got)
	}
}

func TestRealmStampsTheFormat(t *testing.T) {
	realm := testRealm(t)
	realm.world.Shops[0].Sentences = world.Sentences{2, 6}
	realm.SetFormat(FormatV28, nil)

	hero := enlist(realm, "Ala")
	do(realm, hero, "idź do zbrojowni")

	_, request, ok := realm.Haggle(hero, "co polecasz?", Intent{Action: ActionChat})
	if !ok || request.Decision.Format != FormatV28 || request.Decision.Limit() != "Długość odpowiedzi: od dwóch do sześciu zdań." {
		t.Fatalf("request = %+v", request.Decision)
	}

	if line := request.SlotLine(); !strings.Contains(line, "{cena:kij} to cena «Kij» za sztukę") {
		t.Errorf("a keeper's wares as slots: %q", line)
	}

	// The talk goes on without the voice tag the game put in front.
	realm.HaggleRemember(hero, "co polecasz?", "[kpina] Kij za 12 kapsli.")
	if history := realm.session(hero).History(); history[len(history)-1].Text != "Kij za 12 kapsli." {
		t.Errorf("history = %+v", history)
	}

	// Wounds are told by a slot, not by numbers.
	realm.players[hero].hp = 5
	if _, request, _ = realm.Haggle(hero, "jestem ranny, zerkniesz?", Intent{Action: ActionChat}); !strings.Contains(request.Hint, "{zdrowie}") ||
		!strings.Contains(request.SlotLine(), "{zdrowie} to zdrowie gracza") {
		t.Errorf("wounds: %q / %q", request.Hint, request.SlotLine())
	}

	// v27, the default, is stamped too and changes nothing.
	realm.SetFormat(FormatV27, nil)
	if _, request, _ = realm.Haggle(hero, "co polecasz?", Intent{Action: ActionChat}); request.Decision.Limit() != ReplyLimit || len(request.Slots) != 0 {
		t.Errorf("v27 request = %+v", request)
	}
}
