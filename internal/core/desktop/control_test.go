package desktop

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/commands"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

// computer is a working stand-in that remembers what happened on it.
type computer struct {
	apps          []App
	justInstalled []App
	windows       []Window
	opened        []string
	front         int64
	places        map[int64]string
	volume        int
	broken        error
	windowsAfter  time.Time
	// startsWith is the window an app shows once it has started, which takes startsIn.
	startsWith Window
	startsIn   time.Duration
	startedAt  time.Time
	keepsFront error
	browsed    []string
	closed     []int64
	changed    string
}

func (c *computer) Apps(_ context.Context, fresh bool) ([]App, error) {
	if fresh {
		return slices.Concat(c.apps, c.justInstalled), c.broken
	}
	return c.apps, c.broken
}
func (c *computer) Open(_ context.Context, app App) error {
	c.opened = append(c.opened, app.Name)
	c.startedAt = time.Now().Add(c.startsIn)
	return c.broken
}
func (c *computer) Browse(_ context.Context, address string) error {
	c.browsed = append(c.browsed, address)
	return c.broken
}
func (c *computer) Windows(context.Context) ([]Window, error) {
	if time.Now().Before(c.windowsAfter) {
		return nil, c.broken
	}
	if c.startsWith.ID != 0 && len(c.opened) > 0 && !time.Now().Before(c.startedAt) {
		return append(slices.Clone(c.windows), c.startsWith), c.broken
	}
	return c.windows, c.broken
}
func (c *computer) BringToFront(_ context.Context, window Window) error {
	if c.keepsFront != nil {
		return c.keepsFront
	}
	c.front = window.ID
	return c.broken
}
func (c *computer) Arrange(_ context.Context, window Window, place string) error {
	c.places = map[int64]string{window.ID: place}
	return c.broken
}
func (c *computer) Close(_ context.Context, window Window) error {
	c.closed = append(c.closed, window.ID)
	return c.broken
}
func (c *computer) ChangeWallpaper(context.Context) error       { return c.broken }
func (c *computer) SwitchDesktop(context.Context, string) error { return c.broken }
func (c *computer) ControlMedia(_ context.Context, change string) error {
	c.changed = change
	return c.broken
}

func (c *computer) ChangeVolume(_ context.Context, change string) (int, error) {
	c.changed = change
	return c.volume, c.broken
}

func office() *computer {
	return &computer{
		apps: []App{{"1", "Notepad"}, {"2", "Notepad++"}, {"3", "Microsoft Teams"}, {"4", "Visual Studio Code"}, {"5", "Visual Studio 2022"}},
		windows: []Window{
			{ID: 10, Title: "Chat | Microsoft Teams", App: "ms-teams", Front: true},
			{ID: 11, Title: "News - Google Chrome", App: "chrome"},
			{ID: 12, Title: "Mail - Google Chrome", App: "chrome"},
		},
	}
}

func do(t *testing.T, on *computer, command commands.Command) string {
	t.Helper()
	var said string
	synctest.Test(t, func(t *testing.T) {
		var err error
		said, err = NewControl(on, map[string]string{"vs code": "Visual Studio Code"}, sites).Do(t.Context(), command)
		if err != nil {
			t.Fatalf("%+v failed: %v", command, err)
		}
	})
	return said
}

func expectSaid(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("Jarvis said %q, want %q", got, want)
	}
}

func TestAnExactNameWinsOverALongerOne(t *testing.T) {
	pc := office()
	expectSaid(t, do(t, pc, commands.Command{Kind: commands.OpenApp, Target: "notepad"}), "Opening Notepad.")
	if !slices.Equal(pc.opened, []string{"Notepad"}) {
		t.Errorf("opened %v", pc.opened)
	}
}

func TestPartOfANameIsEnough(t *testing.T) {
	expectSaid(t, do(t, office(), commands.Command{Kind: commands.OpenApp, Target: "teams"}), "Opening Microsoft Teams.")
}

func TestANicknameOpensTheRightApp(t *testing.T) {
	expectSaid(t, do(t, office(), commands.Command{Kind: commands.OpenApp, Target: "vs code"}), "Opening Visual Studio Code.")
}

func TestJarvisAsksWhenSeveralAppsFitAndOpensNone(t *testing.T) {
	pc := office()
	_, err := NewControl(pc, nil, nil).Do(context.Background(), commands.Command{Kind: commands.OpenApp, Target: "visual studio"})
	if err == nil || err.Error() != "Which one: Visual Studio Code and Visual Studio 2022?" {
		t.Errorf("got %v", err)
	}
	if len(pc.opened) > 0 {
		t.Errorf("opened %v without an answer", pc.opened)
	}
}

func TestAnAppInstalledAMinuteAgoIsFound(t *testing.T) {
	pc := office()
	pc.justInstalled = []App{{"6", "Spotify"}}
	expectSaid(t, do(t, pc, commands.Command{Kind: commands.OpenApp, Target: "spotify"}), "Opening Spotify.")
}

func TestAnUnknownAppIsReportedAsUnknown(t *testing.T) {
	_, err := NewControl(office(), nil, nil).Do(context.Background(), commands.Command{Kind: commands.OpenApp, Target: "my servers"})
	if !errors.Is(err, commands.ErrUnknownName) {
		t.Errorf("got %v", err)
	}
}

func TestAnOpenedAppComesInFrontOfTheOtherWindows(t *testing.T) {
	pc := office()
	pc.startsWith, pc.startsIn = Window{ID: 20, Title: "Untitled - Notepad", App: "Notepad"}, 3*time.Second
	expectSaid(t, do(t, pc, commands.Command{Kind: commands.OpenApp, Target: "notepad"}), "Opening Notepad.")
	expectFront(t, pc, 20)
}

func TestTheNewWindowOfAnAppIsPreferredOverItsOldOne(t *testing.T) {
	pc := office()
	pc.startsWith, pc.startsIn = Window{ID: 20, Title: "Meeting | Microsoft Teams", App: "ms-teams"}, time.Second
	do(t, pc, commands.Command{Kind: commands.OpenApp, Target: "teams"})
	expectFront(t, pc, 20)
}

func TestAnAppThatOnlyRunsOnceShowsTheWindowItHas(t *testing.T) {
	pc := office()
	do(t, pc, commands.Command{Kind: commands.OpenApp, Target: "teams"})
	expectFront(t, pc, 10)
}

func TestANewWindowWithAnotherNameStillComesForward(t *testing.T) {
	pc := office()
	pc.startsWith = Window{ID: 20, Title: "deep@laptop: ~", App: "WindowsTerminal", Kind: Terminal}
	do(t, pc, commands.Command{Kind: commands.OpenApp, Target: "notepad"})
	expectFront(t, pc, 20)
}

func TestJarvisSaysWhenAnOpenedAppStaysBehind(t *testing.T) {
	pc := office()
	pc.startsWith, pc.keepsFront = Window{ID: 20, Title: "Untitled - Notepad"}, errors.New("refused")
	expectSaid(t, do(t, pc, commands.Command{Kind: commands.OpenApp, Target: "notepad"}), "Notepad is open, but it stayed behind the other windows.")
}

func expectFront(t *testing.T, on *computer, want int64) {
	t.Helper()
	if on.front != want {
		t.Errorf("window %d came forward, want %d", on.front, want)
	}
}

func TestTheMostRecentWindowOfAnAppComesForward(t *testing.T) {
	pc := office()
	do(t, pc, commands.Command{Kind: commands.SwitchTo, Target: "chrome"})
	if pc.front != 11 {
		t.Errorf("window %d came forward, want 11", pc.front)
	}
}

func TestAnAppThatIsStillStartingCanAlreadyBeArranged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pc := office()
		pc.windowsAfter = time.Now().Add(2 * time.Second)
		control := NewControl(pc, nil, nil)
		for _, command := range []commands.Command{{Kind: commands.OpenApp, Target: "teams"}, {Kind: commands.Arrange, Target: "teams", Value: "left"}} {
			if _, err := control.Do(t.Context(), command); err != nil {
				t.Fatal(err)
			}
		}
		if pc.places[10] != "left" {
			t.Errorf("placed %v", pc.places)
		}
	})
}

func TestJarvisGivesUpOnAWindowThatNeverAppears(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pc := &computer{apps: []App{{"1", "Notepad"}}}
		control := NewControl(pc, nil, nil)
		if _, err := control.Do(t.Context(), commands.Command{Kind: commands.OpenApp, Target: "notepad"}); err != nil {
			t.Fatal(err)
		}
		started := time.Now()
		_, err := control.Do(t.Context(), commands.Command{Kind: commands.SwitchTo, Target: "notepad"})
		if waited := time.Since(started); !errors.Is(err, commands.ErrUnknownName) || waited > windowWait+windowCheck {
			t.Errorf("got %v after %s", err, waited)
		}
	})
}

func TestThisMeansTheWindowInFront(t *testing.T) {
	pc := office()
	do(t, pc, commands.Command{Kind: commands.Arrange, Target: commands.ThisWindow, Value: "left"})
	if pc.places[10] != "left" {
		t.Errorf("placed %v", pc.places)
	}
}

func TestThereIsNoThisWhenNothingIsInFront(t *testing.T) {
	_, err := NewControl(&computer{}, nil, nil).Do(context.Background(), commands.Command{Kind: commands.Arrange, Value: "left"})
	if !errors.Is(err, commands.ErrUnknownName) {
		t.Errorf("got %v", err)
	}
}

func TestOpenWindowsAreReadOutBriefly(t *testing.T) {
	expectSaid(t, do(t, &computer{}, commands.Command{Kind: commands.ListWindows}), "Nothing is open.")
	one := &computer{windows: []Window{{Title: "Notes"}}}
	expectSaid(t, do(t, one, commands.Command{Kind: commands.ListWindows}), "You have Notes.")
	six := &computer{windows: []Window{{Title: "A"}, {Title: "B"}, {Title: "C"}, {Title: "D"}, {Title: "E"}, {Title: "F"}}}
	expectSaid(t, do(t, six, commands.Command{Kind: commands.ListWindows}), "You have A, B, C, D, E and 1 more.")
}

func TestTheNewVolumeIsSpoken(t *testing.T) {
	expectSaid(t, do(t, &computer{volume: 40}, commands.Command{Kind: commands.ChangeVolume, Value: "up"}), "Volume is at 40 percent.")
	expectSaid(t, do(t, &computer{}, commands.Command{Kind: commands.ChangeVolume, Value: "mute"}), "Muted.")
}

func TestMusicIsPaused(t *testing.T) {
	pc := &computer{}
	expectSaid(t, do(t, pc, commands.Command{Kind: commands.ControlMedia, Value: "pause"}), "Done.")
	if pc.changed != "pause" {
		t.Errorf("the computer was told %q", pc.changed)
	}
}

func TestAFailureOnTheComputerIsNotReportedAsDone(t *testing.T) {
	pc := office()
	pc.broken = errors.New("blocked")
	kinds := []commands.Kind{commands.OpenApp, commands.SwitchTo, commands.Arrange, commands.SwitchDesktop, commands.ChangeVolume, commands.ControlMedia}
	for _, kind := range kinds {
		if _, err := NewControl(pc, nil, nil).Do(context.Background(), commands.Command{Kind: kind, Target: "teams"}); err == nil {
			t.Errorf("%s hid the failure", kind)
		}
	}
}

func TestAnAppIsClosed(t *testing.T) {
	pc := office()
	expectSaid(t, do(t, pc, commands.Command{Kind: commands.Close, Target: "teams"}), "Closed.")
	if !slices.Equal(pc.closed, []int64{10}) {
		t.Errorf("closed %v", pc.closed)
	}
}

func TestATerminalIsClosedOnlyAfterAYesToThatTerminal(t *testing.T) {
	pc := &computer{windows: []Window{{ID: 20, Title: "server", App: "WindowsTerminal", Kind: Terminal, Front: true}}}
	control := NewControl(pc, nil, nil)
	closing := commands.Command{Kind: commands.Close, Target: "server"}
	_, err := control.Do(t.Context(), closing)
	needs, isQuestion := errors.AsType[tools.NeedsYes](err)
	if !isQuestion || len(pc.closed) > 0 {
		t.Fatalf("got %v, closed %v", err, pc.closed)
	}
	closing.Agreed = needs.Agreement()
	pc.windows[0].Title = "server, other work"
	if _, err := control.Do(t.Context(), closing); err == nil || len(pc.closed) > 0 {
		t.Error("a yes to one window closed another")
	}
	pc.windows[0].Title = "server"
	if _, err := control.Do(t.Context(), closing); err != nil || len(pc.closed) != 1 {
		t.Errorf("got %v, closed %v", err, pc.closed)
	}
}

func TestAVariantOfAnAppIsNotAQuestion(t *testing.T) {
	pc := &computer{apps: []App{{"1", "Google Chrome"}, {"2", "Google Chrome (Ubuntu)"}}}
	expectSaid(t, do(t, pc, commands.Command{Kind: commands.OpenApp, Target: "chrome"}), "Opening Google Chrome.")
}

func TestOnlyASecurePageIsOpened(t *testing.T) {
	pc := office()
	expectSaid(t, do(t, pc, commands.Command{Kind: commands.OpenPage, Target: "https://example.com/pullrequest/12"}), "Here it is.")
	for _, address := range []string{"file:///etc/passwd", "http://example.com", "calc.exe", "https://"} {
		if _, err := NewControl(pc, nil, nil).Do(t.Context(), commands.Command{Kind: commands.OpenPage, Target: address}); err == nil {
			t.Errorf("opened %q", address)
		}
	}
	if !slices.Equal(pc.browsed, []string{"https://example.com/pullrequest/12"}) {
		t.Errorf("opened %q", pc.browsed)
	}
}

func TestTheVolumeCannotGoBeyondItsEnds(t *testing.T) {
	for asked, given := range map[string]string{"130": "100", "-5": "0", "35": "35"} {
		pc := &computer{}
		do(t, pc, commands.Command{Kind: commands.ChangeVolume, Value: asked})
		if pc.changed != given {
			t.Errorf("%s became %s", asked, pc.changed)
		}
	}
}

func TestAProgramIsFoundByTheNameOfItsFile(t *testing.T) {
	pc := &computer{apps: []App{{ID: "1", Name: "Terminal"}}, windows: []Window{{ID: 7, Title: "Ubuntu", App: "WindowsTerminal", Kind: Terminal}}}
	control := NewControl(pc, map[string]string{"windows terminal": "Terminal"}, nil)
	for _, command := range []commands.Command{{Kind: commands.OpenApp, Target: "WindowsTerminal"}, {Kind: commands.SwitchTo, Target: "terminal"}} {
		if _, err := control.Do(t.Context(), command); err != nil {
			t.Errorf("%s: %v", command.Target, err)
		}
	}
	if len(pc.opened) != 1 || pc.front != 7 {
		t.Errorf("opened %v, window %d in front", pc.opened, pc.front)
	}
}
