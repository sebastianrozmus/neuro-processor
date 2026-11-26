package llm

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sebastianrozmus/neuro-processor/internal/game"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden files of the prompts")

// goldenRequests are narrate requests of every kind the game sends: each
// outcome, for a shopkeeper and the other roles, for one piece and several,
// with a hint and a correction, and a round of a fight.
func goldenRequests() map[string]game.NarrateRequest {
	merchant := game.Merchant{Name: "Ignac", Persona: "Stary handlarz, gburowaty.", Currency: "korków"}
	lore := "Twój towar i ceny za sztukę (korków): «Bosak Strażacki» 40, «Kurtka z Pontonu» 35.\nDzień 7."
	bosak := game.Ware{ID: "bosak", Name: "Bosak Strażacki", Description: "Długi drąg z hakiem, 2 metry.", Price: 40}
	hire := game.Ware{ID: "hire", Name: game.HireName, Price: 85}
	wage := game.Ware{ID: "wage", Name: game.WageName, Price: 15}

	outcomes := []game.Outcome{
		game.OutcomeSold, game.OutcomeCounter, game.OutcomeInsulted, game.OutcomeNoGold, game.OutcomeShort, game.OutcomeUnclear,
		game.OutcomeInfo, game.OutcomeWares, game.OutcomeChat, game.OutcomeFarewell, game.OutcomeWalkedAway, game.OutcomeBought,
		game.OutcomeBid, game.OutcomeUnwanted,
	}

	requests := map[string]game.NarrateRequest{}

	for _, outcome := range outcomes {
		for _, quantity := range []int{1, 3} {
			for _, role := range []string{"", game.RoleMercenary, game.RoleCompanion, game.RoleWitness} {
				item := bosak
				if role == game.RoleMercenary {
					item = hire
				}

				decision := game.Decision{
					Outcome: outcome, Item: item, Quantity: quantity, Offer: 20, Price: 36 * quantity, Gold: 25,
					Mood: game.MoodImpatient, Currency: "korków", Wares: []game.Ware{bosak, {Name: "Kurtka z Pontonu", Price: 35}},
				}

				name := fmt.Sprintf("%s-%d-%s", outcome, quantity, roleKey(role))
				requests[name] = game.NarrateRequest{
					Merchant: merchant, Text: "ile za to?", Decision: decision, Lore: lore, Role: role,
					History: []game.Line{{Player: true, Text: "siema"}, {Text: "[spokój] Czego?"}},
				}
			}
		}
	}

	requests["bid-no-offer"] = game.NarrateRequest{Merchant: merchant, Text: "kupisz?", Lore: lore,
		Decision: game.Decision{Outcome: game.OutcomeBid, Item: bosak, Quantity: 1, Price: 12, Mood: game.MoodCalm, Currency: "korków"}}
	requests["wage-sold"] = game.NarrateRequest{Merchant: merchant, Text: "biorę", Lore: lore, Role: game.RoleMercenary,
		Decision: game.Decision{Outcome: game.OutcomeSold, Item: wage, Quantity: 1, Price: 15, Mood: game.MoodPleased, Currency: "korków"}}
	requests["wage-info"] = game.NarrateRequest{Merchant: merchant, Text: "ile?", Lore: lore, Role: game.RoleMercenary,
		Decision: game.Decision{Outcome: game.OutcomeInfo, Item: wage, Quantity: 1, Price: 15, Mood: game.MoodCalm, Currency: "korków"}}
	requests["chat-aside"] = game.NarrateRequest{Merchant: merchant, Text: "przepraszam", Lore: lore, Hint: "Gracz przeprasza.",
		Decision: game.Decision{Outcome: game.OutcomeChat, Aside: true, Mood: game.MoodCalm}}
	requests["companion-farewell"] = game.NarrateRequest{Merchant: merchant, Text: "ruszamy", Lore: lore, Role: game.RoleCompanion,
		Decision: game.Decision{Outcome: game.OutcomeFarewell, Mood: game.MoodCalm}}
	requests["corrected"] = game.NarrateRequest{Merchant: merchant, Text: "dam 20", Lore: lore, Hint: "Bosak jest dobry.", Correction: "Popraw to.",
		Decision: game.Decision{Outcome: game.OutcomeCounter, Item: bosak, Quantity: 1, Offer: 20, Price: 36, Mood: game.MoodAnnoyed, Currency: "korków"}}
	requests["scene"] = game.NarrateRequest{Merchant: game.Merchant{Name: game.MasterName, Persona: "Mistrz."}, Lore: "Ala 10/12.",
		Decision: game.Decision{Outcome: game.OutcomeScene, Scene: "Ala atakuje (k20: 14 przeciw KP 12): Goblin traci 5 zdrowia."}}
	requests["scene-part"] = game.NarrateRequest{Merchant: game.Merchant{Name: game.MasterName, Persona: "Mistrz."}, Lore: "Ala 10/12.",
		Decision: game.Decision{Outcome: game.OutcomeScene, Part: true, Scene: "Goblin atakuje: Ala traci 2 zdrowia."}}

	return requests
}

func roleKey(role string) string {
	switch role {
	case game.RoleMercenary:
		return "mercenary"
	case game.RoleCompanion:
		return "companion"
	case game.RoleWitness:
		return "witness"
	}

	return "keeper"
}

func TestV28Prompt(t *testing.T) {
	request := goldenRequests()["counter-3-mercenary"]
	request.Decision.Format = game.FormatV28

	messages := narrateMessages(request)
	system, last := messages[0].Content, messages[len(messages)-1].Content

	if !strings.HasPrefix(system, game.RoleMercenary) || strings.Contains(system, "znacznika nastroju w nawiasie") || !strings.Contains(system, "{cena}") {
		t.Errorf("system = %q", system)
	}

	gra := last[strings.Index(last, game.VerdictMark):]
	for _, want := range []string{"{oferta} za twoją służbę", "Kwoty wstawiasz tylko jako sloty", "{cena} to twoja nowa cena", "Długość odpowiedzi: od jednego do trzech zdań."} {
		if !strings.Contains(gra, want) {
			t.Errorf("[GRA] lacks %q: %q", want, gra)
		}
	}

	if digits := regexp.MustCompile(`\d`); digits.MatchString(gra) {
		t.Errorf("[GRA] gives a number: %q", gra)
	}

	// What the character feels is told in v28 and never in v27.
	feeling := "Lubisz, gdy ktoś ci odpyskuje — odpłać się tym samym, ze śmiechem."
	request.Decision.Feeling = feeling
	if last := narrateMessages(request); !strings.Contains(last[len(last)-1].Content, feeling) {
		t.Errorf("v28 [GRA] lacks the feeling: %q", last[len(last)-1].Content)
	}

	request.Decision.Format = game.FormatV27
	if last := narrateMessages(request); strings.Contains(last[len(last)-1].Content, feeling) {
		t.Errorf("v27 [GRA] got the feeling: %q", last[len(last)-1].Content)
	}

	// The narrator sees its past lines with slots in v28, filled in v27.
	request.History = []game.Line{{Player: true, Text: "ile?"}, {Text: "Kij za 12 kapsli.", Raw: "Kij za {cena:kij}."}}
	if messages := narrateMessages(request); messages[2].Content != "Kij za 12 kapsli." {
		t.Errorf("v27 history = %q", messages[2].Content)
	}

	request.Decision.Format = game.FormatV28
	if messages := narrateMessages(request); messages[2].Content != "Kij za {cena:kij}." {
		t.Errorf("v28 history = %q", messages[2].Content)
	}

	// A fight is told the same in both formats.
	scene := goldenRequests()["scene"]
	before := narrateMessages(scene)
	scene.Decision.Format = game.FormatV28
	if after := narrateMessages(scene); after[0] != before[0] || after[len(after)-1] != before[len(before)-1] {
		t.Errorf("a round changed in v28: %q", after)
	}
}

// TestV27PromptsAreUnchanged keeps the prompts, briefs and canned lines of
// the v27 format byte for byte as the run23 model was trained on them.
// Rewrite with: go test ./internal/llm -run TestV27PromptsAreUnchanged -update
func TestV27PromptsAreUnchanged(t *testing.T) {
	type golden struct {
		Messages []map[string]string `json:"messages"`
		Fallback string              `json:"fallback"`
	}

	got := map[string]golden{}
	for name, request := range goldenRequests() {
		got[name] = golden{Messages: Transcript(request, "ODPOWIEDŹ"), Fallback: request.Decision.Fallback()}
	}

	data, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join("testdata", "v27_prompts.golden.json")
	if *updateGolden {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if string(want) != string(data) {
		var old map[string]golden
		_ = json.Unmarshal(want, &old)

		for name, now := range got {
			before, _ := json.Marshal(old[name])
			after, _ := json.Marshal(now)
			if string(before) != string(after) {
				t.Errorf("%s changed:\nwas: %s\nnow: %s", name, before, after)
			}
		}

		if len(old) != len(got) {
			t.Errorf("%d cases, golden has %d", len(got), len(old))
		}
	}
}
