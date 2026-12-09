package combat

import (
	"context"
	"errors"
)

// MomentKind is what kind of moment of a fight is to be told.
type MomentKind int

const (
	MomentLine MomentKind = iota
	MomentSurrender
	MomentRout
	MomentFall
	MomentCombo
	MomentCrit
	MomentAnnounce
	MomentKnockedOut
	MomentTaunt
	MomentVictory
)

// Moment is one moment of a fight for a narrator: who did what to whom,
// with what, in which style. The line it gets back has slots the engine
// fills ({kto}, {kogo:B}...), so the narrator declines nothing (§6a).
type Moment struct {
	Kind    MomentKind
	Actor   Ref
	Target  Ref
	Element string
	Status  string
	Amount  int
	Temper  string
	Style   string
	Recent  []string
	// Used are the templates the fight already used; Line adds to it.
	Used map[string]bool
	// Event is the rules' account of the moment.
	Event Event
}

// CombatNarrator words a moment of a fight.
type CombatNarrator interface {
	Line(ctx context.Context, moment Moment) (string, error)
}

// Templates is the narrator that never fails: a variant from its bank of
// templates with slots, or the rules' own line of the moment when the bank
// has none that fits (or there is no bank).
type Templates struct {
	Bank Bank
}

// Line is a line of the moment.
func (t Templates) Line(_ context.Context, moment Moment) (string, error) {
	if t.Bank == nil {
		return moment.Event.Text(), nil
	}

	return t.Bank.Line(moment), nil
}

// ErrUnavailable is what a narrator without a model behind it answers.
var ErrUnavailable = errors.New("narrator walki niedostępny")

// Small is the small model of §6b (llama-server or wllama): not trained
// yet, so it is always unavailable and the templates speak.
type Small struct{}

// Line is never there yet.
func (Small) Line(context.Context, Moment) (string, error) {
	return "", ErrUnavailable
}

// momentRank is how much each moment deserves a line of its own (§6a):
// the lower, the more.
var momentRank = map[MomentKind]int{
	MomentSurrender: 1, MomentRout: 2, MomentFall: 3, MomentCombo: 4, MomentCrit: 5, MomentAnnounce: 6, MomentKnockedOut: 7,
}

// MomentFor is the moment of character an event is, if it is one: a plea
// for mercy and its answer, a rout, a boss or elite falling, a combination
// of elements, a critical hit, a boss's announced blow, a companion down.
// Plain blows are routine and go to the templates.
func MomentFor(event Event, elite bool) (MomentKind, bool) {
	switch {
	case event.Kind == EvSurrender || event.Kind == EvSpare || event.Kind == EvExecute:
		return MomentSurrender, true
	case event.Kind == EvRout:
		return MomentRout, true
	case event.Kind == EvFalls && elite:
		return MomentFall, true
	case (event.Kind == EvHit || event.Kind == EvMaul) && event.Combo != "":
		return MomentCombo, true
	case event.Kind == EvHit && event.Crit:
		return MomentCrit, true
	case event.Kind == EvAnnounce && elite:
		return MomentAnnounce, true
	case event.Kind == EvKnockedOut:
		return MomentKnockedOut, true
	}

	return MomentLine, false
}

// Trigger is the event of a round most worth a line of its own, if any:
// at most one a round goes to a model.
func Trigger(events []Event, elite func(id int) bool) (int, MomentKind, bool) {
	best, kind, rank := -1, MomentLine, 99

	for index, event := range events {
		id := event.ActorID
		if event.Kind == EvFalls {
			id = event.TargetID
		}

		if moment, ok := MomentFor(event, elite(id)); ok && momentRank[moment] < rank {
			best, kind, rank = index, moment, momentRank[moment]
		}
	}

	return best, kind, best >= 0
}
