package game

import (
	"testing"
	"time"

	"github.com/sebastianrozmus/neuro-processor/internal/combat"
)

// TestStepsAreKeptOnlyWithRun29: the screens get the structured steps of
// a fight only with the features of run29 on; with them off the view has
// nothing new and the fight is told as before.
func TestStepsAreKeptOnlyWithRun29(t *testing.T) {
	for _, on := range []bool{false, true} {
		realm, hero, _ := beggar(t)
		if !on {
			realm.SetCombat(combat.Features{}, false)
		}

		do(realm, hero.name, "e")
		realm.Attack(hero.name, 0)

		view := realm.View(hero.name)
		if !on {
			if view.Combat != nil || len(realm.steps) != 0 {
				t.Fatal("steps kept with the features off")
			}

			continue
		}

		if view.Combat == nil || len(view.Combat.Steps) == 0 {
			t.Fatal("no steps for the screen")
		}

		struck := false
		for _, step := range view.Combat.Steps {
			if len(step.Step.Lines) != len(step.Step.Events) || len(step.Step.Before) == 0 || len(step.Step.After) == 0 {
				t.Fatalf("step %+v: a line and fighters for every event", step.Step)
			}

			for _, event := range step.Step.Events {
				if event.Kind == combat.EvHit && event.Actor == hero.label() {
					struck = true
				}
			}
		}

		if !struck {
			t.Error("the hero's blow is not among the steps")
		}
	}
}

// TestStanceIsATurn: "obrona" (or the menu) makes the hero take a guard,
// which is their turn and a step the screen acts out.
func TestStanceIsATurn(t *testing.T) {
	for text, stance := range map[string]combat.Stance{"obrona": combat.StanceDefend, "garda": combat.StanceDefend, "postawa natarcie": combat.StanceAttack, "unik": combat.StanceDodge} {
		if command := Parse(text); command.Verb != VerbStance || StanceOf(command.Arg) != stance {
			t.Errorf("%q: %v %v", text, command.Verb, StanceOf(command.Arg))
		}
	}

	realm, hero, _ := beggar(t)
	realm.SetCombat(combat.All(), false)
	do(realm, hero.name, "e")

	before := realm.stepSerial
	do(realm, hero.name, "obrona")

	if !logged(realm, hero.name, "Ala przyjmuje gardę.") {
		t.Fatalf("no guard: %v", realm.View(hero.name).Log)
	}

	// The monsters' turns follow it; the stance is among the new steps.
	guarded := false
	for _, step := range realm.steps {
		guarded = guarded || step.Serial > before && step.Step.Events[0].Kind == combat.EvStance
	}

	if !guarded {
		t.Error("the stance is not a step for the screen")
	}
}

// TestJudgeByPosition: the mercy menu picks the beggar by position, and
// the fate is a step the screen acts out.
func TestJudgeByPosition(t *testing.T) {
	realm, hero, bandit := beggar(t)
	realm.SetRoundTimeout(time.Hour)
	do(realm, hero.name, "e")

	current := realm.fightOf(hero)
	current.carried = map[any]*carried{bandit: {morale: 0.1}}

	for range 10 {
		if realm.fightOf(hero) == nil {
			break
		}

		realm.Attack(hero.name, 0)
		bandit.hp = max(bandit.hp, 30)
	}

	if view := realm.View(hero.name); view.Combat == nil || len(view.Combat.Yielded) != 1 {
		t.Fatal("nobody kneels in the view")
	}

	realm.Judge(hero.name, 0, false)

	last := realm.steps[len(realm.steps)-1].Step
	if last.Events[0].Kind != combat.EvExecute || last.After[1].HP != 0 || len(realm.yielded[eastTile]) != 0 {
		t.Errorf("the finish: %+v", last)
	}
}
