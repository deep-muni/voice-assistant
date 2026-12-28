package consent

import "testing"

func TestAClearAnswerIsUnderstood(t *testing.T) {
	for _, words := range []string{"Yes.", "yes please", "Go ahead, Jarvis!", "do it", "Confirmed."} {
		if !IsYes(words) || IsNo(words) {
			t.Errorf("%q is a yes", words)
		}
	}
	for _, words := range []string{"No.", "no thanks", "Don't do it!", "cancel", "never mind", "Leave it, please."} {
		if !IsNo(words) || IsYes(words) {
			t.Errorf("%q is a no", words)
		}
	}
}

func TestAnythingElseIsNoAnswer(t *testing.T) {
	for _, words := range []string{"", "...", "yeah", "okay", "sure", "yes but not today", "yes and delete the other one too", "I said yes to him", "no idea", "not yet", "what would it do"} {
		if IsYes(words) || IsNo(words) {
			t.Errorf("%q was taken for an answer", words)
		}
	}
}
