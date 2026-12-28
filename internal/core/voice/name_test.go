package voice

import "testing"

func TestNearMissesOfTheNameStillWakeJarvis(t *testing.T) {
	for _, text := range []string{"Jarvis, hello", "Javis, hello", "JAVIS hello", "K. Jarvis, hello", "Darvis, hello", "Okay Jarvish, hello", "Here Jarvis, hello", "Hay Jarvis hello"} {
		if request, isAddressed := addressed(text, "Jarvis"); !isAddressed || request != "hello" {
			t.Errorf("%q gave %q, %t", text, request, isAddressed)
		}
	}
}

func TestSimilarEverydayWordsDoNotWakeJarvis(t *testing.T) {
	for _, text := range []string{"Travis is here", "Java is slow", "Java's fine", "James left", "Just do it", "Davis called", "", "...", "Yeah, that is fine."} {
		if _, isAddressed := addressed(text, "Jarvis"); isAddressed {
			t.Errorf("%q woke Jarvis", text)
		}
	}
}

func TestTheNameAloneHasNoRequest(t *testing.T) {
	if request, isAddressed := addressed("Hey Jarvis.", "Jarvis"); !isAddressed || request != "" {
		t.Errorf("got %q, %t", request, isAddressed)
	}
}
