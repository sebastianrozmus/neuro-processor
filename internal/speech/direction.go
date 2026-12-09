package speech

import "context"

// Direction is how one line is to be voiced. Today it is only the emotion
// the game derives from the speaker's mood; a voice-direction tagger (the
// npc-voice-tags project) may later add pauses, interjections and the like
// here, next to Emotion, without the narrators having to write any tag.
type Direction struct {
	Emotion Emotion
}

// Director gives a finished line its voice direction: what was said, by
// whom, and the emotion the game's rules expect (fallback). It reports
// false when it has nothing to say, and the game keeps the fallback. No
// implementation exists yet; the game asks one only when it is given.
type Director interface {
	Direct(ctx context.Context, speaker, line string, fallback Emotion) (Direction, bool)
}
