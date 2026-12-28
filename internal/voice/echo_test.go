package voice

import "testing"

const longAnswer = "Forgive me, sir, I didn't quite catch that. Notepad is in front, with a terminal for the video work, another for the garden plan, and page 63 open in Chrome. Shall I draw the house again?"

func TestAnEchoOfItsOwnWordsIsRecognised(t *testing.T) {
	for _, test := range []struct {
		name, heard string
		share       float64
		isEcho      bool
	}{
		{"heard badly just after it was said", "Another for the guard in plant.", 0.68, true},
		{"heard well", "a terminal for the video work", 0.55, true},
		{"said long before", "Forgive me, sir, I didn't quite catch that.", 0.95, false},
		{"a new request", "Close the terminal and open my mail.", 0.68, false},
		{"an offer taken up before it was made", "Draw the house again.", 0.3, false},
		{"too short to tell", "Chrome.", 0.8, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := cutOffAt(longAnswer, test.share).isEchoedBy(test.heard); got != test.isEcho {
				t.Errorf("%q at %.2f: echo %t, want %t", test.heard, test.share, got, test.isEcho)
			}
		})
	}
}

func TestNothingIsAnEchoWhenJarvisWasNotCutOff(t *testing.T) {
	if (ownWords{}).isEchoedBy("Open the calculator, please.") {
		t.Error("a request was taken for an echo")
	}
}
