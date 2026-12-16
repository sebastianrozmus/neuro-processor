package game

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/sebastianrozmus/neuro-processor/internal/speech"
	"github.com/sebastianrozmus/neuro-processor/internal/trace"
)

// GuardTurn is a keeper's line as the price guard checks it: the [GRA]
// block the model saw, what the player said, the line as written (slots
// and all in v28) and the keeper's earlier lines.
type GuardTurn struct {
	Format   string            `json:"format"`
	System   string            `json:"system"`
	Gra      string            `json:"gra"`
	Player   string            `json:"player"`
	Reply    string            `json:"reply"`
	Previous []string          `json:"previous"`
	Slots    map[string]string `json:"slots"`
	Money    []string          `json:"money"`
	// Forms are the currency's forms (nominative, after 1, after 2–4,
	// after 5+), for the v27 line, which writes amounts in digits.
	Forms []string `json:"forms"`
	// Mode is "check" or "repair".
	Mode string `json:"mode"`
}

// GuardVerdict is what the guard found: the problems left, and the line,
// repaired when a repair was unambiguous.
type GuardVerdict struct {
	Issues   []string `json:"issues"`
	Text     string   `json:"text"`
	Changes  []string `json:"changes"`
	Repaired bool     `json:"repaired"`
}

// PriceGuard checks a keeper's line after the model wrote it, by the same
// rules as the tests of the talking model (check28v2), whatever model
// wrote it: amounts and slots, a sum quoted for one price, the length.
type PriceGuard interface {
	Guard(ctx context.Context, turn GuardTurn) (GuardVerdict, error)
	// Rerolls is how many times a line with problems is written anew
	// before the best one is repaired.
	Rerolls() int
}

var (
	priceGuardMu sync.RWMutex
	priceGuard   PriceGuard
)

// SetPriceGuard turns the price guard on for every keeper's line; nil
// turns it off.
func SetPriceGuard(guard PriceGuard) {
	priceGuardMu.Lock()
	defer priceGuardMu.Unlock()

	priceGuard = guard
}

func currentGuard() PriceGuard {
	priceGuardMu.RLock()
	defer priceGuardMu.RUnlock()

	return priceGuard
}

// Brief is the [GRA] block of a request without the correction: what the
// decision asks for, the hint, in v28 the feeling and the slots, and the
// length limit. The prompt and the price guard read the same text.
func (r NarrateRequest) Brief() string {
	hint := ""
	if r.Hint != "" {
		hint = " " + r.Hint
	}

	if r.Decision.v28() && r.Decision.Feeling != "" {
		hint += " " + r.Decision.Feeling
	}

	if slots := r.SlotLine(); r.Decision.v28() && slots != "" {
		hint += " " + slots
	}

	brief := r.decision().BriefFor(r.Role) + hint

	return brief + " " + fitLimit(brief, r.Decision)
}

// fitLimit is the length line of a brief that does not contradict what
// the brief itself asks: "Odpowiedz jednym krótkim zdaniem" closed by "od
// jednego do trzech zdań" left the model to pick (run39 review, 60). The
// v27 limit stays as the run23 model learnt it.
func fitLimit(brief string, d Decision) string {
	if !d.v28() || d.Outcome == OutcomeScene {
		return d.Limit()
	}

	switch {
	case strings.Contains(brief, "jednym krótkim zdaniem") || strings.Contains(brief, "jednym zdaniem"):
		return "Długość odpowiedzi: " + counts[1] + "."
	case strings.Contains(brief, "najwyżej dwoma zdaniami") || strings.Contains(brief, "najwyżej dwoma krótkimi zdaniami"):
		return "Długość odpowiedzi: od " + countsOf[1] + " do " + countsOf[2] + " zdań."
	}

	return d.Limit()
}

// decision is the request's decision as the speaker words it: the mood in
// their gender, as their card tells it.
func (r NarrateRequest) decision() Decision {
	decision := r.Decision
	decision.masculine = r.Merchant.Name != MasterName && !speech.FeminineOf(r.Merchant.Name, r.Merchant.Persona)

	return decision
}

// guardTurn is the request and a line as the guard checks it. The system
// part holds what check28v2 reads there: the speaker and what they know.
func (r NarrateRequest) guardTurn(line string, mode string) GuardTurn {
	turn := GuardTurn{
		Format: string(FormatV27),
		System: "TWOJA POSTAĆ: " + r.Merchant.Persona + "\n\nCO WIESZ:\n" + r.Lore,
		Gra:    strings.TrimSpace(r.Brief()),
		Player: r.Text,
		Reply:  line,
		Slots:  map[string]string{},
		Forms:  r.Decision.forms().List(),
		Mode:   mode,
	}

	history := r.History
	if r.Decision.v28() {
		turn.Format = string(FormatV28)
		history = RawHistory(history)

		for _, slot := range r.offered() {
			turn.Slots[slot.Name] = slot.Text
			if slot.Money {
				turn.Money = append(turn.Money, slot.Name)
			}
		}
	}

	for _, past := range history {
		if !past.Player {
			turn.Previous = append(turn.Previous, past.Text)
		}
	}

	return turn
}

// guarded is a line the game's own checks passed and the guard did not.
type guarded struct {
	line   string
	issues int
}

// guardLine asks the guard about a line; ok is false when the guard found
// problems. A guard that fails lets the line through: it may only make a
// line better, never stop the talk.
func guardLine(ctx context.Context, guard PriceGuard, request NarrateRequest, line string) (string, []string, bool) {
	verdict, err := guard.Guard(ctx, request.guardTurn(line, "check"))
	if err != nil {
		trace.Default.AddEvent(trace.Event{At: time.Now(), Kind: "straznik-blad", Who: request.Merchant.Name, Text: err.Error()})

		return line, nil, true
	}

	if len(verdict.Issues) > 0 {
		return line, verdict.Issues, false
	}

	if verdict.Text != "" {
		line = verdict.Text
	}

	return line, nil, true
}

// repairBest repairs the line with the fewest problems, the first of them
// on a tie, and logs what is left.
func repairBest(ctx context.Context, guard PriceGuard, request NarrateRequest, lines []guarded) string {
	best := lines[0]
	for _, line := range lines[1:] {
		if line.issues < best.issues {
			best = line
		}
	}

	verdict, err := guard.Guard(ctx, request.guardTurn(best.line, "repair"))
	if err != nil || verdict.Text == "" {
		trace.Default.AddEvent(trace.Event{At: time.Now(), Kind: "straznik-zostawia", Who: request.Merchant.Name, Text: best.line})

		return best.line
	}

	kind := "straznik-zostawia"
	if verdict.Repaired {
		kind = "straznik-naprawia"
	}

	trace.Default.AddEvent(trace.Event{At: time.Now(), Kind: kind, Who: request.Merchant.Name,
		Text: best.line + " => " + verdict.Text + " [" + strings.Join(append(verdict.Changes, verdict.Issues...), "; ") + "]"})

	return verdict.Text
}
