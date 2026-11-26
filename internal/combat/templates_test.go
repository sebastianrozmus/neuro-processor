package combat

import (
	"context"
	"strings"
	"testing"
	"unicode"
)

func TestBankFillsSlotsAndGenders(t *testing.T) {
	wolf := Ref{Name: "Wilczyca", Gender: Feminine, Forms: Cases{Gen: "Wilczycy", Acc: "Wilczycę", Ins: "Wilczycą"}}
	rat := Ref{Name: "Szczur 2", Twin: 2, Forms: Cases{Acc: "Szczura"}}
	moment := MomentOf(Event{Kind: EvMaul, Amount: 7}, wolf, rat)

	line, err := Fill("{kto} {rani|rani|rani|ranią} {kogo:B} na {ile} zdrowia, {>sam|sama|samo|sami} {kto:D} nie widzi.", moment)
	if err != nil || line != "Wilczyca rani Szczura 2 na 7 zdrowia, sam Wilczycy nie widzi." {
		t.Errorf("%q, %v", line, err)
	}

	for _, broken := range []string{"{kto} ma 3 rany.", "{nieznany}", "{kogo:D}", "{a|b}"} {
		if _, err := Fill(broken, moment); err == nil {
			t.Errorf("accepted %q", broken)
		}
	}
}

func TestBankCoversTheMomentsAndFallsBack(t *testing.T) {
	bank := DefaultBank()

	for key, variants := range bank {
		if len(variants) < 2 {
			t.Errorf("%s: %d variants", key, len(variants))
		}
	}

	// Names without forms take a variant in the nominative only.
	hero, rat := Ref{Name: "Ala", Gender: Feminine}, Ref{Name: "Szczur"}
	event := Event{Kind: EvHit, How: HitStrike, Actor: "Ala", Target: "Szczur", Amount: 5}
	line, _ := Templates{Bank: bank}.Line(context.Background(), MomentOf(event, hero, rat))

	if !strings.Contains(line, "5") || strings.Contains(line, "{") || line == event.Text() {
		t.Errorf("line %q", line)
	}

	// What the bank does not know is the rules' line.
	venom := Event{Kind: EvVenom, Target: "Ala", Amount: 3}
	if line, _ := (Templates{Bank: bank}).Line(context.Background(), MomentOf(venom, Ref{}, hero)); line != venom.Text() {
		t.Errorf("fallback %q", line)
	}

	// Every template of the bank fills with full forms, without digits of its own.
	full := Ref{Name: "Ala", Forms: Cases{Gen: "Ali", Dat: "Ali", Acc: "Alę", Ins: "Alą", Loc: "Ali", Voc: "Alu"}}
	moment := Moment{Actor: full, Target: full, Amount: 4, Status: "mokry", Event: Event{Power: "Iskra"}}

	for key, variants := range bank {
		for _, template := range variants {
			line, err := Fill(template, moment)
			if err != nil && !strings.Contains(template, "{czym:") {
				t.Errorf("%s: %q: %v", key, template, err)
			}

			if strings.IndexFunc(strings.ReplaceAll(line, "4", ""), unicode.IsDigit) >= 0 {
				t.Errorf("%s: digits in %q", key, line)
			}
		}
	}
}

func TestBankNeverRepeatsInAFight(t *testing.T) {
	bank := DefaultBank()
	used := map[string]bool{}
	hero, rat := Ref{Name: "Ala", Gender: Feminine}, Ref{Name: "Szczur"}
	seen := map[string]bool{}

	// Names without forms: every nominative variant once before any again.
	fitting := 0
	for _, template := range bank["cios"] {
		if _, err := Fill(template, MomentOf(Event{Kind: EvHit, Amount: 1}, hero, rat)); err == nil {
			fitting++
		}
	}

	for blow := range fitting {
		line := bank.Line(Moment{Actor: hero, Target: rat, Amount: 3, Used: used, Event: Event{Kind: EvHit, Amount: 3, ActorID: blow}})
		shape := strings.ReplaceAll(line, "3", "")
		if seen[shape] {
			t.Fatalf("blow %d repeats %q", blow, line)
		}

		seen[shape] = true
	}

	if fitting < 4 {
		t.Errorf("only %d variants of a blow fit names without forms", fitting)
	}

	// Past them all, the bank starts over instead of failing.
	if line := bank.Line(Moment{Actor: hero, Target: rat, Amount: 3, Used: used, Event: Event{Kind: EvHit, Amount: 3}}); strings.Contains(line, "atakuje:") {
		t.Errorf("fell back to the rules: %q", line)
	}

	for key, variants := range bank {
		if len(variants) < 8 {
			t.Errorf("%s: %d variants, want 8", key, len(variants))
		}
	}
}

func TestMomentTriggers(t *testing.T) {
	events := []Event{
		{Kind: EvHit, ActorID: 1, Amount: 4},
		{Kind: EvKnockedOut, TargetID: 2},
		{Kind: EvHit, ActorID: 1, Crit: true},
		{Kind: EvFalls, TargetID: 10},
		{Kind: EvSurrender, ActorID: 11},
	}

	elite := func(id int) bool { return id == 10 }
	if index, kind, ok := Trigger(events, elite); !ok || index != 4 || kind != MomentSurrender {
		t.Errorf("trigger %d %v %v", index, kind, ok)
	}

	if index, kind, _ := Trigger(events[:4], elite); index != 3 || kind != MomentFall {
		t.Errorf("boss fall: %d %v", index, kind)
	}

	if _, _, ok := Trigger(events[:1], elite); ok {
		t.Error("a plain blow is a moment")
	}

	if _, err := (Small{}).Line(context.Background(), Moment{}); err != ErrUnavailable {
		t.Error("the small model answers")
	}
}
