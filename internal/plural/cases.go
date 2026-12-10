package plural

import (
	"strconv"
	"strings"
)

// Case is the case an amount stands in. Accusative is the one Forms give
// (and the nominative, the same after two and more); the oblique cases
// need Cases.
type Case int

const (
	Accusative Case = iota
	Genitive
	Dative
	Instrumental
	Locative
)

// Cases are the forms of a noun after a number in the oblique cases, each
// as [after one, after any other number]: after a number in an oblique
// case the noun is plural whatever the number ends in ("do 2 pławików", "do
// 5 pławików", "z 22 pławikami"), and singular only after one ("do 1
// pławika").
type Cases struct {
	Gen, Dat, Inst, Loc [2]string
}

// caseKeys are the keys of the forms as a world lists them
// (currency_case_forms): dopełniacz, celownik, narzędnik, miejscownik.
var caseKeys = []string{"dop", "cel", "narz", "msc"}

// CasesFromMap reads the forms as a world lists them: every key of
// caseKeys with two forms, none empty; it reports false otherwise.
func CasesFromMap(listed map[string][]string) (Cases, bool) {
	var cases Cases

	for index, key := range caseKeys {
		forms := listed[key]
		if len(forms) != 2 || strings.TrimSpace(forms[0]) == "" || strings.TrimSpace(forms[1]) == "" {
			return Cases{}, false
		}

		pair := [2]string{strings.TrimSpace(forms[0]), strings.TrimSpace(forms[1])}

		switch index {
		case 0:
			cases.Gen = pair
		case 1:
			cases.Dat = pair
		case 2:
			cases.Inst = pair
		case 3:
			cases.Loc = pair
		}
	}

	return cases, true
}

// pair is the forms of an oblique case; false for the accusative.
func (c Cases) pair(cs Case) ([2]string, bool) {
	switch cs {
	case Genitive:
		return c.Gen, true
	case Dative:
		return c.Dat, true
	case Instrumental:
		return c.Inst, true
	case Locative:
		return c.Loc, true
	}

	return [2]string{}, false
}

// LookupCases gives the oblique forms of a noun named in the form it takes
// after five, as Lookup does the accusative ones: from the table generated
// from SGJP, or "pieces of" something.
func LookupCases(many string) (Cases, bool) {
	many = strings.TrimSpace(many)
	key := strings.ToLower(many)

	if cases, ok := knownCases[key]; ok {
		return cases, true
	}

	for _, prefix := range pieceOf {
		if rest, ok := strings.CutPrefix(key, prefix); ok && rest != "" {
			rest = " " + many[len(many)-len(rest):]
			piece := knownCases["sztuk"]
			add := func(pair [2]string) [2]string { return [2]string{pair[0] + rest, pair[1] + rest} }

			return Cases{Gen: add(piece.Gen), Dat: add(piece.Dat), Inst: add(piece.Inst), Loc: add(piece.Loc)}, true
		}
	}

	return Cases{}, false
}

// PieceCases are the oblique forms of Piece.
var PieceCases = knownCases["sztuk"]

// WithCases are the forms that also know the oblique cases; nil leaves
// them as they are.
func (f Forms) WithCases(cases *Cases) Forms {
	if cases != nil {
		f.Cases = cases
	}

	return f
}

// CountIn is Count in a case: "do 142 pławików", "z 1 pławikiem". The
// accusative, or forms without Cases, give Count.
func (f Forms) CountIn(cs Case, n int) string {
	if f.Cases == nil {
		return f.Count(n)
	}

	pair, ok := f.Cases.pair(cs)
	if !ok {
		return f.Count(n)
	}

	if n == 1 {
		return strconv.Itoa(n) + " " + pair[0]
	}

	return strconv.Itoa(n) + " " + pair[1]
}
