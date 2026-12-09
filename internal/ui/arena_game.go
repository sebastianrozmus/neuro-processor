package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/sebastianrozmus/neuro-processor/internal/combat"
	"github.com/sebastianrozmus/neuro-processor/internal/game"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// The arena on the game's screen: the steps of the fight the realm keeps
// (with the features of run29 on) are queued as beats and played frame by
// frame on ticks of their own, while the player keeps typing and choosing:
// nothing waits for the animation, and nothing waits for a model.

const (
	// momentDelay is how long after its beat a recorded moment of
	// character arrives (the demo's stand-in for a model's latency).
	momentDelay = 18
	// toldKept is how many lines the arena's panel keeps.
	toldKept = 24
	// panelMin is the narrowest the panel beside the picture may be.
	panelMin = 24
)

// arenaTickMsg moves the arena on by a frame; id names the run of ticks,
// so that a stale one changes nothing.
type arenaTickMsg struct {
	id int
}

// told is a line of the arena's panel: a template, shown at once, or a
// master's line streaming in.
type told struct {
	text   string
	master bool
	shown  int
}

// pending is a line that arrives at a later tick.
type pending struct {
	at   int
	text string
}

// arena is the state of the acted-out fight on one screen.
type arena struct {
	// shown is the serial of the last step taken; -1 before the first look.
	shown int
	queue []beat
	frame int
	// field is everybody as the last beat taken leaves them; round the
	// round of the last step.
	field []combat.Fighter
	round int
	told  []told
	later []pending
	tick  int
	// ticking reports that ticks are running; run names their run.
	ticking bool
	run     int
	// pace is the time of a frame (the demo changes it); paused stops it.
	pace    time.Duration
	paused  bool
	colours palette
}

func newArena() arena {
	return arena{shown: -1, pace: arenaTick}
}

// busy reports that something is still to be played or streamed.
func (a arena) busy() bool {
	if len(a.queue) > 0 || len(a.later) > 0 {
		return true
	}

	for _, line := range a.told {
		if line.shown < len([]rune(line.text)) {
			return true
		}
	}

	return false
}

// current is the beat being played and its frame, or nil.
func (a arena) current() (*beat, int) {
	if len(a.queue) == 0 {
		return nil, 0
	}

	return &a.queue[0], a.frame
}

// add queues the beats of a step.
func (a *arena) add(step combat.Passage) {
	beats, field := beatsOf(a.field, step, a.colours, a.round)
	a.queue = append(a.queue, beats...)
	a.field = field

	if step.Round > a.round {
		a.round = step.Round
	}

	if len(a.queue) == len(beats) && len(beats) > 0 {
		a.frame = 0
		a.begin()
	}
}

// begin shows the line of the beat that starts now.
func (a *arena) begin() {
	if len(a.queue) == 0 {
		return
	}

	b := a.queue[0]
	if b.line != "" {
		a.say(b.line, false)
	}

	if b.moment != "" {
		a.later = append(a.later, pending{at: a.tick + momentDelay, text: b.moment})
	}
}

// say adds a line to the panel: a template at once, a master's line
// letter by letter.
func (a *arena) say(text string, master bool) {
	line := told{text: text, master: master}
	if !master {
		line.shown = len([]rune(text))
	}

	a.told = append(a.told, line)
	if len(a.told) > toldKept {
		a.told = a.told[len(a.told)-toldKept:]
	}
}

// step moves the arena on by a frame.
func (a *arena) step() {
	a.tick++

	for index := range a.told {
		if a.told[index].master {
			a.told[index].shown = min(len([]rune(a.told[index].text)), a.told[index].shown+streamPerFrame)
		}
	}

	kept := a.later[:0]
	for _, line := range a.later {
		if line.at <= a.tick {
			a.say(line.text, true)
		} else {
			kept = append(kept, line)
		}
	}

	a.later = kept

	if len(a.queue) == 0 {
		return
	}

	a.frame++
	if a.frame >= a.queue[0].frames {
		a.queue, a.frame = a.queue[1:], 0
		a.begin()
	}
}

// skip ends the beat being played at once.
func (a *arena) skip() {
	if len(a.queue) > 0 {
		a.frame = a.queue[0].frames - 1
		a.step()
	}
}

// still is the field as the screen shows it now: the beat's, or the
// field after everything queued when nothing plays.
func (a arena) still() []combat.Fighter {
	if len(a.queue) > 0 {
		return a.queue[0].from
	}

	return a.field
}

// nextTick schedules the arena's next frame.
func (a *arena) nextTick() tea.Cmd {
	id := a.run

	return tea.Tick(a.pace, func(time.Time) tea.Msg { return arenaTickMsg{id: id} })
}

// kick starts the ticks if something is waiting to be played.
func (a *arena) kick() tea.Cmd {
	if a.ticking || a.paused || !a.busy() {
		return nil
	}

	a.ticking = true
	a.run++

	return a.nextTick()
}

// advance handles a tick: a frame on, and another tick while busy.
func (a *arena) advance(msg arenaTickMsg) tea.Cmd {
	if msg.id != a.run || !a.ticking {
		return nil
	}

	if a.paused {
		a.ticking = false

		return nil
	}

	a.step()

	if !a.busy() {
		a.ticking = false

		return nil
	}

	return a.nextTick()
}

// take queues the steps of the view the screen has not played. Steps from
// before the screen first looked are not replayed, and a field with no
// fight, nothing to play and nobody begging is cleared.
func (a *arena) take(view game.View) {
	if view.Combat == nil {
		return
	}

	a.colours = paletteOf(view.Combat.Elements)

	last := max(a.shown, 0)
	for _, step := range view.Combat.Steps {
		last = max(last, step.Serial)
	}

	if a.shown < 0 {
		a.shown = last

		return
	}

	if view.Fight == nil && !a.busy() && len(view.Combat.Yielded) == 0 {
		a.field, a.round = nil, 0
	}

	if view.Fight != nil && len(a.field) == 0 && len(a.queue) == 0 {
		a.field = fieldOf(view)
	}

	for _, step := range view.Combat.Steps {
		if step.Serial > a.shown {
			a.add(step.Step)
		}
	}

	a.shown = last
}

// fieldOf is the field of a fight before its first step: the viewer's
// side and the monsters, from the view.
func fieldOf(view game.View) []combat.Fighter {
	field := []combat.Fighter{{
		Name: view.Me.Name, Side: combat.Heroes, Kind: combat.KindHero, Look: view.Me.Avatar,
		HP: view.Me.HP, MaxHP: view.Me.MaxHP, Mana: view.Me.Mana, MaxMana: view.Me.MaxMana,
	}}

	for _, ally := range view.Me.Party {
		if ally.HP > 0 {
			field = append(field, combat.Fighter{
				Name: ally.Name, Side: combat.Heroes, Kind: combat.KindCompanion, Look: ally.Avatar,
				HP: ally.HP, MaxHP: ally.MaxHP, Mana: ally.Mana, MaxMana: ally.MaxMana,
			})
		}
	}

	for _, foe := range view.Fight.Monsters {
		field = append(field, combat.Fighter{Name: foe.Name, Side: combat.Foes, Kind: combat.KindMonster, Shape: foe.Shape, Boss: foe.Boss, HP: foe.HP, MaxHP: foe.MaxHP})
	}

	return field
}

// arenaOn reports whether the scene shows the arena: with the features
// of run29 on, while something plays, in a fight without a board (a D&D
// board shows its field between the beats) and while somebody kneels.
func (g Game) arenaOn() bool {
	combatView := g.view.Combat
	if combatView == nil {
		return false
	}

	return g.arena.busy() || len(g.arena.queue) > 0 ||
		(g.view.Fight != nil && g.view.Fight.Board == nil && len(g.arena.still()) > 0) ||
		(len(combatView.Yielded) > 0 && len(g.arena.still()) > 0)
}

// arenaPicture is the current frame of the arena, as terminal text.
func (g Game) arenaPicture() string {
	variant := (g.view.Me.Pos.X*7+g.view.Me.Pos.Y*13)%sceneVariants + 1
	base := arenaBase(g.view.Place.Terrain, variant, g.view.Night)
	b, frame := g.arena.current()
	return arenaImage(base, g.arena.still(), b, frame, g.arena.tick, g.arena.colours).Render()
}

// arenaView is the scene panel with the arena: the picture and, when
// there is room, the panel of the fight beside it.
func arenaView(picture string, a *arena, width int) string {
	room := width - sceneWidth - 1
	if room < panelMin {
		return lipgloss.PlaceHorizontal(width, lipgloss.Center, picture)
	}

	return lipgloss.JoinHorizontal(lipgloss.Top, picture, " ", arenaPanel(a, room, sceneRows))
}

// arenaPanel is the roster with animated bars and the lines of the fight,
// the newest at the bottom, a master's line streaming in.
func arenaPanel(a *arena, width, height int) string {
	field := a.still()
	b, frame := a.current()

	var rows []string

	for _, fighter := range field {
		if fighter.Gone {
			continue
		}

		hp := fighter.HP
		if b != nil {
			if at := indexByName(b.to, fighter.Name); at >= 0 {
				impact, ok := impactAt[b.kind]
				if !ok {
					impact = b.anim / 2
				}

				hp = slide(fighter.HP, b.to[at].HP, frame-impact, 4)
			}
		}

		name := fighter.Name
		style := selfStyle
		if fighter.Side == combat.Foes {
			style = foeStyle
		}

		mark := ""
		switch {
		case hp <= 0:
			mark = dimStyle.Render(" ✝")
		case fighter.Surrendered:
			mark = dimStyle.Render(" (prosi o litość)")
		case fighter.Telegraph:
			mark = badStyle.Render(" !")
		}

		rows = append(rows, healthBar(max(hp, 0), fighter.MaxHP, fightBar)+" "+style.Render(name)+mark)
	}

	rows = append(rows, "")

	room := max(height-len(rows), 1)
	var lines []string

	for index, line := range a.told {
		text := string([]rune(line.text)[:min(line.shown, len([]rune(line.text)))])
		text = lipgloss.NewStyle().Width(width).Render(text)

		switch {
		case line.master:
			text = titleStyle.Render(game.MasterMark) + text
		case index < len(a.told)-1:
			text = dimStyle.Render(text)
		}

		lines = append(lines, strings.Split(text, "\n")...)
	}

	if len(lines) > room {
		lines = lines[len(lines)-room:]
	}

	return lipgloss.NewStyle().Width(width).MaxWidth(width).Height(height).MaxHeight(height).Render(strings.Join(append(rows, lines...), "\n"))
}

// The mercy menu: once a fight is won and somebody kneels, the arrows
// choose them and whether to spare or finish them; Enter decides and Esc
// hides the menu (the commands oszczędź and dobij still work).

// mercyOpen reports whether the mercy menu takes the arrows.
func (g Game) mercyOpen() bool {
	return g.view.Combat != nil && g.view.Fight == nil && len(g.view.Combat.Yielded) > 0 && !g.mercyHidden
}

// mercyKey handles a key of the mercy menu, reporting whether it used it.
func (g *Game) mercyKey(msg tea.KeyMsg) bool {
	beggars := g.view.Combat.Yielded

	switch msg.Type {
	case tea.KeyUp:
		g.mercyPick = max(g.mercyPick-1, 0)
	case tea.KeyDown:
		g.mercyPick = min(g.mercyPick+1, len(beggars)-1)
	case tea.KeyLeft, tea.KeyRight:
		g.mercyFinish = !g.mercyFinish
	case tea.KeyEnter:
		g.realm.Judge(g.name, min(g.mercyPick, len(beggars)-1), !g.mercyFinish)
		g.mercyPick = 0
	case tea.KeyEsc:
		g.mercyHidden = true
	default:
		return false
	}

	return true
}

// mercyView is the mercy menu.
func (g Game) mercyView() string {
	beggars := g.view.Combat.Yielded
	lines := []string{foeStyle.Render("O litość prosi:")}

	for index, name := range beggars {
		pointer := "  "
		if index == g.mercyPick {
			pointer = selfStyle.Render("> ")
		}

		lines = append(lines, pointer+name)
	}

	spare, finish := "[ Oszczędź ]", "  Dobij  "
	if g.mercyFinish {
		spare, finish = "  Oszczędź  ", "[ Dobij ]"
	}

	lines = append(lines, selfStyle.Render(spare)+"  "+badStyle.Render(finish))

	return strings.Join(lines, "\n")
}

// mercyHelp words the keys of the mercy menu.
func mercyHelp() string {
	return "↑↓ kto · ←→ oszczędź albo dobij · Enter decyduje · Esc chowa (polecenia: oszczędź, dobij)"
}

// elementLabel words a spell's element for the menu, in its colour.
func elementLabel(spell world.ItemSpec, elements []combat.ElementSpec) string {
	if spell.Element == "" {
		return ""
	}

	for _, element := range elements {
		if element.ID == spell.Element {
			style := lipgloss.NewStyle()
			if element.Colour != 0 {
				style = style.Foreground(lipgloss.Color(fmt.Sprint(element.Colour)))
			}

			return " · " + style.Render(element.Name)
		}
	}

	return " · " + spell.Element
}
