package main

import (
	"testing"

	"github.com/sebastianrozmus/neuro-processor/internal/game"
	"github.com/sebastianrozmus/neuro-processor/internal/plural"
)

// A fee written in digits in v27 lore becomes its slot (run39 review, 22);
// a sum that is not the ware's price, or a ware without a slot, stays.
func TestSlottedLore(t *testing.T) {
	wares := []game.Ware{{Name: "Umowa najmu", Price: 80}}
	forms := plural.Of("kapsli")

	cases := map[string]string{
		"Twoja służba kosztuje: «Umowa najmu» 80 kapsli, płatne raz, przy dołączeniu.": "Twoja służba kosztuje: «Umowa najmu» {cena:umowa_najmu}, płatne raz, przy dołączeniu.",
		"Twoja służba kosztuje: «Umowa najmu» 75 kapsli, płatne raz.":                  "Twoja służba kosztuje: «Umowa najmu» 75 kapsli, płatne raz.",
		"Masz: «Kij» 12 kapsli.":                                                        "Masz: «Kij» 12 kapsli.",
	}

	for lore, want := range cases {
		if got := slottedLore(lore, wares, forms); got != want {
			t.Errorf("slottedLore(%q) = %q, want %q", lore, got, want)
		}
	}
}
