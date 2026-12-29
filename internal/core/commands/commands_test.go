package commands

import (
	"slices"
	"testing"
)

var sites = Sites{All: []Site{{Name: "google"}, {Name: "youtube"}, {Name: "wikipedia"}}, Usual: "google", Media: "youtube"}

func expect(t *testing.T, sentence string, want ...Command) {
	t.Helper()
	got, understood := NewReader(sites).Understand(sentence)
	if !understood || !slices.Equal(got, want) {
		t.Errorf("%q was understood as %+v (%t), want %+v", sentence, got, understood, want)
	}
}

func expectNotUnderstood(t *testing.T, sentence string) {
	t.Helper()
	if got, understood := NewReader(sites).Understand(sentence); understood {
		t.Errorf("%q was wrongly understood as %+v", sentence, got)
	}
}

func TestSilenceIsNotACommand(t *testing.T) {
	expectNotUnderstood(t, "")
	expectNotUnderstood(t, "Jarvis.")
}

func TestAnAppCanBeOpenedByName(t *testing.T) {
	expect(t, "open notepad", Command{Kind: OpenApp, Target: "notepad"})
	expect(t, "Launch Visual Studio Code.", Command{Kind: OpenApp, Target: "visual studio code"})
}

func TestPolitenessDoesNotChangeTheRequest(t *testing.T) {
	expect(t, "Hey Jarvis, could you please open the Teams app for me?", Command{Kind: OpenApp, Target: "teams"})
	expect(t, "Okay, mute please.", Command{Kind: ChangeVolume, Value: "mute"})
}

func TestAWindowCanBeBroughtForward(t *testing.T) {
	expect(t, "Switch to Chrome", Command{Kind: SwitchTo, Target: "chrome"})
	expect(t, "show me the terminal window", Command{Kind: SwitchTo, Target: "terminal"})
}

func TestAWindowCanBePutOnOneSide(t *testing.T) {
	expect(t, "Put Teams on the right.", Command{Kind: Arrange, Target: "teams", Value: "right"})
	expect(t, "move this to the left side", Command{Kind: Arrange, Target: ThisWindow, Value: "left"})
}

func TestBothSpellingsOfMaximiseWork(t *testing.T) {
	expect(t, "maximise chrome", Command{Kind: Arrange, Target: "chrome", Value: "maximise"})
	expect(t, "maximize it", Command{Kind: Arrange, Target: ThisWindow, Value: "maximise"})
	expect(t, "minimize this", Command{Kind: Arrange, Target: ThisWindow, Value: "minimise"})
}

func TestMusicAndVideosAreControlled(t *testing.T) {
	for change, sentences := range map[string][]string{
		"pause":    {"pause", "Pause the music.", "pause the video", "pause it", "stop the music", "stop playing", "stop playing music"},
		"play":     {"resume", "resume the video", "continue playing", "unpause it", "play the music again", "play the video"},
		"next":     {"next song", "play the next track", "skip this song", "skip to the next video"},
		"previous": {"previous song", "go back to the last song", "play the previous track again"},
	} {
		for _, sentence := range sentences {
			expect(t, sentence, Command{Kind: ControlMedia, Value: change})
		}
	}
	expect(t, "pause the music and mute", Command{Kind: ControlMedia, Value: "pause"}, Command{Kind: ChangeVolume, Value: "mute"})
	expect(t, "play music", Command{Kind: SearchWeb, Target: "music", Value: "youtube"})
	for _, sentence := range []string{"stop", "continue", "next", "skip this", "stop the server", "pause the build", "resume the review"} {
		expectNotUnderstood(t, sentence)
	}
}

func TestTheVolumeCanBeChanged(t *testing.T) {
	expect(t, "turn the volume up", Command{Kind: ChangeVolume, Value: "up"})
	expect(t, "turn down the sound", Command{Kind: ChangeVolume, Value: "down"})
	expect(t, "unmute", Command{Kind: ChangeVolume, Value: "unmute"})
	expect(t, "set the volume to 35 percent", Command{Kind: ChangeVolume, Value: "35"})
	expect(t, "Can you uh make the volume twenty?", Command{Kind: ChangeVolume, Value: "20"})
	expect(t, "volume at half", Command{Kind: ChangeVolume, Value: "50"})
	expect(t, "turn the volume up to the maximum", Command{Kind: ChangeVolume, Value: "100"})
}

func TestTheDesktopBesideThisOneCanBeReached(t *testing.T) {
	expect(t, "go to the next desktop", Command{Kind: SwitchDesktop, Value: "next"})
	expect(t, "previous workspace", Command{Kind: SwitchDesktop, Value: "previous"})
	expect(t, "go to desktop three", Command{Kind: SwitchDesktop, Value: "3"})
	expect(t, "Switch to workspace 2.", Command{Kind: SwitchDesktop, Value: "2"})
}

func TestQuestionsAboutTheTimeAndOpenWindowsNeedNoModel(t *testing.T) {
	expect(t, "What time is it?", Command{Kind: TellTime})
	expect(t, "What’s the date?", Command{Kind: TellDate})
	expect(t, "what's open", Command{Kind: ListWindows})
}

func TestARequestThatNeedsJudgementIsLeftToTheModel(t *testing.T) {
	expectNotUnderstood(t, "open notepad and write a poem")
}

func TestALongDescriptionIsLeftToTheModel(t *testing.T) {
	expect(t, "open one two three four", Command{Kind: OpenApp, Target: "one two three four"})
	expectNotUnderstood(t, "open the file I was working on yesterday")
}

func TestAnUnclearTargetIsLeftToTheModel(t *testing.T) {
	expectNotUnderstood(t, "open it")
	expectNotUnderstood(t, "switch to that")
}

func TestOrdinaryConversationIsLeftToTheModel(t *testing.T) {
	expectNotUnderstood(t, "why is the sky blue")
	expectNotUnderstood(t, "I opened notepad earlier")
}

func TestSeveralCommandsCanBeGivenAtOnce(t *testing.T) {
	expect(t, "Open calculator and put it on the left, please.",
		Command{Kind: OpenApp, Target: "calculator"}, Command{Kind: Arrange, Target: "calculator", Value: "left"})
	expect(t, "Open Teams, put Chrome on the right, and then mute the sound.",
		Command{Kind: OpenApp, Target: "teams"}, Command{Kind: Arrange, Target: "chrome", Value: "right"}, Command{Kind: ChangeVolume, Value: "mute"})
}

func TestThenJoinsCommandsToo(t *testing.T) {
	expect(t, "open teams then mute", Command{Kind: OpenApp, Target: "teams"}, Command{Kind: ChangeVolume, Value: "mute"})
}

func TestNothingIsDoneWhenOnlyPartOfARequestIsClear(t *testing.T) {
	expectNotUnderstood(t, "open notepad and write a poem")
	expectNotUnderstood(t, "mute and then tell me a story")
}

func TestALongChainOfCommandsIsLeftToTheModel(t *testing.T) {
	expectNotUnderstood(t, "mute, unmute, mute, unmute, mute, unmute")
}

func TestTheWebCanBeSearched(t *testing.T) {
	expect(t, "Search for flights to Goa.", Command{Kind: SearchWeb, Target: "flights to goa", Value: "google"})
	expect(t, "google salt and pepper chicken", Command{Kind: SearchWeb, Target: "salt and pepper chicken", Value: "google"})
	expect(t, "search the web for a good laptop", Command{Kind: SearchWeb, Target: "a good laptop", Value: "google"})
	expect(t, "Look up Ada Lovelace on Wikipedia", Command{Kind: SearchWeb, Target: "ada lovelace", Value: "wikipedia"})
}

func TestVideosAreFoundOnYouTube(t *testing.T) {
	want := Command{Kind: SearchWeb, Target: "lofi music", Value: "youtube"}
	expect(t, "play lofi music", want)
	expect(t, "Uh, can you open YouTube with lofi music?", want)
	expect(t, "open YouTube and search for lofi music", want)
	expect(t, "play lofi music on YouTube", want)
}

func TestTheWeatherIsLookedUp(t *testing.T) {
	expect(t, "What what is the temperature in Mumbai right now?", Command{Kind: SearchWeb, Target: "temperature in mumbai", Value: "google"})
	expect(t, "how's the weather", Command{Kind: SearchWeb, Target: "weather", Value: "google"})
}

func TestASearchCanBeOneOfSeveralCommands(t *testing.T) {
	expect(t, "search for pizza and open notepad", Command{Kind: SearchWeb, Target: "pizza", Value: "google"}, Command{Kind: OpenApp, Target: "notepad"})
}

func TestOnlyTheWebsitesOfTheUserAreKnown(t *testing.T) {
	reader := NewReader(Sites{All: []Site{{Name: "Kagi"}, {Name: "dev.to"}}, Usual: "Kagi"})
	for sentence, want := range map[string]Command{
		"search for flights to Goa":         {Kind: SearchWeb, Target: "flights to goa", Value: "Kagi"},
		"kagi flights to Goa":               {Kind: SearchWeb, Target: "flights to goa", Value: "Kagi"},
		"look up generics on dev.to":        {Kind: SearchWeb, Target: "generics", Value: "dev.to"},
		"look up Ada Lovelace on Wikipedia": {Kind: SearchWeb, Target: "ada lovelace on wikipedia", Value: "Kagi"},
		"open youtube":                      {Kind: OpenApp, Target: "youtube"},
	} {
		if got, understood := reader.Understand(sentence); !understood || len(got) != 1 || got[0] != want {
			t.Errorf("%q was understood as %+v (%t), want %+v", sentence, got, understood, want)
		}
	}
	if got, understood := reader.Understand("play some jazz"); understood {
		t.Errorf("without a website for music, it was understood as %+v", got)
	}
}

func TestWithoutAnyWebsiteNothingIsSearched(t *testing.T) {
	for _, sentence := range []string{"search for flights to Goa", "what's the weather", "play some jazz"} {
		if got, understood := NewReader(Sites{}).Understand(sentence); understood {
			t.Errorf("%q was understood as %+v", sentence, got)
		}
	}
}
