package assistant

import "regexp"

// openings are said in turn, so Jarvis does not sound like a machine that knows one sentence.
var openings = []string{"Right away", "Of course", "Certainly", "Very good", "As you wish", "Consider it done"}

// manner is how Jarvis words what it did without the help of a model.
type manner struct {
	callsYou string
	used     int
}

func (m *manner) obliging(result string) string {
	opening := openings[m.used%len(openings)]
	m.used++
	return Address(opening+".", m.callsYou) + " " + result
}

// aboutTheUser is how a model writes when it thinks aloud instead of talking to the user.
var aboutTheUser = regexp.MustCompile(`(?i)\bthe user(?:['’]s)? (?:\w+ )?(?:message|request|question|sentence|input|said|says|asks?|asked|asking|wants?|wanted|seems?)\b|\bI(?:['’]ll| will| should| need to) ask (?:them|the user)\b`)

// noWords is an answer such as "some_name", which nobody would say.
var noWords = regexp.MustCompile(`^\S*_\S*$`)

func isThinkingAloud(words string) bool {
	return aboutTheUser.MatchString(words) || noWords.MatchString(words)
}
