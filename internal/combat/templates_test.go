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
