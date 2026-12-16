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
