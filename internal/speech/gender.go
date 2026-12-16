package speech

import (
	"strings"
	"sync"
)

// masculineInA are men's names that end in a, as women's names do.
var masculineInA = []string{"kuba", "barnaba", "bonawentura", "kosma", "jarema", "zawisza", "sasza", "misza", "grisza", "kosta", "nikita", "dyzma", "boryna"}

// feminineNames are women's names that do not end in a.
var feminineNames = []string{"tamar", "okoye", "miriam", "ruth", "ester", "judyt", "ines", "carmen", "noor", "nur", "ingrid", "astrid", "sigrid", "helga", "agnes", "rachel", "lilith", "iris", "beatrycze", "zuzanne"}

// Titles and nouns tell more than the name next to them: "Pani Kaliber" and
// "Babcia Kastet" are women, "Brat Jaromir" and "Dziadek Bolko" men, while
// "Doktor Lena" is whatever Lena is.
var (
	feminineTitles = []string{
		"pani", "panna", "panienka", "siostra", "siostrzyczka", "matka", "mateczka", "matrona", "ciotka", "ciocia",
		"babka", "babcia", "babunia", "babuleńka", "baba", "lady", "madame", "mademoiselle", "miss", "doktorka",
		"królowa", "królewna", "księżna", "księżniczka", "cesarzowa", "caryca", "hrabina", "baronowa", "hetmanka",
		"wiedźma", "czarownica", "czarodziejka", "wróżka", "wieszczka", "kapłanka", "mniszka", "zakonnica", "przeorysza",
		"karczmarka", "gospodyni", "kupcowa", "zielarka", "znachorka", "akuszerka", "kobieta", "dziewczyna", "dziewczynka",
		"dziewka", "staruszka", "wdowa", "żona", "córka", "mistrzyni", "bogini", "władczyni", "kapitanka", "komendantka",
	}
	masculineTitles = []string{
		"pan", "brat", "braciszek", "sir", "lord", "ojciec", "ojczulek", "wuj", "wujek", "dziadek", "dziad", "dziadunio",
		"mistrz", "król", "królewicz", "książę", "cesarz", "car", "hrabia", "baron", "rycerz", "mnich", "zakonnik", "przeor",
		"opat", "karczmarz", "gospodarz", "kupiec", "kowal", "mężczyzna", "chłopak", "chłopiec", "starzec", "staruszek",
		"wdowiec", "syn", "mąż", "czarownik", "czarnoksiężnik", "czarodziej", "wiedźmin", "szaman", "znachor", "zielarz",
		"felczer", "łowca", "zabójca", "obrońca", "strażnik", "wojownik", "najemnik", "starosta", "wojewoda", "sędzia",
	}
	neutralTitles = []string{"kapitan", "komandor", "doktor", "dr", "sierżant", "kapral", "porucznik", "profesor", "inżynier", "medyk", "kwatermistrz", "sanitariusz", "żerca", "kapłan"}
)

// feminineSuffixes end the women's forms of trades and kinds: łowczyni,
// śpiewaczka, hakerka, bokserka.
var feminineSuffixes = []string{"yni", "czka", "arka", "erka", "istka", "ystka", "antka", "entka"}

// masculineSuffixes end the men's: aptekarz, przemytnik, poganiacz. In a
// name they may be a woman's nickname, so only a description counts them.
var masculineSuffixes = []string{"arz", "nik", "acz", "ista", "ysta"}

// nameBreaks start the part of a name that tells where someone is from:
// "Wiedźma z Bagien", "Ałtyn z Orlicą". The words after them are no name.
var nameBreaks = []string{"z", "ze", "od", "spod", "znad", "zza", "w", "we", "na", "do"}

// In a description these words agree with who it is about. The cues count
// in the first sentence only, the one about the character; the pronouns
// count everywhere, but less.
var (
	feminineCues      = []string{"która", "była"}
	masculineCues     = []string{"który", "był"}
	femininePronouns  = []string{"ona", "jej", "nią", "niej"}
	masculinePronouns = []string{"on", "jego", "niego", "mu", "nim", "niemu"}
)

// cast holds the gender the cards of the world in play give, by name.
var cast = struct {
	sync.RWMutex
	female map[string]bool
}{female: map[string]bool{}}

// Cast records what a character's card says about their gender (see
// Female), so that Feminine and the voices follow the card and not the
// name alone.
func Cast(name string, female bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}

	cast.Lock()
	defer cast.Unlock()

	cast.female[name] = female
}

// Feminine reports whether a character is a woman: as their card says, once
// it was cast, and otherwise as their name tells (see Female).
func Feminine(name string) bool {
	cast.RLock()
	female, known := cast.female[strings.TrimSpace(name)]
	cast.RUnlock()

	if known {
		return female
	}

	return Female("", name, "")
}

// FeminineOf is Feminine for a character whose card is at hand: their
// cast gender, otherwise what the name or the description tells ("Siedemdziesięciodwuletni
// zaklinacz" with no name is a man, "Nastoletnia hakerka" a woman).
func FeminineOf(name, description string) bool {
	cast.RLock()
	female, known := cast.female[strings.TrimSpace(name)]
	cast.RUnlock()

	if known {
		return female
	}

	return Female("", name, description)
}

// Female reports whether a character is a woman. A gender on the card ("f"
// or "m", see Gender) decides. Without one, a gendered title or noun in any
// word of the name tells ("Babcia Kastet", "Wiedźma z Bagien", "Saran
// Śpiewaczka"), and so does the first name ("Jagna", "Gruby Bolo"). A name
// that says nothing ("Pixel", "Kastet") is told by the description
// ("Nastoletnia hakerka, która..."). With no hint at all, as the name alone
// always had it, a character is a man.
func Female(gender, name, description string) bool {
	switch Gender(gender) {
	case "f":
		return true
	case "m":
		return false
	}

	if female, sure := nameGender(name); sure {
		return female
	}

	if female, sure := descriptionGender(description); sure {
		return female
	}

	return false
}

// Gender cleans a gender written on a card: "f" for a woman, "m" for a man,
// "" when it says neither.
func Gender(gender string) string {
	switch strings.ToLower(strings.TrimSpace(gender)) {
	case "f", "k", "female", "woman", "kobieta":
		return "f"
	case "m", "male", "man", "mężczyzna":
		return "m"
	}

	return ""
}

// nameGender reads a name: a gendered title or noun in any of its words
// decides, and so does the first name when it is a known one or ends in a
// ("Jagna", "Stara Jagna") or y ("Gruby Bolo", "Ignacy"). Titles that say
// nothing of who bears them are passed over, and so is where someone is
// from. sure is false when the name says nothing.
func nameGender(name string) (female, sure bool) {
	given := false

	for _, word := range words(name) {
		switch {
		case contains(nameBreaks, word):
			return false, false
		case contains(feminineTitles, word) || hasSuffix(word, feminineSuffixes):
			return true, true
		case contains(masculineTitles, word):
			return false, true
		case contains(neutralTitles, word) || given:
			continue
		}

		// The first word that is no title is the name, or a word for one.
		given = true

		switch {
		case contains(feminineNames, word):
			return true, true
		case contains(masculineInA, word) || strings.HasSuffix(word, "ista") || strings.HasSuffix(word, "ysta"):
			return false, true
		case strings.HasSuffix(word, "a"):
			return true, true
		case strings.HasSuffix(word, "y"):
			return false, true
		}
	}

	return false, false
}

// descriptionGender reads a character's description. The gendered words of
// its opening, up to the first comma, say who the character is
// ("Siedemdziesięcioletnia była bokserka", "Stary przemytnik z papugą") and
// weigh three; the rest of the first sentence weighs one, as it may be
// about someone or something else ("z papugą, która..."), and so do
// pronouns anywhere. sure is false unless one side outweighs the other.
func descriptionGender(description string) (female, sure bool) {
	first, _, _ := strings.Cut(description, ". ")
	opening, rest, _ := strings.Cut(first, ",")
	score := genderCues(opening)*3 + genderCues(rest)

	for _, word := range words(description) {
		switch {
		case contains(femininePronouns, word):
			score++
		case contains(masculinePronouns, word):
			score--
		}
	}

	return score > 0, score != 0
}

// genderCues counts the women's words of a text less the men's.
func genderCues(text string) int {
	score := 0

	for _, word := range words(text) {
		switch {
		case contains(feminineCues, word) || contains(feminineTitles, word) || hasSuffix(word, feminineSuffixes) || strings.HasSuffix(word, "letnia"):
			score++
		case contains(masculineCues, word) || contains(masculineTitles, word) || hasSuffix(word, masculineSuffixes) || strings.HasSuffix(word, "letni"):
			score--
		}
	}

	return score
}

// words splits a text into lower-case words without punctuation.
func words(text string) []string {
	fields := strings.Fields(strings.ToLower(text))
	for index, field := range fields {
		fields[index] = strings.Trim(field, ".,!?;:\"'„”“«»()[]-–—")
	}

	return fields
}

// hasSuffix reports whether a word is longer than one of the suffixes and
// ends in it.
func hasSuffix(word string, suffixes []string) bool {
	for _, suffix := range suffixes {
		if len(word) > len(suffix)+1 && strings.HasSuffix(word, suffix) {
			return true
		}
	}

	return false
}
