package game

import (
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
