// Package consent knows when someone says yes or no to a question.
package consent

import (
	"regexp"
	"time"
)

// Patience is how long a question waits. No answer means no.
const Patience = 45 * time.Second

var (
	// "Yeah" and "okay" are left out on purpose: people say them to each other, and a half-heard "Jarvis" sounds like "yeah".
	yes = regexp.MustCompile(`(?i)^\W*(?:yes|go ahead|do it|confirm(?:ed)?|approved?)(?:\W+(?:yes|please|go ahead|do it|do that|sir|jarvis))*\W*$`)
	no  = regexp.MustCompile(`(?i)^\W*(?:no|nope|don't|do not|cancel|leave it|never ?mind)(?:\W+(?:no|please|thanks|thank you|don't|do not|do it|do that|leave it|sir|jarvis))*\W*$`)
)

func IsYes(words string) bool { return yes.MatchString(words) }

func IsNo(words string) bool { return no.MatchString(words) }
