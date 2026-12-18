package main

import (
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	user := "Mówiący: Kalikst Kadź\nKarta: Kalikst Kadź, Garbarnia. Córka Teodozja.\n\nCo już o sobie mówił:\n- Kalikst urodził się nad zatoką.\n- Kalikst trzyma kozę.\n\n" +
		"Gracz powiedział:\ngdzie sie pan tego wyuczyl?\n\nKwestia mówiącego:\nU wuja w Brzegu. Ciężka szkoła."
	p := parse(user)
	if p.speaker != "Kalikst Kadź" || p.card != "Kalikst Kadź, Garbarnia. Córka Teodozja." || p.said != "gdzie sie pan tego wyuczyl?" || p.line != "U wuja w Brzegu. Ciężka szkoła." ||
		!slices.Equal(p.before, []string{"Kalikst urodził się nad zatoką.", "Kalikst trzyma kozę."}) {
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
