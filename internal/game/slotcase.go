package game

import (
	"strings"
	"unicode"

	"github.com/sebastianrozmus/neuro-processor/internal/plural"
)

// The case of an amount put in a slot is read off the one or two words
// before it, folded: "Zejdę do {cena}" is "do 142 pławików", "przy {cena}"
// "przy 150 pławikach". Wherever the words do not settle it (z, o, na, po,
// w, a verb), the amount stays in the accusative, as it always was.

// genitiveBefore are the words after which an amount stands in the
// genitive: prepositions ("do", "bez") and verbs that take it ("brakuje").
var genitiveBefore = setOf(
	"do", "od", "bez", "u", "dla", "kolo", "okolo", "oprocz", "zamiast", "sprzed", "spod", "wokol",
	"powyzej", "ponizej", "wobec",
	"brakuje", "brakowalo", "zabraknie", "zabraklo", "brak", "potrzeba", "potrzebuje", "potrzebujesz",
	"potrzebujemy", "szukam", "szukasz", "zadam", "zadasz", "zada", "zadaja",
)

// dativeBefore are the prepositions that take the dative.
var dativeBefore = setOf("dzieki", "wbrew", "przeciw", "przeciwko", "ku")

// instrumentalBefore are the prepositions that take the instrumental; "z"
// does only after "razem" or "wraz" ("razem z 150 pławikami"), since alone
// it may as well mean "from" ("z 150 pławików").
var instrumentalBefore = setOf("przed", "nad", "miedzy", "pomiedzy")

// withWords are the words that make "z" mean "together with".
var withWords = setOf("razem", "wraz")

// locativeBefore are the prepositions that take the locative; "o" does only
// after a word of speaking or thinking ("mówimy o 150 pławikach"), since
// alone it is bargaining ("targujemy się o 150 pławików").
var locativeBefore = setOf("przy")

// aboutWords are the words of speaking and thinking "o" takes the locative
// after.
var aboutWords = setOf(
	"mowa", "mowic", "mowie", "mowisz", "mowi", "mowimy", "mowicie", "mowil", "mowila", "mowiles", "mowilas",
	"rozmawiac", "rozmawiamy", "myslec", "mysle", "myslisz", "mysli", "myslal", "myslala", "myslales", "myslalas",
	"zapomnij", "zapomnialem", "zapomnialam", "wspominal", "wspominala", "wspomnial", "wspomniala",
	"slyszal", "slyszala", "slyszales", "slyszalas", "marzysz", "marze", "marzy",
)

// negatedVerbs are the verbs of trade whose object stands in the genitive
// after "nie" ("nie dam 24 pławików"); after any other verb, or "nie jest",
// the accusative stays.
var negatedVerbs = setOf(
	"dam", "dasz", "da", "damy", "dac", "daje", "dajesz", "oddam", "oddasz", "oddac",
	"zaplace", "zaplacisz", "zaplaci", "zaplacimy", "zaplacic", "place", "placisz", "placi",
	"wezme", "wezmiesz", "wezmie", "wziac", "biore", "bierzesz", "przyjme", "przyjmiesz", "przyjmuje",
	"chce", "chcesz", "mam", "masz", "ma", "mamy", "dostaniesz", "dostane", "dostanie", "dostac",
	"zobaczysz", "zarobisz", "zarobie", "wydam", "wydasz", "sprzedam", "kupie", "kupisz", "policze", "licze",
)

// clitics are the short pronouns that may stand between the governing word
// and the amount ("nie dam ci {cena}", "brakuje mi {zloto}"); they are
// skipped.
var clitics = setOf("mi", "ci", "mu", "jej", "im", "nam", "wam", "tobie", "panu", "pani")

func setOf(words ...string) map[string]bool {
	set := make(map[string]bool, len(words))
	for _, word := range words {
		set[word] = true
	}

	return set
}

// wordsBefore are the last words of a text, nearest first, folded, up to
// the given number; they stop at anything that is not a letter or a space
// (a comma, a dot, a slot), since the words beyond govern nothing here.
func wordsBefore(text string, most int) []string {
	runes := []rune(text)
	end := len(runes)

	var words []string
	for len(words) < most {
		for end > 0 && unicode.IsSpace(runes[end-1]) {
			end--
		}

		start := end
		for start > 0 && unicode.IsLetter(runes[start-1]) {
			start--
		}

		if start == end {
			break
		}

		words = append(words, strings.TrimSpace(Fold(string(runes[start:end]))))
		end = start

		if end > 0 && !unicode.IsSpace(runes[end-1]) {
			break
		}
	}

	return words
}

// caseBefore is the case an amount stands in after the given words.
func caseBefore(text string) plural.Case {
	words := wordsBefore(text, 3)
	if len(words) > 0 && clitics[words[0]] {
		words = words[1:]
	}

	if len(words) == 0 {
		return plural.Accusative
	}

	first, second := words[0], ""
	if len(words) > 1 {
		second = words[1]
	}

	switch {
	case genitiveBefore[first]:
		return plural.Genitive
	case dativeBefore[first]:
		return plural.Dative
	case instrumentalBefore[first], (first == "z" || first == "ze") && withWords[second]:
		return plural.Instrumental
	case locativeBefore[first], first == "o" && aboutWords[second]:
		return plural.Locative
	case second == "nie" && negatedVerbs[first]:
		return plural.Genitive
	}

	return plural.Accusative
}
