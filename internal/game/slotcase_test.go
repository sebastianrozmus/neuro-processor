package game

import (
	"strings"
	"testing"

	"github.com/sebastianrozmus/neuro-processor/internal/plural"
)

// brzdek is an invented currency with its oblique forms, as a world would
// list them in currency_case_forms.
var brzdekCases = map[string][]string{
	"dop": {"brzdęka", "brzdęków"}, "cel": {"brzdękowi", "brzdękom"},
	"narz": {"brzdękiem", "brzdękami"}, "msc": {"brzdęku", "brzdękach"},
}

func brzdek(t *testing.T) plural.Forms {
	t.Helper()

	cases, ok := plural.CasesFromMap(brzdekCases)
	if !ok {
		t.Fatal("brzdek has no cases")
	}

	return plural.New("brzdęk", "brzdęk", "brzdęki", "brzdęków").WithCases(&cases)
}

func TestCaseBefore(t *testing.T) {
	for _, test := range []struct {
		before string
		want   plural.Case
	}{
		{"Zejdę do ", plural.Genitive},
		{"Mniej niż od ", plural.Genitive},
		{"Nie ruszę się bez ", plural.Genitive},
		{"Nie dam ", plural.Genitive},
		{"Nie dam ci ", plural.Genitive},
		{"Nie zapłacę ", plural.Genitive},
		{"Brakuje ci ", plural.Genitive},
		{"Przy ", plural.Locative},
		{"Zostaję przy ", plural.Locative},
		{"Mówimy o ", plural.Locative},
		{"Targujemy się o ", plural.Accusative},
		{"Wróć razem z ", plural.Instrumental},
		{"Przyszedłeś z ", plural.Accusative},
		{"Stoję przed ", plural.Instrumental},
		{"Dzięki ", plural.Dative},
		{"Oddam za ", plural.Accusative},
		{"Daj mi ", plural.Accusative},
		{"Biorę po ", plural.Accusative},
		{"Kosztuje ", plural.Accusative},
		{"To nie jest ", plural.Accusative},
		{"Nie, ", plural.Accusative},
		{"Do, ", plural.Accusative},
		{"", plural.Accusative},
		{"{cena} albo do ", plural.Genitive},
		{"{cena} ", plural.Accusative},
		{"ZEJDĘ DO ", plural.Genitive},
	} {
		if got := caseBefore(test.before); got != test.want {
			t.Errorf("%q: got case %d, want %d", test.before, got, test.want)
		}
	}
}

// The table of the proposal: 1, 2, 5, 12, 22 and 142 after "do", "przy",
// "z", "za" and "nie dam".
func TestFillPutsTheAmountInItsCase(t *testing.T) {
	forms := brzdek(t)
	want := map[string][]string{
		"Zejdę do {cena}.":       {"1 brzdęka", "2 brzdęków", "5 brzdęków", "12 brzdęków", "22 brzdęków", "142 brzdęków"},
		"Zostanę przy {cena}.":   {"1 brzdęku", "2 brzdękach", "5 brzdękach", "12 brzdękach", "22 brzdękach", "142 brzdękach"},
		"Przyjdź z {cena}.":      {"1 brzdęk", "2 brzdęki", "5 brzdęków", "12 brzdęków", "22 brzdęki", "142 brzdęki"},
		"Oddam za {cena}.":       {"1 brzdęk", "2 brzdęki", "5 brzdęków", "12 brzdęków", "22 brzdęki", "142 brzdęki"},
		"Nie dam {cena}.":        {"1 brzdęka", "2 brzdęków", "5 brzdęków", "12 brzdęków", "22 brzdęków", "142 brzdęków"},
		"Wraz z {cena} w sakwie": {"1 brzdękiem", "2 brzdękami", "5 brzdękami", "12 brzdękami", "22 brzdękami", "142 brzdękami"},
	}

	for line, forms28 := range want {
		for index, n := range []int{1, 2, 5, 12, 22, 142} {
			slots := []Slot{countSlot(slotPrice, "", forms, n, true)}
			if got := Fill(line, slots); !strings.Contains(got, " "+forms28[index]) {
				t.Errorf("%q with %d: got %q, want %q", line, n, got, forms28[index])
			}
		}
	}

	// Two slots in one line each get their own case.
	slots := []Slot{countSlot(slotPrice, "", forms, 142, true), countSlot(slotOffer, "", forms, 3, true)}
	if got := Fill("Zejdę z {oferta} do {cena}, nie dam {cena}.", slots); got != "Zejdę z 3 brzdęki do 142 brzdęków, nie dam 142 brzdęków." {
		t.Errorf("two slots: %q", got)
	}
}

// Forms without the oblique cases, the switch off or a world without them,
// fill as before: in the accusative.
func TestFillWithoutCasesKeepsTheAccusative(t *testing.T) {
	plain := plural.New("brzdęk", "brzdęk", "brzdęki", "brzdęków")
	slots := []Slot{countSlot(slotPrice, "", plain, 142, true)}

	if got := Fill("Zejdę do {cena}.", slots); got != "Zejdę do 142 brzdęki." {
		t.Errorf("got %q", got)
	}

	// A slot made by hand, with text only, goes in as it is.
	if got := Fill("Przy {zdrowie}.", []Slot{HealthSlot(3, 10)}); got != "Przy 3 z 10." {
		t.Errorf("health: %q", got)
	}
}

// The stream fills slots the same way as a whole line.
func TestSlotStreamFillsTheCase(t *testing.T) {
	var out strings.Builder
	stream := &slotStream{deliver: func(piece string) { out.WriteString(piece) }, tag: "spokój", slots: []Slot{countSlot(slotPrice, "", brzdek(t), 22, true)}}

	for _, piece := range []string{"Zejdę ", "do {ce", "na}", " i ani grosza mniej."} {
		stream.write(piece)
	}

	if got := out.String(); got != "[spokój] Zejdę do 22 brzdęków i ani grosza mniej." {
		t.Errorf("stream: %q", got)
	}
}

func TestRealmFillsSlotsByCaseOnlyWhenAsked(t *testing.T) {
	realm := testRealm(t)
	realm.SetFormat(FormatV28, nil)
	realm.world.Currency = "brzdęków"
	realm.world.CurrencyForms = []string{"brzdęk", "brzdęk", "brzdęki", "brzdęków"}
	realm.world.CurrencyCaseForms = brzdekCases

	hero := enlist(realm, "Ala")
	do(realm, hero, "idź do zbrojowni")

	fill := func() (string, int) {
		_, request, _ := realm.Haggle(hero, "co polecasz?", Intent{Action: ActionChat})
		for _, slot := range request.slots() {
			if slot.Money && strings.HasPrefix(slot.Name, slotWarePrefix) {
				return Fill("Nie zejdę do {"+slot.Name+"}.", request.slots()), slot.Amount
			}
		}

		t.Fatal("no ware slot")

		return "", 0
	}

	if got, price := fill(); got != "Nie zejdę do "+plural.New("brzdęk", "brzdęk", "brzdęki", "brzdęków").Count(price)+"." {
		t.Errorf("switch off should keep the accusative: %q", got)
	}

	realm.SetSlotCases(true)
	if got, price := fill(); got != "Nie zejdę do "+brzdek(t).CountIn(plural.Genitive, price)+"." {
		t.Errorf("switch on: %q", got)
	}

	// Without currency_case_forms an unknown currency stays in the
	// accusative even with the switch on.
	realm.world.CurrencyCaseForms = nil
	_, request, _ := realm.Haggle(hero, "co polecasz?", Intent{Action: ActionChat})
	if request.Decision.CurrencyCases != nil {
		t.Errorf("an unknown currency should have no cases: %+v", request.Decision.CurrencyCases)
	}

	// A known one has them from the table.
	realm.world.Currency, realm.world.CurrencyForms = "koron", nil
	_, request, _ = realm.Haggle(hero, "co polecasz?", Intent{Action: ActionChat})
	if request.Decision.CurrencyCases == nil || request.Decision.CurrencyCases.Gen[1] != "koron" {
		t.Errorf("koron should come from the table: %+v", request.Decision.CurrencyCases)
	}
}
