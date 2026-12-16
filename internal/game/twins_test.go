package game

import (
	"strings"
	"testing"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// Two monsters of one name on a tile are numbered, the numbers stay while
// the fight goes on and go when the tile is calm again.
func TestTwinMonstersAreNumbered(t *testing.T) {
	realm := testRealm(t)
	pos := world.Point{X: 1, Y: 1}
	index := realm.world.Index(pos)

	first, second := rat(1), rat(2)
	other := &monster{id: 3, name: "Błędny Ognik", hp: 10, maxHP: 10}
	realm.monsters[index] = []*monster{first, other, second}

	if got, want := realm.foeName(pos, second), second.name+" 2"; got != want {
		t.Errorf("second twin = %q, want %q", got, want)
	}

	if got, want := realm.foeName(pos, first), first.name+" 1"; got != want {
		t.Errorf("first twin = %q, want %q", got, want)
	}

	if got := realm.foeName(pos, other); got != other.name {
		t.Errorf("a monster without a twin = %q, want %q", got, other.name)
	}

	// The first falls mid-fight: the second keeps its number.
	realm.fights[pos] = &fight{pos: pos}
	first.hp = 0

	if got, want := realm.foeName(pos, second), second.name+" 2"; got != want {
		t.Errorf("survivor mid-fight = %q, want %q", got, want)
	}

	// The fight is over: the survivor is alone and plain again.
	delete(realm.fights, pos)

	if got := realm.foeName(pos, second); got != second.name {
		t.Errorf("survivor after the fight = %q, want %q", got, second.name)
	}

	// Two that wandered in with the same number are told apart again.
	third := rat(4)
	third.mark, second.mark = 1, 1
	realm.monsters[index] = append(realm.monsters[index], third)

	if a, b := realm.foeName(pos, second), realm.foeName(pos, third); a == b {
		t.Errorf("clashing numbers stay: %q and %q", a, b)
	}
}

// The last round of a won fight is told with the fallen still on the
// master's card, under the numbers they fell with.
func TestVictoryLoreListsTheFallen(t *testing.T) {
	realm := testRealm(t)
	pos := world.Point{X: 1, Y: 1}
	first, second := rat(1), rat(2)
	realm.monsters[realm.world.Index(pos)] = []*monster{first, second}
	realm.foeName(pos, first)
	first.hp, second.hp = 0, 0

	current := &fight{pos: pos, beaten: realm.monsters[realm.world.Index(pos)]}
	realm.monsters[realm.world.Index(pos)] = nil
	lore := realm.sceneLore(current, nil, nil)

	for _, want := range []string{"- Szczur Kablowy 1 (", "- Szczur Kablowy 2 (", "pokonany"} {
		if !strings.Contains(lore, want) {
			t.Errorf("lore misses %q:\n%s", want, lore)
		}
	}
}

// The players read the fight without the numbers; the master gets them.
func TestPlayersSeeNoNumbers(t *testing.T) {
	realm := testRealm(t)
	pos := world.Point{X: 1, Y: 1}
	first, second := rat(1), rat(2)
	realm.monsters[realm.world.Index(pos)] = []*monster{first, second}
	realm.foeName(pos, first)

	current := &fight{pos: pos}
	line := "Szczur Kablowy 2 atakuje: Ala traci 3 zdrowia. Szczur Kablowy 1 pada."

	if got, want := realm.plainNames(current, line), "Szczur Kablowy atakuje: Ala traci 3 zdrowia. Szczur Kablowy pada."; got != want {
		t.Errorf("plain = %q, want %q", got, want)
	}

	// The master declines names; the numbers go in any form, damage stays.
	told := "Ala tnie Szczura Kablowego 2 za 2, a Szczur Kablowy 1 gryzie ją za 1."
	if got, want := realm.plainNames(current, told), "Ala tnie Szczura Kablowego za 2, a Szczur Kablowy gryzie ją za 1."; got != want {
		t.Errorf("plain = %q, want %q", got, want)
	}

	realm.tellFight(current, line)
	if len(current.events) != 1 || current.events[0] != line {
		t.Errorf("the master's events lost the numbers: %q", current.events)
	}
}

// "atakuj szczur 2" picks the second rat.
func TestTargetByNumber(t *testing.T) {
	realm := testRealm(t)
	pos := world.Point{X: 1, Y: 1}
	first, second := rat(1), rat(2)
	realm.monsters[realm.world.Index(pos)] = []*monster{first, second}
	realm.foeName(pos, first)

	current := &fight{pos: pos}
	hero := &player{name: "Ala"}

	if got := realm.target(hero, current, first.name+" 2", 0); got != second {
		t.Errorf("target %q = %v, want the second twin", first.name+" 2", got)
	}

	if got := realm.target(hero, current, first.name, 0); got != first {
		t.Errorf("target by name alone = %v, want the first", got)
	}
}

func rat(id int) *monster {
	return &monster{id: id, name: "Szczur Kablowy", hp: 10, maxHP: 10}
}

// A long round is told in parts, each with the state it left: a rat that
// falls in the last part still fights in the first, and a hero who falls is
// "pokonana" in her own gender, not "zdrowie 0/40" (run39 review, 1 and 17).
func TestRoundPartsAreToldWithTheirOwnState(t *testing.T) {
	realm := testRealm(t)
	hero := enlist(realm, "Ala")
	pos := realm.players[hero].pos
	first, second := rat(1), rat(2)
	realm.monsters[realm.world.Index(pos)] = []*monster{first, second}
	realm.foeName(pos, first)

	current := &fight{pos: pos, members: []string{hero}}
	ala := realm.players[hero]

	steps := []struct {
		line        string
		rat, heroHP int
	}{
		{"Szczur Kablowy 2 atakuje: Ala traci 3 zdrowia.", 10, 37},
		{"Ala atakuje: Szczur Kablowy 2 traci 4 zdrowia.", 6, 37},
		{"Szczur Kablowy 1 atakuje: Ala. Pudło.", 6, 37},
		{"Szczur Kablowy 2 atakuje: Ala traci 37 zdrowia.", 6, 0},
		{"Ala pada bez sił.", 6, 0},
		{"Szczur Kablowy 1 atakuje: Szczur Kablowy 2 traci 6 zdrowia. Szczur Kablowy 2 pada.", 0, 0},
	}

	for _, step := range steps {
		second.hp, ala.hp = step.rat, step.heroHP
		realm.tellFight(current, step.line)
	}

	parts := RoundParts(strings.Join(current.events, " "))
	if len(parts) != 2 {
		t.Fatalf("parts = %q", parts)
	}

	sights := partSights(current, parts)
	early, late := realm.sceneLore(current, nil, sights[0]), realm.sceneLore(current, nil, sights[1])

	if !strings.Contains(early, "Szczur Kablowy 2 (galareta), zdrowie 6/") || strings.Contains(early, "pokonan") || !strings.Contains(early, "- Ala, bohaterka, poziom 1, zdrowie 37/") {
		t.Errorf("the first part is told with another state:\n%s", early)
	}

	if !strings.Contains(late, "- Ala, bohaterka, poziom 1, pokonana") || !strings.Contains(late, "Szczur Kablowy 2 (galareta), pokonany") {
		t.Errorf("the fallen heroine is not told as such:\n%s", late)
	}

	// A moment staged outside a fight has no sights: the state as it is now.
	if got := partSights(&fight{events: []string{"Ala oszczędza: Szczur."}}, []string{"Ala oszczędza: Szczur."}); got[0] != nil {
		t.Errorf("sights of an unwatched moment = %v", got)
	}
}
