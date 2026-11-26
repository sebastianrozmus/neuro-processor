// Package plural puts Polish nouns after numbers in the right form: "1
// złoty", "2 złote", "5 złotych", "12 złotych", "22 złote", "112 złotych".
//
// The forms are those of the accusative (biernik), the case an amount
// stands in when it is asked, paid or offered ("chcę 1 koronę", "za 3
// sztuki", "dam 25 złotych"). For two and more it is the same as the
// nominative; for one it differs only for feminine nouns.
package plural

import (
	"strconv"
	"strings"
)

// Forms are the three forms of a noun after a number: after one, after
// numbers ending in 2, 3 or 4 (but not 12, 13, 14), and after the rest.
type Forms struct {
	One, Few, Many string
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
	Piece = Forms{"sztukę", "sztuki", "sztuk"}
	Day   = Forms{"dzień", "dni", "dni"}
	Hour  = Forms{"godzinę", "godziny", "godzin"}
)

// known are nouns by the form a world names them in, the one after five
// ("kapsli", "kredytów"): every currency of the presets and the common
// ones a generated world may pick.
var known = map[string]Forms{
	"złotych":    {"złoty", "złote", "złotych"},
	"zł":         {"zł", "zł", "zł"},
	"groszy":     {"grosz", "grosze", "groszy"},
	"kapsli":     {"kapsel", "kapsle", "kapsli"},
	"kredytów":   {"kredyt", "kredyty", "kredytów"},
	"minut":      {"minutę", "minuty", "minut"},
	"dublonów":   {"dublon", "dublony", "dublonów"},
	"koron":      {"koronę", "korony", "koron"},
	"korków":     {"korek", "korki", "korków"},
	"dukatów":    {"dukat", "dukaty", "dukatów"},
	"talarów":    {"talar", "talary", "talarów"},
	"denarów":    {"denar", "denary", "denarów"},
	"srebrników": {"srebrnik", "srebrniki", "srebrników"},
	"monet":      {"monetę", "monety", "monet"},
	"żetonów":    {"żeton", "żetony", "żetonów"},
	"naboi":      {"nabój", "naboje", "naboi"},
	"funtów":     {"funt", "funty", "funtów"},
	"rubli":      {"rubel", "ruble", "rubli"},
	"dolarów":    {"dolar", "dolary", "dolarów"},
	"euro":       {"euro", "euro", "euro"},
	"punktów":    {"punkt", "punkty", "punktów"},
	"sztuk":      Piece,
	"dni":        Day,
	"godzin":     Hour,
}

// pieceOf are the ways a world writes "pieces of" something: "szt. złota",
// "sztuk srebra".
var pieceOf = []string{"szt. ", "sztuk "}

// Of gives the forms of a noun named in the form it takes after five, as a
// world names its currency. "szt. złota" is spelled out ("1 sztukę złota",
// "2 sztuki złota"), since the voice cannot read the abbreviation. An
// unknown noun ending in -ów gets the regular forms ("dukatów": dukat,
// dukaty); any other unknown one keeps its form after every number, which
// is wrong after one to four but never mangles the word.
func Of(many string) Forms {
	many = strings.TrimSpace(many)
	key := strings.ToLower(many)

	if forms, ok := known[key]; ok {
		return forms
	}

	for _, prefix := range pieceOf {
		if rest, ok := strings.CutPrefix(key, prefix); ok && rest != "" {
			rest = many[len(many)-len(rest):]

			return Forms{Piece.One + " " + rest, Piece.Few + " " + rest, Piece.Many + " " + rest}
		}
	}

	if stem, ok := strings.CutSuffix(many, "ów"); ok && len([]rune(stem)) >= 2 && !strings.Contains(stem, " ") {
		few := stem + "y"
		if strings.HasSuffix(stem, "k") || strings.HasSuffix(stem, "g") {
			few = stem + "i"
		}

		return Forms{stem, few, many}
	}

	return Forms{many, many, many}
}
