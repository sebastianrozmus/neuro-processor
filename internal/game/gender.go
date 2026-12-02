package game

import (
	"github.com/sebastianrozmus/neuro-processor/internal/speech"
	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// mateFeminine reports whether a companion is a woman, as their card says.
func mateFeminine(spec world.CompanionSpec) bool {
	return speech.Female(spec.Gender, spec.Name, spec.Description)
}

// castWorld tells speech the gender on every card of the world: companions,
// keepers and the people of an adventure. speech.Feminine and the voices
// then follow the cards, and "Babcia Kastet" is addressed as a woman.
func castWorld(built *world.World) {
	for _, companion := range built.Companions {
		speech.Cast(companion.Name, mateFeminine(companion))
	}

	for _, shop := range built.Shops {
		speech.Cast(shop.Keeper, speech.Female(shop.Gender, shop.Keeper, shop.Persona))
	}

	for _, person := range built.People {
		speech.Cast(person.Name, speech.Female(person.Gender, person.Name, person.Description))
	}
}
