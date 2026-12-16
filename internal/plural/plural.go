// Package plural puts Polish nouns after numbers in the right form: "1
// złoty", "2 złote", "5 złotych", "12 złotych", "22 złote", "112 złotych".
//
// The form after one is that of the accusative (biernik), the case an
// amount stands in when it is asked, paid or offered ("chcę 1 koronę", "za
// 3 sztuki", "dam 25 złotych"). For two and more it is the same as the
// nominative; for one it differs only for feminine nouns, whose nominative
// Forms keep too.
package plural

import (
	"strconv"
	"strings"
)

// Forms are the forms of a noun after a number: after one (One, in the
// accusative), after numbers ending in 2, 3 or 4 but not 12, 13, 14 (Few),
// after the rest (Many), and the nominative singular (Nominative).
type Forms struct {
	One, Few, Many, Nominative string
}

// New makes forms from the nominative singular, the accusative singular,
// the form after 2–4 and the one after 5, in the order a world lists them
// (currency_forms).
func New(nominative, accusative, few, many string) Forms {
	return Forms{One: accusative, Few: few, Many: many, Nominative: nominative}
}

// FromList reads forms listed in that order; it reports false unless there
// are four, none of them empty.
func FromList(list []string) (Forms, bool) {
	if len(list) != 4 {
		return Forms{}, false
	}

	for _, form := range list {
		if strings.TrimSpace(form) == "" {
			return Forms{}, false
		}
	}

	return New(strings.TrimSpace(list[0]), strings.TrimSpace(list[1]), strings.TrimSpace(list[2]), strings.TrimSpace(list[3])), true
}

// List is the forms in the order of FromList.
func (f Forms) List() []string {
	return []string{f.Nominative, f.One, f.Few, f.Many}
}

// Pick is the form of the noun after n.
func (f Forms) Pick(n int) string {
	if n < 0 {
		n = -n
	}

	switch last, tens := n%10, n%100; {
	case n == 1:
		return f.One
	case last >= 2 && last <= 4 && (tens < 12 || tens > 14):
		return f.Few
	}

	return f.Many
}

// Count is n in digits followed by the noun in its form: "22 złote".
func (f Forms) Count(n int) string {
	if f.Many == "" {
		return strconv.Itoa(n)
	}

	return strconv.Itoa(n) + " " + f.Pick(n)
}

// Units the game counts in besides money.
var (
	Piece = New("sztuka", "sztukę", "sztuki", "sztuk")
	Day   = New("dzień", "dzień", "dni", "dni")
	Hour  = New("godzina", "godzinę", "godziny", "godzin")
)

// known are nouns by the form a world names them in, the one after five
// ("kapsli", "kredytów"): every currency of the presets and the common
// ones a generated world may pick.
var known = map[string]Forms{
	"złotych":    New("złoty", "złoty", "złote", "złotych"),
	"zł":         New("zł", "zł", "zł", "zł"),
	"groszy":     New("grosz", "grosz", "grosze", "groszy"),
	"kapsli":     New("kapsel", "kapsel", "kapsle", "kapsli"),
	"kredytów":   New("kredyt", "kredyt", "kredyty", "kredytów"),
	"minut":      New("minuta", "minutę", "minuty", "minut"),
	"dublonów":   New("dublon", "dublon", "dublony", "dublonów"),
	"koron":      New("korona", "koronę", "korony", "koron"),
	"korków":     New("korek", "korek", "korki", "korków"),
	"dukatów":    New("dukat", "dukat", "dukaty", "dukatów"),
	"talarów":    New("talar", "talar", "talary", "talarów"),
	"denarów":    New("denar", "denar", "denary", "denarów"),
	"srebrników": New("srebrnik", "srebrnik", "srebrniki", "srebrników"),
	"monet":      New("moneta", "monetę", "monety", "monet"),
	"żetonów":    New("żeton", "żeton", "żetony", "żetonów"),
	"naboi":      New("nabój", "nabój", "naboje", "naboi"),
	"funtów":     New("funt", "funt", "funty", "funtów"),
	"rubli":      New("rubel", "rubel", "ruble", "rubli"),
	"dolarów":    New("dolar", "dolar", "dolary", "dolarów"),
	"euro":       New("euro", "euro", "euro", "euro"),
	"punktów":    New("punkt", "punkt", "punkty", "punktów"),
	"muszli":     New("muszla", "muszlę", "muszle", "muszli"),
	"halerzy":    New("halerz", "halerz", "halerze", "halerzy"),
	"kun":        New("kuna", "kunę", "kuny", "kun"),
	"racji":      New("racja", "rację", "racje", "racji"),
	"krążków":    New("krążek", "krążek", "krążki", "krążków"),
	"oboli":      New("obol", "obol", "obole", "oboli"),
	"sztuk":      Piece,
	"dni":        Day,
	"godzin":     Hour,
}

// pieceOf are the ways a world writes "pieces of" something: "szt. złota",
// "sztuk srebra".
var pieceOf = []string{"szt. ", "sztuk "}

// Lookup gives the forms of a noun named in the form it takes after five,
// as a world names its currency, when they are known: from the table, or
// "pieces of" something ("szt. złota" is spelled out, "1 sztukę złota",
// since the voice cannot read the abbreviation).
func Lookup(many string) (Forms, bool) {
	many = strings.TrimSpace(many)
	key := strings.ToLower(many)

	if forms, ok := known[key]; ok {
		return forms, true
	}

	for _, prefix := range pieceOf {
		if rest, ok := strings.CutPrefix(key, prefix); ok && rest != "" {
			rest = many[len(many)-len(rest):]

			return New(Piece.Nominative+" "+rest, Piece.One+" "+rest, Piece.Few+" "+rest, Piece.Many+" "+rest), true
		}
	}

	return Forms{}, false
}

// Of is Lookup that guesses what it does not know: an unknown noun ending
// in -ów gets the regular forms ("szylingów": szyling, szylingi); any
// other keeps its form after every number, which is wrong after one to
// four but never mangles the word. A world should list its forms instead
// (currency_forms); the guess is the last resort.
func Of(many string) Forms {
	if forms, ok := Lookup(many); ok {
		return forms
	}

	many = strings.TrimSpace(many)
	if stem, ok := strings.CutSuffix(many, "ów"); ok && len([]rune(stem)) >= 2 && !strings.Contains(stem, " ") {
		few := stem + "y"
		if strings.HasSuffix(stem, "k") || strings.HasSuffix(stem, "g") {
			few = stem + "i"
		}

		return New(stem, stem, few, many)
	}

	return New(many, many, many, many)
}
