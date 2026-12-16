package game

import (
	"fmt"
	"math/rand"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sebastianrozmus/neuro-processor/internal/combat"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// shapePace is how quick monsters of each shape are.
var shapePace = map[world.Shape]int{
	"beast": 7, "spirit": 7, "serpent": 6, "insect": 6, "humanoid": 5, "machine": 4, "undead": 3, "blob": 2,
}

const bossPaceBonus = 2

// actor is one combatant waiting for a turn: a unit of the heroes' side or
// a monster.
type actor struct {
	unit unit
	foe  *monster
}

type fight struct {
	pos     world.Point
	members []string
	round   int
	timer   *time.Timer
	// board is the battlefield of the D&D mode; nil otherwise. began
	// notes the turn whose movement was last dealt out.
	board *board
	began [2]int
	// queue is the order of this round's turns; turn points at the current.
	queue []actor
	turn  int
	// events are the rules' lines of the current round, for the master;
	// sights the state of the fight right after each of them, so that a
	// part of a long round is told with the state it left, not the one
	// the whole round did (a rat "pokonany" while it still bit).
	events    []string
	sights    []sight
	narrating bool
	// beaten are the monsters of a won fight, cleared from the tile before
	// the last round is told: the master still sees them, as fallen.
	beaten []*monster
	// serial numbers the fight among the realm's; rng is its own stream
	// of dice, seeded from the world's seed, the tile and the serial. The
	// spoils of a won fight are still drawn from the world's dice.
	serial int
	rng    *rand.Rand
	// carried is what units have in the fight beyond the realm's own
	// fields (statuses, stances, announced blows, morale: run29).
	carried map[any]*carried
	// moments are the round's events for the choice of its moment of
	// character; used the templates the fight already used.
	moments []moment
	used    map[string]bool
}

// dice is the stream the rolls of a fight come from: its own, unless the
// realm plays by the dice it had before fights got their own (legacyRNG).
func (r *Realm) dice(current *fight) *rand.Rand {
	if r.legacyRNG || current == nil || current.rng == nil {
		return r.rng
	}

	return current.rng
}

// Attack hits the chosen living monster with whoever has the turn, if the
// turn belongs to the player's party.
func (r *Realm) Attack(name string, target int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	defer r.notify()

	if attacker := r.active(name); attacker != nil {
		r.attack(attacker, "", target)
	}
}

// Cast uses the power at the given position among those the unit with the
// turn knows, aimed at the chosen living monster when it needs a target.
func (r *Realm) Cast(name string, power, target int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	defer r.notify()

	caster := r.active(name)
	if caster == nil {
		return
	}

	current, who := r.turn(caster)
	if current == nil {
		return
	}

	known := who.powers()
	if power < 0 || power >= len(known) {
		return
	}

	if r.castPower(current, who, known[power], "", target) {
		r.next(current)
	}
}

// Auto lets the companion whose turn it is act on their own judgement.
func (r *Realm) Auto(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	defer r.notify()

	leader := r.active(name)
	if leader == nil {
		return
	}

	current, who := r.turn(leader)
	if current == nil {
		return
	}

	member, ok := who.(*companion)
	if !ok {
		r.tell(leader, "Automat jest dla towarzyszy; swoją postacią kierujesz sam.")

		return
	}

	r.autoAct(current, member)
	r.next(current)
}

// Flee tries to escape from a fight to the tile the player came from.
func (r *Realm) Flee(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	defer r.notify()

	if runner := r.active(name); runner != nil {
		r.flee(runner)
	}
}

func (r *Realm) attack(leader *player, named string, index int) {
	current, who := r.turn(leader)
	if current == nil {
		return
	}

	foe := r.target(leader, current, named, index)
	if foe == nil || !r.inReach(current, who, foe) {
		return
	}

	r.strike(current, who, foe)
	r.next(current)
}

// strike is a plain blow of a unit at a monster: by the D&D rules a d20
// decides whether it lands and the weapon's die what it does. The rules
// are internal/combat's.
func (r *Realm) strike(current *fight, who unit, foe *monster) {
	r.combatAct(current, who, func(snap *snapshot, _ int) combat.Action {
		return combat.Action{Kind: combat.Strike, Target: snap.ids[foe]}
	})
}

func (r *Realm) flee(runner *player) {
	current, _ := r.turn(runner)
	if current == nil {
		return
	}

	// Running from a monster's reach gives it a free blow first.
	if r.dnd() {
		for _, foe := range r.foes(current.pos) {
			if r.adjacent(current, foe, unit(runner)) {
				r.tellFight(current, r.foeName(current.pos, foe)+" wyprowadza atak okazyjny na uciekającego.")
				r.maul(current, foe, runner, 1)

				if runner.hp <= 0 || r.fightOf(runner) == nil {
					return
				}
			}
		}
	}

	// The screens act the flight out from how everybody stands before it.
	var standing []combat.Fighter
	if r.acted() {
		standing = r.onScreen(r.snapshot(current))
	}

	// Nimble heroes slip away more often.
	if r.dice(current).Intn(100) >= fleePercent+5*Modifier(runner.abilities[Dexterity]) {
		r.keepDeed(current, current.pos, combat.Event{Kind: combat.EvFleeFailed, Actor: runner.label()}, standing)
		r.tellFight(current, runner.label()+" próbuje uciec, bez skutku.")
		r.next(current)

		return
	}

	r.keepDeed(current, current.pos, combat.Event{Kind: combat.EvFled, Actor: runner.label()}, standing)
	r.tellFight(current, runner.label()+" ucieka z walki.")
	// Running from a companion knocked out is abandoning them too.
	deed := combat.DeedFled
	for _, member := range runner.party {
		if member.hp <= 0 {
			deed = combat.DeedAbandoned
		}
	}

	r.witnessFight(runner, []combat.Event{{Kind: combat.EvFled, Deed: deed}})
	current.stopTimer()
	r.cure(runner)
	r.leaveFight(current, runner)
	r.place(runner, runner.prev, -1)
	r.proceed(current)
}

// turn returns the player's fight and the unit of theirs whose turn it
// is, telling them why not otherwise.
func (r *Realm) turn(leader *player) (*fight, unit) {
	current := r.fightOf(leader)
	if current == nil {
		r.tell(leader, "Nie ma tu z kim walczyć.")

		return nil, nil
	}

	now := r.current(current)
	if now == nil || now.unit == nil {
		return nil, nil
	}

	if now.unit.leader() != leader {
		r.tell(leader, "Teraz tura: "+now.unit.label()+". Czekasz.")

		return nil, nil
	}

	return current, now.unit
}

// current returns the actor whose turn it is, or nil between rounds.
func (r *Realm) current(current *fight) *actor {
	if current.turn < 0 || current.turn >= len(current.queue) {
		return nil
	}

	return &current.queue[current.turn]
}

// target picks the monster a player means: by name if they gave one, by
// position otherwise.
func (r *Realm) target(leader *player, current *fight, named string, index int) *monster {
	foes := r.foes(current.pos)

	if named != "" {
		// "szczur 2" picks the second of two rats.
		for _, foe := range foes {
			if foe.mark > 0 && Matches(foe.name, named) && strings.HasSuffix(strings.TrimSpace(named), " "+strconv.Itoa(foe.mark)) {
				return foe
			}
		}

		for _, foe := range foes {
			if Matches(foe.name, named) {
				return foe
			}
		}

		r.tell(leader, "Nie ma tu takiego przeciwnika.")

		return nil
	}

	return foes[min(max(index, 0), len(foes)-1)]
}

// engage adds a player to the fight on their tile, starting it if needed.
// A new fight begins at once with whoever is quickest.
func (r *Realm) engage(joiner *player) {
	current := r.fights[joiner.pos]
	names := make([]string, 0, r.alive(joiner.pos))

	for _, foe := range r.foes(joiner.pos) {
		names = append(names, foe.name+" ("+foe.traitNames()+")")
	}

	r.meet(joiner, joiner.pos)
	r.tell(joiner, "Walka! Przeciwnicy: "+join(names)+".")

	if current == nil {
		r.fightSerial++
		current = &fight{pos: joiner.pos, members: []string{joiner.name}, serial: r.fightSerial}
		current.rng = combat.NewRNG(combat.FightSeed(r.seed, joiner.pos, current.serial))
		r.fights[joiner.pos] = current
		r.startRound(current)
		r.proceed(current)

		return
	}

	r.tellFight(current, joiner.label()+" dołącza do walki.")
	current.members = append(current.members, joiner.name)

	if r.dnd() {
		r.seat(current)
	}

	// Latecomers act at the end of the round that is going on.
	for _, who := range r.units(joiner) {
		current.queue = append(current.queue, actor{unit: who})
	}

	r.proceed(current)
}

// units lists a player's hero and standing companions.
func (r *Realm) units(leader *player) []unit {
	all := []unit{leader}

	for _, member := range leader.party {
		if member.hp > 0 {
			all = append(all, member)
		}
	}

	return all
}

// startRound opens a round: everyone still standing gets a turn, the
// quickest first. Heroes go before monsters of the same pace.
func (r *Realm) startRound(current *fight) {
	current.stopTimer()
	current.round++
	current.turn = 0
	current.queue = nil

	r.openRound(current)

	if r.dnd() {
		r.seat(current)
	}

	for _, name := range current.members {
		for _, who := range r.units(r.players[name]) {
			current.queue = append(current.queue, actor{unit: who})
		}
	}

	for _, foe := range r.foes(current.pos) {
		r.foeName(current.pos, foe)
		current.queue = append(current.queue, actor{foe: foe})
	}

	sort.SliceStable(current.queue, func(a, b int) bool {
		return r.paceOf(current, current.queue[a]) > r.paceOf(current, current.queue[b])
	})
}

// dealMoves gives the actor whose turn begins its movement, once per turn.
func (r *Realm) dealMoves(current *fight, who any) {
	if current.board == nil {
		return
	}

	if turn := [2]int{current.round, current.turn}; turn != current.began {
		current.began = turn
		current.board.moves = r.cellsOf(who)
	}
}

// openRound is what a new round does by itself (internal/combat): venom
// works in the poisoned, never killing, and the undead knit together;
// with the features of run29, every status works and the place soaks.
func (r *Realm) openRound(current *fight) {
	snap := r.snapshot(current)
	r.settleCombat(current, snap, snap.state.OpenRound(r.dice(current)))
}

// paceOf is what orders the turns: pace, or the initiative rolled for the
// fight in the D&D mode.
func (r *Realm) paceOf(current *fight, who actor) int {
	if current.board != nil {
		if who.foe != nil {
			return current.board.initiative[who.foe]
		}

		return current.board.initiative[who.unit]
	}

	if who.foe != nil {
		return who.foe.pace()
	}

	return who.unit.pace()
}

func (m *monster) pace() int {
	pace := shapePace[m.shape] + m.tier - 1
	if m.boss {
		pace += bossPaceBonus
	}

	return pace
}

// next ends the current actor's turn and plays the fight on. The clock
// set for that turn is stopped: the next one gets its own.
func (r *Realm) next(current *fight) {
	current.stopTimer()
	current.turn++
	r.proceed(current)
}

// proceed plays the fight until it needs a decision from a player or ends:
// monsters strike at once, companions on automatic act at once, fallen and
// departed actors are skipped and a finished round opens the next.
func (r *Realm) proceed(current *fight) {
	for r.fights[current.pos] == current {
		switch {
		case len(current.members) == 0:
			r.disband(current)

			return
		case r.alive(current.pos) == 0:
			r.victory(current)

			return
		case current.turn >= len(current.queue):
			r.narrateRound(current, append([]string(nil), current.members...))
			r.startRound(current)

			continue
		}

		now := current.queue[current.turn]

		switch {
		case now.foe != nil && now.foe.hp > 0:
			r.dealMoves(current, now.foe)
			r.monsterStrikes(current, now.foe)
		case now.foe != nil:
		case !current.has(now.unit.leader().name) || now.unit.health() <= 0:
		default:
			r.dealMoves(current, now.unit)
			member, isCompanion := now.unit.(*companion)
			if isCompanion && member.order != nil {
				told := *member.order
				member.order = nil

				if r.carry(current, member, told) {
					break
				}
			}

			if isCompanion && (member.auto || member.owner.autoFight) {
				r.autoAct(current, member)

				break
			}

			r.armTimer(current)

			return
		}

		current.turn++
	}
}

// monsterStrikes lets a monster act: the way its shape does (a frenzied
// beast twice, a swarm two at once), at random as monsters always did, or
// by the utility AI when the realm plays with tactics.
func (r *Realm) monsterStrikes(current *fight, foe *monster) {
	snap := r.snapshot(current)

	id, ok := snap.ids[foe]
	if !ok {
		return
	}

	rng := r.dice(current)

	lost, events := snap.state.TurnStart(id, rng)
	if !lost {
		var policy combat.Policy = combat.LegacyMonster
		if r.tactics {
			policy = combat.Tactician{}
		}

		action := policy.Choose(combat.Observe(snap.state, combat.Foes), id)
		action.Actor = id
		events = append(events, snap.state.Act(action, rng)...)
	}

	r.settleCombat(current, snap, events)
}

// standing lists everyone on the heroes' side of a fight still on their feet.
func (r *Realm) standing(current *fight) []unit {
	var targets []unit
	for _, name := range current.members {
		targets = append(targets, r.units(r.players[name])...)
	}

	return targets
}

// maul is one blow of a monster at a unit outside the monster's turn: an
// attack of opportunity.
func (r *Realm) maul(current *fight, foe *monster, struck unit, share int) {
	snap := r.snapshot(current)
	r.settleCombat(current, snap, snap.state.Maul(snap.ids[foe], snap.ids[struck], share, r.dice(current)))
}

// autoAct lets a companion choose as companions always did: a potion when
// badly hurt, healing when an ally is wounded, a blast when there is more
// than one foe, a bolt or a blow at the weakest otherwise.
func (r *Realm) autoAct(current *fight, member *companion) {
	r.combatAct(current, member, func(snap *snapshot, id int) combat.Action {
		return combat.LegacyCompanion.Choose(combat.Observe(snap.state, combat.Heroes), id)
	})
}

// wounded reports whether somebody in a player's party is below half health.
func (r *Realm) wounded(leader *player) bool {
	for _, who := range r.units(leader) {
		if who.health()*2 < who.maxHealth() {
			return true
		}
	}

	return false
}

func (r *Realm) indexOf(foes []*monster, wanted *monster) int {
	for index, foe := range foes {
		if foe == wanted {
			return index
		}
	}

	return 0
}

// drink makes a unit use the potion at a bag position during a fight.
func (r *Realm) drink(current *fight, who unit, index int) {
	r.combatAct(current, who, func(_ *snapshot, _ int) combat.Action {
		return combat.Action{Kind: combat.Drink, Item: index}
	})
}

// fall takes a beaten player, with their companions, out of the fight and
// back to the settlement they visited last.
func (r *Realm) fall(current *fight, fallen *player) {
	r.tellFight(current, fallen.label()+" pada bez sił.")
	r.cure(fallen)
	r.leaveFight(current, fallen)

	home := r.world.Towns[fallen.home]
	lost := fallen.gold * fallLossPercent / 100
	fallen.gold -= lost
	fallen.hp = fallen.maxHP() / 2
	fallen.pos, fallen.prev = home, home
	fallen.shop, fallen.talks = -1, nil

	r.tell(fallen, fmt.Sprintf("Budzisz się w osadzie %s. Po drodze przepadło %d %s.", r.placeAt(home).Name, lost, r.world.Currency))
}

// leaveFight takes a player and their companions out of a fight.
func (r *Realm) leaveFight(current *fight, leaving *player) {
	current.remove(leaving.name)

	for _, who := range r.units(leaving) {
		r.unseat(current, who)
	}
}

// disband ends a fight nobody is left in; the monsters recover.
func (r *Realm) disband(current *fight) {
	current.stopTimer()
	current.events, current.sights = nil, nil
	delete(r.fights, current.pos)

	for _, foe := range r.monsters[r.world.Index(current.pos)] {
		if foe.hp > 0 {
			foe.hp = foe.maxHP
		}
	}
}

// victory ends a won fight: gold is shared, experience given to everyone
// who fought and loot drops to the ground.
func (r *Realm) victory(current *fight) {
	current.stopTimer()
	delete(r.fights, current.pos)

	index := r.world.Index(current.pos)
	beaten := r.monsters[index]
	r.monsters[index] = nil
	current.beaten = beaten

	gold, xp, boss, fallen := 0, 0, false, ""

	for _, foe := range beaten {
		stats := world.StatsFor(foe.tier, foe.boss)
		gold += stats.GoldMin + r.rng.Intn(stats.GoldMax-stats.GoldMin+1)
		boss = boss || foe.boss

		if foe.boss {
			fallen = foe.name
			r.dropArtifact(current, index, foe.name)
		}

		if foe.boss {
			xp += bossXP
		} else {
			xp += xpFor[foe.tier-1]
		}

		if r.rng.Intn(100) < lootPercent {
			r.ground[index] = append(r.ground[index], r.loot(foe))
		}
	}

	// Gold is split; experience is not, so fighting together never costs.
	share := gold / len(current.members)
	r.tellFight(current, fmt.Sprintf("Zwycięstwo! Łup na głowę: %d %s, doświadczenie: %d.", share, r.world.Currency, xp))

	for _, name := range current.members {
		// Companions saw the fight; the keepers of a settlement close by
		// see what is left of the monsters.
		r.witness(r.players[name], EventFightWon, KnownSeen, partyNames(r.players[name])...)
		r.witness(r.players[name], EventCleared, KnownTraces, r.townKeepers(current.pos)...)
		r.players[name].gold += share
		r.cure(r.players[name])
		r.forget(r.players[name])
		r.reward(r.players[name], xp)
		r.rewardParty(r.players[name], xp)
	}

	if lying := r.ground[index]; len(lying) > 0 {
		r.tellFight(current, "Na ziemi leży: "+join(itemNames(lying))+".")
	}

	if line := r.mercyLine(current.pos); line != "" {
		r.tellFight(current, line)
	}

	if boss {
		r.won = true

		for _, name := range r.order {
			r.tell(r.players[name], fmt.Sprintf("%s pokonany. Świat «%s» jest ocalony!", fallen, r.world.Name))
		}

		r.aftermath(fallen)
	}

	// A captive held here goes free with whoever of the fight came for
	// them; it is not part of the round, so the narrator is not told.
	for _, name := range current.members {
		for _, job := range r.quests {
			if job.kind == questRescue && job.taker == name && !job.finished && job.pos == current.pos {
				r.free(r.players[name], job)
			}
		}
	}

	r.narrateRound(current, append([]string(nil), current.members...))
}

// loot picks an item a monster of that strength might carry.
func (r *Realm) loot(foe *monster) world.ItemSpec {
	tier := foe.tier
	if foe.boss {
		tier = world.MaxTier
	}

	var fitting []world.ItemSpec

	for _, item := range r.world.Items {
		if item.Tier <= tier {
			fitting = append(fitting, item)
		}
	}

	if len(fitting) == 0 {
		fitting = r.world.Items
	}

	return fitting[r.rng.Intn(len(fitting))]
}

// armTimer makes sure a turn ends even if its player never decides: the
// unit then simply attacks.
func (r *Realm) armTimer(current *fight) {
	if current.timer != nil {
		return
	}

	round, turn := current.round, current.turn
	current.timer = time.AfterFunc(r.roundTimeout, func() {
		r.mu.Lock()
		defer r.mu.Unlock()

		current.timer = nil

		if r.fights[current.pos] != current || current.round != round || current.turn != turn {
			return
		}

		r.timeUp(current)
		r.notify()
	})
}

// timeUp ends a turn nobody decided on: the unit walks up to the nearest
// monster on the board, strikes if it can, and the fight goes on.
func (r *Realm) timeUp(current *fight) {
	now := current.queue[current.turn]
	if now.unit != nil && now.unit.health() > 0 && len(r.foes(current.pos)) > 0 {
		foe := r.foes(current.pos)[0]

		if r.dnd() {
			foe = r.nearestFoe(current, now.unit)
			r.approach(current, now.unit, foe)
		}

		if r.dnd() && !r.adjacent(current, now.unit, foe) {
			r.tellFight(current, "Czas na decyzję minął: "+now.unit.label()+" podchodzi.")
		} else {
			r.tellFight(current, "Czas na decyzję minął: "+now.unit.label()+" atakuje.")
			r.strike(current, now.unit, foe)
		}
	}

	r.next(current)
}

func (r *Realm) fightOf(member *player) *fight {
	if current := r.fights[member.pos]; current != nil && current.has(member.name) {
		return current
	}

	return nil
}

// tellFight records a line of the fight for the master, numbers and all,
// and shows it to the fighters without the numbers.
func (r *Realm) tellFight(current *fight, text string) {
	r.tellFightShown(current, text, text)
}

// tellFightShown records a rules' line for the master and shows the
// fighters another wording of it (a template), without the numbers of twins.
func (r *Realm) tellFightShown(current *fight, text, shown string) {
	current.events = append(current.events, text)
	current.sights = append(current.sights, r.sightOf(current))
	if r.fightTap != nil {
		r.fightTap(text)
	}

	shown = r.plainNames(current, shown)

	for _, name := range current.members {
		r.tell(r.players[name], shown)
	}
}

// plainNames drops the numbers of twin monsters from a line meant for the
// players ("Szczur Kablowy 2 pada." becomes "Szczur Kablowy pada."): they
// are there for the game master, and the players see who is who on the
// board and by health.
func (r *Realm) plainNames(current *fight, text string) string {
	foes := slices.Concat(r.monsters[r.world.Index(current.pos)], current.beaten)

	for _, foe := range foes {
		if foe.mark > 0 {
			text = twinNumber(foe).ReplaceAllString(text, "$1$2")
		}
	}

	return text
}

// twinNumber finds a twin's number after any form of its name: the master
// declines names ("tnie Morowego Upiora 1"), so it matches the number after
// a word sharing the first letters of the name's last word ("Upi…"), short
// enough to survive Polish alternations such as ó/o.
func twinNumber(foe *monster) *regexp.Regexp {
	words := strings.Fields(foe.name)
	last := []rune(words[len(words)-1])
	prefix := string(last[:min(3, len(last))])

	return regexp.MustCompile(`((?:^|[^\p{L}])` + regexp.QuoteMeta(prefix) + `\p{L}*) ` + strconv.Itoa(foe.mark) + `([^\p{L}\p{N}]|$)`)
}

func (f *fight) has(name string) bool {
	return contains(f.members, name)
}

func (f *fight) remove(name string) {
	for index, member := range f.members {
		if member == name {
			f.members = append(f.members[:index], f.members[index+1:]...)

			break
		}
	}
}

func (f *fight) stopTimer() {
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}
}
