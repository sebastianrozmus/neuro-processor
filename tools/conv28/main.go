// Command conv28 renders talk requests in the v28 format from decisions
// recovered from v27 training data, and checks a reply against them the
// way the game does. It reads JSON lines on stdin and writes one JSON line
// per input on stdout: the messages exactly as llm.Transcript gives them,
// the reply with its slots filled, and the game's verdict on the reply.
//
// The converter of the run28 data (neuro-train/run28/build/convert28.py)
// recovers the decision, the lore and the hint; this command words them, so
// that the brief, the slot list and the length line are the engine's own.
//
//	go run ./tools/conv28 < requests.jsonl > rendered.jsonl
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/sebastianrozmus/neuro-processor/internal/game"
	"github.com/sebastianrozmus/neuro-processor/internal/llm"
	"github.com/sebastianrozmus/neuro-processor/internal/plural"
	"github.com/sebastianrozmus/neuro-processor/internal/speech"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

type ware struct {
	Name        string `json:"name"`
	Price       int    `json:"price"`
	Description string `json:"description,omitempty"`
}

type decision struct {
	Outcome  string `json:"outcome"`
	Item     ware   `json:"item"`
	Quantity int    `json:"quantity"`
	Offer    int    `json:"offer"`
	Price    int    `json:"price"`
	Gold     int    `json:"gold"`
	Mood     string `json:"mood"`
	Wares    []ware `json:"wares"`
	Currency string `json:"currency"`
	Aside    bool   `json:"aside"`
	Feeling  string `json:"feeling"`
}

type quest struct {
	Slot    string `json:"slot"`
	Subject string `json:"subject"`
	Reward  int    `json:"reward"`
}

type line struct {
	Player bool   `json:"player"`
	Text   string `json:"text"`
}

type input struct {
	ID        string   `json:"id"`
	Role      string   `json:"role"`
	Name      string   `json:"name"`
	Persona   string   `json:"persona"`
	Lore      string   `json:"lore"`
	History   []line   `json:"history"`
	Text      string   `json:"text"`
	Hint      string   `json:"hint"`
	Decision  decision `json:"decision"`
	WareSlots []ware   `json:"ware_slots"`
	Quests    []quest  `json:"quests"`
	Health    []int    `json:"health"`
	Quiet     bool     `json:"quiet"`
	Forbidden []int    `json:"forbidden"`
	Sentences []int    `json:"sentences"`
	Reply     string   `json:"reply"`

	// A character's traits, relation, the event of the player's words and
	// the deeds they know: given any, the rules work out the feeling and
	// mood of the brief (game.React), in place of decision.feeling/mood.
	Traits   world.Traits     `json:"traits"`
	Relation game.Relation    `json:"relation"`
	Event    string           `json:"event"`
	Deeds    []game.KnownDeed `json:"deeds"`
}

type slotOut struct {
	Name  string `json:"name"`
	Text  string `json:"text"`
	Money bool   `json:"money"`
}

type output struct {
	ID       string              `json:"id"`
	Messages []map[string]string `json:"messages"`
	Filled   string              `json:"filled"`
	Raw      string              `json:"raw"`
	OK       bool                `json:"ok"`
	Reasons  []string            `json:"reasons,omitempty"`
	Kept     bool                `json:"kept,omitempty"`
	Slots    []slotOut           `json:"slots"`
	Offered  []string            `json:"offered"`
	Forms    []string            `json:"forms"`
	Error    string              `json:"error,omitempty"`
	Reaction *game.Reaction      `json:"reaction,omitempty"`
}

// personal reports whether a request asks the rules for the character's
// reaction.
func personal(in input) bool {
	return in.Traits != nil || in.Event != "" || len(in.Deeds) > 0
}

// react puts the rules' reaction of the character in the request's
// decision.
func react(in *input) *game.Reaction {
	if !personal(*in) {
		return nil
	}

	reaction := game.React(in.Traits, in.Relation, game.Event(in.Event), in.Deeds, speech.FeminineOf(in.Name, in.Persona), game.Mood(in.Decision.Mood))
	in.Decision.Feeling, in.Decision.Mood = reaction.Feeling, string(reaction.Mood)

	return &reaction
}

// fixed is a narrator that always writes the same line.
type fixed string

func (f fixed) Narrate(context.Context, game.NarrateRequest) (string, error) { return string(f), nil }

func toWare(w ware) game.Ware {
	return game.Ware{Name: w.Name, Price: w.Price, Description: w.Description}
}

func request(in input) game.NarrateRequest {
	d := in.Decision

	wares := make([]game.Ware, 0, len(d.Wares))
	for _, w := range d.Wares {
		wares = append(wares, toWare(w))
	}

	decision := game.Decision{
		Outcome:   game.Outcome(d.Outcome),
		Item:      toWare(d.Item),
		Quantity:  d.Quantity,
		Offer:     d.Offer,
		Price:     d.Price,
		Gold:      d.Gold,
		Mood:      game.Mood(d.Mood),
		Wares:     wares,
		Currency:  d.Currency,
		Aside:     d.Aside,
		Format:    game.FormatV28,
		Sentences: world.Sentences(in.Sentences),
		Feeling:   d.Feeling,
	}

	forms := plural.Of(d.Currency)
	if known, ok := plural.Lookup(d.Currency); ok {
		forms = known
	}

	shopWares := make([]game.Ware, 0, len(in.WareSlots))
	for _, w := range in.WareSlots {
		shopWares = append(shopWares, toWare(w))
	}

	slots := game.WareSlots(shopWares, forms)
	for _, job := range in.Quests {
		slots = append(slots, game.Slot{Name: job.Slot, About: "nagroda za zlecenie: " + job.Subject, Text: forms.Count(job.Reward), Money: true})
	}

	if len(in.Health) == 2 {
		slots = append(slots, game.HealthSlot(in.Health[0], in.Health[1]))
	}

	history := make([]game.Line, 0, len(in.History))
	for _, l := range in.History {
		history = append(history, game.Line{Player: l.Player, Text: l.Text, Raw: l.Text})
	}

	return game.NarrateRequest{
		Merchant:  game.Merchant{Name: in.Name, Persona: in.Persona, Currency: d.Currency},
		Text:      in.Text,
		Decision:  decision,
		History:   history,
		Lore:      slottedLore(in.Lore, shopWares, forms),
		Hint:      in.Hint,
		Role:      in.Role,
		Slots:     slots,
		Quiet:     in.Quiet,
		Forbidden: in.Forbidden,
	}
}

// pricedWare is a ware's price written out in v27 lore: "«Umowa najmu» 80
// kapsli", "«Żołd dzienny» 12 talonów".
var pricedWare = regexp.MustCompile(`«([^»]+)» (\d+) ([^\s,.;]+(?: [^\s,.;]+)?)`)

// slottedLore puts the slot of a ware's price where v27 lore wrote it in
// digits: the v28 card of a mercenary said "«Umowa najmu» 80 kapsli" while
// every reply was to name the fee by its slot (run39 review, 22). Only a
// ware with a slot, at its own price, in the currency's own words.
func slottedLore(lore string, wares []game.Ware, forms plural.Forms) string {
	slots := game.WareSlots(wares, forms)

	return pricedWare.ReplaceAllStringFunc(lore, func(found string) string {
		match := pricedWare.FindStringSubmatch(found)
		for index, ware := range wares {
			if ware.Name != match[1] || fmt.Sprint(ware.Price) != match[2] || !strings.HasPrefix(forms.Count(ware.Price)+" ", match[2]+" "+strings.Fields(match[3])[0]+" ") {
				continue
			}

			rest := strings.TrimPrefix(match[0], "«"+match[1]+"» "+forms.Count(ware.Price))
			if rest == match[0] {
				continue
			}

			return "«" + match[1] + "» {" + slots[index].Name + "}" + rest
		}

		return found
	})
}

func convert(in input) output {
	reaction := react(&in)
	req := request(in)
	out := output{ID: in.ID, Messages: llm.Transcript(req, in.Reply), Reaction: reaction}

	forms := plural.Of(in.Decision.Currency)
	if known, ok := plural.Lookup(in.Decision.Currency); ok {
		forms = known
	}

	out.Forms = forms.List()

	all := append(req.Decision.Slots(), req.Slots...)
	for _, slot := range all {
		out.Slots = append(out.Slots, slotOut{Name: slot.Name, Text: slot.Text, Money: slot.Money})
	}

	// The slot line of the brief names the slots the reply may write.
	if slotLine := req.SlotLine(); slotLine != "" {
		for _, slot := range all {
			if strings.Contains(slotLine, "{"+slot.Name+"} to ") {
				out.Offered = append(out.Offered, slot.Name)
			}
		}
	}

	reply, err := game.NarrateReply(context.Background(), fixed(in.Reply), req, nil)
	out.Filled, out.Raw = reply.Text, reply.Raw
	out.OK = err == nil

	var rejection *game.Rejection
	if errors.As(err, &rejection) {
		out.Kept = rejection.Kept
		for _, attempt := range rejection.Attempts {
			out.Reasons = append(out.Reasons, attempt.Reason)
		}
	} else if err != nil {
		out.Error = err.Error()
	}

	return out
}

func main() {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 1<<20), 64<<20)

	writer := bufio.NewWriter(os.Stdout)
	defer writer.Flush()

	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)

	for scanner.Scan() {
		var in input
		if err := json.Unmarshal(scanner.Bytes(), &in); err != nil {
			fmt.Fprintln(os.Stderr, "conv28:", err)
			os.Exit(1)
		}

		if err := encoder.Encode(convert(in)); err != nil {
			fmt.Fprintln(os.Stderr, "conv28:", err)
			os.Exit(1)
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "conv28:", err)
		os.Exit(1)
	}
}
