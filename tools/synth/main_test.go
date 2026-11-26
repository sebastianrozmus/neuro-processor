package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastianrozmus/neuro-processor/internal/game"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

func TestPromptsOnlyWritesTasksWithoutAModel(t *testing.T) {
	presets, err := world.Presets()
	if err != nil {
		t.Fatal(err)
	}

	var spec world.Spec
	for _, preset := range presets {
		if preset.Mode != world.ModeAdventure {
			spec = preset

			break
		}
	}

	built, err := world.Build(spec)
	if err != nil {
		t.Fatal(err)
	}

	realm := game.NewRealm(built, 7)
	realm.SetFormat(game.FormatV28, nil)
	hero := realm.Join("Ala", "wojownik")
	realm.Execute(hero, game.Parse("idź do "+built.Shops[0].Name))

	if realm.View(hero).Shop == nil {
		t.Fatal("no shop")
	}

	out := filepath.Join(t.TempDir(), "tasks.jsonl")
	sink := newSink(out)

	for turn, line := range []string{"Co masz na sprzedaż?", "Ładna pogoda, prawda?"} {
		if _, ok := prompt(sink, realm, hero, line, spec.Name, 0, turn); !ok {
			t.Fatalf("turn %d not written", turn)
		}
	}

	file, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	var tasks []map[string]any
	for scanner := bufio.NewScanner(file); scanner.Scan(); {
		var task map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &task); err != nil {
			t.Fatal(err)
		}

		tasks = append(tasks, task)
	}

	if len(tasks) != 2 {
		t.Fatalf("%d tasks, want 2", len(tasks))
	}

	for index, task := range tasks {
		messages, _ := task["messages"].([]any)
		last, _ := messages[len(messages)-1].(map[string]any)
		if last["role"] != "user" || !strings.Contains(last["content"].(string), "[GRA]") || !strings.Contains(last["content"].(string), "Długość odpowiedzi:") {
			t.Errorf("task %d ends with %v", index, last)
		}

		if task["stand_in"] != (index > 0) || task["canned_reply"] == "" {
			t.Errorf("task %d: stand_in %v, canned %q", index, task["stand_in"], task["canned_reply"])
		}
	}

	// The second turn's history holds the first, answered by the canned line.
	messages := tasks[1]["messages"].([]any)
	if len(messages) < 4 {
		t.Errorf("second turn without history: %v", messages)
	}

	// Listing the wares gives their slots.
	if line, _ := tasks[0]["slot_line"].(string); !strings.Contains(line, "{cena:") {
		t.Errorf("the wares' slots missing: %q", line)
	}
}
