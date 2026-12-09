package main

import (
	"testing"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

func TestParsing(t *testing.T) {
	spec := world.Spec{Companions: []world.CompanionSpec{{Name: "Bogna", Role: world.RoleFighter}}}

	got, err := parseParty("lvl4+fighter2+mage1", spec)
	if err != nil || got.level != 4 || len(got.companions) != 2 || got.companions[0].Name != "Bogna" || got.companions[0].Tier != 2 || got.companions[1].Role != world.RoleMage {
		t.Errorf("party: %+v, %v", got, err)
	}

	for _, broken := range []string{"lvl0", "lvl3+bard1"} {
		if _, err := parseParty(broken, spec); err == nil {
			t.Errorf("accepted party %q", broken)
		}
	}

	for text, want := range map[string]foes{"t1": {tier: 1, count: 1}, "t2x3": {tier: 2, count: 3}, "boss": {boss: true, count: 1}} {
		if got, err := parseFoes(text); err != nil || got != want {
			t.Errorf("foes %q: %+v, %v", text, got, err)
		}
	}

	if _, err := parseFoes("t4x2"); err == nil {
		t.Error("accepted tier 4")
	}
}

// TestWorkersDoNotChangeTheOutcome: every fight is seeded by its number.
func TestWorkersDoNotChangeTheOutcome(t *testing.T) {
	cfg, err := setup("", "lvl2+fighter1", "t1x2", "dnd", "all")
	if err != nil {
		t.Fatal(err)
	}

	cfg.n, cfg.seed, cfg.terrain = 300, 7, "plains"

	cfg.workers = 1
	one := run(cfg, "taktyk", legacy)

	cfg.workers = 5
	five := run(cfg, "taktyk", legacy)

	if one.won != five.won || one.rounds != five.rounds || one.hpLeft != five.hpLeft {
		t.Errorf("1 worker %+v, 5 workers %+v", one, five)
	}
}
