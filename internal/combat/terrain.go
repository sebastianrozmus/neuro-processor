package combat

import (
	_ "embed"
	"encoding/json"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// TerrainRule is what a place does to a fight in it.
type TerrainRule struct {
	// Status is put on everybody at the start of every round (a swamp
	// soaks).
	Status string `json:"status,omitempty"`
	// Boosts multiply the damage of elements.
	Boosts map[string]float64 `json:"wzmocnienia,omitempty"`
	// Cramped, above 0, is how many monsters can strike in a round.
	Cramped int    `json:"ciasno,omitempty"`
	Text    string `json:"opis,omitempty"`
}

//go:embed data/terrain.json
var defaultTerrain []byte

// DefaultTerrains are the modifiers of the terrains the game draws.
func DefaultTerrains() map[world.Terrain]TerrainRule {
	terrains, err := ParseTerrains(defaultTerrain)
	if err != nil {
		panic(err)
	}

	return terrains
}

// ParseTerrains reads a table of terrain modifiers.
func ParseTerrains(data []byte) (map[world.Terrain]TerrainRule, error) {
	var terrains map[world.Terrain]TerrainRule

	return terrains, json.Unmarshal(data, &terrains)
}

var builtinTerrains = DefaultTerrains()

// rainRule is what rain does: everybody under it is wet.
var rainRule = TerrainRule{Status: "mokry"}

// terrain is the rule of the fight's place, if the feature is on.
func (s *State) terrain() TerrainRule {
	if !s.Features.Terrain {
		return TerrainRule{}
	}

	terrains := s.Terrains
	if terrains == nil {
		terrains = builtinTerrains
	}

	rule := terrains[s.Terrain]
	if rule.Status == "" && s.Rain {
		rule.Status = rainRule.Status
	}

	return rule
}
