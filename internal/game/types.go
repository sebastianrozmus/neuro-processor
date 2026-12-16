// Package game holds the rules of the game. Everything that decides an
// outcome (prices, gold, patience) lives here and is deterministic; the
// language model only translates player text into an Intent and words the
// merchant's reply.
package game

import (
	"slices"
	"strings"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// Item is a single ware offered by a merchant, or brought to one.
type Item struct {
	ID          string
	Name        string
	Description string
	Kind        world.Kind
	Effect      world.Effect
	Tier        int
	// Aliases are lowercase word stems used to spot the item in player text.
	Aliases   []string
	ListPrice int
	// MinPrice is the lowest price the merchant accepts. It never leaves
	// this package: the model is not told what it is.
	MinPrice int
	// Unlimited items stay in stock after a sale.
	Unlimited bool
}

// Merchant is an NPC the player can haggle with.
type Merchant struct {
	Name     string
	Persona  string
	Greeting string
	Items    []Item
	Patience int
	// Currency is the phrase put after an amount, e.g. "szt. złota".
	Currency string
	// Kinds are the kinds of items the merchant deals in and buys back.
	Kinds []world.Kind
}

// Action is what the player is trying to do in a single turn.
type Action string

const (
	ActionOffer  Action = "offer"
	ActionAccept Action = "accept"
	ActionAsk    Action = "ask"
	ActionChat   Action = "chat"
	ActionLeave  Action = "leave"
	// ActionSell is the player offering one of their own things, for the
	// amount they name or for whatever the merchant gives.
	ActionSell Action = "sell"
)

// Actions lists every action the model may choose from.
var Actions = []Action{ActionOffer, ActionAccept, ActionAsk, ActionChat, ActionLeave, ActionSell}

// Intent is the structured reading of one player message.
type Intent struct {
	Action Action `json:"action"`
	ItemID string `json:"item_id"`
	// Amount is the sum offered for the whole lot.
	Amount int `json:"amount"`
	// Quantity is how many pieces the player wants; 0 when they did not say.
	Quantity int `json:"quantity"`
	// Persuasion rates how convincing the message was, from -2 to 2.
	Persuasion int `json:"persuasion"`
}

// Outcome is the result of applying an Intent to the game state.
type Outcome string

const (
	OutcomeSold     Outcome = "sold"
	OutcomeCounter  Outcome = "counter"
	OutcomeInsulted Outcome = "insulted"
	OutcomeNoGold   Outcome = "no_gold"
	// OutcomeShort means the player wants more pieces than there are.
	OutcomeShort      Outcome = "short"
	OutcomeUnclear    Outcome = "unclear"
	OutcomeInfo       Outcome = "info"
	OutcomeWares      Outcome = "wares"
	OutcomeChat       Outcome = "chat"
	OutcomeFarewell   Outcome = "farewell"
	OutcomeWalkedAway Outcome = "walked_away"
	// OutcomeBought means the merchant buys the player's item at Price;
	// OutcomeBid that they name what they would pay for it, after the
	// player asked for too much when Offer is set; OutcomeUnwanted that
	// they do not deal in such things.
	OutcomeBought   Outcome = "bought"
	OutcomeBid      Outcome = "bid"
	OutcomeUnwanted Outcome = "unwanted"
	// OutcomeScene is not a decision of a talk at all: it asks for the
	// narration of a round of combat the rules have already resolved.
	OutcomeScene Outcome = "scene"
)

// Mood describes how the merchant feels after a turn.
type Mood string

const (
	MoodPleased   Mood = "zadowolona"
	MoodCalm      Mood = "spokojna"
	MoodImpatient Mood = "zniecierpliwiona"
	MoodAnnoyed   Mood = "poirytowana"
	MoodOffended  Mood = "obrażona"
	// MoodAmused and MoodAfraid come only from a character's personality
	// (v28): a gibe that amused, a threat that frightened.
	MoodAmused Mood = "rozbawiona"
	MoodAfraid Mood = "przestraszona"
)

// moodTags are, for each mood, the voice tags that would contradict it and
// the tag that stands in for them. Mockery and fear fit a calm smith; anger
// does not, nor does joy an offended one. A calm keeper who snaps keeps the
// edge of the line: her anger turns into mockery, as calm reprimands do in
// the training talks, rather than fading into calm.
var moodTags = map[Mood]struct {
	wrong []string
	fit   string
}{
	MoodPleased:   {[]string{"gniew", "smutek", "strach"}, "radość"},
	MoodCalm:      {[]string{"gniew"}, "kpina"},
	MoodImpatient: {[]string{"radość", "czułość"}, "kpina"},
	MoodAnnoyed:   {[]string{"radość", "czułość"}, "gniew"},
	MoodOffended:  {[]string{"radość", "czułość", "spokój"}, "gniew"},
	MoodAmused:    {[]string{"gniew", "smutek", "strach"}, "kpina"},
	MoodAfraid:    {[]string{"radość", "kpina", "czułość"}, "strach"},
}

// FitTag returns the voice tag a line spoken in this mood should carry:
// the model's own, unless it contradicts the mood the game asked for.
func (m Mood) FitTag(tag string) string {
	if rule, ok := moodTags[m]; ok && slices.Contains(rule.wrong, tag) {
		return rule.fit
	}

	return tag
}

// Tag is the voice tag a line spoken in this mood carries when the narrator
// writes none (v28): the tag fitMood puts in place of a contradicting one,
// and calm for a calm mood or none.
func (m Mood) Tag() string {
	if rule, ok := moodTags[m]; ok && m != MoodCalm {
		return rule.fit
	}

	return "spokój"
}

// fitMood puts the right tag in front of a line: "[gniew] …" from a calm
// keeper becomes "[spokój] …". Lines without a tag stay as they are.
func fitMood(text string, mood Mood) string {
	if !strings.HasPrefix(text, "[") {
		return text
	}

	end := strings.Index(text, "]")
	if end < 0 {
		return text
	}

	tag := strings.ToLower(strings.TrimSpace(text[1:end]))
	if fit := mood.FitTag(tag); fit != tag {
		return "[" + fit + "]" + text[end+1:]
	}

	return text
}

// Ware is the public view of an item: what the player (and the model) may see.
type Ware struct {
	ID          string
	Name        string
	Description string
	Kind        world.Kind
	Effect      world.Effect
	Tier        int
	Aliases     []string
	Price       int
}

// Decision is everything the rules decided in one turn.
type Decision struct {
	Outcome Outcome
	Item    Ware
	// Quantity is how many pieces the decision is about.
	Quantity int
	// Offer is the amount the player proposed for all of them, or asked
	// for when selling; 0 if none.
	Offer int
	// Price is the sale price for OutcomeSold, otherwise the current ask,
	// in both cases for all the pieces together.
	Price int
	Gold  int
	Mood  Mood
	Wares []Ware
	// Currency is the phrase put after an amount.
	Currency string
	// Scene is what happened in a round of combat, for OutcomeScene.
	Scene string
	// Part marks a Scene that is one part of a round told in several
	// (RoundParts): the master answers it more briefly.
	Part bool
	// Aside marks talk that is no occasion to sell: an apology, a
	// threat, a question from outside the world.
	Aside bool
	// Format is the convention the talk model was trained in: empty or
	// FormatV27 for amounts in digits and a mood tag, FormatV28 for slots.
	Format Format
	// Sentences is how long the speaker talks, in the v28 format.
	Sentences world.Sentences
	// CurrencyForms are the world's forms of the currency after a number
	// (world.Spec.CurrencyForms), for the amounts a v28 line is filled with.
	CurrencyForms []string
	// Feeling is what the speaker feels and knows about the player, for a
	// v28 brief (1–2 sentences); empty says nothing.
	Feeling string
	// Closed marks a keeper met at the inn in the evening: the stall is
	// shut, nothing is sold and no price is named (v28 brief).
	Closed bool
	// masculine is the speaker's gender, for the mood the brief names
	// (NarrateRequest.decision): "obrażony" for a man.
	masculine bool
}

// moodWord is the mood as the brief names it, in the speaker's gender: the
// moods are written as a woman's ("obrażona"), and a man copied them. The
// v27 briefs stay as the run23 model learnt them.
func (d Decision) moodWord() string {
	if d.masculine && d.v28() {
		if stem, ok := strings.CutSuffix(string(d.Mood), "a"); ok {
			return stem + "y"
		}
	}

	return string(d.Mood)
}

// Line is one entry of the dialogue history.
type Line struct {
	Player bool
	Text   string
	// Raw is a keeper's line as the v28 narrator wrote it, with its slots;
	// the narrator is shown that, the rest (the Mind, the screen) Text.
	Raw string
}
