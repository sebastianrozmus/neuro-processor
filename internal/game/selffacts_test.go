package game

import (
	"slices"
	"testing"
)

func TestSelfFactsAreLearnSelfsFilters(t *testing.T) {
	card := "Pszczelarka Kunegunda, Pasieka nad Strugą. Kunegunda to pszczelarka i wdowa: jej mąż Melchior zamarzł w zaspie pod lasem. Wychowuje syna Witka."
	at := SelfLine{Speaker: "Pszczelarka Kunegunda", Line: "[spokój] Bartnictwa nauczył mnie dziadek Gerwazy. Plaster miodu sprzedam za 7 groszy.", Said: "a skad pani to umie?", Hero: "Ala", Card: card, Currency: "groszy"}

	got := SelfFacts([]string{
		"Kunegundę bartnictwa nauczył dziadek Gerwazy",   // grounded, new: kept, made a sentence
		"Mąż Kunegundy, Melchior, zamarzł w zaspie.",     // on the card
		"Kunegunda lubi Alę.",                            // of the hero
		"Kunegunda sprzedaje plaster miodu za 7 groszy.", // a price
		"Kunegunda ma siostrę za morzem.",                // not in the line
	}, at)
	if !slices.Equal(got, []string{"Kunegundę bartnictwa nauczył dziadek Gerwazy."}) {
		t.Errorf("SelfFacts = %q", got)
	}

	// A bare answer is grounded by the kin the player asked about.
	asked := SelfLine{Speaker: "Kalikst", Line: "Nie żyje, dawno.", Said: "a brat jeszcze zyje?"}
	if got := SelfFacts([]string{"Brat Kaliksta nie żyje."}, asked); len(got) != 1 {
		t.Errorf("a fact of the kin asked about: %q", got)
	}

	if !KnownSelf("Kunegunda ma syna.", []string{"Kunegunda ma syna Witka."}) || KnownSelf("Kunegunda ma syna Witka.", []string{"Kunegunda ma syna."}) {
		t.Error("KnownSelf does not follow remember")
	}
}
