package plural

import "testing"

func TestCount(t *testing.T) {
	zloty := Of("złotych")

	for n, want := range map[int]string{
		0: "0 złotych", 1: "1 złoty", 2: "2 złote", 3: "3 złote", 4: "4 złote", 5: "5 złotych", 11: "11 złotych",
		12: "12 złotych", 13: "13 złotych", 14: "14 złotych", 15: "15 złotych", 21: "21 złotych", 22: "22 złote",
		24: "24 złote", 25: "25 złotych", 101: "101 złotych", 102: "102 złote", 111: "111 złotych", 112: "112 złotych",
		114: "114 złotych", 122: "122 złote", 1000: "1000 złotych", 1002: "1002 złote", 1012: "1012 złotych", -2: "-2 złote",
	} {
		if got := zloty.Count(n); got != want {
			t.Errorf("Count(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestOf(t *testing.T) {
	for _, test := range []struct {
		many string
		n    int
		want string
	}{
		{"szt. złota", 1, "1 sztukę złota"},
		{"szt. złota", 3, "3 sztuki złota"},
		{"szt. złota", 12, "12 sztuk złota"},
		{"sztuk srebra", 22, "22 sztuki srebra"},
		{"kapsli", 1, "1 kapsel"},
		{"kapsli", 4, "4 kapsle"},
		{"kapsli", 40, "40 kapsli"},
		{"kredytów", 23, "23 kredyty"},
		{"kredytów", 13, "13 kredytów"},
		{"minut", 1, "1 minutę"},
		{"minut", 32, "32 minuty"},
		{"dublonów", 2, "2 dublony"},
		{"korków", 1, "1 korek"},
		{"korków", 3, "3 korki"},
		{"koron", 1, "1 koronę"},
		{"koron", 44, "44 korony"},
		{"Kredytów", 2, "2 kredyty"},
		// Currencies of the run39 worlds (review, 4: "63 muszli").
		{"muszli", 63, "63 muszle"},
		{"krążków", 1, "1 krążek"},
		{"racji", 24, "24 racje"},
		{"halerzy", 2, "2 halerze"},
		{"kun", 1, "1 kunę"},
		{"oboli", 8, "8 oboli"},
		// Unknown nouns: the regular -ów forms, otherwise the noun as given.
		{"szylingów", 2, "2 szylingi"},
		{"muszelek", 3, "3 muszelek"},
		{"", 7, "7"},
	} {
		if got := Of(test.many).Count(test.n); got != test.want {
			t.Errorf("Of(%q).Count(%d) = %q, want %q", test.many, test.n, got, test.want)
		}
	}
}

func TestListedForms(t *testing.T) {
	forms, ok := FromList([]string{"minuta", "minutę", "minuty", "minut"})
	if !ok || forms.Count(1) != "1 minutę" || forms.Count(3) != "3 minuty" || forms.Count(13) != "13 minut" || forms.Nominative != "minuta" {
		t.Errorf("listed forms = %+v", forms)
	}

	for _, bad := range [][]string{nil, {"a", "b", "c"}, {"a", "", "c", "d"}} {
		if _, ok := FromList(bad); ok {
			t.Errorf("FromList(%q) accepted", bad)
		}
	}

	if _, ok := Lookup("szylingów"); ok {
		t.Error("an unknown currency looked up")
	}

	if forms, ok := Lookup("szt. złota"); !ok || forms.Nominative != "sztuka złota" {
		t.Errorf("Lookup(szt. złota) = %+v", forms)
	}
}

func TestUnits(t *testing.T) {
	for _, test := range []struct {
		forms Forms
		n     int
		want  string
	}{
		{Piece, 1, "1 sztukę"}, {Piece, 2, "2 sztuki"}, {Piece, 5, "5 sztuk"}, {Piece, 12, "12 sztuk"}, {Piece, 22, "22 sztuki"},
		{Day, 1, "1 dzień"}, {Day, 3, "3 dni"}, {Hour, 24, "24 godziny"}, {Hour, 25, "25 godzin"},
	} {
		if got := test.forms.Count(test.n); got != test.want {
			t.Errorf("Count(%d) = %q, want %q", test.n, got, test.want)
		}
	}
}
