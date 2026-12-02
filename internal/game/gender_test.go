package game

import (
	"testing"

	"github.com/sebastianrozmus/neuro-processor/internal/speech"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

func TestCardsTellTheGender(t *testing.T) {
	presets, err := world.Presets()
	if err != nil {
		t.Fatal(err)
	}

	var spec world.Spec
	for _, preset := range presets {
		for _, companion := range preset.Companions {
			if companion.Name == "Pixel" {
				spec = preset
			}
		}
	}

	if spec.Name == "" {
		t.Skip("no preset with Pixel")
	}

	built, err := world.Build(spec)
	if err != nil {
		t.Fatal(err)
	}

	NewRealm(built, 1)

	if !speech.Feminine("Pixel") {
		t.Error("Pixel's card says she is a woman, the game does not")
	}

	if mateFeminine(world.CompanionSpec{Name: "Babcia Kastet", Gender: "m"}) || !mateFeminine(world.CompanionSpec{Name: "Kastet", Description: "Siedemdziesięcioletnia była bokserka."}) {
		t.Error("a companion's gender does not follow the card")
	}
}
