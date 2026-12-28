package assistant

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
