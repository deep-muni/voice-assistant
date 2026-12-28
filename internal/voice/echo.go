package voice

import (
	"strings"
	"unicode"
)

const (
	// aroundLetters is how far from the estimated place in the text the words may be that the room still echoes.
	aroundLetters = 30
	// fewestLetters keeps short answers, such as "yes" or "stop", from being taken for an echo.
	fewestLetters = 10
	// mostWrong is the share of letters that may differ, because an echo is heard badly.
	mostWrong = 0.35
)

// ownWords is what Jarvis was saying when it was cut off. The speaker goes on for a moment after that.
type ownWords struct {
	letters []rune
	place   int
}

// cutOffAt takes the share of the text that was said.
func cutOffAt(text string, share float64) ownWords {
	letters := lettersOf(text)
	return ownWords{letters: letters, place: int(min(1, max(0, share)) * float64(len(letters)))}
}

// isEchoedBy reports whether a sentence is only what Jarvis itself was saying at that moment.
func (w ownWords) isEchoedBy(sentence string) bool {
	heard := lettersOf(sentence)
	if len(heard) < fewestLetters {
		return false
	}
	start, end := max(0, w.place-len(heard)-aroundLetters), min(len(w.letters), w.place+aroundLetters)
	return float64(fewestChanges(heard, w.letters[start:end])) <= mostWrong*float64(len(heard))
}

func lettersOf(text string) []rune {
	return []rune(strings.Map(func(letter rune) rune {
		if unicode.IsLetter(letter) || unicode.IsDigit(letter) {
			return unicode.ToLower(letter)
		}
		return -1
	}, text))
}

// fewestChanges is how many letters have to change to find part somewhere in whole.
func fewestChanges(part, whole []rune) int {
	above := make([]int, len(whole)+1)
	for i, letter := range part {
		row := make([]int, len(whole)+1)
		row[0] = i + 1
		for j, other := range whole {
			change := above[j]
			if letter != other {
				change++
			}
			row[j+1] = min(change, above[j+1]+1, row[j]+1)
		}
		above = row
	}
	fewest := len(part)
	for _, changes := range above {
		fewest = min(fewest, changes)
	}
	return fewest
}
