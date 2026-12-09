package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/sebastianrozmus/neuro-processor/internal/combat"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// The demo of the arena (neuro -demo-fight plik.json) plays a recorded
// fight on its own, without a world or a model: the steps the engine
// recorded, their template lines at once and the recorded moments of
// character a little later, as a model's would come.

// LoadRecording reads a recorded fight.
func LoadRecording(path string) (combat.Recording, error) {
	var recording combat.Recording

	data, err := os.ReadFile(path)
	if err != nil {
		return recording, err
	}

	if err := json.Unmarshal(data, &recording); err != nil {
		return recording, fmt.Errorf("%s: %w", path, err)
	}

	if len(recording.Steps) == 0 {
		return recording, fmt.Errorf("%s: nagranie bez kroków walki", path)
	}

	return recording, nil
}

// Demo plays a recorded fight in the terminal.
type Demo struct {
	recording     combat.Recording
	arena         arena
	width, height int
	done          bool
}

// NewDemo prepares the demo of a recording.
func NewDemo(recording combat.Recording) Demo {
	demo := Demo{recording: recording}
	demo.restart()
	// Init cannot keep what it changes: the first run of ticks is armed here.
	demo.arena.ticking = demo.arena.busy()

	return demo
}

func (d *Demo) restart() {
	pace, paused := d.arena.pace, d.arena.paused
	run := d.arena.run

	d.arena = newArena()
	d.arena.colours = paletteOf(d.recording.Elements)
	d.arena.run = run + 1
	d.done = false

	if pace > 0 {
		d.arena.pace = pace
	}

	d.arena.paused = paused

	if len(d.recording.Steps) > 0 {
		d.arena.field = d.recording.Steps[0].Before
	}

	for _, step := range d.recording.Steps {
		d.arena.add(step)
	}
}

// Init starts the playback.
func (d Demo) Init() tea.Cmd {
	if !d.arena.ticking {
		return nil
	}

	return d.arena.nextTick()
}

// Update plays the frames and takes the keys: space pauses, → skips a
// beat, + and - change the pace, r starts over, q leaves.
func (d Demo) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		d.width, d.height = msg.Width, msg.Height
	case arenaTickMsg:
		cmd := d.arena.advance(msg)
		if !d.arena.busy() {
			d.done = true
		}

		return d, cmd
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return d, tea.Quit
		case " ":
			d.arena.paused = !d.arena.paused
			d.arena.ticking = false
		case "right", "n":
			d.arena.skip()
		case "+", "=":
			d.arena.pace = max(d.arena.pace*2/3, 20*time.Millisecond)
		case "-":
			d.arena.pace = min(d.arena.pace*3/2, 500*time.Millisecond)
		case "r":
			d.restart()
			d.arena.ticking = false
		}
	}

	return d, d.arena.kick()
}

// View draws the arena with its panel and the keys.
func (d Demo) View() string {
	title := d.recording.Title
	if title == "" {
		title = "Walka"
	}

	b, frame := d.arena.current()
	base := arenaBase(terrainOr(d.recording.Terrain), 1, false)
	picture := arenaImage(base, d.arena.still(), b, frame, d.arena.tick, d.arena.colours).Render()

	width := max(d.width, sceneWidth+panelMin+1)
	if d.width == 0 {
		width = sceneWidth + 50
	}

	state := fmt.Sprintf("%d fps", int(time.Second/max(d.arena.pace, time.Millisecond)))
	switch {
	case d.arena.paused:
		state = "pauza"
	case d.done:
		state = "koniec (r od nowa)"
	}

	help := dimStyle.Render("spacja pauza · → następne zdarzenie · + / - tempo · r od nowa · q wyjście   " + state)

	return lipgloss.JoinVertical(lipgloss.Left,
		titleStyle.Render(title)+dimStyle.Render("   demo walki: animacja ze zdarzeń silnika, bez modelu"),
		arenaView(picture, &d.arena, width-2),
		help,
	)
}

// terrainOr is the terrain of a recording, plains when it has none.
func terrainOr(terrain world.Terrain) world.Terrain {
	if strings.TrimSpace(string(terrain)) == "" {
		return "plains"
	}

	return terrain
}
