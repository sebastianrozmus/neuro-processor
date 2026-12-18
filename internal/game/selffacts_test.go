package game

import (
	"slices"
	"testing"
)

func TestSelfFactsAreLearnSelfsFilters(t *testing.T) {
	card := "Zielarka Amelia, Izba pod Lipą. Amelia to zielarka i wdowa: jej mąż Tomasz utonął w młynówce. Wychowuje córkę Ewelinkę."
	at := SelfLine{Speaker: "Zielarka Amelia", Line: "[spokój] Babka Zuzanna nauczyła mnie ziół. Kosztuje to 5 groszy.", Said: "kto cie uczyl?", Hero: "Ala", Card: card, Currency: "groszy"}

	got := SelfFacts([]string{
		"Amelię ziół nauczyła babka Zuzanna",     // grounded, new: kept, made a sentence
		"Mąż Amelii, Tomasz, utonął w młynówce.", // on the card
		"Amelia lubi Alę.",                       // of the hero
		"Amelia bierze 5 groszy za zioła.",       // a price
		"Amelia ma brata w stolicy.",             // not in the line
	}, at)
	if !slices.Equal(got, []string{"Amelię ziół nauczyła babka Zuzanna."}) {
		t.Errorf("SelfFacts = %q", got)
	}

	// A bare answer is grounded by the kin the player asked about.
	asked := SelfLine{Speaker: "Gotfryd", Line: "Nie żyje, dawno.", Said: "a brat zyje?"}
	if got := SelfFacts([]string{"Brat Gotfryda nie żyje."}, asked); len(got) != 1 {
		t.Errorf("a fact of the kin asked about: %q", got)
	}

	if !KnownSelf("Amelia ma córkę.", []string{"Amelia ma córkę Ewelinkę."}) || KnownSelf("Amelia ma córkę Ewelinkę.", []string{"Amelia ma córkę."}) {
		t.Error("KnownSelf does not follow remember")
	}
}
