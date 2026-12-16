package game

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/sebastianrozmus/neuro-processor/internal/speech"
	"github.com/sebastianrozmus/neuro-processor/internal/trace"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

const (
	// MasterName is the name the game master's lines are shown under.
	MasterName = "Mistrz Gry"
	// MasterMark opens every line of the game master in the log.
	MasterMark = MasterName + ": "

	masterPersona = "Mistrz Gry prowadzący tę przygodę. Opisujesz walkę barwnie i konkretnie, jak lektor przy stole: " +
		"kto kogo trafił, jak to wyglądało, co czuje poobijany bohater. Masz lekki, nieco złośliwy humor i słabość do dramatycznych pauz."

	masterTimeout = 90 * time.Second
)

// fighters names the heroes and companions on the players' side of a
// fight: the master may leave them out, but not mangle them.
func (r *Realm) fighters(members []string) []string {
	names := append([]string(nil), members...)
	for _, name := range members {
		if hero := r.players[name]; hero != nil {
			for _, mate := range hero.party {
				names = append(names, mate.spec().Name)
			}
		}
	}

	return names
}

// SetMaster gives the world a game master: a narrator asked, after every
// round of combat, to describe what the rules just resolved. Its lines
// arrive asynchronously and go to everyone in the fight. Record, when set,
// receives every line the master answered well.
func (r *Realm) SetMaster(narrator Narrator, record func(NarrateRequest, string)) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.master, r.record = narrator, record
}

// narrateRound asks the game master to describe the round that just ended
// in a fight. While one description is still being written, the next
// rounds go unnarrated rather than queue up.
func (r *Realm) narrateRound(current *fight, members []string) {
	if r.narration != NarrationStory {
		r.narrateMoment(current, members)

		return
	}

	if r.master == nil || len(current.events) == 0 || current.narrating {
		// A round lost to a description still being written is counted:
		// how often it happens is what the latency of the master costs.
		if r.master != nil && current.narrating && len(current.events) > 0 {
			trace.Default.AddEvent(trace.Event{Kind: "mistrz_runda_pominieta", Text: fmt.Sprintf("round=%d events=%d", current.round, len(current.events))})
		}

		current.events, current.sights = nil, nil

		return
	}

	// A long round is told in parts, one call each, every part checked
	// against its own events: told at once, five events and more came out
	// with blows missed or turned into misses.
	parts := RoundParts(strings.Join(current.events, " "))
	requests := make([]NarrateRequest, 0, len(parts))
	guarded := r.fighters(members)
	sights := partSights(current, parts)

	for index, part := range parts {
		requests = append(requests, NarrateRequest{
			Merchant: Merchant{Name: MasterName, Persona: masterPersona, Currency: r.world.Currency},
			Lore:     r.sceneLore(current, members, sights[index]),
			Decision: Decision{Outcome: OutcomeScene, Scene: part, Part: len(parts) > 1, Currency: r.world.Currency},
			Guarded:  guarded,
		})
	}

	current.events, current.sights, current.narrating = nil, nil, true
	master, record := r.master, r.record

	go func() {
		var (
			answered []NarrateRequest
			told     []string
		)

		started := time.Now()

		for index, request := range requests {
			// A part the master failed is left to the rules' own lines,
			// which the player sees anyway.
			began := time.Now()
			text, err := narratePart(master, request)
			tracePart(index, len(requests), time.Since(began), time.Since(started), err == nil && text != "")

			if err == nil && text != "" {
				answered, told = append(answered, request), append(told, text)
			}
		}

		r.mu.Lock()
		defer r.mu.Unlock()
		defer r.notify()

		current.narrating = false

		if len(told) == 0 {
			return
		}

		said := make([]string, 0, len(told))

		for index, text := range told {
			if record != nil {
				record(answered[index], text)
			}

			// The master narrates in no particular mood; a tag is dropped.
			_, text = speech.SplitMood(text)
			said = append(said, r.plainNames(current, text))
		}

		for _, name := range members {
			if listener := r.players[name]; listener != nil {
				r.tell(listener, MasterMark+strings.Join(said, " "))
			}
		}
	}()
}

// tracePart notes how long the master took over one part of a round, and
// since the round's first part began: first_ms is the wait for the first
// line the player sees, total_ms the part itself. tools/synth -fights with
// NEURO_LOG_TALKS gives the p50 and p95 of a session.
func tracePart(index, parts int, took, since time.Duration, ok bool) {
	first := ""
	if index == 0 {
		first = fmt.Sprintf(" first_ms=%.1f", trace.Ms(took))
	}

	trace.Default.AddEvent(trace.Event{
		Kind: "mistrz_czesc",
		Text: fmt.Sprintf("part=%d parts=%d total_ms=%.1f round_ms=%.1f ok=%t%s", index+1, parts, trace.Ms(took), trace.Ms(since), ok, first),
	})
}

// narratePart has the master tell a round, or one part of it, each part
// with time of its own.
func narratePart(master Narrator, request NarrateRequest) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), masterTimeout)
	defer cancel()

	return Narrate(ctx, master, request)
}

// sight is the state of a fight right after one line of a round: who of
// the heroes still fights and everyone's health.
type sight struct {
	members []string
	hp      map[any]int
}

// sightOf notes the state of a fight as it is now.
func (r *Realm) sightOf(current *fight) sight {
	hp := map[any]int{}

	for _, name := range current.members {
		if hero := r.players[name]; hero != nil {
			hp[hero] = hero.hp

			for _, member := range hero.party {
				hp[member] = member.hp
			}
		}
	}

	for _, foe := range slices.Concat(r.monsters[r.world.Index(current.pos)], current.beaten) {
		hp[foe] = foe.hp
	}

	return sight{members: slices.Clone(current.members), hp: hp}
}

// partSights is the state each part of a round left: the sight after the
// last line the part tells. A part is told with it, so a monster that falls
// only in a later part still fights in this one. Nil where the lines were
// not watched (a moment staged outside a fight): the state as it is now.
func partSights(current *fight, parts []string) []*sight {
	sights := make([]*sight, len(parts))
	if len(current.sights) != len(current.events) {
		return sights
	}

	line, said, told := -1, 0, 0

	for index, part := range parts {
		told += len(roundSentences(part))

		for line+1 < len(current.events) && said+len(roundSentences(current.events[line+1])) <= told {
			line++
			said += len(roundSentences(current.events[line]))
		}

		if line >= 0 {
			sights[index] = &current.sights[line]
		}
	}

	return sights
}

// sceneLore words the state of a fight for the game master: as seen, after
// the events it is told with, or as it is now when seen is nil. The state
// follows the events, so a monster with 1 health left that lost 5 had 6.
func (r *Realm) sceneLore(current *fight, members []string, seen *sight) string {
	var lore strings.Builder

	health := func(who any, now int) int {
		if seen != nil {
			if hp, ok := seen.hp[who]; ok {
				return hp
			}
		}

		return now
	}

	if seen != nil {
		members = seen.members
	}

	place := r.placeAt(current.pos)
	fmt.Fprintf(&lore, "Świat: %s. Miejsce walki: %s. %s\n", r.world.Name, place.Name, place.Description)

	if style := r.world.Style; !style.Empty() {
		fmt.Fprintf(&lore, "Styl opowieści: %s\n", style.Look)
	}
	lore.WriteString("Bohaterowie:\n")

	for _, name := range members {
		hero := r.players[name]
		if hero == nil {
			continue
		}

		she := speech.Feminine(hero.name)
		fmt.Fprintf(&lore, "- %s, %s, poziom %d, %s, broń: %s, pancerz: %s\n",
			hero.name, gendered(she, "bohater", "bohaterka"), hero.level, fighterState(health(hero, hero.hp), hero.maxHP(), she), orNothing(hero.weapon), orNothing(hero.armor))

		for _, member := range hero.party {
			spec := member.spec()
			mate := mateFeminine(spec)
			fmt.Fprintf(&lore, "- %s, %s (drużyna: %s), %s\n", spec.Name, genderedRole(spec), hero.name, fighterState(health(member, member.hp), member.maxHealth(), mate))
		}
	}

	lore.WriteString("Przeciwnicy:\n")

	foes := r.monsters[r.world.Index(current.pos)]
	if len(foes) == 0 {
		foes = current.beaten
	}

	for _, foe := range foes {
		state := fmt.Sprintf("zdrowie %d/%d", max(health(foe, foe.hp), 0), foe.maxHP)
		if health(foe, foe.hp) <= 0 {
			state = "pokonany"
		}

		fmt.Fprintf(&lore, "- %s (%s), %s\n", r.foeName(current.pos, foe), describeShape(foe.shape), state)
	}

	return lore.String()
}

// fighterState words the health of a hero or a companion: one with none
// left has fallen, in their gender.
func fighterState(hp, most int, she bool) string {
	if hp <= 0 {
		return gendered(she, "pokonany", "pokonana")
	}

	return fmt.Sprintf("zdrowie %d/%d", hp, most)
}

// describeShape words what kind of creature a monster is.
func describeShape(shape world.Shape) string {
	switch shape {
	case "beast":
		return "bestia"
	case "undead":
		return "nieumarły"
	case "humanoid":
		return "humanoid"
	case "spirit":
		return "duch"
	case "serpent":
		return "wąż"
	case "insect":
		return "owad lub rój"
	case "machine":
		return "maszyna"
	}

	return "galareta"
}
