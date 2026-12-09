package combat

import (
	"math"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// Tactician is the utility AI of run29: every action it may take is worth
// a weighted sum of what it does (damage, a kill, the threat it removes,
// the risk it runs, the health it restores, the weakness it hits), the
// weights coming from the unit's temperament. It picks the best, or with a
// temperature samples among the good ones, by noise and never by dice.
type Tactician struct {
	// Weights scale the parts of the worth; zero is the default of each.
	Weights Weights
}

// Weights are the strengths of the parts of an action's worth, the same
// for every temperament: what CMA-ES tunes (F5) while the temperament
// keeps the character.
type Weights struct {
	Damage, Kill, Threat, Focus, Role, Edge, Heal, Potion, Flee, Announce, Near float64
}

// DefaultWeights are the weights before any tuning.
var DefaultWeights = Weights{Damage: 1, Kill: 0.6, Threat: 0.5, Focus: 0.6, Role: 0.4, Edge: 0.5, Heal: 1, Potion: 1.2, Flee: 1, Announce: 1, Near: 0.3}

func (t Tactician) weights() Weights {
	if t.Weights == (Weights{}) {
		return DefaultWeights
	}

	return t.Weights
}

// option is one action with its worth.
type option struct {
	act   Action
	worth float64
}

// Choose picks the unit's action.
func (t Tactician) Choose(view View, actor int) Action {
	me := view.Unit(actor)
	if me == nil {
		return Action{Kind: Wait, Actor: actor}
	}

	enemies := view.Living(me.Side.Other())
	if len(enemies) == 0 {
		return Action{Kind: Wait, Actor: actor}
	}

	w, temper := t.weights(), me.Temper
	health := float64(me.HP) / float64(max(me.MaxHP, 1))
	hurt := health < temper.threshold()

	var options []option

	add := func(act Action, worth float64) {
		act.Actor = actor
		options = append(options, option{act, worth})
	}

	strongest := 0
	for _, enemy := range enemies {
		strongest = max(strongest, enemy.Might)
	}

	for index, enemy := range enemies {
		damage := estimate(&view, me, enemy, me.Element, me.Might)
		worth := t.against(&view, me, enemy, damage, index, strongest)

		act := Action{Kind: Strike, Target: enemy.ID, Second: NoTarget}
		if view.Mode == DnD {
			act.Approach = enemy.ID
			if _, near := view.reach(me, enemy); !near {
				act.Kind, worth = Wait, worth*0.4
			}
		}

		add(act, worth)

		if view.Features.Intents && me.Kind == KindMonster && (me.Boss || me.Tier >= 2) && me.Intent.Kind == IntentNone {
			heavy := estimate(&view, me, enemy, me.Element, 2*me.Might)
			add(Action{Kind: Announce, Target: enemy.ID}, 0.55*w.Announce*t.against(&view, me, enemy, heavy, index, strongest)*(0.5+temper.Aggression))
		}
	}

	for index, power := range me.Powers {
		if me.Mana < power.Cost && !power.Innate {
			continue
		}

		cost := 0.0
		if !power.Innate {
			cost = 0.15 * float64(power.Cost) / float64(max(me.MaxMana, 1))
		}

		switch power.Effect {
		case world.EffectBolt:
			for order, enemy := range enemies {
				if view.Mode == DnD && distance(me.Pos, enemy.Pos) > BoltRange {
					continue
				}

				damage := estimate(&view, me, enemy, power.Element, power.Power+power.Power/8)
				add(Action{Kind: Cast, Power: index, Target: enemy.ID}, t.against(&view, me, enemy, damage, order, strongest)-cost)
			}
		case world.EffectBlast:
			total := 0.0
			for order, enemy := range enemies {
				total += t.against(&view, me, enemy, estimate(&view, me, enemy, power.Element, power.Power), order, strongest)
			}

			add(Action{Kind: Cast, Power: index, Target: enemies[0].ID}, total*0.8-cost)
		case world.EffectHeal:
			missing := 0.0
			for _, ally := range view.Living(me.Side) {
				missing += math.Min(float64(power.Power), float64(ally.MaxHP-ally.HP)) / float64(max(ally.MaxHP, 1))
			}

			add(Action{Kind: Cast, Power: index}, w.Heal*missing*(0.5+temper.Caution)-cost)
		}
	}

	if hurt {
		for index, item := range me.Bag {
			if item.Effect == world.EffectHeal {
				gained := math.Min(float64(item.Power), float64(me.MaxHP-me.HP)) / float64(max(me.MaxHP, 1))
				add(Action{Kind: Drink, Item: index}, w.Potion*gained*(0.5+temper.Caution))

				break
			}
		}

		if me.Kind == KindHero && !temper.NoSurrender {
			add(Action{Kind: Flee}, w.Flee*temper.Caution*temper.Fear*(1-health)*1.5)
		}
	}

	best := t.pick(options, temper, me.ID, view.Round, view.Turn)
	best.Stance = t.stance(&view, me, hurt)

	return best
}

// against is what hitting an enemy for some damage is worth to a unit of a
// temperament.
func (t Tactician) against(view *View, me, enemy *UnitView, damage float64, order, strongest int) float64 {
	w, temper := t.weights(), me.Temper
	dealt := math.Min(damage, float64(enemy.HP)) / float64(max(enemy.MaxHP, 1))

	kill := 0.0
	if damage >= float64(enemy.HP) {
		kill = 1
	}

	weak := 1 - float64(enemy.HP)/float64(max(enemy.MaxHP, 1))
	threat := float64(enemy.Might) / float64(max(strongest, 1))

	role := 0.0
	switch enemy.Role {
	case world.RoleHealer:
		role = 1
	case world.RoleMage:
		role = 0.6
	}

	edge := 0.0
	if view.Elements != nil && view.Features.Elements && me.Element != "" {
		edge = view.Elements.Edge(me.Element, enemy.Element) - 1
	}

	near := 1 - float64(order)/8
	if view.Mode == DnD {
		near = 1 - float64(distance(me.Pos, enemy.Pos))/float64(BoardWidth)
	}

	// The honourable do not finish off the beaten.
	worth := temper.Aggression * (w.Damage*dealt + w.Kill*kill*(1-0.7*temper.Honor))
	worth += temper.Cunning * (w.Focus*weak*(1-temper.Honor) + w.Role*role*(1-0.5*temper.Honor) + w.Edge*edge + w.Threat*threat*0.5)
	worth += temper.Honor * w.Threat * threat // the honourable take on the strongest
	worth += (1 - temper.Cunning) * w.Near * near

	return worth
}

// estimate is the damage a unit can expect to deal an enemy with a blow
// of a base and an element, as far as it can see.
func estimate(view *View, me, enemy *UnitView, element string, base int) float64 {
	damage := float64(base) * 1.25
	if view.Mode == DnD {
		damage = float64(me.WeaponDie+1)/2 + float64(Modifier(me.Scores[Strength]))
		if base > me.Might {
			damage = float64(base)
		}

		damage *= 0.6 // the chance to hit
	}

	if enemy.Kind != KindMonster {
		damage -= float64(enemy.Guard)
	}

	if view.Features.Elements && view.Elements != nil && element != "" {
		damage *= view.Elements.Edge(element, enemy.Element)
	}

	if view.Features.Stances && enemy.Stance == StanceDefend {
		damage /= 2
	}

	return math.Max(damage, 1)
}

// stance is how a unit of a temperament holds itself: on guard when hurt
// or when a heavy blow is announced at it, attacking when it is bold.
func (t Tactician) stance(view *View, me *UnitView, hurt bool) Stance {
	if !view.Features.Stances {
		return StanceNone
	}

	temper := me.Temper

	for _, enemy := range view.Living(me.Side.Other()) {
		if enemy.Intent.Kind == IntentHeavy && enemy.Intent.Target == me.ID && (temper.Cunning > 0.3 || temper.Caution > 0.5) {
			if nimble(&Unit{Kind: me.Kind, Shape: me.Shape, Role: me.Role, Scores: me.Scores}) && view.Mode != DnD {
				return StanceDodge
			}

			return StanceDefend
		}
	}

	switch {
	case hurt && temper.Caution >= 0.5:
		return StanceDefend
	case temper.Aggression >= 0.75:
		return StanceAttack
	}

	return StanceNone
}

// pick is the best option, or one sampled by worth with the
// temperament's temperature; the jitter is noise of who, when and which.
func (t Tactician) pick(options []option, temper Temperament, who, round, turn int) Action {
	if len(options) == 0 {
		return Action{Kind: Wait, Actor: who}
	}

	jitter := 0.05 * (1 - temper.Cunning)
	for index := range options {
		options[index].worth += jitter * noise("eps", who, round, turn, index)
	}

	if temper.Temperature > 0 {
		top := options[0].worth
		for _, option := range options {
			top = math.Max(top, option.worth)
		}

		total := 0.0
		weights := make([]float64, len(options))
		for index, option := range options {
			weights[index] = math.Exp((option.worth - top) / temper.Temperature)
			total += weights[index]
		}

		draw := noise("softmax", who, round, turn) * total
		for index, weight := range weights {
			if draw -= weight; draw <= 0 {
				return options[index].act
			}
		}
	}

	best := options[0]
	for _, option := range options[1:] {
		if option.worth > best.worth {
			best = option
		}
	}

	return best.act
}
