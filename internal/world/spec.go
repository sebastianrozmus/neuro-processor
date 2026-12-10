// Package world describes a game world as data. A Spec holds only names,
// descriptions and tiers, so it can come from a built-in preset or from a
// language model; every number the game uses is derived from it here.
package world

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Kind is what an item is used for.
type Kind string

const (
	KindWeapon Kind = "weapon"
	KindArmor  Kind = "armor"
	KindPotion Kind = "potion"
	// KindSpell is a scroll or manual that teaches a power when used.
	KindSpell Kind = "spell"
	// KindCharm is a magic item worn for a passive bonus.
	KindCharm Kind = "charm"
)

// Kinds lists every item kind.
var Kinds = []Kind{KindWeapon, KindArmor, KindPotion, KindSpell, KindCharm}

// Effect says what a potion, spell or charm does.
type Effect string

const (
	EffectNone  Effect = "none"
	EffectHeal  Effect = "heal"
	EffectMana  Effect = "mana"
	EffectBolt  Effect = "bolt"
	EffectBlast Effect = "blast"
	EffectPower Effect = "power"
	EffectWard  Effect = "ward"
	EffectVigor Effect = "vigor"
	EffectFocus Effect = "focus"
)

// Effects lists every effect.
var Effects = []Effect{
	EffectNone, EffectHeal, EffectMana, EffectBolt, EffectBlast, EffectPower, EffectWard, EffectVigor, EffectFocus,
}

// effectsOf lists the effects an item kind may have, the default first.
var effectsOf = map[Kind][]Effect{
	KindWeapon: {EffectNone},
	KindArmor:  {EffectNone},
	KindPotion: {EffectHeal, EffectMana},
	KindSpell:  {EffectBolt, EffectBlast, EffectHeal},
	KindCharm:  {EffectPower, EffectWard, EffectVigor, EffectFocus},
}

// Terrain selects how a place is drawn.
type Terrain string

// Terrains lists every terrain a place can have.
var Terrains = []Terrain{
	"plains", "forest", "mountain", "swamp", "desert", "ruins",
	"cave", "snow", "wasteland", "water", "street", "station",
}

// Shape selects how a monster is drawn.
type Shape string

// Shapes lists every monster shape.
var Shapes = []Shape{"beast", "undead", "humanoid", "spirit", "serpent", "insect", "machine", "blob"}

// ShopKind decides what a shop sells.
type ShopKind string

const (
	ShopArmory    ShopKind = "armory"
	ShopAlchemist ShopKind = "alchemist"
	ShopMagic     ShopKind = "magic"
	// ShopCaravan is the merchant on the road, who deals in everything;
	// no world declares one, the game sends it out.
	ShopCaravan ShopKind = "caravan"
)

// ShopKinds lists every kind of shop.
var ShopKinds = []ShopKind{ShopArmory, ShopAlchemist, ShopMagic}

// Role is what a companion does in a fight.
type Role string

const (
	RoleFighter Role = "fighter"
	RoleHealer  Role = "healer"
	RoleMage    Role = "mage"
)

// Roles lists every companion role.
var Roles = []Role{RoleFighter, RoleHealer, RoleMage}

// SiteKind decides what a special place holds.
type SiteKind string

const (
	// SiteTreasure is a guarded cache of valuable items.
	SiteTreasure SiteKind = "treasure"
	// SiteShrine restores health and power to whoever visits it.
	SiteShrine SiteKind = "shrine"
)

// SiteKinds lists every kind of special place.
var SiteKinds = []SiteKind{SiteTreasure, SiteShrine}

const (
	// MaxTier is the highest tier of places, monsters and items.
	MaxTier = 3

	maxTowns      = 3
	maxPlaces     = 12
	maxSites      = 5
	maxCompanions = 6
	maxMonsters   = 12
	maxItems      = 24
	// maxArtifacts is how many artifacts of one kind a world may have.
	maxArtifacts    = 5
	maxName         = 40
	maxText         = 600
	defaultCurrency = "szt. złota"
	defaultGreeting = "Czego szukasz?"
)

// PlaceSpec is a kind of location. Danger 0 marks a settlement; 1 to 3 are
// increasingly hostile regions.
type PlaceSpec struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Terrain     Terrain `json:"terrain"`
	Danger      int     `json:"danger"`
}

// SiteSpec is a special place found on a single tile of the map.
type SiteSpec struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Kind        SiteKind `json:"kind"`
}

// MonsterSpec is a kind of monster of tier 1 to 3.
type MonsterSpec struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Shape       Shape  `json:"shape"`
	Tier        int    `json:"tier"`
	// Temperament names a preset of how it fights and Element what its
	// blow is made of (run29); both optional, read by internal/combat.
	Temperament string `json:"temperament,omitempty"`
	Element     string `json:"element,omitempty"`
}

// BossSpec is the monster whose defeat wins the game.
type BossSpec struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Shape       Shape  `json:"shape"`
	Temperament string `json:"temperament,omitempty"`
	Element     string `json:"element,omitempty"`
}

// CompanionSpec is a hero for hire, waiting in a settlement's inn. A legend
// is far stronger than the rest and is not bought but paid by the day.
type CompanionSpec struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Role        Role      `json:"role"`
	Tier        int       `json:"tier"`
	Legend      bool      `json:"legend,omitempty"`
	Sentences   Sentences `json:"zdania,omitempty"`
	Traits      Traits    `json:"cechy,omitempty"`
	// Gender is "f" for a woman, "m" for a man; without it the game reads
	// the name and the description (see speech.Female).
	Gender string `json:"gender,omitempty"`
}

// Traits is a character's personality, each trait from 0 to 1; a trait
// left out is neutral (NeutralTrait). It decides how the character takes
// what the player says and does (v28).
type Traits map[string]float64

// The traits a character may have.
const (
	TraitIrritable = "drazliwosc"   // takes offence easily
	TraitBanter    = "lubi_docinki" // takes a gibe as a game
	TraitPride     = "duma"
	TraitGreed     = "chciwosc"
	TraitTrusting  = "ufnosc"
	TraitTalkative = "gadatliwosc"
	TraitHumor     = "humor"
	TraitHonor     = "honor"
	TraitFear      = "lek"
)

// TraitNames are every trait, in the order they are listed.
var TraitNames = []string{TraitIrritable, TraitBanter, TraitPride, TraitGreed, TraitTrusting, TraitTalkative, TraitHumor, TraitHonor, TraitFear}

// NeutralTrait is the value of a trait a character has no word on.
const NeutralTrait = 0.5

// Of is a trait's value, neutral when unknown, clamped to 0..1.
func (t Traits) Of(name string) float64 {
	value, ok := t[name]
	if !ok {
		return NeutralTrait
	}

	return min(max(value, 0), 1)
}

// Sentences is how long a character talks: at least and at most so many
// sentences a line, e.g. [1, 3] for a curt smith and [2, 6] for a
// storyteller. Empty or invalid means DefaultSentences. Only the v28 talk
// format uses it; v27 keeps its fixed limits.
type Sentences []int

// DefaultSentences is the length of a line of anyone without a budget.
var DefaultSentences = [2]int{1, 3}

// maxSentences caps a budget: a line longer than that is a monologue.
const maxSentences = 10

// Range is the budget as the lowest and highest count of sentences.
func (s Sentences) Range() (int, int) {
	if len(s) != 2 || s[0] < 1 || s[1] < s[0] || s[1] > maxSentences {
		return DefaultSentences[0], DefaultSentences[1]
	}

	return s[0], s[1]
}

// ItemSpec is a kind of item of tier 1 to 3.
type ItemSpec struct {
	ID          string `json:"-"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Kind        Kind   `json:"kind"`
	Effect      Effect `json:"effect"`
	Tier        int    `json:"tier"`
	// Fixed things of an adventure cannot be picked up.
	Fixed bool `json:"fixed,omitempty"`
	// Artifact marks one of the world's legendary pieces: no shop sells
	// it, only a fallen boss leaves one behind.
	Artifact bool `json:"artifact,omitempty"`
	// Strength, when set, is the item's power instead of the one its tier
	// gives: an artifact's, or one made by hand in the inspector.
	Strength int `json:"strength,omitempty"`
	// Element is what a weapon's blow or a spell is made of (run29), one
	// of the world's elements; empty is plain.
	Element string `json:"element,omitempty"`
}

// ShopSpec is a building found in every settlement, with its keeper.
type ShopSpec struct {
	Name     string   `json:"name"`
	Kind     ShopKind `json:"kind"`
	Keeper   string   `json:"keeper"`
	Persona  string   `json:"persona"`
	Greeting string   `json:"greeting"`
	// Sentences is how long the keeper talks (v28); empty means the default.
	Sentences Sentences `json:"zdania,omitempty"`
	// Traits is the keeper's personality (v28).
	Traits Traits `json:"cechy,omitempty"`
	// Gender is the keeper's, as a companion's.
	Gender string `json:"gender,omitempty"`
}

// OriginSpec is the record of a world's generation.
type OriginSpec struct {
	Theme string `json:"theme"`
	Model string `json:"model"`
	When  string `json:"when"`
	Brief string `json:"brief"`
}

// StyleSpec is the style card of a generated world: what the player's
// inspiration ("w stylu Cowboy Bebop") looks and sounds like, written down
// once so that every prompt and picture of the world can follow it.
type StyleSpec struct {
	// Source is the player's own words.
	Source string `json:"source,omitempty"`
	// Look is the era, technology, aesthetics and mood, in Polish.
	Look string `json:"look,omitempty"`
	// Dialogue is the tone of speech with a couple of example lines.
	Dialogue string `json:"dialogue,omitempty"`
	// Characters names the archetypes that fit.
	Characters string `json:"characters,omitempty"`
	// Art is a list of English keywords for drawing pictures in the style.
	Art string `json:"art,omitempty"`
}

// Empty reports whether the card says nothing.
func (s *StyleSpec) Empty() bool {
	return s == nil || s.Look == "" && s.Dialogue == "" && s.Characters == "" && s.Art == ""
}

// Card words the style for a language model, in Polish.
func (s *StyleSpec) Card() string {
	if s.Empty() {
		return ""
	}

	var card strings.Builder

	for _, line := range []struct{ label, text string }{
		{"Świat i estetyka", s.Look},
		{"Ton rozmów", s.Dialogue},
		{"Postacie", s.Characters},
	} {
		if line.text != "" {
			fmt.Fprintf(&card, "%s: %s\n", line.label, line.text)
		}
	}

	return strings.TrimRight(card.String(), "\n")
}

func (s *StyleSpec) normalize() {
	s.Source = clip(s.Source, maxText)
	s.Look = clip(s.Look, maxText)
	s.Dialogue = clip(s.Dialogue, maxText)
	s.Characters = clip(s.Characters, maxText)
	s.Art = clip(s.Art, maxText)
}

// Spec is the full description of a world.
type Spec struct {
	Name string `json:"name"`
	// Mode is the kind of game the world is played as.
	Mode  Mode   `json:"mode,omitempty"`
	Intro string `json:"intro"`
	// Currency is the phrase put after an amount, e.g. "kredytów".
	Currency string `json:"currency"`
	// CurrencyForms are the forms of the currency after a number, for the
	// lines the game fills in: the nominative singular, the accusative
	// singular, after 2–4 and after 5, e.g. ["minuta", "minutę", "minuty",
	// "minut"]. Without them the game looks the currency up, or guesses.
	CurrencyForms []string `json:"currency_forms,omitempty"`
	// CurrencyCaseForms are the oblique forms of the currency after a
	// number, generated once from SGJP (tools/straznik/case_forms.py): "dop",
	// "cel", "narz" and "msc", each [after one, after any other number], e.g.
	// "dop": ["pławika", "pławików"]. A slot of a v28 line is filled in the
	// case its preposition asks for ("do 142 pławików") when
	// NEURO_SLOT_PRZYPADEK is on; without them the game looks the currency
	// up, or keeps the accusative.
	CurrencyCaseForms map[string][]string `json:"currency_case_forms,omitempty"`
	// Season, when set ("zima"), is the only season the world knows: the
	// winter that never ends, the summer of a desert.
	Season string `json:"season,omitempty"`
	// Weather, when set ("deszcz", "mgła", "upał", "śnieżyca"), is the sky
	// that holds most days: the city where it never stops raining.
	Weather string `json:"weather,omitempty"`
	// Skyless marks a world with no sky over it: under the ground, aboard a
	// ship among the stars. It has no seasons and no weather, and the
	// keepers are told none.
	Skyless bool `json:"skyless,omitempty"`
	// Style is the card of the inspiration a generated world follows.
	Style *StyleSpec `json:"style,omitempty"`
	// Origin says where a generated world came from: the player's theme,
	// the model and the brief it was given. Presets have none.
	Origin *OriginSpec `json:"origin,omitempty"`
	// Backdrops name embedded art shown behind the world in the menu.
	Backdrops []string      `json:"backdrops,omitempty"`
	Places    []PlaceSpec   `json:"places"`
	Sites     []SiteSpec    `json:"sites"`
	Monsters  []MonsterSpec `json:"monsters"`
	Boss      BossSpec      `json:"boss"`
	Items     []ItemSpec    `json:"items"`
	// Artifacts are the legendary weapons, armours and charms that bosses
	// leave behind, five of each kind at most.
	Artifacts  []ItemSpec      `json:"artifacts,omitempty"`
	Shops      []ShopSpec      `json:"shops"`
	Companions []CompanionSpec `json:"companions"`

	// Events are the scripted turns of the story of a world with a map.
	Events []EventSpec `json:"events,omitempty"`

	// An adventure is made of these instead; Goal is what the player is
	// told to achieve.
	Goal   string       `json:"goal,omitempty"`
	Rooms  []RoomSpec   `json:"rooms,omitempty"`
	Things []ThingSpec  `json:"things,omitempty"`
	People []PersonSpec `json:"people,omitempty"`
	Steps  []StepSpec   `json:"steps,omitempty"`
	// Case is the truth of an investigation; Deadline, in hours, is how
	// long the player has before Loss is told and the game is lost (0
	// means no limit).
	Case     *CaseSpec `json:"case,omitempty"`
	Deadline int       `json:"deadline,omitempty"`
	Loss     string    `json:"loss,omitempty"`

	// Elements is the world's dictionary of elements and Temperaments its
	// presets of fighting (run29), as internal/combat reads them; a world
	// without them fights as before.
	Elements     json.RawMessage `json:"elementy,omitempty"`
	Temperaments json.RawMessage `json:"temperamenty,omitempty"`
}

// Sells reports whether a shop of this kind trades in items of the given kind.
func (k ShopKind) Sells(kind Kind) bool {
	switch k {
	case ShopArmory:
		return kind == KindWeapon || kind == KindArmor
	case ShopAlchemist:
		return kind == KindPotion
	case ShopCaravan:
		return true
	}

	return kind == KindSpell || kind == KindCharm
}

// Normalize cleans a spec of any origin so the game can rely on it: texts
// are trimmed, tiers clamped, unknown values replaced, repeated names
// dropped and item IDs assigned. It fails only when the spec lacks something the game cannot
// do without.
func (s *Spec) Normalize() error {
	s.Name = clip(s.Name, maxName)
	s.Intro = clip(s.Intro, maxText)
	s.Currency = clip(s.Currency, maxName)
	s.Boss.Name = clip(s.Boss.Name, maxName)
	s.Boss.Description = clip(s.Boss.Description, maxText)
	s.Boss.Shape = knownOr(Shapes, s.Boss.Shape)

	if s.Currency == "" {
		s.Currency = defaultCurrency
	}

	// Forms are four words or none.
	if len(s.CurrencyForms) != 4 || slices.ContainsFunc(s.CurrencyForms, func(form string) bool { return clip(form, maxName) == "" }) {
		s.CurrencyForms = nil
	}

	for index := range s.CurrencyForms {
		s.CurrencyForms[index] = clip(s.CurrencyForms[index], maxName)
	}

	s.CurrencyCaseForms = caseForms(s.CurrencyCaseForms)

	if s.Style != nil {
		s.Style.normalize()

		if s.Style.Empty() {
			s.Style = nil
		}
	}

	s.Mode = knownOr(Modes, s.Mode)

	if s.Mode.Rooms() {
		s.normalizeAdventure()
		s.normalizeEvents()

		return s.checkAdventure()
	}

	s.normalizePlaces()
	s.normalizeCreatures()
	s.normalizeItems()
	s.normalizeShops()
	s.normalizeEvents()

	return s.check()
}

func (s *Spec) normalizePlaces() {
	places, towns := make([]PlaceSpec, 0, len(s.Places)), 0

	for _, place := range s.Places {
		place.Name = clip(place.Name, maxName)
		place.Description = clip(place.Description, maxText)
		place.Danger = min(max(place.Danger, 0), MaxTier)
		place.Terrain = knownOr(Terrains, place.Terrain)

		if place.Danger == 0 {
			towns++
		}

		taken := slices.ContainsFunc(places, func(other PlaceSpec) bool { return other.Name == place.Name })
		if place.Name == "" || taken || len(places) == maxPlaces || (place.Danger == 0 && towns > maxTowns) {
			continue
		}

		places = append(places, place)
	}

	sites := make([]SiteSpec, 0, len(s.Sites))
	for _, site := range s.Sites {
		site.Name = clip(site.Name, maxName)
		site.Description = clip(site.Description, maxText)
		site.Kind = knownOr(SiteKinds, site.Kind)

		taken := slices.ContainsFunc(sites, func(other SiteSpec) bool { return other.Name == site.Name })
		if site.Name != "" && !taken && len(sites) < maxSites {
			sites = append(sites, site)
		}
	}

	s.Places, s.Sites = places, sites
}

func (s *Spec) normalizeCreatures() {
	monsters := make([]MonsterSpec, 0, len(s.Monsters))

	for _, monster := range s.Monsters {
		monster.Name = clip(monster.Name, maxName)
		monster.Description = clip(monster.Description, maxText)
		monster.Tier = min(max(monster.Tier, 1), MaxTier)
		monster.Shape = knownOr(Shapes, monster.Shape)

		taken := slices.ContainsFunc(monsters, func(other MonsterSpec) bool { return other.Name == monster.Name })
		if monster.Name != "" && !taken && len(monsters) < maxMonsters {
			monsters = append(monsters, monster)
		}
	}

	s.Monsters = monsters

	companions := make([]CompanionSpec, 0, len(s.Companions))

	for _, companion := range s.Companions {
		companion.Name = clip(companion.Name, maxName)
		companion.Description = clip(companion.Description, maxText)
		companion.Tier = min(max(companion.Tier, 1), MaxTier)
		companion.Role = knownOr(Roles, companion.Role)
		companion.Gender = cleanGender(companion.Gender)

		// There is one legend to a world; further ones are ordinary heroes.
		legends := slices.ContainsFunc(companions, func(other CompanionSpec) bool { return other.Legend })
		companion.Legend = companion.Legend && !legends

		taken := slices.ContainsFunc(companions, func(other CompanionSpec) bool { return other.Name == companion.Name })
		if companion.Name != "" && !taken && len(companions) < maxCompanions {
			companions = append(companions, companion)
		}
	}

	s.Companions = companions
}

func (s *Spec) normalizeItems() {
	items := make([]ItemSpec, 0, len(s.Items))

	for _, item := range s.Items {
		item, ok := CleanItem(item)
		taken := slices.ContainsFunc(items, func(other ItemSpec) bool { return other.Name == item.Name })

		if !ok || taken || len(items) == maxItems {
			continue
		}

		item.ID = fmt.Sprintf("item-%d", len(items)+1)
		items = append(items, item)
	}

	s.Items = items

	artifacts := make([]ItemSpec, 0, len(s.Artifacts))

	for _, item := range s.Artifacts {
		item, ok := CleanItem(item)
		taken := slices.ContainsFunc(append(artifacts, items...), func(other ItemSpec) bool { return other.Name == item.Name })
		ofKind := 0

		for _, other := range artifacts {
			if other.Kind == item.Kind {
				ofKind++
			}
		}

		if !ok || taken || !Wearable(item.Kind) || ofKind == maxArtifacts {
			continue
		}

		item.ID, item.Artifact, item.Tier = fmt.Sprintf("artifact-%d", len(artifacts)+1), true, MaxTier
		if item.Strength == 0 {
			item.Strength = powers[item.Kind][item.Effect][MaxTier-1] * artifactStrengthPercent / 100
		}

		artifacts = append(artifacts, item)
	}

	s.Artifacts = artifacts
}

// Wearable reports whether items of the kind are worn: weapons, armours
// and charms.
func Wearable(kind Kind) bool {
	return kind == KindWeapon || kind == KindArmor || kind == KindCharm
}

// CleanItem tidies an item of any origin: texts trimmed, tier clamped, the
// effect made to fit the kind. It reports false for an item the game cannot
// use: one without a name or of an unknown kind.
func CleanItem(item ItemSpec) (ItemSpec, bool) {
	item.Name = clip(item.Name, maxName)
	item.Description = clip(item.Description, maxText)
	item.Tier = min(max(item.Tier, 1), MaxTier)

	allowed, known := effectsOf[item.Kind]
	if item.Kind == KindThing {
		allowed, known = []Effect{EffectNone}, true
	}

	if item.Name == "" || !known {
		return item, false
	}

	item.Effect = knownOr(allowed, item.Effect)
	item.Strength = min(max(item.Strength, 0), maxStrength(item))

	return item, true
}

// cleanGender keeps "f" or "m" from a card's gender, in either case, and
// drops anything else: the game then reads the name and description.
func cleanGender(gender string) string {
	switch gender = strings.ToLower(strings.TrimSpace(gender)); gender {
	case "f", "m":
		return gender
	}

	return ""
}

func (s *Spec) normalizeShops() {
	shops := make([]ShopSpec, 0, len(s.Shops))

	for _, shop := range s.Shops {
		shop.Name = clip(shop.Name, maxName)
		shop.Keeper = clip(shop.Keeper, maxName)
		shop.Persona = clip(shop.Persona, maxText)
		shop.Greeting = clip(shop.Greeting, maxText)
		shop.Kind = knownOr(ShopKinds, shop.Kind)
		shop.Gender = cleanGender(shop.Gender)

		if shop.Greeting == "" {
			shop.Greeting = defaultGreeting
		}

		taken := slices.ContainsFunc(shops, func(other ShopSpec) bool { return other.Kind == shop.Kind })
		if shop.Name != "" && shop.Keeper != "" && !taken {
			shops = append(shops, shop)
		}
	}

	s.Shops = shops
}

func (s *Spec) check() error {
	switch {
	case s.Name == "":
		return errors.New("world has no name")
	case s.Boss.Name == "":
		return errors.New("world has no boss")
	case len(s.Shops) == 0:
		return errors.New("world has no shops")
	case len(s.Monsters) == 0:
		return errors.New("world has no monsters")
	case len(s.TownPlaces()) == 0 || len(s.TownPlaces()) == len(s.Places):
		return errors.New("world needs a settlement and at least one dangerous place")
	case !slices.ContainsFunc(s.Items, func(item ItemSpec) bool { return item.Kind == KindWeapon }):
		return errors.New("world has no weapons")
	}

	return nil
}

// TownPlaces returns the indexes of the places that are settlements.
func (s *Spec) TownPlaces() []int {
	var towns []int

	for index, place := range s.Places {
		if place.Danger == 0 {
			towns = append(towns, index)
		}
	}

	return towns
}

// Item returns the item with the given ID.
func (s *Spec) Item(id string) (ItemSpec, bool) {
	for _, item := range append(s.Items[:len(s.Items):len(s.Items)], s.Artifacts...) {
		if item.ID == id {
			return item, true
		}
	}

	return ItemSpec{}, false
}

// ShopFor returns the index of the shop that sells items of the given kind.
// Kinds no shop specialises in are sold by the first shop.
func (s *Spec) ShopFor(kind Kind) int {
	for index, shop := range s.Shops {
		if shop.Kind.Sells(kind) {
			return index
		}
	}

	return 0
}

// clip shortens a text to the limit. A long text is cut after the last
// sentence that fits, so that it does not stop in the middle of a word;
// only when no sentence ends in the second half is it cut at a word, with
// an ellipsis.
func clip(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}

	cut := string(runes[:limit])
	if at := strings.LastIndexAny(cut, ".!?"); at >= limit/2 && at+1 == len(cut) || at >= limit/2 && strings.HasPrefix(cut[at+1:], " ") {
		return strings.TrimSpace(cut[:at+1])
	}

	if at := strings.LastIndex(cut, " "); at >= limit/2 {
		return strings.TrimSpace(cut[:at]) + "…"
	}

	return strings.TrimSpace(cut) + "…"
}

// knownOr returns value if it is one of known, and the first known otherwise.
func knownOr[T comparable](known []T, value T) T {
	if slices.Contains(known, value) {
		return value
	}

	return known[0]
}

// KnownTerrain returns the terrain if the game can draw it, the first one
// otherwise.
func KnownTerrain(terrain Terrain) Terrain {
	return knownOr(Terrains, terrain)
}

// caseKeys are the keys of currency_case_forms.
var caseKeys = []string{"dop", "cel", "narz", "msc"}

// caseForms keeps currency_case_forms only whole: the four keys, two
// forms each, none empty; anything else is dropped.
func caseForms(listed map[string][]string) map[string][]string {
	if len(listed) == 0 {
		return nil
	}

	kept := make(map[string][]string, len(caseKeys))
	for _, key := range caseKeys {
		forms := listed[key]
		if len(forms) != 2 || clip(forms[0], maxName) == "" || clip(forms[1], maxName) == "" {
			return nil
		}

		kept[key] = []string{clip(forms[0], maxName), clip(forms[1], maxName)}
	}

	return kept
}
