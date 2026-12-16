package game

import (
	"context"
	"strings"
	"time"

	"github.com/sebastianrozmus/neuro-processor/internal/combat"
	"github.com/sebastianrozmus/neuro-processor/internal/speech"
)

// CombatNarration is how fights are told (§6a).
type CombatNarration string

const (
	// NarrationStory is the game as it was: the players read the rules'
	// lines and the master tells every round whole. The default.
	NarrationStory CombatNarration = ""
	// NarrationTemplates: routine lines from the bank of templates, no
	// model at all.
	NarrationTemplates CombatNarration = "szablony"
	// NarrationLLM: templates, and the master (the big model) only for the
	// moments of character, one line a round at most.
	NarrationLLM CombatNarration = "duzy"
	// NarrationSmall: templates, and the small model of §6b for the
	// moments; until it is trained the templates speak alone.
	NarrationSmall CombatNarration = "maly"
)

// The time a moment's line may take before the templates stand alone.
const (
	momentTimeoutLLM   = 4 * time.Second
	momentTimeoutSmall = 1500 * time.Millisecond
)

// SetCombatNarration chooses how fights are told.
func (r *Realm) SetCombatNarration(mode CombatNarration) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.narration = mode
	if r.bank == nil && mode != NarrationStory {
		r.bank = combat.DefaultBank()
	}
}

// moment is an event of the round with the names it needs, kept for the
// choice of the round's moment of character.
type moment struct {
	event         combat.Event
	actor, target combat.Ref
	elite         bool
}

// shown is the line the players read for an event: the rules' own in the
// story mode, a template otherwise. The master always gets the rules'.
func (r *Realm) shown(current *fight, snap *snapshot, event combat.Event) string {
	if r.narration == NarrationStory || r.bank == nil {
		return event.Text()
	}

	actor, target := refOf(snap, event.ActorID), refOf(snap, event.TargetID)
	elite := false

	for _, id := range []int{event.ActorID, event.TargetID} {
		if unit := snap.state.Unit(id); unit != nil && (unit.Boss || unit.Kind == combat.KindMonster && unit.Tier >= 3) {
			elite = true
		}
	}

	current.moments = append(current.moments, moment{event: event, actor: actor, target: target, elite: elite})

	if current.used == nil {
		current.used = map[string]bool{}
	}

	return r.bank.Line(combat.Moment{Actor: actor, Target: target, Amount: event.Amount, Status: event.Status, Element: event.Element, Event: event, Used: current.used})
}

// refOf is how a unit of the snapshot is named, with its gender.
func refOf(snap *snapshot, id int) combat.Ref {
	if unit := snap.state.Unit(id); unit != nil {
		return unit.Ref
	}

	return combat.Ref{}
}

// momentNarrator is the backend that tells a moment of character.
func (r *Realm) momentNarrator(current *fight, members []string) (combat.CombatNarrator, time.Duration) {
	switch r.narration {
	case NarrationLLM:
		if r.master == nil {
			return nil, 0
		}

		return &masterMoments{master: r.master, lore: r.sceneLore(current, members, nil), guarded: r.fighters(members), currency: r.world.Currency}, momentTimeoutLLM
	case NarrationSmall:
		return combat.Small{}, momentTimeoutSmall
	}

	return nil, 0
}

// narrateMoment tells, at the end of a round in a mode with templates, the
// one moment of character the round had, if any, through the backend; the
// players already read the template, so a failure costs nothing.
func (r *Realm) narrateMoment(current *fight, members []string) {
	moments := current.moments
	current.moments, current.events, current.sights = nil, nil, nil

	events := make([]combat.Event, len(moments))
	for index, kept := range moments {
		events[index] = kept.event
	}

	index, kind, ok := combat.Trigger(events, func(id int) bool {
		for _, kept := range moments {
			if (kept.event.ActorID == id || kept.event.TargetID == id) && kept.elite {
				return true
			}
		}

		return false
	})

	backend, timeout := r.momentNarrator(current, members)
	if !ok || backend == nil || current.narrating {
		return
	}

	chosen := moments[index]
	request := combat.Moment{Kind: kind, Actor: chosen.actor, Target: chosen.target, Amount: chosen.event.Amount, Status: chosen.event.Status, Element: chosen.event.Element, Event: chosen.event}
	current.narrating = true

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		text, err := backend.Line(ctx, request)

		r.mu.Lock()
		defer r.mu.Unlock()
		defer r.notify()

		current.narrating = false

		if err != nil || strings.TrimSpace(text) == "" {
			return
		}

		_, text = speech.SplitMood(text)
		text = r.plainNames(current, text)

		for _, name := range members {
			if listener := r.players[name]; listener != nil {
				r.tell(listener, MasterMark+text)
			}
		}
	}()
}

// masterMoments is the big model as a narrator of moments: the master,
// briefed with the moment's one rules' line and the scene, checked by the
// same validators as a round.
type masterMoments struct {
	master   Narrator
	lore     string
	guarded  []string
	currency string
}

// Line is the master's sentence on the moment.
func (m *masterMoments) Line(ctx context.Context, moment combat.Moment) (string, error) {
	return Narrate(ctx, m.master, NarrateRequest{
		Merchant: Merchant{Name: MasterName, Persona: masterPersona, Currency: m.currency},
		Lore:     m.lore,
		Decision: Decision{Outcome: OutcomeScene, Scene: moment.Event.Text(), Currency: m.currency},
		Guarded:  m.guarded,
	})
}
