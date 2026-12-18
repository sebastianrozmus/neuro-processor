package main

import (
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	user := "Mówiący: Gotfryd Żarno\nKarta: Gotfryd Żarno, Kuźnia. Syn Kuba.\n\nCo już o sobie mówił:\n- Gotfryd pochodzi z gór.\n- Gotfryd ma psa.\n\n" +
		"Gracz powiedział:\na kto pana uczyl?\n\nKwestia mówiącego:\nStary Mikołaj. Bił po łapach."
	p := parse(user)
	if p.speaker != "Gotfryd Żarno" || p.card != "Gotfryd Żarno, Kuźnia. Syn Kuba." || p.said != "a kto pana uczyl?" || p.line != "Stary Mikołaj. Bił po łapach." ||
		!slices.Equal(p.before, []string{"Gotfryd pochodzi z gór.", "Gotfryd ma psa."}) {
		t.Errorf("parse = %+v", p)
	}

	if p := parse("Mówiący: A\nKarta: K\n\nCo już o sobie mówił:\n- nic\n\nGracz powiedział:\nx\n\nKwestia mówiącego:\ny"); len(p.before) != 0 {
		t.Errorf("nothing said before: %q", p.before)
	}
}

func TestMcNemar(t *testing.T) {
	if p := binomTwoSided(7, 0); p < 0.015 || p > 0.016 {
		t.Errorf("p(7, 0) = %f", p)
	}

	if binomTwoSided(0, 0) != 1 || binomTwoSided(5, 5) != 1 {
		t.Error("ties")
	}
}
