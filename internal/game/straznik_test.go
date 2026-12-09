package game

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/sebastianrozmus/neuro-processor/internal/plural"
)

// fakeGuard faults the lines listed in issues and repairs by repairs.
type fakeGuard struct {
	issues  map[string][]string
	repairs map[string]string
	tries   int
	err     error
	turns   []GuardTurn
}

func (g *fakeGuard) Rerolls() int { return g.tries }

func (g *fakeGuard) Guard(_ context.Context, turn GuardTurn) (GuardVerdict, error) {
	g.turns = append(g.turns, turn)
	if g.err != nil {
		return GuardVerdict{}, g.err
	}

	if turn.Mode == "repair" {
		if fixed, ok := g.repairs[turn.Reply]; ok {
			return GuardVerdict{Text: fixed, Repaired: true, Changes: []string{"naprawa"}}, nil
		}

		return GuardVerdict{Text: turn.Reply, Issues: g.issues[turn.Reply]}, nil
	}

	return GuardVerdict{Text: turn.Reply, Issues: g.issues[turn.Reply]}, nil
}

func withGuard(t *testing.T, guard PriceGuard) {
	t.Helper()
	SetPriceGuard(guard)
	t.Cleanup(func() { SetPriceGuard(nil) })
}

const (
	sumLine   = "{oferta}? Za mało. Chcę {cena}. Razem wychodzi {cena}."
	twoFaults = "{oferta}? Za mało. Chcę {cena}. Razem {cena}, a Wszystko Razem {cena}."
	cleanLine = "{oferta}? Za mało. Chcę {cena}, ani grosza mniej."
)

func TestGuardRerollsAndTakesTheFirstCleanLine(t *testing.T) {
	guard := &fakeGuard{issues: map[string][]string{sumLine: {"suma-jednej-ceny"}}, tries: 2}
	withGuard(t, guard)

	narrator := &scriptedNarrator{replies: []string{sumLine, cleanLine}}
	reply, err := NarrateReply(context.Background(), narrator, NarrateRequest{Decision: counter28()}, nil)
	if err != nil || reply.Raw != cleanLine || narrator.calls != 2 {
		t.Fatalf("got %q, %v after %d calls", reply.Raw, err, narrator.calls)
	}

	if want := "[spokój] 22 złote? Za mało. Chcę 112 złotych, ani grosza mniej."; reply.Text != want {
		t.Errorf("text = %q, want %q", reply.Text, want)
	}

	// The guard reads the [GRA] block the model saw, the slots and the line as written.
	turn := guard.turns[0]
	if turn.Format != "v28" || turn.Reply != sumLine || turn.Slots["cena"] != "112 złotych" || !slices.Contains(turn.Money, "oferta") ||
		!strings.Contains(turn.Gra, "{cena}") || strings.Contains(turn.Gra, "112") {
		t.Errorf("turn = %+v", turn)
	}
}

func TestGuardRepairsTheBestLineWhenRerollsRunOut(t *testing.T) {
	guard := &fakeGuard{
		issues:  map[string][]string{sumLine: {"suma-jednej-ceny"}, twoFaults: {"suma-jednej-ceny", "zdania:4"}},
		repairs: map[string]string{sumLine: "{oferta}? Za mało. Chcę {cena}."},
		tries:   2,
	}
	withGuard(t, guard)

	narrator := &scriptedNarrator{replies: []string{twoFaults, sumLine, twoFaults}}
	reply, err := NarrateReply(context.Background(), narrator, NarrateRequest{Decision: counter28()}, nil)
	if err != nil || narrator.calls != 3 {
		t.Fatalf("%v after %d calls", err, narrator.calls)
	}

	if reply.Raw != "{oferta}? Za mało. Chcę {cena}." || reply.Text != "[spokój] 22 złote? Za mało. Chcę 112 złotych." {
		t.Errorf("reply = %+v", reply)
	}

	// Nothing unambiguous to repair: the best line stays as written.
	guard.repairs = nil
	narrator = &scriptedNarrator{replies: []string{twoFaults, sumLine, twoFaults}}
	if reply, _ := NarrateReply(context.Background(), narrator, NarrateRequest{Decision: counter28()}, nil); reply.Raw != sumLine {
		t.Errorf("kept %q, want the line with fewest problems", reply.Raw)
	}
}

func TestGuardThatFailsLetsTheLineThrough(t *testing.T) {
	withGuard(t, &fakeGuard{err: errors.New("brak połączenia"), tries: 2})

	narrator := &scriptedNarrator{replies: []string{sumLine}}
	if reply, err := NarrateReply(context.Background(), narrator, NarrateRequest{Decision: counter28()}, nil); err != nil || reply.Raw != sumLine || narrator.calls != 1 {
		t.Errorf("got %q, %v after %d calls", reply.Raw, err, narrator.calls)
	}
}

func TestGuardV27GetsTheTextAndTheCurrencyForms(t *testing.T) {
	guard := &fakeGuard{tries: 2}
	withGuard(t, guard)

	request := counterRequest()
	request.Decision.Currency = "denarów"
	narrator := &scriptedNarrator{replies: []string{"Za 80? Daj 140."}}
	if _, err := Narrate(context.Background(), narrator, request); err != nil {
		t.Fatal(err)
	}

	turn := guard.turns[0]
	if turn.Format != "v27" || turn.Reply != "Za 80? Daj 140." || len(turn.Forms) != 4 || turn.Forms[3] != "denarów" || len(turn.Slots) != 0 {
		t.Errorf("turn = %+v", turn)
	}
}

func TestGuardLeavesFightsAlone(t *testing.T) {
	guard := &fakeGuard{tries: 2}
	withGuard(t, guard)

	request := NarrateRequest{Decision: Decision{Outcome: OutcomeScene, Scene: "Runda 1."}}
	_, _ = Narrate(context.Background(), &scriptedNarrator{replies: []string{"Runda mija spokojnie."}}, request)
	if len(guard.turns) != 0 {
		t.Errorf("a fight went to the price guard: %+v", guard.turns)
	}
}

// The game already puts the currency after a number in its form when it
// fills a slot (plural.Forms): the guard does not do it again in v28.
func TestFilledSlotsAgreeWithTheNumber(t *testing.T) {
	denar := plural.New("denar", "denar", "denary", "denarów")
	slots := []Slot{
		{Name: "a", Text: denar.Count(1)}, {Name: "b", Text: denar.Count(3)}, {Name: "c", Text: denar.Count(5)},
		{Name: "d", Text: denar.Count(22)}, {Name: "e", Text: plural.Of("złotych").Count(2)}, {Name: "f", Text: plural.Of("złotych").Count(5)},
	}

	got := Fill("{a}, {b}, {c}, {d}, {e}, {f}.", slots)
	if want := "1 denar, 3 denary, 5 denarów, 22 denary, 2 złote, 5 złotych."; got != want {
		t.Errorf("Fill = %q, want %q", got, want)
	}
}
