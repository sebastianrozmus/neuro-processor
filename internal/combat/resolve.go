package combat

import (
	"math"
	"math/rand"
	"sort"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// resolver carries out one step of a fight on a state, collecting what
// happened.
type resolver struct {
	s   *State
	rng *rand.Rand
	out []Event
}

func (r *resolver) emit(event Event) {
	r.out = append(r.out, event)
}

// Resolve is the action of the unit whose turn it is, carried out on a
// copy of the state: the state after it and what happened.
func Resolve(s State, a Action, rng *rand.Rand) (State, []Event) {
	s = s.Clone()
	events := s.Apply(a, rng)

	return s, events
}

// Next plays the fight on to the next unit that has to decide: rounds
// open, statuses work, the stunned lose their turns and the broken give
// up. It returns that unit, or nil once the fight is over, and what
// happened on the way.
func (s *State) Next(rng *rand.Rand) (*Unit, []Event) {
	r := &resolver{s: s, rng: rng}

	for !s.Over {
		switch {
		case !s.heroesPresent():
			s.Over, s.Winner = true, Foes

			continue
		case len(s.Living(Foes)) == 0:
			s.Over, s.Winner = true, Heroes

			continue
		case s.Turn >= len(s.Queue):
			r.startRound()

			continue
		}

		unit := s.Unit(s.Queue[s.Turn])
		if unit == nil || !unit.Active() || r.lostTurn(unit) {
			s.Turn++

			continue
		}

		if s.Mode == DnD {
			s.Moves = unit.Cells
		}

		return unit, r.out
	}

	return nil, r.out
}

// Apply carries out the action of the unit whose turn it is and ends its
// turn. An action of anyone else changes nothing.
func (s *State) Apply(a Action, rng *rand.Rand) []Event {
	r := &resolver{s: s, rng: rng}

	actor := s.Current()
	if actor == nil || actor.ID != a.Actor || !actor.Active() {
		return nil
	}

	r.takeStance(actor, a.Stance)

	if actor.Side == Foes {
		r.monsterTurn(actor, a)
	} else {
		r.unitTurn(actor, a)
	}

	s.Turn++

	return r.out
}

// Act carries out an action of any unit still fighting, outside the
// state's own order of turns: for a realm that keeps the queue itself.
// Stance, approach and everything the action does happen as in Apply.
func (s *State) Act(a Action, rng *rand.Rand) []Event {
	r := &resolver{s: s, rng: rng}

	actor := s.Unit(a.Actor)
	if actor == nil || !actor.Active() {
		return nil
	}

	r.takeStance(actor, a.Stance)

	if actor.Side == Foes {
		r.monsterTurn(actor, a)
	} else {
		r.unitTurn(actor, a)
	}

	return r.out
}

// Maul is one blow of a monster at a unit, a share of its full force: an
// attack of opportunity, outside the monster's turn.
func (s *State) Maul(foe, struck, share int, rng *rand.Rand) []Event {
	r := &resolver{s: s, rng: rng}

	attacker, target := s.Unit(foe), s.Unit(struck)
	if attacker == nil || target == nil || !attacker.Active() || !target.Alive() {
		return nil
	}

	r.maul(attacker, target, share, false)

	return r.out
}

// OpenRound is what the start of round s.Round does by itself: statuses
// and venom work, the undead knit, the place soaks, the outnumbered waver.
// The realm, which seats and orders the turns itself, calls it.
func (s *State) OpenRound(rng *rand.Rand) []Event {
	r := &resolver{s: s, rng: rng}
	r.open()

	return r.out
}

// TurnStart reports whether a unit loses the turn that just came to it:
// stunned, or broken and giving up or running. It says so.
func (s *State) TurnStart(id int, rng *rand.Rand) (bool, []Event) {
	r := &resolver{s: s, rng: rng}

	unit := s.Unit(id)
	if unit == nil || !unit.Active() {
		return false, nil
	}

	lost := r.lostTurn(unit)

	return lost, r.out
}

// open is what the start of a round does by itself, before the turns.
func (r *resolver) open() {
	if r.s.Round > 1 {
		r.tick()
	}

	r.soak()
	r.shake()
}

// heroesPresent reports whether a hero is still in the fight.
func (s *State) heroesPresent() bool {
	for index := range s.Units {
		if unit := &s.Units[index]; unit.Kind == KindHero && unit.Alive() {
			return true
		}
	}

	return false
}

// startRound opens a round: statuses work, everyone still standing gets a
// turn, the quickest first, the heroes' side before monsters of the same
// pace.
func (r *resolver) startRound() {
	s := r.s
	s.Round++
	s.Turn, s.Queue, s.Struck = 0, nil, 0
	r.open()

	if s.Mode == DnD {
		r.seat()
	}

	for _, side := range []Side{Heroes, Foes} {
		for index := range s.Units {
			if unit := &s.Units[index]; unit.Side == side && unit.Active() {
				s.Queue = append(s.Queue, unit.ID)
			}
		}
	}

	pace := func(id int) int {
		unit := s.Unit(id)
		if s.Mode == DnD {
			return unit.Initiative
		}

		return unit.Pace
	}

	sort.SliceStable(s.Queue, func(a, b int) bool { return pace(s.Queue[a]) > pace(s.Queue[b]) })
}

// tick is what a new round does by itself: venom works in the poisoned
// (never killing) and the undead knit together. With statuses on, every
// status works on everybody.
func (r *resolver) tick() {
	s := r.s

	if !s.Features.Statuses {
		for index := range s.Units {
			unit := &s.Units[index]
			if unit.Side != Heroes || !unit.Alive() || unit.Venom() <= 0 {
				continue
			}

			unit.setStatus(StatusVenom, unit.Venom()-1)

			if hurt := min(PoisonDamage, unit.HP-1); hurt > 0 {
				unit.HP -= hurt
				r.emit(Event{Kind: EvVenom, Target: unit.Ref.Name, TargetID: unit.ID, Amount: hurt})
			}
		}
	} else {
		r.statuses()
	}

	for index := range s.Units {
		unit := &s.Units[index]
		if unit.Side != Foes || !unit.Active() || unit.Shape != "undead" {
			continue
		}

		if gained := min(2*unit.Tier, unit.MaxHP-unit.HP); gained > 0 {
			unit.HP += gained
			r.emit(Event{Kind: EvRegen, Target: unit.Ref.Name, TargetID: unit.ID, Amount: gained})
		}
	}
}

// statuses work at the start of a round: what burns takes its damage and
// every status that lasts by rounds wears off by one. Those that take a
// turn wear off by taking it.
func (r *resolver) statuses() {
	elements := r.s.elements()

	for index := range r.s.Units {
		unit := &r.s.Units[index]
		if !unit.Alive() {
			continue
		}

		for _, name := range elements.statusOrder() {
			rounds := unit.Statuses[name]
			if rounds <= 0 {
				continue
			}

			rule := elements.Statuses[name]
			if rule.SkipTurn || rule.FailPercent > 0 {
				continue
			}

			unit.setStatus(name, rounds-1)

			hurt := rule.Damage[0]
			if spread := rule.Damage[1] - rule.Damage[0]; spread > 0 {
				hurt += r.rng.Intn(spread + 1)
			}

			if rule.NotLethal {
				hurt = min(hurt, unit.HP-1)
			}

			if hurt <= 0 || !unit.Alive() {
				continue
			}

			unit.HP -= hurt

			if name == StatusVenom {
				r.emit(Event{Kind: EvVenom, Target: unit.Ref.Name, TargetID: unit.ID, Amount: hurt})
			} else {
				r.emit(Event{Kind: EvStatusTick, Target: unit.Ref.Name, TargetID: unit.ID, Amount: hurt, Status: rule.Name})
			}

			r.shaken(unit, hurt)

			if unit.HP <= 0 {
				r.down(unit)
			}
		}
	}
}

// soak puts the status of the place on everybody, once a round: in the
// first round it is said, later it just holds.
func (r *resolver) soak() {
	rule := r.s.terrain()
	if rule.Status == "" || !r.s.Features.Statuses {
		return
	}

	status, ok := r.s.elements().Statuses[rule.Status]
	if !ok {
		return
	}

	for index := range r.s.Units {
		if unit := &r.s.Units[index]; unit.Alive() && !unit.Has(rule.Status) {
			unit.setStatus(rule.Status, status.Rounds)
		}
	}

	if r.s.Round == 1 {
		text := rule.Text
		if text == "" {
			text = "deszcz: wszyscy są mokrzy"
		}

		r.emit(Event{Kind: EvStatus, Status: status.Name, Line: Capitalized(text) + "."})
	}
}

// seat puts everybody new on the board: the heroes on the left, their
// companions behind them, the monsters on the right; each rolls
// initiative.
func (r *resolver) seat() {
	for _, side := range []Side{Heroes, Foes} {
		for index := range r.s.Units {
			unit := &r.s.Units[index]
			if unit.Side != side || unit.Seated || !unit.Alive() {
				continue
			}

			column := 0
			switch {
			case unit.Side == Foes:
				column = BoardWidth - 2
			case unit.Kind == KindHero:
				column = 1
			}

			unit.Pos, unit.Seated = r.freeCell(column), true

			if side == Heroes {
				unit.Initiative = D(r.rng, 20) + Modifier(unit.Scores[Dexterity])
			} else {
				unit.Initiative = D(r.rng, 20) + unit.Pace - 5
			}
		}
	}
}

// freeCell finds an empty cell in or next to a column, the middle row first.
func (r *resolver) freeCell(column int) world.Point {
	for spread := 0; spread < BoardWidth; spread++ {
		for _, x := range []int{column - spread, column + spread} {
			for _, y := range []int{1, 0, 2} {
				at := world.Point{X: x, Y: y}
				if x >= 0 && x < BoardWidth && !r.s.occupied(at) {
					return at
				}
			}
		}
	}

	return world.Point{}
}

// occupied reports whether somebody still in the fight stands on a cell;
// one who surrendered steps aside.
func (s *State) occupied(at world.Point) bool {
	for index := range s.Units {
		if unit := &s.Units[index]; unit.Seated && unit.Active() && unit.Pos == at {
			return true
		}
	}

	return false
}

// adjacent reports whether two units stand next to each other.
func adjacent(a, b *Unit) bool {
	return a.Seated && b.Seated && distance(a.Pos, b.Pos) <= 1
}

// steps are the ways a unit may walk, in the order it tries them.
var steps = []world.Point{{Y: -1}, {Y: 1}, {X: 1}, {X: -1}}

// Walk is where a unit walking from one cell towards another ends up with
// the moves it has, never into an occupied cell, and how many moves it
// used: the way the game always walked its pieces.
func Walk(from, to world.Point, moves int, occupied func(world.Point) bool) (world.Point, int) {
	used := 0

	for used < moves && distance(from, to) > 1 {
		best, moved := distance(from, to), false

		for _, by := range steps {
			next := world.Point{X: from.X + by.X, Y: from.Y + by.Y}
			if next.X < 0 || next.X >= BoardWidth || next.Y < 0 || next.Y >= BoardHeight || occupied(next) {
				continue
			}

			if d := distance(next, to); d < best {
				from, moved = next, true
				used++

				break
			}
		}

		if !moved {
			break
		}
	}

	return from, used
}

// approach walks a unit towards a target as far as its movement allows,
// stopping within reach.
func (r *resolver) approach(who, target *Unit) {
	if r.s.Mode != DnD || target == nil || !who.Seated || !target.Seated || r.rooted(who) {
		return
	}

	to, used := Walk(who.Pos, target.Pos, r.s.Moves, r.s.occupied)
	who.Pos = to
	r.s.Moves -= used
}

// nearest is the unit of a side closest to a unit, the first of equals.
func (s *State) nearest(to *Unit, side Side) *Unit {
	var found *Unit

	best := BoardWidth + BoardHeight
	for _, unit := range s.Living(side) {
		if d := distance(to.Pos, unit.Pos); found == nil || d < best {
			found, best = unit, d
		}
	}

	return found
}

// unitTurn carries out the action of a hero or a companion.
func (r *resolver) unitTurn(who *Unit, a Action) {
	s := r.s

	if a.Approach != 0 {
		r.approach(who, s.Unit(a.Approach))
	}

	switch a.Kind {
	case Strike:
		foe := s.Unit(a.Target)
		if foe == nil || foe.Side != Foes || !foe.Active() {
			return
		}

		if s.Mode == DnD && !adjacent(who, foe) {
			r.emit(Event{Kind: EvApproach, Actor: who.Ref.Name, ActorID: who.ID})

			return
		}

		r.strike(who, foe)
	case Cast:
		r.cast(who, a)
	case Drink:
		r.drink(who, a.Item)
	case Flee:
		r.flee(who)
	case Step:
		r.step(who, world.Point{X: a.Dir[0], Y: a.Dir[1]})
	case Spare, Execute:
		r.judge(who, s.Unit(a.Target), a.Kind == Spare)
	case Wait:
		if a.Approach != 0 {
			r.emit(Event{Kind: EvApproach, Actor: who.Ref.Name, ActorID: who.ID})
		}
	}
}

// strike is a plain blow of a unit at a monster: by the D&D rules a d20
// decides whether it lands and the weapon's die what it does.
func (r *resolver) strike(who, foe *Unit) {
	element := who.Element
	if element == "" {
		element = Physical
	}

	if r.s.Mode == Imagination {
		r.hit(who, foe, Roll(r.rng, who.Might), Event{How: HitStrike}, element, false)

		return
	}

	strength := Modifier(who.Scores[Strength])
	class := MonsterClass(foe) + r.classShift(foe)
	hit, crit, roll := AttackRoll(r.rng, Proficiency(who.Level)+strength-r.penalty(who), class)

	if !hit {
		r.emit(Event{Kind: EvMiss, Actor: who.Ref.Name, Target: foe.Ref.Name, ActorID: who.ID, TargetID: foe.ID, Roll: roll, Class: class})

		return
	}

	damage := D(r.rng, who.WeaponDie) + strength
	if crit {
		damage += D(r.rng, who.WeaponDie)
	}

	r.hit(who, foe, max(1, damage), Event{How: HitStrikeDnD, Roll: roll, Crit: crit}, element, false)
}

// hit wounds a monster, as far as its trait lets a blow of that kind
// through, and says so.
func (r *resolver) hit(who, foe *Unit, damage int, account Event, element string, spell bool) {
	blow := account.How == HitStrike || account.How == HitStrikeDnD
	note := ""

	if r.dodges(foe, who) {
		return
	}

	damage, extra, combo := r.modify(who, foe, damage, element)

	switch {
	case foe.Shape == "spirit" && blow && !r.s.Features.Elements:
		damage, note = max(1, damage/2), " (widmo)"
	case foe.Shape == "humanoid" && blow && r.rng.Intn(ShieldChance) == 0:
		damage, note = max(1, damage/2), " (tarcza)"
	case foe.Shape == "machine":
		damage, note = max(1, damage-foe.Tier-1), " (pancerz)"
	}

	damage = max(1, damage)
	foe.HP -= damage

	account.Kind, account.Actor, account.Target = EvHit, who.Ref.Name, foe.Ref.Name
	account.ActorID, account.TargetID, account.Amount = who.ID, foe.ID, damage
	account.Element, account.Note, account.Combo = element, note+extra, combo
	r.emit(account)
	r.shaken(foe, damage)

	if foe.HP <= 0 {
		r.down(foe)

		return
	}

	r.afflict(foe, element, spell)
}

// cast uses a power of a unit.
func (r *resolver) cast(who *Unit, a Action) {
	if a.Power < 0 || a.Power >= len(who.Powers) {
		return
	}

	power := who.Powers[a.Power]

	cost := power.Cost
	if power.Innate {
		cost = 0
	}

	if who.Mana < cost {
		return
	}

	s := r.s
	intellect := Modifier(who.Scores[Intelligence])

	switch power.Effect {
	case world.EffectBolt:
		foe := s.Unit(a.Target)
		if foe == nil || foe.Side == who.Side || !foe.Active() {
			return
		}

		if s.Mode == DnD && distance(who.Pos, foe.Pos) > BoltRange {
			return
		}

		damage := power.Power + r.rng.Intn(power.Power/4+1)

		if s.Mode == DnD {
			class := MonsterClass(foe) + r.classShift(foe)
			hit, crit, roll := AttackRoll(r.rng, Proficiency(who.Level)+intellect-r.penalty(who), class)

			switch {
			case !hit:
				r.emit(Event{Kind: EvCastMiss, Actor: who.Ref.Name, ActorID: who.ID, Power: power.Name, Roll: roll, Class: class})
				r.pay(who, cost)

				return
			case crit:
				damage *= 2
			}
		}

		r.hit(who, foe, damage, Event{How: HitBolt, Power: power.Name}, power.Element, true)
	case world.EffectBlast:
		caught := s.Living(who.Side.Other())

		if s.Mode == DnD {
			centre := s.Unit(a.Target)
			if centre == nil || !centre.Active() || centre.Side == who.Side {
				if len(caught) == 0 {
					return
				}

				centre = caught[0]
			}

			var near []*Unit
			for _, foe := range caught {
				if distance(centre.Pos, foe.Pos) <= BlastRadius {
					near = append(near, foe)
				}
			}

			caught = near
		}

		r.emit(Event{Kind: EvBlast, Actor: who.Ref.Name, ActorID: who.ID, Power: power.Name, Element: power.Element})

		difficulty := 8 + Proficiency(who.Level) + intellect
		for _, foe := range caught {
			if s.Mode == DnD && Save(r.rng, foe.Tier, difficulty) {
				r.hit(who, foe, max(1, power.Power/2), Event{How: HitBlast, Saved: true}, power.Element, true)

				continue
			}

			r.hit(who, foe, power.Power, Event{How: HitBlast}, power.Element, true)
		}
	default:
		// Wisdom strengthens healing.
		healed := max(1, power.Power+Modifier(who.Scores[Wisdom]))

		for index := range s.Units {
			if ally := &s.Units[index]; ally.Side == who.Side && ally.Alive() {
				ally.HP = min(ally.MaxHP, ally.HP+healed)
			}
		}

		r.emit(Event{Kind: EvHealParty, Actor: who.Ref.Name, ActorID: who.ID, Power: power.Name, Amount: healed})
	}

	r.pay(who, cost)
}

// pay takes the cost of a power, which the other side sees.
func (r *resolver) pay(who *Unit, cost int) {
	who.Mana -= cost
	r.seen(who, 0, cost)
}

func (r *resolver) seen(who *Unit, potions, mana int) {
	if r.s.Seen == nil {
		r.s.Seen = map[int]Seen{}
	}

	seen := r.s.Seen[who.ID]
	seen.Potions += potions
	seen.Mana += mana
	r.s.Seen[who.ID] = seen
}

// drink makes a unit use the potion at a bag position.
func (r *resolver) drink(who *Unit, index int) {
	if index < 0 || index >= len(who.Bag) {
		return
	}

	item := who.Bag[index]
	who.Bag = append(who.Bag[:index:index], who.Bag[index+1:]...)
	r.seen(who, 1, 0)

	if item.Effect == world.EffectMana {
		gained := min(item.Power, who.MaxMana-who.Mana)
		who.Mana += gained
		r.emit(Event{Kind: EvDrinkMana, Actor: who.Ref.Name, ActorID: who.ID, Power: item.Name, Amount: gained})

		return
	}

	gained := min(item.Power, who.MaxHP-who.HP)
	who.HP += gained

	cured := ""
	if who.Venom() > 0 {
		who.setStatus(StatusVenom, 0)
		cured = " Jad przestaje działać."
	}

	r.emit(Event{Kind: EvDrinkHeal, Actor: who.Ref.Name, ActorID: who.ID, Power: item.Name, Amount: gained, Note: cured})
}

// flee tries to take a hero, with their companions, out of the fight.
// Running from a monster's reach gives it a free blow first.
func (r *resolver) flee(runner *Unit) {
	s := r.s

	if s.Mode == DnD {
		for _, foe := range s.Living(Foes) {
			if adjacent(foe, runner) {
				r.emit(Event{Kind: EvOpportunity, Actor: foe.Ref.Name, ActorID: foe.ID})
				r.maul(foe, runner, 1, false)

				if !runner.Alive() {
					return
				}
			}
		}
	}

	if r.rooted(runner) || r.rng.Intn(100) >= FleePercent+5*Modifier(runner.Scores[Dexterity]) {
		r.emit(Event{Kind: EvFleeFailed, Actor: runner.Ref.Name, ActorID: runner.ID})

		return
	}

	deed := DeedFled
	for index := range s.Units {
		if ally := &s.Units[index]; ally.Leader == runner.ID && ally.ID != runner.ID && ally.HP <= 0 && !ally.Gone {
			deed = DeedAbandoned
		}
	}

	r.emit(Event{Kind: EvFled, Actor: runner.Ref.Name, ActorID: runner.ID, Deed: deed})
	r.leave(runner)
}

// leave takes a hero and everyone who follows them out of the fight.
func (r *resolver) leave(hero *Unit) {
	for index := range r.s.Units {
		if unit := &r.s.Units[index]; unit.ID == hero.ID || (hero.Kind == KindHero && unit.Leader == hero.ID) {
			unit.Gone = true
		}
	}
}

// step walks a unit one cell; leaving a monster's reach costs a free blow
// from it.
func (r *resolver) step(who *Unit, by world.Point) {
	s := r.s
	if s.Mode != DnD || abs(by.X)+abs(by.Y) != 1 || s.Moves <= 0 || r.rooted(who) {
		return
	}

	to := world.Point{X: who.Pos.X + by.X, Y: who.Pos.Y + by.Y}
	if to.X < 0 || to.X >= BoardWidth || to.Y < 0 || to.Y >= BoardHeight || s.occupied(to) {
		return
	}

	for _, foe := range s.Living(Foes) {
		if distance(who.Pos, foe.Pos) <= 1 && distance(to, foe.Pos) > 1 {
			r.emit(Event{Kind: EvOpportunityStep, Actor: foe.Ref.Name, Target: who.Ref.Name, ActorID: foe.ID, TargetID: who.ID})
			r.maul(foe, who, 1, false)

			if !who.Alive() {
				return
			}
		}
	}

	who.Pos = to
	s.Moves--
}

// monsterTurn lets a monster act the way its shape does: a frenzied beast
// strikes twice, a swarm bites two at once. A strike with no target picks
// one at random, as monsters always did.
func (r *resolver) monsterTurn(foe *Unit, a Action) {
	s := r.s

	if rule := s.terrain(); rule.Cramped > 0 && s.Struck >= rule.Cramped {
		r.emit(Event{Kind: EvCramped, Actor: foe.Ref.Name, ActorID: foe.ID})

		return
	}

	if s.Features.Intents && foe.Intent.Kind == IntentHeavy {
		r.unleash(foe)

		return
	}

	if s.Features.Intents && a.Kind == Announce && CanAnnounce(foe) {
		if target := s.Unit(a.Target); target != nil && target.Side == Heroes && target.Active() {
			foe.Intent = Intent{Kind: IntentHeavy, Target: target.ID}
			r.emit(Event{Kind: EvAnnounce, Actor: foe.Ref.Name, Target: target.Ref.Name, ActorID: foe.ID, TargetID: target.ID})

			return
		}
	}

	chosen := s.Unit(a.Target)
	if chosen != nil && (chosen.Side != Heroes || !chosen.Active()) {
		chosen = nil
	}

	blows := 1
	if foe.Shape == "beast" && foe.HP*2 < foe.MaxHP {
		blows = 2
	}

	// On the board the monster first closes in on its prey, or on
	// whoever is nearest.
	if s.Mode == DnD {
		target := chosen
		if target == nil {
			target = s.nearest(foe, Heroes)
		}

		if target == nil {
			return
		}

		r.approach(foe, target)
	}

	s.Struck++

	for range blows {
		targets := s.Living(Heroes)

		if s.Mode == DnD {
			var near []*Unit
			for _, who := range targets {
				if adjacent(foe, who) {
					near = append(near, who)
				}
			}

			if len(near) == 0 {
				r.emit(Event{Kind: EvCloses, Actor: foe.Ref.Name, ActorID: foe.ID})

				return
			}

			targets = near
		}

		if len(targets) == 0 {
			return
		}

		first := indexOf(targets, chosen)
		if foe.Shape == "insect" && len(targets) > 1 {
			if first < 0 {
				first = r.rng.Intn(len(targets))
			}

			second := indexOf(targets, s.Unit(a.Second))
			if second < 0 || second == first {
				second = (first + 1 + r.rng.Intn(len(targets)-1)) % len(targets)
			}

			r.maul(foe, targets[first], 2, false)
			r.maul(foe, targets[second], 2, false)

			continue
		}

		if first < 0 {
			first = r.rng.Intn(len(targets))
		}

		r.maul(foe, targets[first], 1, false)
	}
}

func indexOf(units []*Unit, wanted *Unit) int {
	if wanted == nil {
		return -1
	}

	for index, unit := range units {
		if unit == wanted {
			return index
		}
	}

	return -1
}

// CanAnnounce reports whether a monster has a heavy blow to announce: the
// boss and the elite of tier 2 and up.
func CanAnnounce(u *Unit) bool {
	return u.Kind == KindMonster && (u.Boss || u.Tier >= 2)
}

// unleash lands the heavy blow announced a turn ago.
func (r *resolver) unleash(foe *Unit) {
	target := r.s.Unit(foe.Intent.Target)
	foe.Intent = Intent{}

	if target == nil || !target.Active() {
		target = r.s.nearest(foe, Heroes)
		if target == nil {
			return
		}
	}

	r.approach(foe, target)

	if r.s.Mode == DnD && !adjacent(foe, target) {
		r.emit(Event{Kind: EvCloses, Actor: foe.Ref.Name, ActorID: foe.ID})

		return
	}

	r.s.Struck++
	r.maul(foe, target, 1, true)
}

// maul is one blow of a monster at a unit, a share of its full force. By
// the D&D rules it has to beat the armour class first and venom allows a
// saving throw.
func (r *resolver) maul(foe, struck *Unit, share int, heavy bool) {
	s := r.s
	damage, note, critical := 0, "", false

	if r.dodges(struck, foe) {
		return
	}

	if s.Mode == DnD {
		bonus, class := 2+foe.Tier, ArmourClass(struck)+r.classShift(struck)
		if foe.Boss {
			bonus += 2
		}

		// Acid eats through armour: only nimbleness counts against a blob.
		if foe.Shape == "blob" {
			class = 10 + Modifier(struck.Scores[Dexterity]) + r.classShift(struck)
			if struck.Guard > 0 {
				note = " Kwas przeżera zbroję."
			}
		}

		hit, crit, roll := AttackRoll(r.rng, bonus-r.penalty(foe), class)
		if !hit {
			r.emit(Event{Kind: EvMiss, Actor: foe.Ref.Name, Target: struck.Ref.Name, ActorID: foe.ID, TargetID: struck.ID, Roll: roll, Class: class})

			return
		}

		count, sides, plus := MonsterDice(foe)
		if crit {
			count *= 2
			critical = true
		}

		for range count {
			damage += D(r.rng, sides)
		}

		damage = (damage + plus) / share
	} else {
		damage = Roll(r.rng, foe.Might) / share

		if foe.Shape == "blob" {
			if struck.Guard > 0 {
				note = " Kwas przeżera zbroję."
			}
		} else {
			damage -= struck.Guard
		}
	}

	if heavy {
		damage *= 2
	}

	// Furia: a cornered boss hits half as hard again.
	if foe.Boss && foe.HP*3 < foe.MaxHP {
		damage = damage * 3 / 2
	}

	element := foe.Element
	if element == "" {
		element = Physical
	}

	damage, extra, combo := r.modify(foe, struck, damage, element)
	damage = max(1, damage)
	struck.HP -= damage

	if foe.Shape == "serpent" && struck.HP > 0 {
		if s.Mode == DnD && Save(r.rng, Modifier(struck.Scores[Constitution]), 10+2*foe.Tier) {
			note += " Rzut obronny udany: jad nie działa."
		} else {
			struck.setStatus(StatusVenom, PoisonRounds)
			note += " Jad działa!"
		}
	}

	r.emit(Event{Kind: EvMaul, Actor: foe.Ref.Name, Target: struck.Ref.Name, ActorID: foe.ID, TargetID: struck.ID, Amount: damage, Note: extra + note, Element: element, Combo: combo, Crit: critical})

	if struck.HP <= 0 {
		r.down(struck)

		return
	}

	r.afflict(struck, element, false)
}

// down takes a unit at zero health out: a monster falls, a companion is
// knocked out, a hero falls and leaves with their companions.
func (r *resolver) down(unit *Unit) {
	switch unit.Kind {
	case KindMonster:
		r.emit(Event{Kind: EvFalls, Target: unit.Ref.Name, TargetID: unit.ID})
		r.mourn(unit)
	case KindCompanion:
		unit.HP = 0
		unit.setStatus(StatusVenom, 0)
		r.emit(Event{Kind: EvKnockedOut, Target: unit.Ref.Name, TargetID: unit.ID, Female: unit.Ref.Gender == Feminine})
	default:
		r.emit(Event{Kind: EvHeroFalls, Target: unit.Ref.Name, TargetID: unit.ID})
		r.leave(unit)
	}

	unit.Intent = Intent{}
}

// judge decides the fate of a monster that surrendered.
func (r *resolver) judge(who, beaten *Unit, spare bool) {
	if beaten == nil || !beaten.Surrendered || !beaten.Alive() {
		return
	}

	if spare {
		beaten.Gone = true
		r.emit(Event{Kind: EvSpare, Actor: who.Ref.Name, Target: beaten.Ref.Name, ActorID: who.ID, TargetID: beaten.ID, Deed: DeedSpared})

		return
	}

	beaten.HP = 0
	r.emit(Event{Kind: EvExecute, Actor: who.Ref.Name, Target: beaten.Ref.Name, ActorID: who.ID, TargetID: beaten.ID, Deed: DeedExecuted})
}

// Settle decides, once a fight is won, the fate of every monster that
// surrendered: the hero's honour spares or finishes them.
func (s *State) Settle(spare func(hero, beaten *Unit) bool) []Event {
	r := &resolver{s: s}

	var hero *Unit
	for index := range s.Units {
		if unit := &s.Units[index]; unit.Kind == KindHero && unit.Alive() {
			hero = unit

			break
		}
	}

	if hero == nil {
		return nil
	}

	for index := range s.Units {
		if beaten := &s.Units[index]; beaten.Surrendered && beaten.Alive() {
			r.judge(hero, beaten, spare(hero, beaten))
		}
	}

	return r.out
}

// takeStance changes how a unit holds itself, free, before it acts.
func (r *resolver) takeStance(who *Unit, stance Stance) {
	if !r.s.Features.Stances || stance == StanceNone || stance == who.Stance {
		return
	}

	who.Stance = stance
	words := map[Stance]string{StanceAttack: "rusza do natarcia", StanceDefend: "przyjmuje gardę", StanceDodge: "szykuje się do uniku"}[stance]
	r.emit(Event{Kind: EvStance, Actor: who.Ref.Name, ActorID: who.ID, Note: words})
}

// nimble reports whether a unit is quick enough to dodge.
func nimble(u *Unit) bool {
	if u.Kind == KindMonster {
		return u.Shape == "beast" || u.Shape == "spirit" || u.Shape == "insect" || u.Shape == "serpent"
	}

	return Modifier(u.Scores[Dexterity]) >= 1 || u.Role == world.RoleMage
}

// dodges reports whether a unit in the stance of dodging slips a blow
// (one in four, for the nimble), saying so.
func (r *resolver) dodges(target, attacker *Unit) bool {
	if !r.s.Features.Stances || target.Stance != StanceDodge || !nimble(target) || r.s.Mode == DnD {
		return false
	}

	if r.rng.Intn(4) != 0 {
		return false
	}

	r.emit(Event{Kind: EvDodge, Actor: attacker.Ref.Name, Target: target.Ref.Name, ActorID: attacker.ID, TargetID: target.ID})

	return true
}

// classShift is what a stance does to a unit's armour class on the board:
// attacking opens the guard, dodging closes it.
func (r *resolver) classShift(u *Unit) int {
	if !r.s.Features.Stances {
		return 0
	}

	switch u.Stance {
	case StanceAttack:
		return -2
	case StanceDodge:
		if nimble(u) {
			return 2
		}
	}

	return 0
}

// penalty is what statuses take off a unit's attack rolls.
func (r *resolver) penalty(u *Unit) int {
	if !r.s.Features.Statuses {
		return 0
	}

	total := 0
	for name, rounds := range u.Statuses {
		if rounds > 0 {
			total += r.s.elements().Statuses[name].HitPenalty
		}
	}

	return total
}

// rooted reports whether a status keeps a unit from moving and fleeing.
func (r *resolver) rooted(u *Unit) bool {
	if !r.s.Features.Statuses {
		return false
	}

	for name, rounds := range u.Statuses {
		if rounds > 0 && r.s.elements().Statuses[name].Root {
			return true
		}
	}

	return false
}

// modify is what stances, elements, terrain and combinations do to a
// blow, with the words it adds to the account. With every feature off it
// changes nothing and draws no dice.
func (r *resolver) modify(attacker, target *Unit, damage int, element string) (int, string, string) {
	s := r.s
	note := ""

	if s.Features.Stances {
		switch attacker.Stance {
		case StanceAttack:
			damage = damage * 5 / 4
		case StanceDefend:
			damage = damage * 3 / 4
		}

		switch target.Stance {
		case StanceAttack:
			damage = damage * 5 / 4
		case StanceDefend:
			damage /= 2
		}
	}

	if !s.Features.Elements || s.Elements == nil {
		return damage, note, ""
	}

	elements := s.Elements
	factor := elements.Resistance(target, element)
	if element != Physical {
		factor *= elements.Edge(element, target.Element)
	}

	if boost, ok := s.terrain().Boosts[element]; ok {
		factor *= boost
	}

	switch spec, _ := elements.Element(element); {
	case factor > 1.01:
		note = " — słabość na " + accusative(spec, element) + "!"
	case factor < 0.99:
		note = " — odporny na " + accusative(spec, element)
	}

	combined := ""

	if combo, ok := elements.Combo(target, element); ok && s.Features.Statuses {
		combined = combo.Text

		if combo.Factor > 0 {
			factor *= combo.Factor
		}

		if combo.Removes {
			target.setStatus(combo.Status, 0)
		}

		if rule, ok := elements.Statuses[combo.Gives]; ok {
			target.setStatus(combo.Gives, rule.Rounds)
		}

		if combo.Text != "" {
			note += " (" + combo.Text + ")"
		}
	}

	return int(math.Round(float64(damage) * factor)), note, combined
}

func accusative(spec ElementSpec, id string) string {
	switch {
	case spec.Accusative != "":
		return spec.Accusative
	case spec.Name != "":
		return spec.Name
	case id == Physical:
		return "broń"
	}

	return id
}

// afflict leaves the status of an element on a unit it hit: always from a
// power, one blow in three from a weapon.
func (r *resolver) afflict(target *Unit, element string, spell bool) {
	s := r.s
	if !s.Features.Statuses || s.Elements == nil || !target.Alive() {
		return
	}

	spec, ok := s.Elements.Element(element)
	if !ok || spec.Status == "" {
		return
	}

	if !spell && r.rng.Intn(3) != 0 {
		return
	}

	rule := s.Elements.Statuses[spec.Status]
	fresh := !target.Has(spec.Status)
	target.setStatus(spec.Status, max(rule.Rounds, 1))

	if rule.SkipTurn || rule.FailPercent > 0 {
		// A status that takes a turn breaks an announced blow.
		if target.Intent.Kind != IntentNone {
			target.Intent = Intent{}
			r.emit(Event{Kind: EvBroken, Actor: target.Ref.Name, ActorID: target.ID, Status: rule.Name})
		}
	}

	if fresh {
		r.emit(Event{Kind: EvStatus, Target: target.Ref.Name, TargetID: target.ID, Status: rule.Name, Line: target.Ref.Name + " " + rule.For(target.Ref.Gender) + "."})
	}
}

// lostTurn reports whether a unit loses the turn that just came: to a
// status that takes it, or because it broke and gives up or runs. It
// says so.
func (r *resolver) lostTurn(unit *Unit) bool {
	s := r.s

	if s.Features.Statuses {
		for _, name := range s.elements().statusOrder() {
			rule := s.elements().Statuses[name]
			if !unit.Has(name) {
				continue
			}

			switch {
			case rule.SkipTurn:
				unit.setStatus(name, unit.Statuses[name]-1)
				r.emit(Event{Kind: EvStunned, Actor: unit.Ref.Name, ActorID: unit.ID, Status: rule.Name})

				return true
			case rule.FailPercent > 0:
				unit.setStatus(name, unit.Statuses[name]-1)

				if r.rng.Intn(100) < rule.FailPercent {
					r.emit(Event{Kind: EvStunned, Actor: unit.Ref.Name, ActorID: unit.ID, Status: rule.Name})

					return true
				}
			}
		}
	}

	return r.breaks(unit)
}

// Morale.

// breakPoint is the morale under which a monster gives up or runs.
const breakPoint = 0.35

// shaken lowers a monster's morale for a wound: the more it fears, the
// faster.
func (r *resolver) shaken(unit *Unit, damage int) {
	if !r.s.Features.Morale || unit.Kind != KindMonster || unit.Temper.NoMorale || unit.MaxHP <= 0 {
		return
	}

	unit.Morale -= float64(damage) / float64(unit.MaxHP) * 1.5 * unit.Temper.Fear
}

// mourn lowers the morale of a fallen monster's side.
func (r *resolver) mourn(fallen *Unit) {
	if !r.s.Features.Morale {
		return
	}

	weight := 0.25
	if fallen.Boss {
		weight = 0.6
	}

	for _, ally := range r.s.Living(fallen.Side) {
		if ally.Kind == KindMonster && !ally.Temper.NoMorale {
			ally.Morale -= weight * ally.Temper.Fear
		}
	}
}

// shake lowers, at the start of a round, the morale of a side that is
// outnumbered.
func (r *resolver) shake() {
	if !r.s.Features.Morale {
		return
	}

	foes, heroes := r.s.Living(Foes), r.s.Living(Heroes)
	if len(heroes) <= len(foes) {
		return
	}

	for _, foe := range foes {
		if !foe.Temper.NoMorale {
			foe.Morale -= 0.05 * float64(len(heroes)-len(foes)) * foe.Temper.Fear
		}
	}
}

// breaks reports whether a monster's morale gave way: the honourable
// throw down their weapons, the rest run, unless they cannot.
func (r *resolver) breaks(unit *Unit) bool {
	if !r.s.Features.Morale || unit.Kind != KindMonster || unit.Temper.NoMorale || unit.Morale >= breakPoint {
		return false
	}

	surrender := !unit.Temper.NoSurrender && (unit.Temper.Honor >= 0.35 || r.rooted(unit))
	if !surrender && r.rooted(unit) {
		return false
	}

	unit.Intent = Intent{}

	if surrender {
		unit.Surrendered = true
		r.emit(Event{Kind: EvSurrender, Actor: unit.Ref.Name, ActorID: unit.ID})

		return true
	}

	unit.Gone = true
	r.emit(Event{Kind: EvRout, Actor: unit.Ref.Name, ActorID: unit.ID})

	return true
}
