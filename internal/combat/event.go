package combat

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// EventKind is what happened.
type EventKind int

const (
	// EvHit is a blow or a power wounding a monster; How says which.
	EvHit EventKind = iota
	// EvMiss is a blow that missed (the D&D mode).
	EvMiss
	// EvCastMiss is a bolt that missed.
	EvCastMiss
	// EvFalls is a monster falling.
	EvFalls
	// EvMaul is a monster wounding a unit of the heroes' side.
	EvMaul
	// EvKnockedOut is a companion falling; EvHeroFalls a hero.
	EvKnockedOut
	EvHeroFalls
	// EvCloses is a monster walking up without reaching anyone;
	// EvApproach a unit of the heroes' side doing the same.
	EvCloses
	EvApproach
	// EvOpportunity is a free blow at a runner; EvOpportunityStep at one
	// leaving a monster's reach.
	EvOpportunity
	EvOpportunityStep
	EvFleeFailed
	EvFled
	// EvBlast opens a blast; EvHealParty is a healing power.
	EvBlast
	EvHealParty
	EvDrinkMana
	EvDrinkHeal
	// EvVenom is the venom working at the start of a round, EvRegen the
	// undead knitting together.
	EvVenom
	EvRegen

	// What run29 adds.

	// EvStatus is a status taking hold, EvStatusTick one working at the
	// start of a round.
	EvStatus
	EvStatusTick
	// EvStunned is a unit losing its turn to a status.
	EvStunned
	// EvAnnounce is a heavy blow announced; EvBroken one lost to a status.
	EvAnnounce
	EvBroken
	// EvStance is a unit taking a stance; EvDodge one slipping a blow.
	EvStance
	EvDodge
	// EvSurrender, EvRout: a monster giving up, or running.
	EvSurrender
	EvRout
	// EvSpare, EvExecute: the fate of one that gave up.
	EvSpare
	EvExecute
	// EvCramped is a monster that cannot reach in a narrow place.
	EvCramped
)

// HowHit is what kind of hit an EvHit is.
type HowHit int

const (
	HitStrike HowHit = iota
	HitStrikeDnD
	HitBolt
	HitBlast
)

// Deed is what a fight gives the bus of deeds (3b): somebody saw the
// hero do it. The realm turns it into its own Event.
type Deed string

const (
	DeedNone     Deed = ""
	DeedSpared   Deed = "oszczedzenie"
	DeedExecuted Deed = "dobicie"
	DeedFled     Deed = "ucieczka"
	DeedShielded Deed = "oslona"
	// DeedAbandoned: the hero ran, leaving a knocked-out companion.
	DeedAbandoned Deed = "porzucenie"
)

// Event is one thing that happened in a fight, with all it takes to word
// it the way the game's rules always did.
type Event struct {
	Kind     EventKind
	How      HowHit
	Actor    string
	Target   string
	ActorID  int
	TargetID int
	Amount   int
	Roll     int
	Class    int
	Crit     bool
	Saved    bool
	Female   bool
	Power    string
	Status   string
	Element  string
	// Note is what follows the account: the trait that softened a blow,
	// the venom, a weakness.
	Note string
	// Combo names the combination of elements the hit was, if any.
	Combo string
	Deed  Deed
	// Text overrides the account, for lines a world words itself (a
	// status's own words).
	Line string
}

// Text is the event as the rules' line the players and the master get.
func (e Event) Text() string {
	if e.Line != "" {
		return e.Line
	}

	switch e.Kind {
	case EvHit:
		return e.hitPrefix() + fmt.Sprintf("%s traci %d zdrowia", e.Target, e.Amount) + closing(e.Note)
	case EvMiss:
		return fmt.Sprintf("%s atakuje: %s. Pudło (k20: %d przeciw KP %d).", e.Actor, e.Target, e.Roll, e.Class)
	case EvCastMiss:
		return fmt.Sprintf("%s używa: %s. Pudło (k20: %d przeciw KP %d).", e.Actor, e.Power, e.Roll, e.Class)
	case EvFalls:
		return e.Target + " pada."
	case EvMaul:
		// A critical blow is the attacker's, as a hero's is: "Trafienie
		// krytyczne!" after the damage was read as nobody's.
		if e.Crit {
			return fmt.Sprintf("%s atakuje (trafienie krytyczne!): %s traci %d zdrowia.%s", e.Actor, e.Target, e.Amount, e.Note)
		}

		return fmt.Sprintf("%s atakuje: %s traci %d zdrowia.%s", e.Actor, e.Target, e.Amount, e.Note)
	case EvKnockedOut:
		if e.Female {
			return e.Target + " pada nieprzytomna. Odpoczynek w osadzie postawi ją na nogi."
		}

		return e.Target + " pada nieprzytomny. Odpoczynek w osadzie postawi go na nogi."
	case EvHeroFalls:
		return e.Target + " pada bez sił."
	case EvCloses:
		return e.Actor + " zbliża się."
	case EvApproach:
		return e.Actor + " podchodzi."
	case EvOpportunity:
		return e.Actor + " wyprowadza atak okazyjny na uciekającego."
	case EvOpportunityStep:
		return fmt.Sprintf("%s wyprowadza atak okazyjny na odchodzącego: %s.", e.Actor, e.Target)
	case EvFleeFailed:
		return e.Actor + " próbuje uciec, bez skutku."
	case EvFled:
		return e.Actor + " ucieka z walki."
	case EvBlast:
		return fmt.Sprintf("%s używa: %s.", e.Actor, e.Power)
	case EvHealParty:
		// Each one up to the amount, never past their most: "Drużyna
		// odzyskuje do 13 zdrowia" read as healed to 13 (run39 review, 75).
		return fmt.Sprintf("%s używa: %s. Każdy w drużynie odzyskuje najwyżej %d zdrowia.", e.Actor, e.Power, e.Amount)
	case EvDrinkMana:
		return fmt.Sprintf("%s używa: %s (+%d mocy).", e.Actor, e.Power, e.Amount)
	case EvDrinkHeal:
		return fmt.Sprintf("%s używa: %s (+%d zdrowia).%s", e.Actor, e.Power, e.Amount, e.Note)
	case EvVenom:
		return fmt.Sprintf("Jad działa: %s traci %d zdrowia.", e.Target, e.Amount)
	case EvRegen:
		return fmt.Sprintf("%s zrasta się: odzyskuje %d zdrowia.", e.Target, e.Amount)
	case EvStatusTick:
		return fmt.Sprintf("%s: %s traci %d zdrowia.", Capitalized(e.Status), e.Target, e.Amount)
	case EvStatus:
		return fmt.Sprintf("%s: %s.", e.Target, e.Status)
	case EvStunned:
		return fmt.Sprintf("%s traci turę (%s).", e.Actor, e.Status)
	case EvAnnounce:
		return fmt.Sprintf("%s bierze zamach na: %s — w następnej turze uderzy z całej siły.", e.Actor, e.Target)
	case EvBroken:
		return fmt.Sprintf("%s traci zamach (%s).", e.Actor, e.Status)
	case EvStance:
		return e.Actor + " " + e.Note + "."
	case EvDodge:
		return fmt.Sprintf("%s robi unik: %s chybia.", e.Target, e.Actor)
	case EvSurrender:
		return e.Actor + " rzuca broń i prosi o litość."
	case EvRout:
		return e.Actor + " ucieka."
	case EvSpare:
		return fmt.Sprintf("%s oszczędza: %s.", e.Actor, e.Target)
	case EvExecute:
		return fmt.Sprintf("%s dobija: %s.", e.Actor, e.Target)
	case EvCramped:
		return e.Actor + " nie może się przecisnąć w ciasnym przejściu."
	}

	return ""
}

func (e Event) hitPrefix() string {
	switch e.How {
	case HitStrike:
		return e.Actor + " atakuje: "
	case HitStrikeDnD:
		if e.Crit {
			return e.Actor + " atakuje (k20: 20, trafienie krytyczne!): "
		}

		return fmt.Sprintf("%s atakuje (k20: %d): ", e.Actor, e.Roll)
	case HitBolt:
		return fmt.Sprintf("%s używa: %s. ", e.Actor, e.Power)
	}

	if e.Saved {
		return "Rzut obronny udany, "
	}

	return ""
}

// closing ends a line after its note: with a full stop, unless the note
// ends it with an exclamation.
func closing(note string) string {
	if strings.HasSuffix(note, "!") {
		return note
	}

	return note + "."
}

// Lines are the texts of events.
func Lines(events []Event) []string {
	lines := make([]string, 0, len(events))
	for _, event := range events {
		if text := event.Text(); text != "" {
			lines = append(lines, text)
		}
	}

	return lines
}

// Capitalized is a word with its first letter in upper case.
func Capitalized(word string) string {
	first, size := utf8.DecodeRuneInString(word)
	if first == utf8.RuneError {
		return word
	}

	return string(unicode.ToUpper(first)) + word[size:]
}
