// Package combat is the core of a fight, apart from the realm: the state of
// both sides as values, the actions, their resolution, the policies that
// choose them and what each side may see. It knows nothing of clocks,
// players' logs or language models, so a fight can be played headless,
// thousands of times, for balance and for training (tools/arena).
package combat

import (
	"encoding/binary"
	"hash/fnv"
	"math/rand"

	"github.com/sebastianrozmus/neuro-processor/internal/world"
)

// FightSeed is the seed of one fight's own stream of dice: the world's
// seed, the tile and the number of the fight. The same fight with the same
// decisions then rolls the same, whatever the weather, the pulse of the
// world or anything else drew from the world's dice before it.
func FightSeed(worldSeed int64, pos world.Point, serial int) int64 {
	hash := fnv.New64a()

	var buf [8]byte
	for _, value := range []int64{worldSeed, int64(pos.X), int64(pos.Y), int64(serial)} {
		binary.LittleEndian.PutUint64(buf[:], uint64(value))
		_, _ = hash.Write(buf[:])
	}

	return int64(hash.Sum64() & (1<<63 - 1))
}

// NewRNG is the stream of dice of a fight with the given seed.
func NewRNG(seed int64) *rand.Rand {
	return rand.New(rand.NewSource(seed))
}

// noise is a deterministic number in [0, 1) for the given words: the
// jitter of a policy's choices. It never draws from a fight's dice, so a
// decision does not shift the rolls that follow it.
func noise(words ...any) float64 {
	hash := fnv.New64a()

	for _, word := range words {
		switch word := word.(type) {
		case string:
			_, _ = hash.Write([]byte(word))
		case int:
			var buf [8]byte
			binary.LittleEndian.PutUint64(buf[:], uint64(word))
			_, _ = hash.Write(buf[:])
		case int64:
			var buf [8]byte
			binary.LittleEndian.PutUint64(buf[:], uint64(word))
			_, _ = hash.Write(buf[:])
		}

		_, _ = hash.Write([]byte{'|'})
	}

	return float64(hash.Sum64()>>11) / float64(1<<53)
}
