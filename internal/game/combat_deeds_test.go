package game

import (
	"strings"
	"testing"
	"time"

	"github.com/sebastianrozmus/neuro-processor/internal/combat"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

func TestDeedsOfAFightReachTheCompanions(t *testing.T) {
	realm := partyRealm(t)
	realm.world.Companions[0].Traits = world.Traits{world.TraitHonor: 0.9}
	realm.SetFormat(FormatV28, nil)
	hero := realm.players[enlist(realm, "Ala")]
	recruit(realm, hero, 0)

	realm.witnessFight(hero, []combat.Event{{Kind: combat.EvSpare, Deed: combat.DeedSpared}})
	rel := realm.relationOf(hero, "Bogna Topór")

	if rel.Respect <= 0 || len(rel.deeds) != 1 || rel.deeds[0].event != EventSpared {
		t.Fatalf("after mercy: %+v", rel)
	}

	trust := rel.Trust
	realm.witnessFight(hero, []combat.Event{{Kind: combat.EvExecute, Deed: combat.DeedExecuted}})

	if rel.Trust >= trust-0.2 {
		t.Errorf("an honourable companion trusts one who finished a beggar: %v -> %v", trust, rel.Trust)
	}

	if line := deedLine(EventExecuted, KnownSeen, realm.temperOf("Bogna Topór"), true); !strings.Contains(line, "Widziałaś") || !strings.Contains(line, "nie ufasz") {
		t.Errorf("deed line: %q", line)
	}

	// Running from a knocked-out companion is running, and abandoning.
	realm.witnessFight(hero, []combat.Event{{Kind: combat.EvFled, Deed: combat.DeedAbandoned}})
	if last := rel.deeds[len(rel.deeds)-1].event; last != EventAbandoned || rel.deeds[len(rel.deeds)-2].event != EventFled {
		t.Errorf("deeds: %+v", rel.deeds)
	}
}

func TestDisloyalCompanionsRefuseDanger(t *testing.T) {
	for _, loyal := range []bool{false, true} {
		realm := partyRealm(t)
		realm.SetRoundTimeout(time.Hour)
		realm.SetCombat(combat.Features{Loyalty: true}, false)
		hero := realm.players[enlist(realm, "Ala")]
		hero.hp = 999
		member := recruit(realm, hero, 0)
		member.hp = 3

		trust := map[bool]float64{false: -1, true: 1}[loyal]
		hero.relations = map[string]*relation{"Bogna Topór": {Relation: Relation{Trust: trust, Respect: trust}}}

		do(realm, hero.name, "e")
		current := realm.fightOf(hero)

		realm.carry(current, member, Parse("atakuj"))

		if refused := logged(realm, hero.name, "Bogna Topór odmawia: za duże ryzyko."); refused == loyal {
			t.Errorf("loyal %v: refused %v", loyal, refused)
		}
	}
}
