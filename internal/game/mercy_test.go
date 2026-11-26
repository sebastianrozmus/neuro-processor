package game

import (
	"strings"
	"testing"
	"time"

	"github.com/sebastianrozmus/neuro-processor/internal/combat"
)

// beggar is a fight against a bandit about to break, with morale on.
func beggar(t *testing.T) (*Realm, *player, *monster) {
	t.Helper()

	realm := partyRealm(t)
	realm.SetRoundTimeout(time.Hour)
	realm.SetCombat(combat.Features{Morale: true}, false)
	realm.SetFormat(FormatV28, nil)

	hero := realm.players[enlist(realm, "Ala")]
	hero.hp = 999
	recruit(realm, hero, 0)

	kind := shaped(realm, "Bandyta", "humanoid", 2)
	placeFoes(realm, kind)
	bandit := realm.monsters[realm.world.Index(eastTile)][0]

	return realm, hero, bandit
}

func TestBeatenEnemiesBegAndAreJudged(t *testing.T) {
	for _, spare := range []bool{true, false} {
		realm, hero, bandit := beggar(t)
		do(realm, hero.name, "e")

		current := realm.fightOf(hero)
		if current == nil {
			t.Fatal("no fight")
		}

		// Broken: on its next turn it throws down its weapon.
		current.carried = map[any]*carried{bandit: {morale: 0.1}}
		for range 10 {
			if realm.fightOf(hero) == nil {
				break
			}

			realm.Attack(hero.name, 0)
			bandit.hp = max(bandit.hp, 30)
		}

		if !logged(realm, hero.name, "Bandyta rzuca broń i prosi o litość.") || !logged(realm, hero.name, "O litość prosi: Bandyta. Zdecyduj: oszczędź albo dobij.") {
			t.Fatalf("no plea: %v", realm.View(hero.name).Log)
		}

		if len(realm.monsters[realm.world.Index(eastTile)]) != 0 || len(realm.yielded[eastTile]) != 1 {
			t.Fatalf("the beggar is still fighting or gone: %d yielded", len(realm.yielded[eastTile]))
		}

		command, line, deed := "oszczędź bandytę", "Ala oszczędza: Bandyta.", EventSpared
		if !spare {
			command, line, deed = "dobij go", "Ala dobija: Bandyta.", EventExecuted
		}

		do(realm, hero.name, command)

		if !logged(realm, hero.name, line) || len(realm.yielded[eastTile]) != 0 {
			t.Errorf("spare %v: %v", spare, realm.View(hero.name).Log)
		}

		rel := realm.relationOf(hero, "Bogna Topór")
		if last := rel.deeds[len(rel.deeds)-1]; last.event != deed {
			t.Errorf("spare %v: the companion saw %v", spare, last.event)
		}

		if !spare && realm.slain["Bandyta"] != 1 {
			t.Error("the finished beggar is not among the slain")
		}

		do(realm, hero.name, "oszczędź")
		if lastLog(realm, hero.name) != "Nikt tu nie prosi o litość." {
			t.Errorf("judging nobody: %q", lastLog(realm, hero.name))
		}
	}
}

func TestMercyCommandsParse(t *testing.T) {
	for text, verb := range map[string]Verb{
		"oszczędź bandytę": VerbSpare, "daruj mu życie": VerbSpare, "puść go wolno": VerbSpare, "zlituj się": VerbSpare,
		"dobij go": VerbExecute, "wykończ bandytę": VerbExecute, "zgładź go": VerbExecute,
	} {
		if got := Parse(text).Verb; got != verb {
			t.Errorf("%q: %v, want %v", text, got, verb)
		}
	}
}

func TestRun29SentencesFollowTheirBlow(t *testing.T) {
	scene := "Ala rzuca: Fala. Wilczyca traci 6 zdrowia. Wilczyca jest mokra. Wilk 2 atakuje: Ala traci 3 zdrowia. Wilk 2 traci zamach (zamrożenie)."
	if events := RoundEvents(scene); len(events) != 2 || !strings.HasSuffix(events[0], "jest mokra.") {
		t.Errorf("events: %q", events)
	}
}
