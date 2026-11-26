package combat

import "testing"

func benchState(seed int64, features Features) *State {
	return randomFight(seed, Imagination, features)
}

// BenchmarkFight is one whole fight with the legacy policies: the goal is
// under 100 µs, so a million fights tune in minutes.
func BenchmarkFight(b *testing.B) {
	states := make([]*State, 64)
	for index := range states {
		states[index] = benchState(int64(index), Features{})
	}

	b.ResetTimer()

	for index := range b.N {
		s := states[index%len(states)].Clone()
		Play(&s, NewRNG(int64(index)), Legacy(Greedy), 200, false)
	}
}

// BenchmarkFightTactics is a fight of the utility AI with every feature.
func BenchmarkFightTactics(b *testing.B) {
	states := make([]*State, 64)
	for index := range states {
		states[index] = benchState(int64(index), All())
	}

	b.ResetTimer()

	for index := range b.N {
		s := states[index%len(states)].Clone()
		Play(&s, NewRNG(int64(index)), Tactics(Tactician{}), 200, false)
	}
}
