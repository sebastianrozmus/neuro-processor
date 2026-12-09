// Package slowo holds the word formation the game takes from Raróg
// (rarog.slowotworstwo), worked out ahead of time and embedded: the
// feminine forms of roles and trades ("wojownik" and "wojowniczka"), the
// adjective and the inhabitants of a settlement ("Kraków": "krakowski",
// "krakowianin", "krakowianka"). Every form is from the SGJP dictionary or
// a guess Raróg was sure of; Source tells which.
//
// It is off unless switched on (NEURO_SLOWOTWORSTWO); while off every
// lookup finds nothing and the game says what it said before.
package slowo

import (
	_ "embed"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
)

//go:embed data/slowo.json
var raw []byte

// Form is one derived word and where it comes from: "sgjp" (the
// dictionary) or "guess" (outside it, made with high confidence).
type Form struct {
	Form       string  `json:"form"`
	Source     string  `json:"source"`
	Confidence float64 `json:"confidence"`
}

// Place is what a settlement's name gives: its adjective and the words
// for a man and a woman who live there; a word not known is empty.
type Place struct {
	Adjective   Form `json:"place_adj"`
	Inhabitant  Form `json:"inhabitant_m"`
	Inhabitantf Form `json:"inhabitant_f"`
}

type table struct {
	Feminine map[string]Form  `json:"feminine"`
	Places   map[string]Place `json:"places"`
}

var (
	enabled atomic.Bool
	once    sync.Once
	data    table
)

// Enable switches the word formation on or off.
func Enable(on bool) {
	enabled.Store(on)
}

// On reports whether the word formation is switched on.
func On() bool {
	return enabled.Load()
}

func load() *table {
	once.Do(func() {
		if err := json.Unmarshal(raw, &data); err != nil {
			data = table{}
		}
	})

	return &data
}

// Feminine is the feminine form of a role or a trade: "wojowniczka" for
// "wojownik". It finds nothing while switched off or for a noun the table
// lacks.
func Feminine(noun string) (string, bool) {
	if !On() {
		return "", false
	}

	form, ok := load().Feminine[strings.ToLower(noun)]
	if !ok || form.Form == "" {
		return "", false
	}

	return form.Form, true
}

// PlaceOf is what a settlement's name gives, while switched on.
func PlaceOf(name string) (Place, bool) {
	if !On() {
		return Place{}, false
	}

	place, ok := load().Places[name]

	return place, ok && (place.Adjective.Form != "" || place.Inhabitant.Form != "" || place.Inhabitantf.Form != "")
}

// PlaceLore is one sentence about a settlement's words for the keeper's
// lore, or "" when there is nothing to tell or the switch is off.
func PlaceLore(name string) string {
	place, ok := PlaceOf(name)
	if !ok {
		return ""
	}

	var parts []string

	if place.Inhabitant.Form != "" && place.Inhabitantf.Form != "" {
		parts = append(parts, "mieszkaniec to "+place.Inhabitant.Form+", mieszkanka to "+place.Inhabitantf.Form)
	} else if place.Inhabitant.Form != "" {
		parts = append(parts, "mieszkaniec to "+place.Inhabitant.Form)
	}

	if place.Adjective.Form != "" {
		parts = append(parts, "przymiotnik: "+place.Adjective.Form)
	}

	if len(parts) == 0 {
		return ""
	}

	return "Słowa od nazwy osady " + name + ": " + strings.Join(parts, "; ") + "."
}
