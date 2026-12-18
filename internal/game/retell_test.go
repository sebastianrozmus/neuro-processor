package game

import (
	"strings"
	"testing"
)

// A fact that only retells the card in other words is the card: on SN23 the
// Mind noted such paraphrases and the engine let all of them through.
func TestCardSaysRetold(t *testing.T) {
	eufemia := "Zielarka Eufemia, Izba Zielarki. Eufemia to czterdziestoletnia zielarka, która przyszła z miasta nad rzeką i nauczyła się ziół u siostry Scholastyki w klasztorze. Nie wyszła za mąż. Jej brat Józef jest księdzem w sąsiedniej parafii."
	hipolit := "Hipolit Prasa, Kuźnia przy Tłoczni. Hipolit to pięćdziesięciopięcioletni kowal. Jego żona Marianna zmarła na febrę, a bliźniacy Jaś i Staś pracują z nim przy tłoczni."
	seweryn := "Przewodnik Seweryn, wojownik. Trzydziestopięcioletni przewodnik z blizną na przedramieniu od pękniętej liny. Fachu nauczył go ojciec, też przewodnik."

	cases := []struct {
		fact, card, speaker string
		retold              bool
	}{
		{"Eufemia pochodzi z miasta nad rzeką.", eufemia, "Zielarka Eufemia", true},
		{"Eufemię uczyła siostra Scholastyka w klasztorze.", eufemia, "Zielarka Eufemia", true},
		{"Marianna, żona Hipolita, nie żyje.", hipolit, "Hipolit Prasa", true},
		{"Hipolit ma dwóch synów, bliźniaków, którzy pracują z nim przy tłoczni.", hipolit, "Hipolit Prasa", true},
		{"Seweryn ma bliznę na przedramieniu od pękniętej liny na żlebie.", seweryn, "Przewodnik Seweryn", true},
		// New: life where the card tells of none, a new name, new words.
		{"Ojciec Seweryna żyje.", seweryn, "Przewodnik Seweryn", false},
		{"Seweryna wyciągnął ojciec, gdy pękła lina.", seweryn, "Przewodnik Seweryn", false},
		{"Hipolit ma kuźnię po ojcu.", hipolit, "Hipolit Prasa", false},
		{"Eufemia ma siostrzenicę Agatę w mieście.", eufemia, "Zielarka Eufemia", false},
	}

	for _, c := range cases {
		if got := cardSays(c.fact, c.card, strings.Fields(Fold(c.speaker))); got != c.retold {
			t.Errorf("cardSays(%q) = %v, want %v", c.fact, got, c.retold)
		}
	}
}

// A new fact of kin the card names is new: the names and kin it shares
// with the card are who it is of, not what it says. On dev-v2 the engine
// dropped such facts of five items the Mind got right (run23); repeats of
// the card are still the card.
func TestCardSaysNewOfKinOnTheCard(t *testing.T) {
	kunegunda := "Pszczelarka Kunegunda, Pasieka nad Strugą. Kunegunda to pięćdziesięcioletnia pszczelarka i wdowa: jej mąż Melchior zamarzł w zaspie pod lasem. Wychowuje syna Witka. Pszczół doglądać nauczył ją dziadek Gerwazy. Odzywa się rzadko, ale ciepło."
	jowita := "Procarka Jowita, wojownik. Trzydziestojednoletnia procarka, której brat Sylwin zginął w wąwozie. Dorastała w osadzie flisaków. Skryta i zawsze trafia."
	florentyn := "Bosman Florentyn, wojownik. Pięćdziesięciotrzyletni bosman bez dwóch palców u lewej dłoni. Ma żonę Leokadię i bliźniaczki Teklę i Domicelę. Surowy dla załogi, czuły dla swoich."
	serafin := "Alchemik Serafin, Pracownia na Wzgórzu. Serafin to osiemdziesięcioletni alchemik i wdowiec, który wychowuje wnuczkę Iwonkę. Destylacji nauczył się od aptekarza z portu. Gada wolno i gubi wątek."
	celestyna := "Celestyna Pióro, mag. Dziewiętnastoletnia czarodziejka, sierota z przytułku przy kolegiacie. Zaklęć nauczył ją kanonik Prokop. Psotna i roztrzepana."
	hipolit := "Hipolit Prasa, Kuźnia przy Tłoczni. Hipolit to pięćdziesięciopięcioletni kowal. Jego żona Marianna zmarła na febrę, a bliźniacy Jaś i Staś pracują z nim przy tłoczni."

	cases := []struct {
		fact, card, speaker string
		retold              bool
	}{
		{"Kunegunda ma syna Witka, który odymia z nią pszczoły.", kunegunda, "Pszczelarka Kunegunda", false},
		{"Jowitę celować uczył brat Sylwin.", jowita, "Procarka Jowita", false},
		{"Leokadia, żona Florentyna, pochodzi z rybackiej wsi.", florentyn, "Bosman Florentyn", false},
		{"Wnuczka Serafina, Iwonka, ma dwanaście lat.", serafin, "Alchemik Serafin", false},
		{"Kanonik Prokop, który uczył Celestynę zaklęć, nie żyje.", celestyna, "Celestyna Pióro", false},
		// The card again, of the same kin.
		{"Kunegunda ma syna Witka.", kunegunda, "Pszczelarka Kunegunda", true},
		{"Kunegunda wychowuje syna Witka.", kunegunda, "Pszczelarka Kunegunda", true},
		{"Mąż Kunegundy, Melchior, zamarzł w zaspie.", kunegunda, "Pszczelarka Kunegunda", true},
		{"Brat Jowity, Sylwin, zginął w wąwozie.", jowita, "Procarka Jowita", true},
		{"Florentyn ma żonę Leokadię i bliźniaczki Teklę i Domicelę.", florentyn, "Bosman Florentyn", true},
		{"Serafin wychowuje wnuczkę Iwonkę.", serafin, "Alchemik Serafin", true},
		{"Celestynę zaklęć nauczył kanonik Prokop.", celestyna, "Celestyna Pióro", true},
		{"Marianna, żona Hipolita, nie żyje.", hipolit, "Hipolit Prasa", true},
	}

	for _, c := range cases {
		if got := cardSays(c.fact, c.card, strings.Fields(Fold(c.speaker))); got != c.retold {
			t.Errorf("cardSays(%q) = %v, want %v", c.fact, got, c.retold)
		}
	}
}
