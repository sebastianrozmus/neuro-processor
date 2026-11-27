package game_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/sebastianrozmus/neuro-processor/internal/game"
)

// The intent benchmark: player lines with gold labels, scored against
// game.Parse and, when INTENTS_PRED names prediction files written by
// tools/intents, against a model and the hybrid of both.
//
//	go test ./internal/game -run TestIntents -v
//	INTENTS_PRED=pred-a.jsonl,pred-b.jsonl go test ./internal/game -run TestIntents -v

type intentCase struct {
	Text string   `json:"text"`
	Gold string   `json:"gold"`
	Cat  string   `json:"cat"`
	Alt  []string `json:"alt"`
}

type intentPred struct {
	Text  string  `json:"text"`
	Label string  `json:"label"`
	Ms    float64 `json:"ms"`
}

var verbLabels = map[game.Verb]string{
	game.VerbUnknown: "unknown", game.VerbGo: "go", game.VerbLook: "look", game.VerbTake: "take",
	game.VerbDrop: "drop", game.VerbUse: "use", game.VerbAttack: "attack", game.VerbCast: "cast",
	game.VerbHeal: "heal", game.VerbFlee: "flee", game.VerbRest: "rest", game.VerbVisit: "visit",
	game.VerbHire: "hire", game.VerbDismiss: "dismiss", game.VerbGive: "give", game.VerbTakeBack: "takeback",
	game.VerbShow: "show", game.VerbAuto: "auto", game.VerbSay: "say", game.VerbOpen: "open",
	game.VerbJournal: "journal", game.VerbQuest: "quest", game.VerbAccept: "accept", game.VerbWait: "wait",
	game.VerbFollow: "follow", game.VerbAccuse: "accuse", game.VerbCode: "code", game.VerbBag: "bag",
	game.VerbBestiary: "bestiary", game.VerbSave: "save", game.VerbHelp: "help", game.VerbQuit: "quit",
	game.VerbSpare: "spare", game.VerbExecute: "execute", game.VerbStance: "stance",
}

func loadIntents(t *testing.T) []intentCase {
	t.Helper()

	f, err := os.Open(filepath.Join("testdata", "intents", "intents.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	var cases []intentCase

	scan := bufio.NewScanner(f)
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if line == "" {
			continue
		}

		var c intentCase
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			t.Fatalf("%s: %v", line, err)
		}

		cases = append(cases, c)
	}

	return cases
}

// intentHit says whether a label answers a case. Plain talk is answered by
// "say", "unknown" or "talk" alike: none of them runs a game action.
func intentHit(c intentCase, label string) bool {
	talk := func(l string) bool { return l == "talk" || l == "say" || l == "unknown" }
	if label == c.Gold || slices.Contains(c.Alt, label) {
		return true
	}

	if c.Gold == "talk" || slices.Contains(c.Alt, "talk") {
		return talk(label)
	}

	return false
}

// looksLikeTalk picks the lines the hybrid sends to the model: what Parse
// did not recognise, and lines that read as a sentence rather than a command.
func looksLikeTalk(text string, cmd game.Command) bool {
	if cmd.Verb == game.VerbUnknown {
		return true
	}

	if strings.ContainsAny(text, "?,!") {
		return true
	}

	return len(strings.Fields(text)) >= 4 && cmd.Verb != game.VerbCast && cmd.Verb != game.VerbGive
}

type intentScore struct {
	hit, all map[string]int
	ms       float64
	calls    int
	misses   map[string][]string
}

func newIntentScore() *intentScore {
	return &intentScore{hit: map[string]int{}, all: map[string]int{}, misses: map[string][]string{}}
}

func (s *intentScore) add(c intentCase, label string) {
	s.all[c.Cat]++
	s.all[""]++

	if intentHit(c, label) {
		s.hit[c.Cat]++
		s.hit[""]++

		return
	}

	s.misses[c.Cat] = append(s.misses[c.Cat], fmt.Sprintf("%q→%s (gold %s)", c.Text, label, c.Gold))
}

func (s *intentScore) report(t *testing.T, name string) {
	t.Helper()

	cats := make([]string, 0, len(s.all))
	for cat := range s.all {
		if cat != "" {
			cats = append(cats, cat)
		}
	}

	sort.Strings(cats)

	var b strings.Builder

	fmt.Fprintf(&b, "%-22s all %5.1f%% (%d/%d)", name, 100*float64(s.hit[""])/float64(s.all[""]), s.hit[""], s.all[""])

	if s.calls > 0 {
		fmt.Fprintf(&b, "  model %d calls, %.0f ms/call, %.0f ms/line", s.calls, s.ms/float64(s.calls), s.ms/float64(s.all[""]))
	}

	for _, cat := range cats {
		fmt.Fprintf(&b, "\n    %-11s %5.1f%% (%d/%d)", cat, 100*float64(s.hit[cat])/float64(s.all[cat]), s.hit[cat], s.all[cat])
	}

	t.Log(b.String())

	if testing.Verbose() {
		for _, cat := range cats {
			for _, miss := range s.misses[cat] {
				t.Logf("  miss %s/%s: %s", name, cat, miss)
			}
		}
	}
}

func loadIntentPreds(t *testing.T, path string) map[string]intentPred {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	preds := map[string]intentPred{}

	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}

		var p intentPred
		if err := json.Unmarshal([]byte(line), &p); err != nil {
			t.Fatalf("%s: %v", path, err)
		}

		preds[p.Text] = p
	}

	return preds
}

func TestIntents(t *testing.T) {
	cases := loadIntents(t)

	// Every third line (index 2, 5, 8, ...) is held out: the parser's words
	// and phrases are not tuned to them, so this score shows how it does on
	// lines it has not seen.
	parsed, held := newIntentScore(), newIntentScore()
	for index, c := range cases {
		label := verbLabels[game.Parse(c.Text).Verb]

		parsed.add(c, label)

		if index%3 == 2 {
			held.add(c, label)
		}
	}

	parsed.report(t, "word list")
	held.report(t, "word list held out")

	if os.Getenv("INTENTS_PRED") == "" {
		return
	}

	for _, path := range strings.Split(os.Getenv("INTENTS_PRED"), ",") {
		preds := loadIntentPreds(t, path)
		name := strings.TrimSuffix(filepath.Base(path), ".jsonl")

		model, hybrid := newIntentScore(), newIntentScore()

		for _, c := range cases {
			p, ok := preds[c.Text]
			if !ok {
				t.Fatalf("%s: no prediction for %q", path, c.Text)
			}

			model.add(c, p.Label)
			model.ms += p.Ms
			model.calls++

			cmd := game.Parse(c.Text)
			if looksLikeTalk(c.Text, cmd) {
				hybrid.add(c, p.Label)
				hybrid.ms += p.Ms
				hybrid.calls++
			} else {
				hybrid.add(c, verbLabels[cmd.Verb])
			}
		}

		model.report(t, name)
		hybrid.report(t, "hybrid "+name)
	}
}
