package game

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// Two keepers and a coward, as profiles of traits.
var (
	jester = world.Traits{world.TraitBanter: 0.9, world.TraitHumor: 0.8, world.TraitPride: 0.2, world.TraitIrritable: 0.2, world.TraitFear: 0.1}
	proud  = world.Traits{world.TraitBanter: 0.1, world.TraitHumor: 0.2, world.TraitPride: 0.9, world.TraitIrritable: 0.8, world.TraitFear: 0.1}
	coward = world.Traits{world.TraitBanter: 0.2, world.TraitPride: 0.2, world.TraitIrritable: 0.3, world.TraitFear: 0.9}
)

func TestTheSameInsultByTemper(t *testing.T) {
	fond := Relation{Sympathy: 0.2}

	for _, test := range []struct {
		name     string
		traits   world.Traits
		stance   stance
		mood     Mood
		tag      string
		warmer   bool // sympathy goes up
		cheaper  bool // the price leans down
		feeling  string
		disliked bool
	}{
		{"jester", jester, stanceAmused, MoodAmused, "kpina", true, true, "odpyskuje", false},
		{"proud", proud, stanceOffended, MoodOffended, "gniew", false, false, "uraziła twoją dumę", false},
		{"coward", coward, stanceAfraid, MoodAfraid, "strach", false, true, "Boisz się", false},
	} {
		temper := temperFrom(test.traits)
		taken := react(temper, fond, EventInsult)
		after := moved(fond, taken.delta)

		if taken.stance != test.stance || moodOf(taken.stance, MoodCalm) != test.mood || test.mood.Tag() != test.tag {
			t.Errorf("%s: stance %q, mood %q (%q)", test.name, taken.stance, moodOf(taken.stance, MoodCalm), test.mood.Tag())
		}

		if warmer := after.Sympathy > fond.Sympathy; warmer != test.warmer {
			t.Errorf("%s: sympathy %.2f → %.2f", test.name, fond.Sympathy, after.Sympathy)
		}

		before, lean := priceLean(temper, fond, stanceNone, 0), priceLean(temper, after, taken.stance, 0)
		if cheaper := lean < before; cheaper != test.cheaper {
			t.Errorf("%s: price lean %d → %d", test.name, before, lean)
		}

		rel := &relation{Relation: after}
		if line := feeling(rel, EventInsult, taken.stance, temper, false, false); !strings.Contains(line, test.feeling) {
			t.Errorf("%s: feeling %q", test.name, line)
		}
	}

	// The proud keeper's respect falls; the jester's does not.
	if moved(fond, react(temperFrom(proud), fond, EventInsult).delta).Respect >= 0 || moved(fond, react(temperFrom(jester), fond, EventInsult).delta).Respect < 0 {
		t.Error("respect after an insult does not follow pride")
	}

	// A jester who dislikes the player takes the same gibe less kindly.
	cold := Relation{Sympathy: -0.8}
	if taken := react(temperFrom(jester), cold, EventInsult); taken.stance == stanceAmused {
		t.Errorf("a disliked player amuses: %+v", taken)
	}
}

func TestEventsByTemper(t *testing.T) {
	honest := temperFrom(world.Traits{world.TraitHonor: 0.9, world.TraitFear: 0.2})
	timid := temperFrom(world.Traits{world.TraitHonor: 0.2, world.TraitFear: 0.9})
	greedy := temperFrom(world.Traits{world.TraitGreed: 0.9})
	modest := temperFrom(world.Traits{world.TraitGreed: 0.1})

	for _, test := range []struct {
		name   string
		event  Event
		a, b   temper
		better func(a, b Relation) bool
	}{
		{"fleeing shames the honourable", EventFled, timid, honest, func(a, b Relation) bool { return a.Respect > b.Respect }},
		{"cleared monsters reassure the timid", EventCleared, timid, honest, func(a, b Relation) bool { return a.Trust > b.Trust }},
		{"a generous payment warms the greedy", EventGenerous, greedy, modest, func(a, b Relation) bool { return a.Sympathy > b.Sympathy }},
		{"a threat frightens the timid, angers the honourable", EventThreat, timid, honest, func(a, b Relation) bool { return a.Respect > b.Respect }},
	} {
		a, b := react(test.a, Relation{}, test.event), react(test.b, Relation{}, test.event)
		if !test.better(a.delta, b.delta) {
			t.Errorf("%s: %+v vs %+v", test.name, a, b)
		}
	}

	if react(timid, Relation{}, EventThreat).stance != stanceAfraid || react(honest, Relation{}, EventThreat).stance != stanceOffended {
		t.Error("a threat's mood does not follow fear")
	}
}

func TestPriceUtility(t *testing.T) {
	neutral := temperFrom(nil)

	for _, test := range []struct {
		name   string
		temper temper
		rel    Relation
		mood   stance
		chance float64
		want   int
	}{
		{"neutral", neutral, Relation{}, stanceNone, 0, 0},
		{"greedy", temperFrom(world.Traits{world.TraitGreed: 1}), Relation{}, stanceNone, 0, 5},
		{"liked, respected, trusted", neutral, Relation{1, 1, 1}, stanceNone, 0, -15},
		{"disliked", neutral, Relation{-1, -1, -1}, stanceNone, 0, 22},
		{"hurt pride", temperFrom(proud), Relation{}, stanceOffended, 0, 14},
		{"amused", neutral, Relation{}, stanceAmused, 0, -5},
		{"afraid", temperFrom(coward), Relation{}, stanceAfraid, 0, -9},
		{"noise up", neutral, Relation{}, stanceNone, 1, 2},
		{"noise down", neutral, Relation{}, stanceNone, -1, -2},
		{"capped", temperFrom(world.Traits{world.TraitGreed: 1, world.TraitPride: 1}), Relation{-1, -1, -1}, stanceOffended, 1, 25},
	} {
		if got := priceLean(test.temper, test.rel, test.mood, test.chance); got != test.want {
			t.Errorf("%s: lean %d, want %d", test.name, got, test.want)
		}
	}

	if refuses(neutral, Relation{}, stanceNone) || !refuses(temperFrom(proud), Relation{-1, -0.5, -1}, stanceOffended) || refuses(temperFrom(world.Traits{world.TraitGreed: 1}), Relation{-0.6, 0, -0.6}, stanceNone) {
		t.Error("refusal does not follow the relation, pride and greed")
	}

	// The noise is seeded: the same turn always rolls the same.
	if noise("Ala", "Kowal", 3, 7) != noise("Ala", "Kowal", 3, 7) || noise("Ala", "Kowal", 3, 7) == noise("Ala", "Kowal", 3, 8) {
		t.Error("noise is not seeded by the turn")
	}

	for events := range 50 {
		if chance := noise("Ala", "Kowal", 1, events); chance < -1 || chance > 1 {
			t.Fatalf("noise %f out of range", chance)
		}
	}
}

func TestOnlyWitnessesKnow(t *testing.T) {
	realm := testRealm(t)
	realm.SetFormat(FormatV28, nil)
	hero := realm.players[enlist(realm, "Ala")]

	realm.witness(hero, EventFled, KnownSeen, "Bogna")
	if len(hero.relations) != 1 || hero.relations["Bogna"] == nil || hero.relations["Kowal"] != nil {
		t.Fatalf("relations = %+v", hero.relations)
	}

	// The keepers see what a fight by their settlement left; far away, nobody.
	if near := realm.townKeepers(home); len(near) != 2 || near[0] != "Kowal" {
		t.Errorf("near the settlement: %v", near)
	}

	if far := realm.townKeepers(world.Point{X: 0, Y: 0}); len(far) != 0 {
		t.Errorf("far from settlements: %v", far)
	}

	// In v27 nobody takes anything to heart.
	realm.SetFormat(FormatV27, nil)
	realm.witness(hero, EventQuestDone, KnownSeen, "Kowal")
	if hero.relations["Kowal"] != nil {
		t.Error("a v27 realm keeps relations")
	}
}

func TestPersonalityInTheTalk(t *testing.T) {
	realm := testRealm(t)
	realm.world.Shops[0].Traits = jester
	realm.world.Shops[1].Traits = proud
	realm.SetFormat(FormatV28, nil)

	hero := enlist(realm, "Ala")
	do(realm, hero, "idź do zbrojowni")

	realm.relationOf(realm.players[hero], "Kowal").Sympathy = 0.3
	decision, request, _ := realm.Haggle(hero, "ty stary matole", Intent{Action: ActionChat})
	if decision.Mood != MoodAmused || !strings.Contains(request.Decision.Feeling, "odpyskuje") || strings.Contains(request.Hint, "urażon") {
		t.Errorf("the jester: mood %q, feeling %q, hint %q", decision.Mood, request.Decision.Feeling, request.Hint)
	}

	if rel := realm.players[hero].relations["Kowal"]; rel.Sympathy <= 0.3 {
		t.Errorf("the jester likes the player less: %+v", rel.Relation)
	}

	realm.CloseShop(hero)
	do(realm, hero, "idź do chaty zielarki")

	decision, request, _ = realm.Haggle(hero, "ty stary matole", Intent{Action: ActionChat})
	if decision.Mood != MoodOffended || !strings.Contains(request.Decision.Feeling, "dumę") {
		t.Errorf("the proud: mood %q, feeling %q", decision.Mood, request.Decision.Feeling)
	}

	// Insulted again and again, the proud keeper turns the player away:
	// a purchase is only talk.
	for range 6 {
		realm.Haggle(hero, "ty stary matole", Intent{Action: ActionChat})
	}

	wares := realm.View(hero).Shop.Wares
	decision, request, _ = realm.Haggle(hero, "biorę", Intent{Action: ActionAccept, ItemID: wares[0].ID})
	if decision.Outcome == OutcomeSold || !strings.Contains(request.Decision.Feeling, "Nie chcesz z nim handlować") {
		t.Errorf("the refusal: %+v, feeling %q", decision.Outcome, request.Decision.Feeling)
	}

	// v27 is untouched: no feeling, the stock mood.
	realm.SetFormat(FormatV27, nil)
	if decision, request, _ = realm.Haggle(hero, "ty stary matole", Intent{Action: ActionChat}); decision.Mood != MoodOffended || request.Decision.Feeling != "" {
		t.Errorf("v27: %q, %q", decision.Mood, request.Decision.Feeling)
	}
}

func TestRelationsAreSaved(t *testing.T) {
	realm := testRealm(t)
	realm.SetFormat(FormatV28, nil)
	name := enlist(realm, "Ala")
	hero := realm.players[name]

	realm.witness(hero, EventQuestDone, KnownSeen, "Kowal")
	realm.witness(hero, EventCleared, KnownTraces, "Jagna")
	hero.relations["Jagna"].deeds[0].told = true

	state := realm.State(name)
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}

	var read State
	if err := json.Unmarshal(data, &read); err != nil {
		t.Fatal(err)
	}

	restored, err := Restore(read, 1)
	if err != nil {
		t.Fatal(err)
	}

	got := restored.players[name].relations
	for _, who := range []string{"Kowal", "Jagna"} {
		was, now := hero.relations[who], got[who]
		if now == nil || now.Relation != was.Relation || now.events != was.events || len(now.deeds) != len(was.deeds) || now.deeds[0] != was.deeds[0] {
			t.Errorf("%s: was %+v, now %+v", who, was, now)
		}
	}

	// Out-of-range values in a save are clamped.
	if clamped := restoredRelations([]RelationState{{Name: "X", Relation: Relation{Sympathy: 3, Trust: -9}}}); clamped["X"].Sympathy != 1 || clamped["X"].Trust != -1 {
		t.Errorf("clamped = %+v", clamped["X"])
	}

	// A save from before relations has none.
	if restoredRelations(nil) != nil || relationStates(nil) != nil {
		t.Error("empty relations are saved")
	}
}

func TestReactForToolsMatchesTheRealm(t *testing.T) {
	// The same insult in three tempers, as tools/conv28 asks for it.
	for traits, want := range map[*world.Traits]string{&jester: "odpyskuje", &proud: "uraziła twoją dumę", &coward: "Boisz się"} {
		got := React(*traits, Relation{Sympathy: 0.2}, EventInsult, nil, false, MoodCalm)
		if !strings.Contains(got.Feeling, want) || got.Stance == "" {
			t.Errorf("%v: %+v", *traits, got)
		}
	}

	// A deed the character saw is told once, in their gender, with no event.
	got := React(coward, Relation{}, "", []KnownDeed{{Event: EventCleared, How: KnownTraces}}, true, MoodCalm)
	if got.Feeling != "Widziałaś ślady: gracz przegonił potwory spod osady — jesteś mu wdzięczna, ale trochę się go boisz." || got.Mood != MoodCalm {
		t.Errorf("a deed: %+v", got)
	}

	// The honourable despise a runner; it is in the relation, so dearer.
	honest := world.Traits{world.TraitHonor: 0.9}
	fled := React(honest, Relation{}, "", []KnownDeed{{Event: EventFled, How: KnownSeen}}, false, MoodCalm)
	if !strings.Contains(fled.Feeling, "masz go za tchórza") || fled.Lean <= React(honest, Relation{}, "", nil, false, MoodCalm).Lean {
		t.Errorf("a runner: %+v", fled)
	}
}
