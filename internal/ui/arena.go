package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/sebastianrozmus/neuro-processor/internal/combat"
)

// The arena acts a fight out (run29, §6c): every step the engine resolved
// becomes beats, one for each structured event (who, at whom, what, which
// element, hit or miss, how much, which status), and every beat is a short
// animation of the figures played at arenaFPS. The narration is never
// parsed: its line only rides along with the beat it belongs to, and a beat
// lasts as long as the longer of its animation and its line.

const (
	// arenaTick is the time of one frame: 12.5 frames a second.
	arenaTick = 80 * time.Millisecond
	// charsPerFrame is how fast a line is read: a beat holds at least
	// until its line would be read at this pace, at most maxTextFrames.
	charsPerFrame = 5
	maxTextFrames = 25
	// streamPerFrame is how many letters of a master's line appear in a
	// frame while it streams in.
	streamPerFrame = 4
)

// beatKind is what a beat acts out.
type beatKind int

const (
	beatPause beatKind = iota
	beatRound
	beatSwing
	beatMiss
	beatDodge
	beatBlock
	beatStruck
	beatBolt
	beatBoltMiss
	beatBlast
	beatHeal
	beatDrink
	beatStatus
	beatTick
	beatRegen
	beatTelegraph
	beatBroken
	beatStunned
	beatStance
	beatFlee
	beatFleeFail
	beatRout
	beatSurrender
	beatSpare
	beatExecute
	beatFall
	beatStep
)

// animFrames is how many frames each kind of beat animates for; impactAt
// the frame its blow lands, when the bars start to move.
var animFrames = map[beatKind]int{
	beatPause: 4, beatRound: 8, beatSwing: 10, beatMiss: 9, beatDodge: 9, beatBlock: 10, beatStruck: 6,
	beatBolt: 12, beatBoltMiss: 11, beatBlast: 12, beatHeal: 10, beatDrink: 10, beatStatus: 6, beatTick: 7,
	beatRegen: 6, beatTelegraph: 12, beatBroken: 7, beatStunned: 7, beatStance: 6, beatFlee: 14, beatFleeFail: 10,
	beatRout: 14, beatSurrender: 12, beatSpare: 12, beatExecute: 12, beatFall: 8, beatStep: 5,
}

var impactAt = map[beatKind]int{
	beatSwing: 4, beatMiss: 4, beatDodge: 4, beatBlock: 4, beatStruck: 0, beatBolt: 8, beatBoltMiss: 8,
	beatBlast: 6, beatHeal: 3, beatDrink: 5, beatTick: 1, beatRegen: 1, beatExecute: 4, beatFall: 1,
}

// beat is one event acted out: who did what to whom, the line told with
// it, and everyone on the field as they stood when it began and ended.
type beat struct {
	kind          beatKind
	event         combat.Event
	actor, target string
	// element is the id of the element the beat is made of; colour how
	// it is painted.
	element string
	colour  uint8
	line    string
	// moment is a narrator's line of character that arrives a little
	// after the beat starts (the demo's recorded ones).
	moment   string
	from, to []combat.Fighter
	// anim is how many frames the animation takes, frames how long the
	// beat lasts with its line.
	anim, frames int
}

// palette is what the arena knows of a world's elements: their colours,
// and the element each status comes from.
type palette struct {
	colours  map[string]uint8
	statuses map[string]string
}

// Colours of things that are not elements.
const (
	colourSteel uint8 = 252
	colourGuard uint8 = 250
	colourMana  uint8 = 39
	colourAlarm uint8 = 196
	colourGold  uint8 = 220
	colourMiss  uint8 = 245
)

func paletteOf(elements []combat.ElementSpec) palette {
	p := palette{colours: map[string]uint8{}, statuses: map[string]string{}}

	for _, element := range elements {
		if element.Colour != 0 {
			p.colours[element.ID] = element.Colour
		}

		if element.Status != "" {
			p.statuses[element.Status] = element.ID
		}
	}

	return p
}

// colourOf is the colour of an element; physical blows are steel.
func (p palette) colourOf(element string) uint8 {
	if colour, ok := p.colours[element]; ok {
		return colour
	}

	if element == "" || element == combat.Physical {
		return colourSteel
	}

	return colourSpark
}

// statusColour is the colour of a status: its element's, venom's purple.
func (p palette) statusColour(status string) uint8 {
	if status == combat.StatusVenom {
		return colourVenom
	}

	if element, ok := p.statuses[status]; ok {
		return p.colourOf(element)
	}

	return colourSpark
}

var folder = strings.NewReplacer("ą", "a", "ć", "c", "ę", "e", "ł", "l", "ń", "n", "ó", "o", "ś", "s", "ź", "z", "ż", "z")

// statusKey is the key of a status named in an event ("zamrożenie" →
// "zamrozenie"): the dictionaries key statuses by their names without
// diacritics.
func statusKey(name string) string {
	return folder.Replace(strings.ToLower(name))
}

// kindOf is the kind of beat an event is acted out as.
func kindOf(event combat.Event) beatKind {
	switch event.Kind {
	case combat.EvHit:
		switch {
		case event.How == combat.HitBolt:
			return beatBolt
		case event.How == combat.HitBlast:
			return beatStruck
		case strings.Contains(event.Note, "tarcza") || strings.Contains(event.Note, "pancerz"):
			return beatBlock
		}

		return beatSwing
	case combat.EvMaul:
		return beatSwing
	case combat.EvMiss:
		return beatMiss
	case combat.EvCastMiss:
		return beatBoltMiss
	case combat.EvDodge:
		return beatDodge
	case combat.EvBlast:
		return beatBlast
	case combat.EvHealParty:
		return beatHeal
	case combat.EvDrinkHeal, combat.EvDrinkMana:
		return beatDrink
	case combat.EvStatus:
		return beatStatus
	case combat.EvStatusTick, combat.EvVenom:
		return beatTick
	case combat.EvRegen:
		return beatRegen
	case combat.EvAnnounce:
		return beatTelegraph
	case combat.EvBroken:
		return beatBroken
	case combat.EvStunned:
		return beatStunned
	case combat.EvStance:
		return beatStance
	case combat.EvFled:
		return beatFlee
	case combat.EvFleeFailed:
		return beatFleeFail
	case combat.EvRout:
		return beatRout
	case combat.EvSurrender:
		return beatSurrender
	case combat.EvSpare:
		return beatSpare
	case combat.EvExecute:
		return beatExecute
	case combat.EvFalls, combat.EvKnockedOut, combat.EvHeroFalls:
		return beatFall
	case combat.EvCloses, combat.EvApproach, combat.EvOpportunity, combat.EvOpportunityStep:
		return beatStep
	}

	return beatPause
}

// beatsOf turns a step of a fight into beats, starting from the field as
// the screen last had it. It returns the beats and the field after them.
func beatsOf(field []combat.Fighter, step combat.Passage, colours palette, round int) ([]beat, []combat.Fighter) {
	cast := merged(field, step.Before)

	var beats []beat

	if step.Round > round && step.Round > 0 {
		line := fmt.Sprintf("Runda %d", step.Round)
		beats = append(beats, beat{kind: beatRound, line: line, from: cast, to: cast, anim: animFrames[beatRound], frames: animFrames[beatRound]})
	}

	for index, event := range step.Events {
		line := event.Text()
		if index < len(step.Lines) && step.Lines[index] != "" {
			line = step.Lines[index]
		}

		next := applied(cast, event)
		if index == len(step.Events)-1 {
			next = merged(next, step.After)
		}

		kind := kindOf(event)
		element := event.Element
		if kind == beatStatus || kind == beatTick {
			element = colours.statuses[statusKey(event.Status)]
		}

		b := beat{
			kind: kind, event: event, actor: event.Actor, target: event.Target, element: element,
			line: line, from: cast, to: next, anim: animFrames[kind],
		}

		b.colour = colours.colourOf(element)
		if kind == beatTick && event.Kind == combat.EvVenom {
			b.colour = colourVenom
		}

		b.frames = max(b.anim, min(maxTextFrames, (len([]rune(line))+charsPerFrame-1)/charsPerFrame))
		beats = append(beats, b)
		cast = next
	}

	if len(beats) > 0 && step.Moment != "" {
		beats[len(beats)-1].moment = step.Moment
	}

	return beats, cast
}

// merged is the field of the next step: everybody it has, as it has them,
// and those who knelt before and are still waiting for their fate.
func merged(field, next []combat.Fighter) []combat.Fighter {
	out := slices.Clone(next)

	for _, kept := range field {
		if !kept.Surrendered || kept.Gone || kept.HP <= 0 || indexByName(out, kept.Name) >= 0 {
			continue
		}

		out = append(out, kept)
	}

	if len(out) == 0 {
		return slices.Clone(field)
	}

	return out
}

func indexByName(field []combat.Fighter, name string) int {
	for index := range field {
		if field[index].Name == name {
			return index
		}
	}

	return -1
}

// applied is the field after an event: health, mana, statuses and fates
// as the event says, before the step's own account settles the rest.
func applied(field []combat.Fighter, event combat.Event) []combat.Fighter {
	out := slices.Clone(field)
	for index := range out {
		out[index].Statuses = slices.Clone(out[index].Statuses)
	}

	target, actor := indexByName(out, event.Target), indexByName(out, event.Actor)

	hurt := func(at, amount int) {
		if at >= 0 {
			out[at].HP = max(0, out[at].HP-amount)
		}
	}

	heal := func(at, amount int) {
		if at >= 0 {
			out[at].HP = min(out[at].MaxHP, out[at].HP+amount)
		}
	}

	switch event.Kind {
	case combat.EvHit, combat.EvMaul, combat.EvStatusTick, combat.EvVenom:
		hurt(target, event.Amount)
	case combat.EvRegen:
		heal(target, event.Amount)
	case combat.EvDrinkHeal:
		heal(actor, event.Amount)
	case combat.EvDrinkMana:
		if actor >= 0 {
			out[actor].Mana = min(out[actor].MaxMana, out[actor].Mana+event.Amount)
		}
	case combat.EvHealParty:
		for index := range out {
			if out[index].Side == combat.Heroes && out[index].HP > 0 && !out[index].Gone {
				heal(index, event.Amount)
			}
		}
	case combat.EvStatus:
		if key := statusKey(event.Status); target >= 0 && !slices.Contains(out[target].Statuses, key) {
			out[target].Statuses = append(out[target].Statuses, key)
			slices.Sort(out[target].Statuses)
		}
	case combat.EvAnnounce:
		if actor >= 0 {
			out[actor].Telegraph = true
		}
	case combat.EvBroken:
		if actor >= 0 {
			out[actor].Telegraph = false
		}
	case combat.EvFalls, combat.EvKnockedOut, combat.EvHeroFalls:
		if target >= 0 {
			out[target].HP, out[target].Telegraph, out[target].Statuses = 0, false, nil
		}
	case combat.EvSurrender:
		if actor >= 0 {
			out[actor].Surrendered, out[actor].Telegraph = true, false
		}
	case combat.EvRout:
		if actor >= 0 {
			out[actor].Gone = true
		}
	case combat.EvFled:
		if actor >= 0 {
			// Whoever follows the runner leaves with them.
			for index := range out {
				if out[index].Side == out[actor].Side {
					out[index].Gone = true
				}
			}
		}
	case combat.EvSpare:
		if target >= 0 {
			out[target].Gone = true
		}
	case combat.EvExecute:
		if target >= 0 {
			out[target].HP = 0
		}
	}

	return out
}
