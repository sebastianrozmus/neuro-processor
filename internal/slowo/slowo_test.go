package slowo

import (
	"strings"
	"testing"
)

func TestOffFindsNothing(t *testing.T) {
	Enable(false)

	if _, ok := Feminine("wojownik"); ok {
		t.Fatal("wyłączone słowotwórstwo zwróciło formę żeńską")
	}

	if PlaceLore("Szary Bród") != "" {
		t.Fatal("wyłączone słowotwórstwo zwróciło opis osady")
	}
}

func TestTableLoads(t *testing.T) {
	Enable(true)
	defer Enable(false)

	if load().Feminine == nil {
		t.Fatal("tabela bez form żeńskich")
	}
}

func TestPlaceLoreWords(t *testing.T) {
	Enable(true)
	defer Enable(false)

	tab := load()
	saved, had := tab.Places["Testowo"]
	tab.Places["Testowo"] = Place{Adjective: Form{Form: "testowski"}, Inhabitant: Form{Form: "testowianin"}, Inhabitantf: Form{Form: "testowianka"}}
	defer func() {
		if had {
			tab.Places["Testowo"] = saved
		} else {
			delete(tab.Places, "Testowo")
		}
	}()

	got := PlaceLore("Testowo")
	for _, want := range []string{"testowianin", "testowianka", "testowski"} {
		if !strings.Contains(got, want) {
			t.Fatalf("brak %q w %q", want, got)
		}
	}
}
