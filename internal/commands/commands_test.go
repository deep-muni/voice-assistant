package commands

import (
	"slices"
	"testing"
)

func expect(t *testing.T, sentence string, want ...Command) {
	t.Helper()
	got, understood := Understand(sentence)
	if !understood || !slices.Equal(got, want) {
		t.Errorf("%q was understood as %+v (%t), want %+v", sentence, got, understood, want)
	}
}

func expectNotUnderstood(t *testing.T, sentence string) {
	t.Helper()
	if got, understood := Understand(sentence); understood {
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

func TestTheVolumeCanBeChanged(t *testing.T) {
	expect(t, "turn the volume up", Command{Kind: ChangeVolume, Value: "up"})
	expect(t, "turn down the sound", Command{Kind: ChangeVolume, Value: "down"})
	expect(t, "unmute", Command{Kind: ChangeVolume, Value: "unmute"})
}

func TestTheDesktopBesideThisOneCanBeReached(t *testing.T) {
	expect(t, "go to the next desktop", Command{Kind: SwitchDesktop, Value: "next"})
	expect(t, "previous workspace", Command{Kind: SwitchDesktop, Value: "previous"})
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
