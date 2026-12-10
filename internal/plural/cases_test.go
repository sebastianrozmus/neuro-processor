package plural

import "testing"

func TestCasesFromMapNeedsEveryCase(t *testing.T) {
	whole := map[string][]string{
		"dop": {"brzdęka", "brzdęków"}, "cel": {"brzdękowi", "brzdękom"},
		"narz": {"brzdękiem", "brzdękami"}, "msc": {"brzdęku", "brzdękach"},
	}

	cases, ok := CasesFromMap(whole)
	if !ok || cases.Gen != [2]string{"brzdęka", "brzdęków"} || cases.Loc != [2]string{"brzdęku", "brzdękach"} {
		t.Fatalf("got %+v, %v", cases, ok)
	}

	for _, broken := range []map[string][]string{
		nil,
		{"dop": {"brzdęka", "brzdęków"}},
		{"dop": {"brzdęka"}, "cel": {"a", "b"}, "narz": {"a", "b"}, "msc": {"a", "b"}},
		{"dop": {"brzdęka", " "}, "cel": {"a", "b"}, "narz": {"a", "b"}, "msc": {"a", "b"}},
	} {
		if _, ok := CasesFromMap(broken); ok {
			t.Errorf("%v should not be read", broken)
		}
	}
}

func TestCountInAgreesWithTheNumber(t *testing.T) {
	cases := Cases{
		Gen: [2]string{"brzdęka", "brzdęków"}, Dat: [2]string{"brzdękowi", "brzdękom"},
		Inst: [2]string{"brzdękiem", "brzdękami"}, Loc: [2]string{"brzdęku", "brzdękach"},
	}
	forms := New("brzdęk", "brzdęk", "brzdęki", "brzdęków").WithCases(&cases)

	for _, test := range []struct {
		cs   Case
		n    int
		want string
	}{
		{Accusative, 1, "1 brzdęk"},
		{Accusative, 22, "22 brzdęki"},
		{Accusative, 12, "12 brzdęków"},
		{Genitive, 1, "1 brzdęka"},
		{Genitive, 2, "2 brzdęków"},
		{Genitive, 142, "142 brzdęków"},
		{Dative, 1, "1 brzdękowi"},
		{Dative, 3, "3 brzdękom"},
		{Instrumental, 1, "1 brzdękiem"},
		{Instrumental, 24, "24 brzdękami"},
		{Locative, 1, "1 brzdęku"},
		{Locative, 150, "150 brzdękach"},
	} {
		if got := forms.CountIn(test.cs, test.n); got != test.want {
			t.Errorf("case %d, %d: got %q, want %q", test.cs, test.n, got, test.want)
		}
	}

	if got := New("brzdęk", "brzdęk", "brzdęki", "brzdęków").CountIn(Genitive, 3); got != "3 brzdęki" {
		t.Errorf("forms without cases should keep the accusative, got %q", got)
	}
}

func TestLookupCases(t *testing.T) {
	if cases, ok := LookupCases("koron"); !ok || cases.Gen[0] != "korony" || cases.Inst[1] != "koronami" {
		t.Errorf("koron: %+v, %v", cases, ok)
	}

	if cases, ok := LookupCases("szt. złota"); !ok || cases.Gen != [2]string{"sztuki złota", "sztuk złota"} {
		t.Errorf("szt. złota: %+v, %v", cases, ok)
	}

	if _, ok := LookupCases("brzdęków"); ok {
		t.Error("an unknown currency should not have cases")
	}

	// Every currency of known has its oblique forms, but the units of time.
	for many := range known {
		if _, ok := knownCases[many]; !ok && many != "dni" && many != "godzin" {
			t.Errorf("%s has no oblique forms: run tools/straznik/case_forms.py --go", many)
		}
	}
}
