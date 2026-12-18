package game

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/sebastianrozmus/neuro-processor/internal/plural"
)

func TestFeeAsked(t *testing.T) {
	for text, want := range map[string]bool{
		"jaka stawka?":                       true,
		"Ileż to bierzecie za dzień służby?": true,
		"Jaka zapłata?":                      true,
		"Za ile poszłaby pani ze mną?":       true,
		"co chcesz za wyprawe":               true,
		"a ile?":                             true,
		"ile kosztuje twoja służba?":         true,
		"idziesz ze mną?":                    false,
		"ile masz lat?":                      false,
		"skąd masz ten topór?":               false,
		"dam ci 80, ile chcesz?":             false,
		"dam ci podwyżkę, jaka stawka?":      false,
	} {
		if got := feeAsked(text); got != want {
			t.Errorf("feeAsked(%q) = %v, want %v", text, got, want)
		}
	}
}

// A mercenary in small talk names no fee unasked, but the brief lets him
// name it when asked; asked, his answer is no error in v27 nor in v28.
func TestFeeAskedIsAnswered(t *testing.T) {
	lore := "Twoja służba kosztuje: «Umowa najmu» 60 korków."

	// v27: the realm does not forbid the fee when it is asked.
	asked := NarrateRequest{Merchant: Merchant{Name: "Rataj", Currency: "korków"}, Text: "jaka stawka?", Decision: Decision{Outcome: OutcomeChat}, Lore: lore, Role: RoleMercenary}
	narrator := &scriptedNarrator{replies: []string{"[spokój] 60 korków, płatne raz, z góry."}}
	if text, err := Narrate(context.Background(), narrator, asked); err != nil || narrator.calls != 1 || text != narrator.replies[0] {
		t.Errorf("v27 fee asked for refused: %q, %v after %d calls", text, err, narrator.calls)
	}

	// v28: the fee's slot is offered and its use passes.
	fee := WareSlots([]Ware{{Name: HireName, Price: 60}}, plural.Of("korków"))
	chat28 := NarrateRequest{Merchant: Merchant{Name: "Rataj", Currency: "korków"}, Text: "Ileż to bierzecie za dzień służby?",
		Decision: Decision{Outcome: OutcomeChat, Format: FormatV28, Currency: "korków"}, Lore: lore, Role: RoleMercenary, Slots: fee}
	if line := chat28.SlotLine(); !strings.Contains(line, "{cena:umowa_najmu}") {
		t.Errorf("the fee not offered when asked: %q", line)
	}

	narrator = &scriptedNarrator{replies: []string{"Za {cena:umowa_najmu} pójdę z tobą choćby na bagna."}}
	reply, err := NarrateReply(context.Background(), narrator, chat28, nil)
	if err != nil || narrator.calls != 1 || !strings.Contains(reply.Text, "Za 60 korków pójdę") || reply.Raw != narrator.replies[0] {
		t.Errorf("v28 fee asked for refused: %q, %v after %d calls", reply.Text, err, narrator.calls)
	}

	// Not asked, the fee is refused in both formats alike: corrected, and
	// after the second try the canned line, never the line with the fee.
	unasked27 := asked
	unasked27.Text, unasked27.Forbidden = "idziesz ze mną?", []int{60}
	unasked28 := chat28
	unasked28.Text = "idziesz ze mną?"

	var rejection *Rejection
	_, err = NarrateReply(context.Background(), &scriptedNarrator{replies: []string{"[spokój] 60 korków i idę."}}, unasked27, nil)
	if !errors.As(err, &rejection) || rejection.Kept {
		t.Errorf("v27 unasked fee kept: %v", err)
	}

	_, err = NarrateReply(context.Background(), &scriptedNarrator{replies: []string{"Za {cena:umowa_najmu} idę."}}, unasked28, nil)
	if !errors.As(err, &rejection) || rejection.Kept || rejection.Attempts[0].Reason != reasonUnaskedSlot {
		t.Errorf("v28 unasked fee kept: %v", err)
	}

	// The other bans hold whatever the player asks: a companion proposes
	// no pay, a line told to name no amount names none.
	mate := NarrateRequest{Merchant: Merchant{Name: "Bogna", Currency: "kapsli"}, Text: "jaka stawka?", Decision: Decision{Outcome: OutcomeChat}, Role: RoleCompanion}
	narrator = &scriptedNarrator{replies: []string{"[spokój] Daj 30 kapsli.", "[spokój] Umowa stoi."}}
	if text, _ := Narrate(context.Background(), narrator, mate); text != "[spokój] Umowa stoi." || narrator.calls != 2 {
		t.Errorf("a companion's price when asked: %q after %d calls", text, narrator.calls)
	}

	if !unasked("Nie podawaj żadnych kwot.", false, "jaka stawka?") || unasked(chatBriefs[RoleMercenary], false, "jaka stawka?") ||
		!unasked(chatBriefs[RoleMercenary], false, "idziesz?") || !unasked(chatBriefs[RoleMercenary], true, "jaka stawka?") {
		t.Error("unasked does not follow the brief")
	}
}
