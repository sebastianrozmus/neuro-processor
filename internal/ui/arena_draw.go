package ui

import (
	"slices"
	"strings"
	"unicode"

	"github.com/sebastianrozmus/neuro-processor/internal/combat"
	"github.com/sebastianrozmus/neuro-processor/internal/game"
	"github.com/sebastianrozmus/neuro-processor/internal/pix"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// The arena is drawn on the scene's canvas: the heroes' figures on the
// left facing right, the monsters on the right, everybody's health under
// their feet, statuses over their heads. A frame of a beat is computed as
// plain values first (where everybody leans, what flies where), then
// painted: the first part is what the golden frames test.

const (
	arenaFeet     = groundLine - 1
	arenaBar      = 8
	monsterHeight = 13
	bossHeight    = 18
)

var heroZone = [2]int{2, 29}

var foeZone = [2]int{35, sceneWidth - 2}

// post is where a fighter stands: the bottom centre of their sprite and
// the way they face (+1 right, -1 left).
type post struct {
	x, y   int
	sprite pix.Image
	dir    int
}

// pose is how a fighter is drawn in a frame.
type pose struct {
	dx, dy                int
	tint                  uint8
	hidden, kneel, fallen bool
	hp, maxHP             int
	mana, maxMana         int
	statuses              []string
	telegraph             bool
	hero                  bool
}

// markKind is a kind of effect drawn over the fighters.
type markKind int

const (
	markLine markKind = iota
	markShot
	markBolt
	markRing
	markText
	markSpark
	markBottle
	markShield
	markStars
)

// mark is one effect of a frame.
type mark struct {
	kind         markKind
	x, y, x2, y2 int
	colour       uint8
	text         string
	scale        int
}

// spriteOf is how a fighter is drawn: a hero's figure, or a monster's
// sprite fitted to the arena.
func spriteOf(fighter combat.Fighter) pix.Image {
	if fighter.Side == combat.Heroes {
		return figureFor(game.PieceView{Avatar: fighter.Look, Role: fighter.Role})
	}

	sprite, ok := loadSprite(game.MonsterView{Name: baseName(fighter.Name), Shape: fighter.Shape, Boss: fighter.Boss})
	if !ok {
		return figureFor(game.PieceView{})
	}

	limit := monsterHeight
	if fighter.Boss {
		limit = bossHeight
	}

	if factor := (sprite.H + limit - 1) / limit; factor > 1 {
		sprite = sprite.Shrink(factor)
	}

	return sprite
}

// baseName is a name without a twin's number, so that twins pose alike.
func baseName(name string) string {
	trimmed := strings.TrimRightFunc(name, unicode.IsDigit)
	if trimmed != name {
		return strings.TrimSpace(trimmed)
	}

	return name
}

// arenaLayout places everybody on the field: each side spread over its
// half, in order, the second of three a little further back.
func arenaLayout(field []combat.Fighter) map[string]post {
	posts := map[string]post{}

	for _, side := range []combat.Side{combat.Heroes, combat.Foes} {
		var standing []combat.Fighter
		for _, fighter := range field {
			if fighter.Side == side {
				standing = append(standing, fighter)
			}
		}

		zone, dir := heroZone, 1
		if side == combat.Foes {
			zone, dir = foeZone, -1
		}

		if len(standing) == 0 {
			continue
		}

		slot := (zone[1] - zone[0]) / len(standing)

		for index, fighter := range standing {
			x := zone[0] + slot*index + slot/2
			if side == combat.Foes {
				x = zone[1] - slot*index - slot/2
			}

			y := arenaFeet
			if len(standing) >= 3 && index%2 == 1 {
				y -= 3
			}

			posts[fighter.Name] = post{x: x, y: y, sprite: spriteOf(fighter), dir: dir}
		}
	}

	return posts
}

// rest is how a fighter looks standing still, as the field has them.
func rest(fighter combat.Fighter) pose {
	return pose{
		hidden: fighter.Gone, kneel: fighter.Surrendered && fighter.HP > 0, fallen: fighter.HP <= 0,
		hp: fighter.HP, maxHP: fighter.MaxHP, mana: fighter.Mana, maxMana: fighter.MaxMana,
		statuses: fighter.Statuses, telegraph: fighter.Telegraph, hero: fighter.Side == combat.Heroes,
	}
}

// thrust is how far a striker leans in at each frame of a swing, in
// sixths of their reach.
var thrust = []int{0, 1, 3, 5, 6, 5, 3, 2, 1, 0}

// arenaFrame is a frame of the arena: frame f of the beat, or the field
// standing still without one. tick runs on through every frame, for what
// flickers by itself.
func arenaFrame(b *beat, f int, field []combat.Fighter, posts map[string]post, tick int, colours palette) (map[string]pose, []mark) {
	looks := map[string]pose{}

	if b == nil {
		for _, fighter := range field {
			looks[fighter.Name] = rest(fighter)
		}

		return looks, nil
	}

	// The field turns from how the beat found it to how it leaves it at
	// the moment the blow lands; the bars slide over four frames from then.
	impact, hasImpact := impactAt[b.kind]
	if !hasImpact {
		impact = b.anim / 2
	}

	for _, fighter := range b.to {
		state := fighter
		if before := indexByName(b.from, fighter.Name); before >= 0 && f < impact {
			state = b.from[before]
		}

		shown := rest(state)

		if before := indexByName(b.from, fighter.Name); before >= 0 {
			old := b.from[before]
			shown.hp = slide(old.HP, fighter.HP, f-impact, 4)
			shown.mana = slide(old.Mana, fighter.Mana, f-impact, 4)
		}

		// Who falls, flees or is spared stays in sight until the beat
		// has acted it out.
		if f < b.anim {
			switch b.kind {
			case beatFlee, beatRout, beatSpare:
				shown.hidden = false
			case beatFall, beatExecute:
				shown.fallen = state.HP <= 0 && f >= impact+2
			}
		}

		looks[fighter.Name] = shown
	}

	if f >= b.anim {
		return looks, nil
	}

	actor, hasActor := posts[b.actor]
	target, hasTarget := posts[b.target]
	towards := 1

	if hasActor {
		towards = actor.dir
		if hasTarget && target.x != actor.x {
			towards = sign(target.x - actor.x)
		}
	}

	var marks []mark

	set := func(name string, change func(*pose)) {
		if shown, ok := looks[name]; ok {
			change(&shown)
			looks[name] = shown
		}
	}

	number := func(at post, from int, text string, colour uint8, scale int) {
		if f < from {
			return
		}

		top := at.y - at.sprite.H - 6*scale
		marks = append(marks, mark{kind: markText, x: at.x, y: top - (f - from), colour: colour, text: text, scale: scale})
	}

	struck := func(at post, name string, from int, colour uint8, away int) {
		set(name, func(shown *pose) {
			switch f - from {
			case 0:
				shown.tint = colourFlash
			case 1:
				shown.tint = colour
			}

			if step := f - from; step >= 0 && step < 4 {
				shown.dx += away * []int{2, 3, 2, 1}[step]
			}
		})
	}

	reach := 0
	if hasActor && hasTarget {
		reach = min(max(max(target.x-actor.x, actor.x-target.x)-12, 4), 14)
	}

	swing := func() {
		if !hasActor || f >= len(thrust) {
			return
		}

		set(b.actor, func(shown *pose) { shown.dx += towards * reach * thrust[f] / 6 })

		// The weapon sweeps from above to below in front of the striker.
		if f >= 2 && f <= 4 {
			hand := actor.x + towards*(actor.sprite.W/2+reach*thrust[f]/6)
			shoulder := actor.y - actor.sprite.H*2/3
			ends := [][2]int{{3, -4}, {5, -1}, {4, 3}}[f-2]
			colour := colourSteel
			if b.element != "" && b.element != combat.Physical {
				colour = b.colour
			}

			marks = append(marks, mark{kind: markLine, x: hand, y: shoulder, x2: hand + towards*ends[0], y2: shoulder + ends[1], colour: colour})
		}
	}

	amount := "-" + itoa(b.event.Amount)
	scale := 1
	if b.event.Crit {
		scale = 2
	}

	switch b.kind {
	case beatSwing, beatBlock:
		swing()

		if !hasTarget {
			break
		}

		if b.kind == beatBlock {
			if f == 4 || f == 5 {
				x := target.x - towards*(target.sprite.W/2)
				marks = append(marks, mark{kind: markShield, x: x, y: target.y - target.sprite.H/2, colour: colourGuard})
				marks = append(marks, mark{kind: markSpark, x: x, y: target.y - target.sprite.H/2 - 1, colour: colourGold})
			}

			set(b.target, func(shown *pose) {
				if f >= 4 && f < 6 {
					shown.dx += towards
				}
			})
			number(target, 5, amount, colourMiss, 1)

			break
		}

		struck(target, b.target, 4, b.colour, towards)
		number(target, 4, amount, colourBlood, scale)

		if b.event.Crit && f >= 4 && f <= 6 {
			marks = append(marks, mark{kind: markSpark, x: target.x, y: target.y - target.sprite.H/2, colour: colourGold})
		}

		if b.event.Combo != "" && f >= 5 {
			marks = append(marks, mark{kind: markRing, x: target.x, y: target.y - target.sprite.H/2, x2: 2 + (f-5)*2, colour: b.colour})
		}
	case beatMiss, beatDodge:
		swing()

		if hasTarget && f >= 3 && f <= 7 {
			// The target slips aside: back and up, then back in place.
			set(b.target, func(shown *pose) {
				shown.dx += towards * []int{2, 4, 4, 3, 1}[f-3]
				shown.dy -= []int{1, 2, 2, 1, 0}[f-3]

				if b.kind == beatDodge && f == 4 {
					shown.tint = 159
				}
			})

			if f == 4 {
				x := target.x - towards*(target.sprite.W/2+1)
				marks = append(marks, mark{kind: markLine, x: x, y: target.y - target.sprite.H + 2, x2: x - towards, y2: target.y - 2, colour: colourMiss})
			}
		}
	case beatStruck:
		if hasTarget {
			struck(target, b.target, 0, b.colour, -target.dir)
			number(target, 0, amount, colourBlood, 1)
		}
	case beatBolt, beatBoltMiss:
		if hasActor {
			set(b.actor, func(shown *pose) {
				if f < 8 {
					shown.dy = -1
				}
			})

			if f < 4 {
				marks = append(marks, mark{kind: markRing, x: actor.x + towards*(actor.sprite.W/2), y: actor.y - actor.sprite.H*2/3, x2: 1 + f/2, colour: b.colour})
			}
		}

		if !hasActor {
			break
		}

		x0, y0 := actor.x+towards*(actor.sprite.W/2+1), actor.y-actor.sprite.H*2/3
		x1, y1 := x0+towards*30, y0

		if hasTarget {
			x1, y1 = target.x, target.y-target.sprite.H/2
		}

		if b.kind == beatBoltMiss {
			// A miss flies past the target and off the field.
			x1 += towards * 12
			y1 -= 4
		}

		if f >= 3 && f <= 8 {
			progress := f - 3
			x, y := x0+(x1-x0)*progress/5, y0+(y1-y0)*progress/5

			switch shotStyle(b.element) {
			case "bolt":
				if f >= 6 {
					marks = append(marks, mark{kind: markBolt, x: x0, y: y0, x2: x1, y2: y1, colour: b.colour})
				}
			case "rock":
				// A stone flies in an arc.
				y -= []int{0, 3, 5, 5, 3, 0}[progress]
				marks = append(marks, mark{kind: markShot, x: x, y: y, x2: x - towards*2, y2: y, colour: b.colour, scale: 2})
			default:
				marks = append(marks, mark{kind: markShot, x: x, y: y, x2: x - towards*4, y2: y, colour: b.colour, scale: 1})
			}
		}

		if b.kind == beatBolt && hasTarget {
			struck(target, b.target, 8, b.colour, towards)
			number(target, 8, amount, b.colour, scale)

			if f >= 8 {
				marks = append(marks, mark{kind: markRing, x: target.x, y: target.y - target.sprite.H/2, x2: 1 + (f - 8), colour: b.colour})
			}
		}
	case beatBlast:
		if hasActor {
			set(b.actor, func(shown *pose) { shown.dy = -1 })

			if f >= 2 {
				marks = append(marks, mark{kind: markRing, x: actor.x, y: actor.y - actor.sprite.H/2, x2: (f - 1) * 5, colour: b.colour})
			}
		}
	case beatHeal:
		for name, at := range posts {
			if shown := looks[name]; !shown.hero || shown.hidden || shown.fallen {
				continue
			}

			if f >= 1 {
				marks = append(marks, mark{kind: markText, x: at.x - 3 + (f % 3), y: at.y - at.sprite.H/2 - f, colour: colourLife, text: "+", scale: 1})
			}

			number(at, 3, "+"+itoa(b.event.Amount), colourLife, 1)
		}
	case beatDrink:
		if hasActor {
			colour := colourLife
			if b.event.Kind == combat.EvDrinkMana {
				colour = colourMana
			}

			if f < 6 {
				// The bottle rises from the hand to the mouth.
				hand := actor.x + towards*(actor.sprite.W/2-1)
				marks = append(marks, mark{kind: markBottle, x: hand, y: actor.y - actor.sprite.H/3 - f*actor.sprite.H/12, colour: colour})
			}

			set(b.actor, func(shown *pose) {
				if f == 6 || f == 7 {
					shown.tint = colour
				}

				if f >= 3 && f < 6 {
					shown.dy = -1
				}
			})
			number(actor, 5, "+"+itoa(b.event.Amount), colour, 1)
		}
	case beatStatus:
		if hasTarget {
			set(b.target, func(shown *pose) {
				if f%2 == 1 {
					shown.tint = b.colour
				}
			})
		}
	case beatTick:
		if hasTarget {
			set(b.target, func(shown *pose) {
				if f == 1 || f == 2 {
					shown.tint = b.colour
				}
			})
			number(target, 1, amount, b.colour, 1)
		}
	case beatRegen:
		if hasTarget {
			set(b.target, func(shown *pose) {
				if f == 1 || f == 2 {
					shown.tint = colourLife
				}
			})
			number(target, 1, "+"+itoa(b.event.Amount), colourLife, 1)
		}
	case beatTelegraph:
		if hasActor {
			// The wind-up: raised and drawn back, flickering, with a sign.
			set(b.actor, func(shown *pose) {
				shown.dy = -2
				shown.dx -= towards * 2
				shown.telegraph = false

				if f%2 == 0 {
					shown.tint = colourGold
				}
			})

			if f%4 != 3 {
				marks = append(marks, mark{kind: markText, x: actor.x, y: actor.y - actor.sprite.H - 14, colour: colourAlarm, text: "!", scale: 2})
			}
		}
	case beatBroken, beatStunned:
		if hasActor {
			set(b.actor, func(shown *pose) {
				shown.dx += 1 - 2*(f%2)
				if b.kind == beatBroken && f%2 == 0 {
					shown.tint = colourMiss
				}
			})

			if b.kind == beatStunned {
				marks = append(marks, mark{kind: markStars, x: actor.x, y: actor.y - actor.sprite.H - 2, x2: f, colour: colourGold})
			}
		}
	case beatStance:
		if hasActor {
			switch {
			case strings.Contains(b.event.Note, "gard"):
				if f >= 1 {
					marks = append(marks, mark{kind: markShield, x: actor.x + towards*(actor.sprite.W/2+1), y: actor.y - actor.sprite.H/2, colour: colourGuard})
				}
			case strings.Contains(b.event.Note, "natarc"):
				set(b.actor, func(shown *pose) {
					shown.dx += towards
					if f%2 == 1 {
						shown.tint = colourBlood
					}
				})
			default:
				set(b.actor, func(shown *pose) {
					shown.dx -= towards * 2
					if f == 2 {
						shown.tint = 159
					}
				})
			}
		}
	case beatFlee, beatRout:
		// The runner and their side run off the field, away from the foe.
		away := -1
		if b.kind == beatRout || (hasActor && actor.dir < 0) {
			away = 1
		}

		for _, fighter := range b.to {
			before := indexByName(b.from, fighter.Name)
			if !fighter.Gone || before < 0 || b.from[before].Gone {
				continue
			}

			at := posts[fighter.Name]
			distance := sceneWidth/2 + at.sprite.W
			set(fighter.Name, func(shown *pose) {
				if f >= 2 {
					shown.dx += away * distance * (f - 1) / (b.anim - 2)
					shown.dy = -(f % 2)
				}
			})
		}
	case beatFleeFail:
		if hasActor {
			set(b.actor, func(shown *pose) {
				shown.dx -= actor.dir * []int{0, 2, 4, 6, 6, 5, 4, 3, 1, 0}[min(f, 9)]
				if f == 5 {
					shown.dy, shown.tint = 1, colourMiss
				}
			})
		}
	case beatSurrender:
		if hasActor {
			// The weapon falls to the ground, then they kneel.
			if f >= 1 && f <= 6 {
				hand := actor.x + actor.dir*(actor.sprite.W/2)
				y := actor.y - actor.sprite.H/2 + (f-1)*actor.sprite.H/10
				marks = append(marks, mark{kind: markLine, x: hand, y: y, x2: hand + actor.dir*3, y2: y + 1, colour: colourSteel})
			}

			if f > 6 {
				hand := actor.x + actor.dir*(actor.sprite.W/2)
				marks = append(marks, mark{kind: markLine, x: hand, y: actor.y, x2: hand + actor.dir*3, y2: actor.y, colour: colourSteel})
			}

			set(b.actor, func(shown *pose) { shown.kneel = f >= 4 })
		}
	case beatSpare:
		if hasActor && hasTarget {
			set(b.actor, func(shown *pose) { shown.dx += towards * min(f, 3) })
			set(b.target, func(shown *pose) {
				shown.kneel = f < 5

				if f >= 6 {
					shown.dx += target.dir * -1 * (f - 5) * (sceneWidth / 2) / (b.anim - 6)
				}
			})
		}
	case beatExecute:
		swing()

		if hasTarget && f >= 4 && f <= 6 {
			top, side := target.y-target.sprite.H, target.sprite.W/2
			marks = append(marks, mark{kind: markLine, x: target.x - side, y: top, x2: target.x + side, y2: target.y, colour: colourBlood})
			marks = append(marks, mark{kind: markLine, x: target.x - side + 1, y: top, x2: target.x + side + 1, y2: target.y, colour: colourFlash})
		}

		if hasTarget {
			set(b.target, func(shown *pose) {
				shown.kneel = f < 6
				switch f {
				case 4:
					shown.tint = colourFlash
				case 5:
					shown.tint = colourBlood
				}
			})
		}
	case beatFall:
		if hasTarget {
			set(b.target, func(shown *pose) {
				switch {
				case f == 0:
					shown.tint = colourFlash
				case f < 3:
					shown.tint = colourShadow
					shown.dy = f
				}
			})
		}
	case beatStep:
		if hasActor {
			set(b.actor, func(shown *pose) { shown.dx += towards * []int{1, 2, 2, 1, 0}[min(f, 4)] })
		}
	}

	return looks, marks
}

// shotStyle is how a spell of an element flies: lightning strikes, a
// stone arcs, the rest fly as a glowing shot.
func shotStyle(element string) string {
	switch element {
	case "blyskawica":
		return "bolt"
	case "ziemia":
		return "rock"
	}

	return "shot"
}

// slide is a value moving from one number to another over frames.
func slide(from, to, at, frames int) int {
	switch {
	case at <= 0:
		return from
	case at >= frames:
		return to
	}

	return from + (to-from)*at/frames
}

func sign(value int) int {
	switch {
	case value < 0:
		return -1
	case value > 0:
		return 1
	}

	return 0
}

func itoa(value int) string {
	if value < 0 {
		return "-" + itoa(-value)
	}

	if value < 10 {
		return string(rune('0' + value))
	}

	return itoa(value/10) + string(rune('0'+value%10))
}

// statusIcons are 3x3 pictures of the statuses, over the heads.
var statusIcons = map[string][3]string{
	"podpalenie": {".#.", "###", "###"},
	"mokry":      {".#.", "#.#", ".#."},
	"zamrozenie": {"#.#", ".#.", "#.#"},
	"porazenie":  {"##.", ".#.", ".##"},
	"oplatanie":  {"###", "#.#", "###"},
	"jad":        {"#.#", "...", "#.#"},
}

// paintArena draws a frame of the arena onto a canvas.
func paintArena(canvas *pix.Image, field []combat.Fighter, posts map[string]post, looks map[string]pose, marks []mark, colours palette, tick int) {
	order := slices.Clone(field)
	slices.SortStableFunc(order, func(a, b combat.Fighter) int { return posts[a.Name].y - posts[b.Name].y })

	for _, fighter := range order {
		at, placed := posts[fighter.Name]
		shown, ok := looks[fighter.Name]

		if !placed || !ok || shown.hidden {
			continue
		}

		sprite := at.sprite
		x, y := at.x-sprite.W/2+shown.dx, at.y-sprite.H+shown.dy

		switch {
		case shown.fallen:
			sprite = squashed(sprite).Tint(colourShadow)
			y = at.y - sprite.H + 1
		case shown.kneel:
			sprite = kneeling(sprite)
			y = at.y - sprite.H + shown.dy
		}

		if shown.tint != 0 {
			sprite = sprite.Tint(shown.tint)
		}

		canvas.Draw(sprite, x, y)

		if shown.fallen {
			continue
		}

		pixBar(canvas, at.x+shown.dx, at.y+1, shown.hp, shown.maxHP, colourLife, colourHurt)

		if shown.hero && shown.maxMana > 0 {
			pixBar(canvas, at.x+shown.dx, at.y+2, shown.mana, shown.maxMana, colourMana, 236)
		}

		// Statuses over the head, the sign of an announced blow above them.
		top := y - 4
		left := at.x + shown.dx - (len(shown.statuses)*4-1)/2

		for index, status := range shown.statuses {
			icon, known := statusIcons[status]
			if !known {
				icon = [3]string{"###", "###", "###"}
			}

			colour := colours.statusColour(status)
			for row, line := range icon {
				for column, cell := range line {
					// Fire flickers.
					if cell == '#' && !(status == "podpalenie" && row == 0 && tick%2 == 1) {
						canvas.Set(left+index*4+column, top+row, colour)
					}
				}
			}
		}

		if shown.telegraph && tick%4 != 3 {
			sign := pix.Text("!", colourAlarm, 1)
			canvas.Draw(sign, at.x+shown.dx-sign.W/2+1, top-6)
		}
	}

	for _, effect := range marks {
		paintMark(canvas, effect)
	}
}

// paintMark draws one effect.
func paintMark(canvas *pix.Image, effect mark) {
	switch effect.kind {
	case markLine:
		canvas.Line(effect.x, effect.y, effect.x2, effect.y2, effect.colour)
	case markShot:
		canvas.Line(effect.x, effect.y, effect.x2, effect.y2, colourShadowOf(effect.colour))

		for dy := range effect.scale + 1 {
			for dx := range effect.scale + 1 {
				canvas.Set(effect.x+dx, effect.y+dy-effect.scale/2, effect.colour)
			}
		}

		canvas.Set(effect.x, effect.y, colourFlash)
	case markBolt:
		canvas.Bolt(effect.x, effect.y, effect.x2, effect.y2, effect.colour)
	case markRing:
		canvas.Ring(effect.x, effect.y, effect.x2, effect.colour)
	case markText:
		text := pix.Text(effect.text, effect.colour, effect.scale)
		canvas.Draw(text, effect.x-text.W/2, max(0, effect.y))
	case markSpark:
		for _, d := range [][2]int{{0, 0}, {-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-2, -2}, {2, -2}, {-2, 2}, {2, 2}} {
			canvas.Set(effect.x+d[0], effect.y+d[1], effect.colour)
		}
	case markBottle:
		canvas.Set(effect.x, effect.y-1, colourGuard)
		canvas.Set(effect.x, effect.y, effect.colour)
		canvas.Set(effect.x+1, effect.y, effect.colour)
		canvas.Set(effect.x, effect.y+1, effect.colour)
		canvas.Set(effect.x+1, effect.y+1, effect.colour)
	case markShield:
		canvas.Line(effect.x, effect.y-3, effect.x, effect.y+3, effect.colour)
		canvas.Line(effect.x+1, effect.y-2, effect.x+1, effect.y+2, colourGold)
	case markStars:
		for index := range 3 {
			phase := (effect.x2 + index*2) % 6
			canvas.Set(effect.x-3+phase, effect.y-(index%2), effect.colour)
		}
	}
}

// colourShadowOf is the darker trail of a coloured shot.
func colourShadowOf(colour uint8) uint8 {
	if colour >= 16 && colour <= 231 {
		c := int(colour) - 16
		r, g, b := c/36, (c/6)%6, c%6

		return uint8(16 + max(r-2, 0)*36 + max(g-2, 0)*6 + max(b-2, 0))
	}

	return colourShadow
}

// pixBar draws a small bar under a fighter.
func pixBar(canvas *pix.Image, cx, y, value, limit int, full, empty uint8) {
	if limit <= 0 {
		return
	}

	filled := max(0, min(arenaBar, (arenaBar*value+limit-1)/limit))
	left := cx - arenaBar/2

	for x := range arenaBar {
		colour := empty
		if x < filled {
			colour = full
		}

		canvas.Set(left+x, y, colour)
	}
}

// squashed is a fallen figure: every other row, lying low.
func squashed(sprite pix.Image) pix.Image {
	out := pix.New(sprite.W, (sprite.H+1)/2)
	out.Palette, out.CellW, out.CellH = sprite.Palette, sprite.CellW, sprite.CellH

	for y := range out.H {
		copy(out.Pix[y*out.W:(y+1)*out.W], sprite.Pix[2*y*sprite.W:(2*y+1)*sprite.W])
	}

	return out
}

// kneeling is a figure on its knees: the legs folded away.
func kneeling(sprite pix.Image) pix.Image {
	height := sprite.H * 2 / 3
	out := pix.New(sprite.W, height+1)
	out.Palette, out.CellW, out.CellH = sprite.Palette, sprite.CellW, sprite.CellH
	copy(out.Pix, sprite.Pix[:height*sprite.W])
	copy(out.Pix[height*sprite.W:], sprite.Pix[(sprite.H-1)*sprite.W:])

	return out
}

// arenaImage is a whole frame of the arena on a canvas: the place's
// picture when it has one, a bare field otherwise.
func arenaImage(base pix.Image, field []combat.Fighter, b *beat, f, tick int, colours palette) pix.Image {
	canvas := base.Clone()
	if canvas.W == 0 {
		canvas = pix.New(sceneWidth, sceneHeight)
	}

	shown := field
	if b != nil {
		shown = merged(b.from, b.to)
		for _, fighter := range b.from {
			if indexByName(shown, fighter.Name) < 0 {
				shown = append(shown, fighter)
			}
		}
	}

	posts := arenaLayout(shown)
	looks, marks := arenaFrame(b, f, shown, posts, tick, colours)
	paintArena(&canvas, shown, posts, looks, marks, colours, tick)

	return canvas
}

// arenaBase is the picture a fight is acted out on: the place's.
func arenaBase(terrain world.Terrain, variant int, night bool) pix.Image {
	base, ok := loadScene(terrain, variant)
	if !ok {
		return pix.Image{}
	}

	if night {
		base = base.Dim()
	}

	return base
}
