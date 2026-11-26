package combat

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Bank is the bank of templates of the narrator (§6a): for each kind of
// moment a few variants with slots the engine fills, so that nothing the
// player reads is declined by a model.
//
// Slots: {kto} and {kogo} are who acts and whom it is done to, in the
// nominative; {kto:D}, {kogo:B}, {kogo:C}, {kogo:N}, {kogo:Ms} the other
// cases (D, C, B, N, Ms, W); {ile} the amount, {czym} the power, {status}
// the status. {a|b|c|d} is a word in the actor's gender (masculine,
// feminine, neuter, plural), {>a|b|c|d} in the target's.
type Bank map[string][]string

//go:embed data/lines.json
var defaultLines []byte

// DefaultBank is the first bank of templates.
func DefaultBank() Bank {
	var bank Bank
	if err := json.Unmarshal(defaultLines, &bank); err != nil {
		panic(err)
	}

	return bank
}

// momentKeys are the kinds of events the bank has templates for.
func momentKey(event Event) string {
	switch event.Kind {
	case EvHit:
		if event.How == HitBolt || event.How == HitBlast {
			return "moc"
		}

		return "cios"
	case EvMiss:
		return "pudlo"
	case EvMaul:
		return "rana"
	case EvFalls:
		return "upadek"
	case EvStatus:
		return "status"
	case EvAnnounce:
		return "zapowiedz"
	case EvSurrender:
		return "kapitulacja"
	case EvRout:
		return "ucieczka_wroga"
	case EvSpare:
		return "oszczedzenie"
	case EvExecute:
		return "dobicie"
	}

	return ""
}

var slot = regexp.MustCompile(`\{([^{}]*)\}`)

// Fill puts the moment into a template. It fails on an unknown slot, on a
// form of a name the moment does not know, and on a digit outside {ile}:
// the bank never writes numbers itself.
func Fill(template string, moment Moment) (string, error) {
	if strings.IndexFunc(slot.ReplaceAllString(template, ""), unicode.IsDigit) >= 0 {
		return "", fmt.Errorf("cyfra poza slotem: %q", template)
	}

	var failure error

	line := slot.ReplaceAllStringFunc(template, func(found string) string {
		text, err := fillSlot(found[1:len(found)-1], moment)
		if err != nil && failure == nil {
			failure = err
		}

		return text
	})

	if failure != nil {
		return "", failure
	}

	return Capitalized(line), nil
}

func fillSlot(name string, moment Moment) (string, error) {
	if strings.Contains(name, "|") {
		gender := moment.Actor.Gender
		if strings.HasPrefix(name, ">") {
			name, gender = name[1:], moment.Target.Gender
		}

		words := strings.Split(name, "|")
		if len(words) != 4 {
			return "", fmt.Errorf("rodzaj potrzebuje czterech form: %q", name)
		}

		return words[gender], nil
	}

	who, form, _ := strings.Cut(name, ":")

	switch who {
	case "kto":
		return formOf(moment.Actor, form)
	case "kogo":
		return formOf(moment.Target, form)
	case "ile":
		return strconv.Itoa(moment.Amount), nil
	case "czym":
		if form != "" || moment.Event.Power == "" {
			return "", fmt.Errorf("brak formy mocy %q", name)
		}

		return moment.Event.Power, nil
	case "status":
		if moment.Status == "" {
			return "", fmt.Errorf("brak statusu")
		}

		return moment.Status, nil
	}

	return "", fmt.Errorf("nieznany slot %q", name)
}

// formOf is a case of a name, with a twin's number after it.
func formOf(ref Ref, form string) (string, error) {
	if ref.Name == "" {
		return "", fmt.Errorf("brak imienia")
	}

	if form == "" {
		return ref.Name, nil
	}

	value := map[string]string{"D": ref.Forms.Gen, "C": ref.Forms.Dat, "B": ref.Forms.Acc, "N": ref.Forms.Ins, "Ms": ref.Forms.Loc, "W": ref.Forms.Voc}[form]
	if value == "" {
		return "", fmt.Errorf("brak formy %s: %s", form, ref.Name)
	}

	if ref.Twin > 0 {
		value += " " + strconv.Itoa(ref.Twin)
	}

	return value, nil
}

// MomentOf is the moment of an event, with the names as the fight knows
// them.
func MomentOf(event Event, actor, target Ref) Moment {
	return Moment{Actor: actor, Target: target, Amount: event.Amount, Status: event.Status, Element: event.Element, Event: event}
}

// Line picks a variant of the moment's kind, the same for the same moment,
// never one the fight already used (Moment.Used) while another fits,
// skipping those the names have no forms for; with none that fits, the
// rules' own line.
func (b Bank) Line(moment Moment) string {
	variants := b[momentKey(moment.Event)]
	if len(variants) == 0 {
		return moment.Event.Text()
	}

	hash := fnv.New32a()
	fmt.Fprintf(hash, "%s|%s|%d|%d|%d", moment.Actor.Name, moment.Target.Name, moment.Amount, moment.Event.Kind, len(moment.Used))
	first := int(hash.Sum32() % uint32(len(variants)))

	// A variant used in this fight waits until every other that fits
	// was used too.
	for _, fresh := range []bool{true, false} {
		for offset := range variants {
			template := variants[(first+offset)%len(variants)]
			if fresh && moment.Used[template] {
				continue
			}

			line, err := Fill(template, moment)
			if err != nil {
				continue
			}

			if moment.Used != nil {
				if !fresh {
					for _, other := range variants {
						delete(moment.Used, other)
					}
				}

				moment.Used[template] = true
			}

			return line
		}
	}

	return moment.Event.Text()
}
