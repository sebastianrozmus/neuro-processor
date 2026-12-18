package game

import (
	"context"
	"errors"
	"testing"
)

// Both tries refused for soft reasons: the one that repeats the speaker's
// earlier words least is spoken, the last one when they repeat as much.
func TestKeptLineRepeatsLeast(t *testing.T) {
	history := []Line{
		{Player: true, Text: "co słychać?"},
		{Text: "[spokój] Kuźnia stygnie, a węgiel drożeje z każdym dniem. Synowie poszli na ryby nad starą młynówkę."},
	}
	request := NarrateRequest{Merchant: Merchant{Name: "Bonifacy"}, Text: "a co u synów?", Decision: Decision{Outcome: OutcomeChat}, History: history}

	// The second try, though corrected, repeats more than the first.
	narrator := &scriptedNarrator{replies: []string{
		"[spokój] Synowie poszli na ryby, wrócą wieczorem.",
		"[spokój] Kuźnia stygnie, a węgiel drożeje z każdym dniem, synowie poszli na ryby nad starą młynówkę.",
	}}
	var rejection *Rejection
	text, err := Narrate(context.Background(), narrator, request)
	if !errors.As(err, &rejection) || !rejection.Kept || text != narrator.replies[0] {
		t.Errorf("kept %q, %v", text, err)
	}

	// As much repeated: the last try, which heard the correction.
	narrator = &scriptedNarrator{replies: []string{
		"[spokój] Synowie poszli na ryby, wrócą wieczorem.",
		"[spokój] Mówię, synowie poszli na ryby. Wrócą.",
	}}
	if text, _ := Narrate(context.Background(), narrator, request); text != narrator.replies[1] {
		t.Errorf("a tie kept %q", text)
	}

	// An echo and a question: the line without the echo.
	request.Decision.Outcome, request.Text = OutcomeChat, "a co u synów?"
	narrator = &scriptedNarrator{replies: []string{
		"[spokój] Synowie poszli na ryby nad starą młynówkę.",
		"[spokój] Łowią. A ty masz dzieci?",
	}}
	request.Hint = "nie pytaj"
	if text, _ := Narrate(context.Background(), narrator, request); text != narrator.replies[1] {
		t.Errorf("an echo kept over a question: %q", text)
	}
}
