package game

import (
	"testing"

	"github.com/sebastianrozmus/neuro-processor/internal/slowo"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

func TestMateRoleNameFollowsSwitch(t *testing.T) {
	she := world.CompanionSpec{Name: "Bogna Topór", Gender: "f", Role: world.RoleFighter}
	he := world.CompanionSpec{Name: "Radwan", Gender: "m", Role: world.RoleHealer}

	slowo.Enable(false)

	if got := mateRoleName(she); got != "wojownik" {
		t.Fatalf("wyłączone: %q, chcę „wojownik”", got)
	}

	slowo.Enable(true)
	defer slowo.Enable(false)

	if got := mateRoleName(she); got != "wojowniczka" {
		t.Fatalf("włączone: %q, chcę „wojowniczka”", got)
	}

	if got := mateRoleName(he); got != "uzdrowiciel" {
		t.Fatalf("mężczyzna: %q, chcę „uzdrowiciel”", got)
	}
}
