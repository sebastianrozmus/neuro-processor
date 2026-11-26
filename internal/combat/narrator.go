package combat

import "context"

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
