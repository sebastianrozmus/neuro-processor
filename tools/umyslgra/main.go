// Command umyslgra counts the Mind's notes of a speaker on dev-v2 the way
// the game takes them: the facts a model wrote are passed through the
// filters of Realm.LearnSelf (game.SelfFacts) and the memory of what the
// speaker said before (game.KnownSelf), with no threshold on P([]). A
// false alarm is a negative item with a fact that survives; a miss is a
// positive one left with none. Raw counts (any fact at all) are shown
// beside them, and every model is paired with the first one (McNemar,
// exact). Recorded outputs only: no model is asked.
//
//	go run ./tools/umyslgra -dev dev-v2.jsonl run23=gen/dev-run23.jsonl m40s20=gen/dev-m40s20.jsonl
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"

	"github.com/sebastianrozmus/neuro-processor/internal/game"
)

type item struct {
	ID   string `json:"id"`
	Cat  string `json:"cat"`
	Neg  bool   `json:"neg"`
	User string `json:"user"`
}

type output struct {
	ID      string `json:"id"`
	Samples []struct {
		Facts []string `json:"facts"`
	} `json:"samples"`
}

// row is one item as one model fared on it.
type row struct {
	raw, kept  []string
	errRaw, er bool
}

// parsed are the parts of a dev-v2 prompt.
type parsed struct {
	speaker, card, said, line string
	before                    []string
}

// heads open the parts of a dev-v2 prompt, each on a line of its own.
var heads = []string{"Mówiący:", "Karta:", "Co już o sobie mówił:", "Gracz powiedział:", "Kwestia mówiącego:"}

// section is the part of a prompt after head, up to the next head.
func section(user, head string) string {
	start := strings.Index(user, head)
	if start < 0 {
		return ""
	}

	rest := user[start+len(head):]
	for _, next := range heads {
		if next == head {
			continue
		}

		if end := strings.Index(rest, "\n"+next); end >= 0 {
			rest = rest[:end]
		}
	}

	return strings.TrimSpace(rest)
}

func parse(user string) parsed {
	p := parsed{
		speaker: section(user, "Mówiący:"),
		card:    section(user, "Karta:"),
		said:    section(user, "Gracz powiedział:"),
		line:    section(user, "Kwestia mówiącego:"),
	}

	for _, line := range strings.Split(section(user, "Co już o sobie mówił:"), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "-"))
		if line != "" && line != "nic" {
			p.before = append(p.before, line)
		}
	}

	return p
}

func readLines(path string, each func([]byte) error) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 1<<24)
	for scanner.Scan() {
		if len(strings.TrimSpace(scanner.Text())) == 0 {
			continue
		}

		if err := each(scanner.Bytes()); err != nil {
			return err
		}
	}

	return scanner.Err()
}

// binomTwoSided is the exact two-sided McNemar p for b against c.
func binomTwoSided(b, c int) float64 {
	n := b + c
	if n == 0 {
		return 1
	}

	k := min(b, c)
	sum := 0.0
	for i := 0; i <= k; i++ {
		lg, _ := math.Lgamma(float64(n + 1))
		la, _ := math.Lgamma(float64(i + 1))
		lb, _ := math.Lgamma(float64(n - i + 1))
		sum += math.Exp(lg - la - lb - float64(n)*math.Ln2)
	}

	return math.Min(1, 2*sum)
}

func main() {
	dev := flag.String("dev", "/mnt/d/neuro-train/run28/umysl-fix/dev-v2.jsonl", "dev-v2 items")
	skip := flag.String("skip", "onufry", "items whose id holds this are left out (as devV2R36.py does); empty keeps all")
	currency := flag.String("currency", "", "world currency for the price filter; dev-v2 does not name it, the stems of pay still apply")
	detail := flag.String("detail", "", "JSONL with every item and model: the facts written and those the game keeps")
	flag.Parse()

	var items []item
	if err := readLines(*dev, func(raw []byte) error {
		var it item
		if err := json.Unmarshal(raw, &it); err != nil {
			return err
		}

		if *skip == "" || !strings.Contains(it.ID, *skip) {
			items = append(items, it)
		}

		return nil
	}); err != nil {
		panic(err)
	}

	var models []model

	for _, arg := range flag.Args() {
		tag, path, ok := strings.Cut(arg, "=")
		if !ok {
			path, tag = arg, arg
		}

		outs := map[string][]string{}
		if err := readLines(path, func(raw []byte) error {
			var out output
			if err := json.Unmarshal(raw, &out); err != nil {
				return err
			}

			if len(out.Samples) > 0 {
				outs[out.ID] = out.Samples[0].Facts
			}

			return nil
		}); err != nil {
			fmt.Fprintln(os.Stderr, "pomijam", tag, err)

			continue
		}

		m := model{tag: tag, rows: map[string]row{}}
		for _, it := range items {
			facts, ok := outs[it.ID]
			if !ok {
				continue
			}

			p := parse(it.User)
			var kept []string
			for _, fact := range game.SelfFacts(facts, game.SelfLine{Speaker: p.speaker, Line: p.line, Said: p.said, Card: p.card, Currency: *currency}) {
				if !game.KnownSelf(fact, append(append([]string(nil), p.before...), kept...)) {
					kept = append(kept, fact)
				}
			}

			r := row{raw: facts, kept: kept}
			if it.Neg {
				r.errRaw, r.er = len(facts) > 0, len(kept) > 0
			} else {
				r.errRaw, r.er = len(facts) == 0, len(kept) == 0
			}

			m.rows[it.ID] = r
		}

		models = append(models, m)
	}

	var detailOut *json.Encoder
	if *detail != "" {
		file, err := os.Create(*detail)
		if err != nil {
			panic(err)
		}
		defer file.Close()
		detailOut = json.NewEncoder(file)
		detailOut.SetEscapeHTML(false)
	}

	fmt.Println("| model | n | FA surowe | chybienia surowe | razem surowe | FA w grze | chybienia w grze | razem w grze | tylko model / tylko " + firstTag(models) + " (w grze) | p McNemar |")
	fmt.Println("|---|---|---|---|---|---|---|---|---|---|")

	for index, m := range models {
		fa, miss, faG, missG, nneg, npos := 0, 0, 0, 0, 0, 0
		onlyM, onlyB := 0, 0
		ids := make([]string, 0, len(m.rows))
		for id := range m.rows {
			ids = append(ids, id)
		}
		sort.Strings(ids)

		neg := map[string]bool{}
		cat := map[string]string{}
		for _, it := range items {
			neg[it.ID], cat[it.ID] = it.Neg, it.Cat
		}

		for _, id := range ids {
			r := m.rows[id]
			if neg[id] {
				nneg++
				fa += b2i(r.errRaw)
				faG += b2i(r.er)
			} else {
				npos++
				miss += b2i(r.errRaw)
				missG += b2i(r.er)
			}

			if index > 0 {
				if base, ok := models[0].rows[id]; ok {
					onlyM += b2i(r.er && !base.er)
					onlyB += b2i(base.er && !r.er)
				}
			}

			if detailOut != nil {
				_ = detailOut.Encode(map[string]any{"model": m.tag, "id": id, "cat": cat[id], "neg": neg[id], "facts": r.raw, "kept": r.kept, "err_raw": r.errRaw, "err_game": r.er})
			}
		}

		pair, p := "—", "—"
		if index > 0 {
			pair, p = fmt.Sprintf("%d / %d", onlyM, onlyB), fmt.Sprintf("%.3f", binomTwoSided(onlyM, onlyB))
		}

		fmt.Printf("| %s | %d | %d/%d | %d/%d | %d | %d/%d | %d/%d | %d | %s | %s |\n", m.tag, len(m.rows), fa, nneg, miss, npos, fa+miss, faG, nneg, missG, npos, faG+missG, pair, p)
	}
}

// model is one model's rows by item.
type model struct {
	tag  string
	rows map[string]row
}

func firstTag(models []model) string {
	if len(models) == 0 {
		return "pierwszy"
	}

	return models[0].tag
}

func b2i(b bool) int {
	if b {
		return 1
	}

	return 0
}
