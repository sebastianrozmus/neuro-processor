package combat

import "github.com/sebastianrozmus/neuro-processor/internal/world"

// Policy chooses what a unit does with its turn, from what its side sees.
// It never draws dice: whatever is random in it comes from noise.
type Policy interface {
	Choose(view View, actor int) Action
}

// PolicyFunc is a function that is a policy.
type PolicyFunc func(view View, actor int) Action

// Choose calls the function.
func (f PolicyFunc) Choose(view View, actor int) Action {
	return f(view, actor)
}

// LegacyMonster is how monsters always fought: no decision at all, a
// random target drawn when the blow is resolved, in the same order of
// draws as ever.
var LegacyMonster = PolicyFunc(func(_ View, actor int) Action {
	return Action{Kind: Strike, Actor: actor, Target: NoTarget, Second: NoTarget}
})

// weakest is the living unit of a side with the least health, the first
// of equals.
func weakest(units []*UnitView) *UnitView {
	var found *UnitView

	for _, unit := range units {
		if found == nil || unit.HP < found.HP {
			found = unit
		}
	}

	return found
}

// LegacyCompanion is a companion on automatic as the game always had
// them: a potion when badly hurt, healing when an ally is wounded, a blast
// when there is more than one foe, a bolt at the weakest, a blow at it
// otherwise. On the board they first walk up to the weakest.
var LegacyCompanion = PolicyFunc(func(view View, actor int) Action {
	me := view.Unit(actor)
	if me == nil || len(view.Living(me.Side.Other())) == 0 {
		return Action{Kind: Wait, Actor: actor}
	}

	foes := view.Living(me.Side.Other())

	if me.HP*5 < me.MaxHP*2 {
		for index, item := range me.Bag {
			if item.Effect == world.EffectHeal {
				return Action{Kind: Drink, Actor: actor, Item: index}
			}
		}
	}

	heal, blast, bolt := -1, -1, -1

	for index, power := range me.Powers {
		if me.Mana < power.Cost && !power.Innate {
			continue
		}

		switch power.Effect {
		case world.EffectHeal:
			heal = index
		case world.EffectBlast:
			blast = index
		case world.EffectBolt:
			bolt = index
		}
	}

	prey := weakest(foes)
	act := Action{Actor: actor, Target: prey.ID}
	at, near := me.Pos, true

	if view.Mode == DnD {
		act.Approach = prey.ID
		at, near = view.reach(me, prey)
	}

	switch {
	case heal >= 0 && wounded(&view, me.Leader):
		act.Kind, act.Power = Cast, heal
	case blast >= 0 && len(foes) > 1:
		act.Kind, act.Power, act.Target = Cast, blast, foes[0].ID
	case bolt >= 0 && (view.Mode != DnD || distance(at, prey.Pos) <= BoltRange):
		act.Kind, act.Power = Cast, bolt
	case !near:
		act.Kind = Wait
	default:
		act.Kind = Strike
	}

	return act
})

// wounded reports whether somebody who follows a leader, or the leader,
// is below half health.
func wounded(view *View, leader int) bool {
	for index := range view.Units {
		unit := &view.Units[index]
		if unit.Alive && (unit.Leader == leader || unit.ID == leader) && unit.HP*2 < unit.MaxHP {
			return true
		}
	}

	return false
}

// FirstFoe is the plainest player: a blow at the first monster still
// standing, walking up to the nearest on the board first.
var FirstFoe = PolicyFunc(func(view View, actor int) Action {
	me := view.Unit(actor)
	foes := view.Living(me.Side.Other())

	if len(foes) == 0 {
		return Action{Kind: Wait, Actor: actor}
	}

	prey := foes[0]
	if view.Mode == DnD {
		prey = nearestView(me, foes)
		if _, near := view.reach(me, prey); !near {
			return Action{Kind: Wait, Actor: actor, Target: prey.ID, Approach: prey.ID}
		}

		return Action{Kind: Strike, Actor: actor, Target: prey.ID, Approach: prey.ID}
	}

	return Action{Kind: Strike, Actor: actor, Target: prey.ID}
})

// Greedy is a player bot: a potion below 30% health, otherwise the
// strongest power it can pay for, at the weakest monster, or a blow.
var Greedy = PolicyFunc(func(view View, actor int) Action {
	me := view.Unit(actor)
	foes := view.Living(me.Side.Other())

	if len(foes) == 0 {
		return Action{Kind: Wait, Actor: actor}
	}

	if me.HP*10 < me.MaxHP*3 {
		for index, item := range me.Bag {
			if item.Effect == world.EffectHeal {
				return Action{Kind: Drink, Actor: actor, Item: index}
			}
		}
	}

	prey := weakest(foes)
	act := Action{Kind: Strike, Actor: actor, Target: prey.ID}
	at, near := me.Pos, true

	if view.Mode == DnD {
		act.Approach = prey.ID
		at, near = view.reach(me, prey)
	}

	for index, power := range me.Powers {
		if me.Mana < power.Cost && !power.Innate {
			continue
		}

		switch {
		case power.Effect == world.EffectBlast && len(foes) > 1:
			act.Kind, act.Power, act.Target = Cast, index, foes[0].ID

			return act
		case power.Effect == world.EffectBolt && (view.Mode != DnD || distance(at, prey.Pos) <= BoltRange):
			act.Kind, act.Power = Cast, index

			return act
		}
	}

	if !near {
		act.Kind = Wait
	}

	return act
})

func nearestView(to *UnitView, units []*UnitView) *UnitView {
	var found *UnitView

	best := BoardWidth + BoardHeight
	for _, unit := range units {
		if d := distance(to.Pos, unit.Pos); found == nil || d < best {
			found, best = unit, d
		}
	}

	return found
}
