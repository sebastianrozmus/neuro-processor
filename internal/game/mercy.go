package game

import (
	"github.com/sebastianrozmus/neuro-processor/internal/combat"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// Mercy (run29): a monster whose morale broke may throw down its weapon
// instead of running. It leaves the fight and waits on its tile for the
// heroes to spare it ("oszczędź") or finish it ("dobij"). Either is a deed
// the companions see (3b) and a line of the rules the master gets.

// yield puts a monster that surrendered among those waiting on a tile.
func (r *Realm) yield(pos world.Point, beaten *monster) {
	if r.yielded == nil {
		r.yielded = map[world.Point][]*monster{}
	}

	r.yielded[pos] = append(r.yielded[pos], beaten)
}

// mercyLine is what the rules say, once a fight is won, of those still
// waiting for their fate.
func (r *Realm) mercyLine(pos world.Point) string {
	waiting := r.yielded[pos]
	if len(waiting) == 0 {
		return ""
	}

	names := make([]string, 0, len(waiting))
	for _, foe := range waiting {
		names = append(names, marked(foe))
	}

	return "O litość prosi: " + join(names) + ". Zdecyduj: oszczędź albo dobij."
}

// judge spares or finishes a monster that begged for mercy on the hero's
// tile: the one named, or the first.
func (r *Realm) judge(hero *player, what string, spare bool) {
	waiting := r.yielded[hero.pos]
	if len(waiting) == 0 {
		r.tell(hero, "Nikt tu nie prosi o litość.")

		return
	}

	chosen := 0
	for index, foe := range waiting {
		if what != "" && (Matches(foe.name, what) || Matches(marked(foe), what)) {
			chosen = index

			break
		}
	}

	beaten := waiting[chosen]
	r.yielded[hero.pos] = append(waiting[:chosen:chosen], waiting[chosen+1:]...)

	event := combat.Event{Kind: combat.EvSpare, Actor: hero.label(), Target: marked(beaten), Deed: combat.DeedSpared}
	if !spare {
		event.Kind, event.Deed = combat.EvExecute, combat.DeedExecuted
		beaten.hp = 0

		// A beggar finished still counts among the slain.
		r.slain[beaten.name]++
		if hero.bestiary == nil {
			hero.bestiary = map[int]int{}
		}

		hero.bestiary[beaten.kind]++
	}

	line := event.Text()

	if current := r.fightOf(hero); current != nil {
		r.tellFight(current, line)
	} else {
		for _, name := range r.order {
			if other := r.players[name]; other.pos == hero.pos {
				r.tell(other, line)
			}
		}

		// The master tells the moment on its own, the beaten one in sight.
		r.narrateRound(&fight{pos: hero.pos, members: []string{hero.name}, events: []string{line}, beaten: []*monster{beaten}}, []string{hero.name})
	}

	r.witnessFight(hero, []combat.Event{event})
}
