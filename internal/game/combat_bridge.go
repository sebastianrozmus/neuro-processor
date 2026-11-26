package game

import (
	"github.com/sebastianrozmus/neuro-processor/internal/combat"
	"github.com/sebastianrozmus/neuro-processor/internal/speech"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// The bridge to internal/combat: every rule of a blow, a power, a potion
// and the start of a round is resolved there, on a snapshot of the fight;
// the realm keeps the queue, the clock, the board and the players' logs,
// writes the outcome back and tells it. With the features of run29 off
// (the default) the lines are the game's as they always were.

// SetCombat switches on features of run29 for the realm's fights, and with
// tactics the utility AI for the monsters. The zero values are the game as
// it was.
func (r *Realm) SetCombat(features combat.Features, tactics bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.combatFeatures, r.tactics = features, tactics
}

// carried is what a unit has in a fight beyond what the realm keeps on it:
// statuses other than venom, a stance, an announced blow, morale.
type carried struct {
	statuses map[string]int
	stance   combat.Stance
	intent   combat.Intent
	morale   float64
}

// snapshot is a fight as internal/combat sees it, with the way back to the
// realm's units and monsters.
type snapshot struct {
	state    *combat.State
	units    map[int]unit
	monsters map[int]*monster
	ids      map[any]int
	// before is how the fighters stood when the snapshot was taken, kept
	// only for the screens that act the fight out.
	before []combat.Fighter
}

// dictionaries are the world's elements and presets, read once.
func (r *Realm) dictionaries() (*combat.Elements, combat.Presets) {
	if r.presets == nil {
		elements, presets, err := combat.Dictionaries(&r.world.Spec)
		if err != nil {
			elements, presets = nil, combat.DefaultPresets()
		}

		if elements == nil && r.combatFeatures.Elements {
			elements = combat.DefaultElements()
		}

		r.elements, r.presets = elements, presets
	}

	return r.elements, r.presets
}

// snapshot takes the fight as it stands: everybody of the heroes' side on
// their feet, in the order of the members, and the living monsters, named
// as the tile names them before anything happens.
func (r *Realm) snapshot(current *fight) *snapshot {
	elements, presets := r.dictionaries()
	snap := &snapshot{units: map[int]unit{}, monsters: map[int]*monster{}, ids: map[any]int{}}

	state := &combat.State{
		Features: r.combatFeatures, Round: current.round, Terrain: r.placeAt(current.pos).Terrain,
		Rain: r.weather == WeatherRain,
	}

	if r.dnd() {
		state.Mode = combat.DnD
	}

	if r.combatFeatures.Elements {
		state.Elements = elements
	}

	if current.board != nil {
		state.Moves = current.board.moves
	}

	next := 0
	for _, name := range current.members {
		hero := r.players[name]
		leader := next + 1

		for _, who := range r.units(hero) {
			next++
			snap.units[next], snap.ids[who] = who, next
			state.Units = append(state.Units, r.combatUnit(current, who, next, leader))
		}
	}

	for _, foe := range r.foes(current.pos) {
		next++
		snap.monsters[next], snap.ids[foe] = foe, next
		state.Units = append(state.Units, r.combatMonster(current, foe, next, presets))
	}

	snap.state = state

	if r.acted() {
		snap.before = r.onScreen(snap)
	}

	return snap
}

func (r *Realm) combatUnit(current *fight, who unit, id, leader int) combat.Unit {
	scores := who.scores()

	out := combat.Unit{
		ID: id, Ref: combat.Ref{Name: who.label()}, Side: combat.Heroes, Kind: combat.KindHero, Leader: leader,
		Level: levelOf(who), HP: who.health(), MaxHP: who.maxHealth(), Mana: who.energy(), MaxMana: who.maxEnergy(),
		Might: who.might(), Guard: who.guard(), Pace: who.pace(), Scores: [6]int(scores[:]),
		WeaponDie: weaponDie(who), Cells: r.cellsOf(who), Morale: 1,
	}

	if weapon := who.arms(); weapon != nil {
		out.Element = weapon.Element
	}

	if member, ok := who.(*companion); ok {
		spec := member.spec()
		out.Kind, out.Role, out.Tier, out.Temper = combat.KindCompanion, spec.Role, spec.Tier, combat.FromTraits(spec.Traits)

		if speech.Feminine(spec.Name) {
			out.Ref.Gender = combat.Feminine
		}
	} else if speech.Feminine(who.label()) {
		out.Ref.Gender = combat.Feminine
	}

	for _, power := range who.powers() {
		out.Powers = append(out.Powers, combat.Power{Name: power.Name, Effect: power.Effect, Power: power.Power(), Cost: power.Cost(), Innate: isInnate(power), Element: power.Element})
	}

	for _, item := range *who.pack() {
		out.Bag = append(out.Bag, combat.Item{Name: item.Name, Effect: item.Effect, Power: item.Power()})
	}

	r.restore(current, who, &out)

	if who.venom() > 0 {
		if out.Statuses == nil {
			out.Statuses = map[string]int{}
		}

		out.Statuses[combat.StatusVenom] = who.venom()
	}

	return out
}

func (r *Realm) combatMonster(current *fight, foe *monster, id int, presets combat.Presets) combat.Unit {
	var out combat.Unit

	if foe.boss {
		out = combat.BossOf(id, r.world.Boss, presets)
	} else if foe.kind >= 0 && foe.kind < len(r.world.Monsters) {
		out = combat.MonsterOf(id, r.world.Monsters[foe.kind], presets)
	} else {
		out = combat.Monster(id, foe.name, foe.shape, foe.tier, false, presets)
	}

	out.Ref = combat.Ref{Name: r.foeName(current.pos, foe), Twin: foe.mark}
	out.Shape, out.Tier, out.Boss = foe.shape, foe.tier, foe.boss
	out.HP, out.MaxHP, out.Might, out.Pace, out.Cells = foe.hp, foe.maxHP, foe.attack, foe.pace(), r.cellsOf(foe)
	out.Morale = 1
	r.restore(current, foe, &out)

	return out
}

// restore puts on a unit of the snapshot where it stands and what the
// fight carries for it.
func (r *Realm) restore(current *fight, who any, out *combat.Unit) {
	if current.board != nil {
		out.Pos, out.Seated = current.board.cells[who]
	}

	if extra := current.carried[who]; extra != nil {
		out.Stance, out.Intent, out.Morale = extra.stance, extra.intent, extra.morale

		for name, rounds := range extra.statuses {
			if out.Statuses == nil {
				out.Statuses = map[string]int{}
			}

			out.Statuses[name] = rounds
		}
	}
}

// settleCombat writes what the snapshot became back onto the realm's units and
// monsters, then tells what happened, the way the rules always told it:
// fallen monsters credited, a fallen hero sent home, deeds witnessed.
func (r *Realm) settleCombat(current *fight, snap *snapshot, events []combat.Event) {
	for index := range snap.state.Units {
		out := &snap.state.Units[index]

		var key any
		if who, ok := snap.units[out.ID]; ok {
			who.setHealth(out.HP)
			who.setEnergy(out.Mana)
			who.setVenom(out.Statuses[combat.StatusVenom])
			drunk(who.pack(), out.Bag)
			key = who
		} else if foe, ok := snap.monsters[out.ID]; ok {
			foe.hp = out.HP
			key = foe
		}

		if current.board != nil && out.Seated {
			current.board.cells[key] = out.Pos
		}

		r.carryOver(current, key, out)
	}

	if current.board != nil {
		current.board.moves = snap.state.Moves
	}

	r.tellCombat(current, snap, events)
}

// carryOver keeps what a unit has in the fight beyond the realm's fields, if
// the features of run29 gave it anything.
func (r *Realm) carryOver(current *fight, key any, out *combat.Unit) {
	extra := carried{stance: out.Stance, intent: out.Intent, morale: out.Morale}

	for name, rounds := range out.Statuses {
		if name != combat.StatusVenom && rounds > 0 {
			if extra.statuses == nil {
				extra.statuses = map[string]int{}
			}

			extra.statuses[name] = rounds
		}
	}

	if extra.statuses == nil && extra.stance == combat.StanceNone && extra.intent == (combat.Intent{}) && extra.morale == 1 {
		delete(current.carried, key)

		return
	}

	if current.carried == nil {
		current.carried = map[any]*carried{}
	}

	current.carried[key] = &extra
}

// tellCombat tells the events of a fight's step, with the blows the
// screens show, in the order they happened.
func (r *Realm) tellCombat(current *fight, snap *snapshot, events []combat.Event) {
	var lines []string
	if r.acted() && len(events) > 0 {
		// The step is kept before anything leaves the tile, with the
		// fighters as the snapshot ended; the lines follow as they are told.
		defer func(after []combat.Fighter) {
			r.keepStep(current.pos, current.round, events, lines, snap.before, after)
		}(r.onScreen(snap))
	}

	for _, event := range events {
		foe := snap.monsters[event.TargetID]
		foeID := -1
		if foe != nil {
			foeID = foe.id
		}

		switch event.Kind {
		case combat.EvHit:
			kind := map[combat.HowHit]BlowKind{combat.HitStrike: BlowHit, combat.HitStrikeDnD: BlowHit, combat.HitBolt: BlowBolt, combat.HitBlast: BlowBlast}[event.How]
			r.blowBy(current.pos, foeID, -event.Amount, kind, event.Actor, event.Target)
		case combat.EvMaul:
			r.blowBy(current.pos, -1, -event.Amount, BlowWound, event.Actor, event.Target)
		case combat.EvVenom:
			r.blowBy(current.pos, -1, -event.Amount, BlowPoison, "", event.Target)
		case combat.EvStatusTick:
			if foe != nil {
				r.blowBy(current.pos, foeID, -event.Amount, BlowPoison, "", event.Target)
			} else {
				r.blowBy(current.pos, -1, -event.Amount, BlowPoison, "", event.Target)
			}
		case combat.EvRegen:
			r.blowBy(current.pos, foeID, event.Amount, BlowRegen, "", event.Target)
		case combat.EvDrinkHeal:
			r.blowBy(current.pos, -1, event.Amount, BlowHeal, event.Actor, event.Actor)
		case combat.EvHealParty:
			r.blowBy(current.pos, -1, event.Amount, BlowHeal, event.Actor, "")
		}

		if event.Kind == combat.EvHeroFalls {
			lines = append(lines, event.Text())

			if hero, ok := snap.units[event.TargetID].(*player); ok {
				r.fall(current, hero)
			}

			continue
		}

		shown := r.shown(current, snap, event)
		lines = append(lines, r.plainNames(current, shown))
		r.tellFightShown(current, event.Text(), shown)

		switch event.Kind {
		case combat.EvFalls:
			if foe != nil {
				r.fell(current, foe)
			}
		case combat.EvRout:
			if gone := snap.monsters[event.ActorID]; gone != nil {
				r.dismissFoe(current, gone)
			}
		case combat.EvSurrender:
			// One who begs for mercy leaves the fight and waits for the
			// heroes to spare or finish them (oszczędź / dobij).
			if beaten := snap.monsters[event.ActorID]; beaten != nil {
				r.dismissFoe(current, beaten)
				r.yield(current.pos, beaten)
			}
		}

		if event.Deed != combat.DeedNone {
			if actor, ok := snap.units[event.ActorID]; ok {
				r.witnessFight(actor.leader(), []combat.Event{event})
			}
		}
	}
}

// dismissFoe takes a monster off its tile without a kill.
func (r *Realm) dismissFoe(current *fight, gone *monster) {
	index := r.world.Index(current.pos)

	for at, foe := range r.monsters[index] {
		if foe == gone {
			r.monsters[index] = append(r.monsters[index][:at:at], r.monsters[index][at+1:]...)

			break
		}
	}

	r.unseat(current, gone)
	delete(current.carried, gone)
}

// combatAct resolves an action of a unit or a monster in combat and tells it.
func (r *Realm) combatAct(current *fight, who any, build func(snap *snapshot, id int) combat.Action) {
	snap := r.snapshot(current)

	id, ok := snap.ids[who]
	if !ok {
		return
	}

	action := build(snap, id)
	action.Actor = id
	r.settleCombat(current, snap, snap.state.Act(action, r.dice(current)))
}

// drunk takes out of a bag what the fight used up: internal/combat drank
// one potion, and the bag it left is the realm's without that one.
func drunk(bag *[]world.ItemSpec, left []combat.Item) {
	for len(*bag) > len(left) {
		at := len(left)
		for index := range left {
			if (*bag)[index].Name != left[index].Name {
				at = index

				break
			}
		}

		*bag = remove(*bag, at)
	}
}

// powerIndex is the place of a power among a unit's.
func powerIndex(who unit, power world.ItemSpec) int {
	for index, known := range who.powers() {
		if known.ID == power.ID && known.Name == power.Name {
			return index
		}
	}

	return -1
}
