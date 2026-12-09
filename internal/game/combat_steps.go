package game

import (
	"slices"
	"strings"

	"github.com/sebastianrozmus/neuro-processor/internal/combat"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// The fight acted out on the screen (§6c): with the features of run29 on,
// the realm keeps every step of its fights as internal/combat told it,
// structured, and the screens animate those. The narration is never parsed
// for it. With the features off nothing is kept and the screens fight as
// they always did.

// stepsKept is how many recent steps of fights the realm remembers.
const stepsKept = 48

// CombatStepView is one step of a fight where the viewer stands. Serial
// grows with every step, so a screen can tell new ones from those it
// has played.
type CombatStepView struct {
	Serial int
	Pos    world.Point
	Step   combat.Passage
}

// CombatView is what a screen needs to act fights out: the features on,
// the world's elements (names and colours), the latest steps where the
// viewer stands and who begs for mercy there.
type CombatView struct {
	Features combat.Features
	Elements []combat.ElementSpec
	Steps    []CombatStepView
	// Yielded names the monsters on the viewer's tile that threw down
	// their weapons and wait for oszczędź or dobij.
	Yielded []string
}

// acted reports whether fights are kept for the screens to act out: only
// with some feature of run29 on.
func (r *Realm) acted() bool {
	return r.combatFeatures != (combat.Features{})
}

// onScreen are the fighters of a snapshot as a screen shows them, heroes
// with their looks.
func (r *Realm) onScreen(snap *snapshot) []combat.Fighter {
	fighters := snap.state.Fighters()

	for index := range snap.state.Units {
		id := snap.state.Units[index].ID
		switch who := snap.units[id].(type) {
		case *player:
			fighters[index].Look = who.avatar
		case *companion:
			fighters[index].Look = who.avatar()
		}
	}

	return fighters
}

// keepStep remembers a step of a fight for the screens.
func (r *Realm) keepStep(pos world.Point, round int, events []combat.Event, lines []string, before, after []combat.Fighter) {
	r.stepSerial++

	step := combat.Passage{Round: round, Events: slices.Clone(events), Lines: slices.Clone(lines), Before: before, After: after}
	r.steps = append(r.steps, CombatStepView{Serial: r.stepSerial, Pos: pos, Step: step})

	if len(r.steps) > stepsKept {
		r.steps = r.steps[len(r.steps)-stepsKept:]
	}
}

// keepDeed remembers a step the realm resolves on its own, outside
// internal/combat: a flight, or the fate of one who begged for mercy.
func (r *Realm) keepDeed(current *fight, pos world.Point, event combat.Event, fighters []combat.Fighter) {
	if !r.acted() {
		return
	}

	round, line := 0, event.Text()
	if current != nil {
		round, line = current.round, r.plainNames(current, line)
	}

	r.keepStep(pos, round, []combat.Event{event}, []string{line}, fighters, deedDone(fighters, event))
}

// deedDone is the field after a deed the realm resolves itself: the runner
// and their side gone, the spared gone, the finished dead.
func deedDone(fighters []combat.Fighter, event combat.Event) []combat.Fighter {
	after := slices.Clone(fighters)

	for index := range after {
		switch {
		case event.Kind == combat.EvFled && after[index].Side == combat.Heroes:
			after[index].Gone = true
		case event.Kind == combat.EvSpare && after[index].Name == event.Target:
			after[index].Gone = true
		case event.Kind == combat.EvExecute && after[index].Name == event.Target:
			after[index].HP = 0
		}
	}

	return after
}

// heroFighter is a hero as a screen shows them, outside a snapshot.
func heroFighter(hero *player) combat.Fighter {
	return combat.Fighter{
		Name: hero.label(), Side: combat.Heroes, Kind: combat.KindHero, Look: hero.avatar,
		HP: hero.hp, MaxHP: hero.maxHP(), Mana: hero.mana, MaxMana: hero.maxMana(),
	}
}

// combatView is what the viewer's screen needs to act fights out, or nil
// with the features of run29 off.
func (r *Realm) combatView(viewer *player) *CombatView {
	if !r.acted() {
		return nil
	}

	view := &CombatView{Features: r.combatFeatures}

	if elements, _ := r.dictionaries(); elements != nil {
		view.Elements = slices.Clone(elements.List)
	}

	for _, step := range r.steps {
		if step.Pos == viewer.pos {
			view.Steps = append(view.Steps, step)
		}
	}

	for _, beaten := range r.yielded[viewer.pos] {
		view.Yielded = append(view.Yielded, marked(beaten))
	}

	return view
}

// Stance makes whoever has the turn take a stance, which is their turn:
// defending, attacking or dodging (run29). Without the feature of stances
// nothing happens.
func (r *Realm) Stance(name string, stance combat.Stance) {
	r.mu.Lock()
	defer r.mu.Unlock()
	defer r.notify()

	if leader := r.active(name); leader != nil {
		r.stance(leader, stance)
	}
}

// StanceOf is the stance a typed command names: unik, natarcie (or atak),
// and obrona (garda) for anything else.
func StanceOf(words string) combat.Stance {
	switch folded := Fold(words); {
	case strings.Contains(folded, "unik") || strings.Contains(folded, "uchyl") || strings.Contains(folded, "odskocz") ||
		strings.Contains(folded, "dodge") || strings.Contains(folded, "dodz") || strings.Contains(folded, "evade"):
		return combat.StanceDodge
	case strings.Contains(folded, "natarc") || strings.Contains(folded, "atak") || strings.Contains(folded, "szarz") ||
		strings.Contains(folded, "charge") || strings.Contains(folded, "berserk"):
		return combat.StanceAttack
	}

	return combat.StanceDefend
}

func (r *Realm) stance(leader *player, stance combat.Stance) {
	if !r.combatFeatures.Stances {
		r.tell(leader, "W tym świecie walczy się bez postaw.")

		return
	}

	current, who := r.turn(leader)
	if current == nil {
		return
	}

	r.combatAct(current, who, func(*snapshot, int) combat.Action {
		return combat.Action{Kind: combat.Wait, Target: combat.NoTarget, Stance: stance}
	})
	r.next(current)
}

// Judge spares or finishes the one at the given position among those who
// beg for mercy on the player's tile.
func (r *Realm) Judge(name string, index int, spare bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	defer r.notify()

	hero := r.active(name)
	if hero == nil {
		return
	}

	if len(r.yielded[hero.pos]) == 0 {
		r.tell(hero, "Nikt tu nie prosi o litość.")

		return
	}

	r.judgeAt(hero, index, spare)
}
