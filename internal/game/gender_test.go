package game

import (
	"slices"
	"strings"
	"testing"
)

// The mood in a v28 brief is told in the speaker's gender: "obrażona" from
// the moods' own spelling was copied by men (run39 review, 20). A keeper
// with no name is told by the card (58); v27 briefs stay as they were.
func TestMoodFollowsTheSpeakersGender(t *testing.T) {
	cases := []struct {
		name, persona string
		format        Format
		want          string
	}{
		{"Bogdan Kowal", "Kowal.", FormatV28, "Nastrój twojej postaci: obrażony."},
		{"Jagna", "Zielarka.", FormatV28, "Nastrój twojej postaci: obrażona."},
		{"", "Siedemdziesięcioletni zaklinacz, wyniosły.", FormatV28, "Nastrój twojej postaci: obrażony."},
		{"", "Nastoletnia hakerka.", FormatV28, "Nastrój twojej postaci: obrażona."},
		{"Bogdan Kowal", "Kowal.", FormatV27, "Nastrój twojej postaci: obrażona."},
	}

	for _, test := range cases {
		request := NarrateRequest{
			Merchant: Merchant{Name: test.name, Persona: test.persona},
			Decision: Decision{Outcome: OutcomeChat, Mood: MoodOffended, Format: test.format},
		}

		if brief := request.Brief(); !strings.Contains(brief, test.want) {
			t.Errorf("%q (%s): brief %q misses %q", test.name+test.persona, test.format, brief, test.want)
		}
	}
}

// The client hires, the detective is hired: each word in its own gender
// (run39 review, 20: "wynajął go" said of Marta).
func TestHiredByTakesBothGenders(t *testing.T) {
	cases := []struct {
		she    bool
		client string
		want   string
	}{
		{false, "sołtys Kazimierz", "wynajął go"},
		{true, "sołtys Kazimierz", "wynajął ją"},
		{true, "Wdowa Halina", "wynajęła ją"},
		{false, "Wdowa Halina", "wynajęła go"},
	}

	for _, test := range cases {
		if got := hiredBy(test.she, test.client); got != test.want {
			t.Errorf("hiredBy(%t, %q) = %q, want %q", test.she, test.client, got, test.want)
		}
	}
}

// A heroine's wounds are told in her gender (run39 review, 8).
func TestWoundsInTheHerosGender(t *testing.T) {
	realm := testRealm(t)
	hero := realm.players[enlist(realm, "Kasia")]
	hero.hp = 1

	if hint, ok := realm.wounds(hero, "ale mnie boli ramię"); !ok || !strings.Contains(hint, "jest ciężko ranna") {
		t.Errorf("wounds = %q, %t", hint, ok)
	}
}

// A nick typed lower-case is a name in the lore, and a lower-case
// heroine's name still tells her gender (run39 review, 69).
func TestPlayersNameIsCapitalisedInTheLore(t *testing.T) {
	if got := called("kasia"); got != "Kasia" {
		t.Errorf("called = %q", got)
	}

	if got := called("żaneta"); got != "Żaneta" {
		t.Errorf("called = %q", got)
	}

	realm := testRealm(t)
	hero := realm.players[enlist(realm, "kasia")]
	hero.hp = 1

	if lore := realm.lore(hero, nil); !strings.Contains(lore, "Twój rozmówca: Kasia, ciężko ranna.") {
		t.Errorf("lore: %s", lore)
	}
}

// Deeds from before the talk are told as past, in the speaker's gender: a
// mercenary left unpaid walked out, and owes nothing now (run39 review, 33).
func TestDeedLinesTellThePast(t *testing.T) {
	greedy := temper{greed: 0.9}

	cases := []struct {
		event    Event
		feminine bool
		want     string
	}{
		{EventWageUnpaid, true, "Gracz nie zapłacił ci kiedyś żołdu, więc odeszłaś z jego drużyny"},
		{EventWageUnpaid, false, "więc odszedłeś z jego drużyny"},
		{EventQuestDone, false, "Gracz wykonał już kiedyś twoje zlecenie — jesteś mu wdzięczny."},
		{EventGenerous, true, "Gracz kupił już kiedyś u ciebie bez targowania"},
	}

	for _, test := range cases {
		if got := deedLine(test.event, KnownSeen, greedy, test.feminine); !strings.Contains(got, test.want) {
			t.Errorf("deedLine(%s) = %q, want %q", test.event, got, test.want)
		}
	}

	if line := stanceLines[EventHaggle][stanceCold]; strings.Contains(line, "Natarczyw") {
		t.Errorf("a first offer is called pushy: %q", line)
	}
}

// The weather the rules roll is named so as not to contradict the world:
// clear sky in a city of endless rain is a break in it, snow on Mars a
// dust storm (run39 review, 27, 43).
func TestWeatherKeepsToTheWorld(t *testing.T) {
	cases := []struct {
		intro, usual string
		weather      Weather
		want         string
	}{
		{"W megamieście deszcz nie przestaje padać od lat.", "deszcz", WeatherClear, "pogoda: przejaśnienie, choć zwykle pada."},
		{"Od czterdziestu dni nad Dorzeczem leje bez przerwy.", "", WeatherClear, "pogoda: przejaśnienie, choć zwykle pada."},
		{"Burze pyłowe odcinają marsjańskie osady od szlaków.", "", WeatherSnow, "pogoda: burza pyłowa."},
		{"Rzeka zaleje wioskę, jeśli nikt nie naprawi tamy.", "", WeatherClear, "pogoda: pogodnie."},
		{"Zwykły świat.", "", WeatherRain, "pogoda: deszcz."},
	}

	for _, test := range cases {
		realm := testRealm(t)
		realm.world.Intro, realm.world.Weather, realm.weather = test.intro, test.usual, test.weather

		if got := realm.sky(); !strings.HasSuffix(got, test.want) {
			t.Errorf("sky(%q) = %q, want …%q", test.intro, got, test.want)
		}
	}
}

// A threatened character gives way in words only: told "ustąp", a
// mercenary joined with no deal (run39 review, 34).
func TestFearPromisesNoDeal(t *testing.T) {
	for _, event := range []Event{EventThreat, EventInsult} {
		if line := stanceLines[event][stanceAfraid]; !strings.Contains(line, "niczego, czego gra nie rozstrzygnęła, nie obiecuj") {
			t.Errorf("%s: %q", event, line)
		}
	}
}

// A healer in the party knows when they heal, and rest is advised where the
// hero sits (run39 review, 35, 79).
func TestHealerTalksOfHealingAsTheGameHeals(t *testing.T) {
	realm := partyRealm(t)
	hero := enlist(realm, "Ala")
	ala := realm.players[hero]
	ala.gold = 500
	do(realm, hero, "s", "s", "najmij jaromira")

	kind := ala.party[0].kind
	ala.shop = realm.mateTalk(kind)
	ala.hp = 5

	if lore := realm.mateLore(ala, kind, nil); !strings.Contains(lore, "Leczysz w walce albo na rozkaz gracza") {
		t.Errorf("the healer's lore: %s", lore)
	}

	hint, ok := realm.wounds(ala, "jestem ranna, opatrzysz mnie?")
	if !ok || !strings.Contains(hint, "na rozkaz gracza") || !strings.Contains(hint, "odpoczynek tutaj, w osadzie") {
		t.Errorf("wounds: %q", hint)
	}
}

// A rumour cut short ends on a word that says something, not on "i" or
// "od" for the model to finish (run39 review, 28).
func TestCrumbEndsOnAWordThatSaysSomething(t *testing.T) {
	fact := &Fact{Text: "Helena zauważyła, że Ludwik po ostatnim koncercie przygotował małą podróżną torbę i od tamtej pory unika ludzi na deptaku."}
	words := strings.Fields(fact.Text)

	got := crumb(fact)
	if !strings.HasSuffix(got, " …") {
		t.Fatalf("crumb = %q", got)
	}

	last := strings.Fields(strings.TrimSuffix(got, " …"))
	if tail := last[len(last)-1]; slices.Contains(crumbTail, tail) || len(last) >= len(words) {
		t.Errorf("crumb = %q", got)
	}
}

// A fact naming the keeper is about them, not a rumour (run39 review, 71).
func TestAFactAboutTheSpeakerIsTheirOwn(t *testing.T) {
	realm := testRealm(t)
	realm.world.Shops[0].Keeper = "Ludwik Kasprzak"

	if !realm.aboutSpeaker(0, &Fact{Subject: "Tajemnica fotografa", Text: "Helena widziała, że Ludwik spakował torbę."}) {
		t.Error("Ludwik's own secret is a rumour to him")
	}

	if !realm.aboutSpeaker(0, &Fact{Subject: "Torba Ludwika", Text: "Spakowana."}) {
		t.Error("an inflected name is missed")
	}

	if realm.aboutSpeaker(0, &Fact{Subject: "Młyn", Text: "W młynie nocą świeci światło."}) {
		t.Error("a fact about the mill is about the keeper")
	}
}

// A brief that asks for one sentence is not closed by "od jednego do
// trzech zdań" (run39 review, 60).
func TestLengthLineFollowsTheBrief(t *testing.T) {
	request := NarrateRequest{
		Merchant: Merchant{Name: "Jagna"},
		Decision: Decision{Outcome: OutcomeChat, Mood: MoodCalm, Format: FormatV28},
		Hint:     "Gracz tylko się wita. Odpowiedz jednym krótkim zdaniem: odwzajemnij powitanie po swojemu i zapytaj, czego chce. Nic więcej.",
	}

	if brief := request.Brief(); !strings.HasSuffix(brief, "Długość odpowiedzi: jedno zdanie.") || strings.Contains(brief, "do trzech") {
		t.Errorf("brief = %q", brief)
	}

	request.Hint = "Gracz mówi o swojej stracie. Odpowiedz po swojemu, najwyżej dwoma zdaniami."
	if brief := request.Brief(); !strings.HasSuffix(brief, "Długość odpowiedzi: od jednego do dwóch zdań.") {
		t.Errorf("brief = %q", brief)
	}

	request.Hint = ""
	if brief := request.Brief(); !strings.HasSuffix(brief, request.Decision.Limit()) {
		t.Errorf("brief = %q", brief)
	}
}

// A ware with no description is offered without "powiedz, do czego jest"
// and without empty brackets (run39 review, 48).
func TestWareWithoutDescriptionIsNotExplained(t *testing.T) {
	wares := []Ware{{Name: "Kij Pielgrzyma", Price: 10}}
	price := func(Ware) string { return "{cena:kij_pielgrzyma}" }

	fitting := pricedWaresAsked([]string{"masz", "kij", "pielgrzyma"}, wares, price)
	if len(fitting) != 1 || fitting[0] != "«Kij Pielgrzyma» {cena:kij_pielgrzyma}" {
		t.Errorf("fitting = %q", fitting)
	}
}
