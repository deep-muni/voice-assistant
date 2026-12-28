package voice

import (
	"context"
	"slices"
	"strings"
	"time"
)

const (
	// beforeSentence is how much earlier it may have been played, because the microphone runs behind and speech is
	// noticed a moment after it starts.
	beforeSentence = 2 * time.Second
	longestSpeech  = 28 * time.Second
	justNow        = 2 * time.Second
	// leastSilence has to pass after Jarvis spoke, because its own voice is played too.
	leastSilence = 300 * time.Millisecond
)

// isFromSpeakers reports whether a sentence came out of this computer, such as from a video, and not from the user.
func (c *Conversation) isFromSpeakers(ctx context.Context, sentence string) bool {
	if c.Speakers == nil {
		return false
	}
	last := min(min(longestSpeech, time.Since(c.beganAt))+beforeSentence, time.Since(c.saidAt))
	return last > 0 && isPartOf(sentence, c.Speakers.Words(ctx, last))
}

// isSomethingPlaying is about other apps, so it looks at the time since Jarvis itself was silent.
func (c *Conversation) isSomethingPlaying(ctx context.Context) bool {
	last := min(justNow, time.Since(c.saidAt)-leastSilence)
	return c.Speakers != nil && last > 0 && c.Speakers.Played(ctx, last)
}

// isPartOf reports whether a sentence is a part of what was played. A short one has to be in it word for word.
func isPartOf(sentence, played string) bool {
	heard := lettersOf(sentence)
	if len(heard) == 0 {
		return false
	}
	if len(heard) < fewestLetters {
		words, all := wordsOf(sentence), wordsOf(played)
		for i := range max(0, len(all)-len(words)+1) {
			if slices.Equal(all[i:i+len(words)], words) {
				return true
			}
		}
		return false
	}
	return float64(fewestChanges(heard, lettersOf(played))) <= mostWrong*float64(len(heard))
}

func wordsOf(text string) []string {
	var words []string
	for word := range strings.FieldsSeq(text) {
		if letters := lettersOf(word); len(letters) > 0 {
			words = append(words, string(letters))
		}
	}
	return words
}
