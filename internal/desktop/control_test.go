package desktop

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deep-muni/voice-assistant/internal/commands"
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
}

func (c *computer) Apps(_ context.Context, fresh bool) ([]App, error) {
	if fresh {
		return slices.Concat(c.apps, c.justInstalled), c.broken
	}
	return c.apps, c.broken
}
func (c *computer) Open(_ context.Context, app App) error {
	c.opened = append(c.opened, app.Name)
	return c.broken
}
func (c *computer) Windows(context.Context) ([]Window, error) {
	if time.Now().Before(c.windowsAfter) {
		return nil, c.broken
	}
	return c.windows, c.broken
}
func (c *computer) BringToFront(_ context.Context, window Window) error {
	c.front = window.ID
	return c.broken
}
func (c *computer) Arrange(_ context.Context, window Window, place string) error {
	c.places = map[int64]string{window.ID: place}
	return c.broken
}
func (c *computer) SwitchDesktop(context.Context, string) error { return c.broken }
func (c *computer) ChangeVolume(context.Context, string) (int, error) {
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
	said, err := NewControl(on, map[string]string{"vs code": "Visual Studio Code"}).Do(context.Background(), command)
	if err != nil {
		t.Fatalf("%+v failed: %v", command, err)
	}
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
	_, err := NewControl(pc, nil).Do(context.Background(), commands.Command{Kind: commands.OpenApp, Target: "visual studio"})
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
	_, err := NewControl(office(), nil).Do(context.Background(), commands.Command{Kind: commands.OpenApp, Target: "my servers"})
	if !errors.Is(err, ErrUnknownName) {
		t.Errorf("got %v", err)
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
		control := NewControl(pc, nil)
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
		control := NewControl(pc, nil)
		if _, err := control.Do(t.Context(), commands.Command{Kind: commands.OpenApp, Target: "notepad"}); err != nil {
			t.Fatal(err)
		}
		started := time.Now()
		_, err := control.Do(t.Context(), commands.Command{Kind: commands.SwitchTo, Target: "notepad"})
		if waited := time.Since(started); !errors.Is(err, ErrUnknownName) || waited > windowWait+windowCheck {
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
	_, err := NewControl(&computer{}, nil).Do(context.Background(), commands.Command{Kind: commands.Arrange, Value: "left"})
	if !errors.Is(err, ErrUnknownName) {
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

func TestAFailureOnTheComputerIsNotReportedAsDone(t *testing.T) {
	pc := office()
	pc.broken = errors.New("blocked")
	kinds := []commands.Kind{commands.OpenApp, commands.SwitchTo, commands.Arrange, commands.SwitchDesktop, commands.ChangeVolume}
	for _, kind := range kinds {
		if _, err := NewControl(pc, nil).Do(context.Background(), commands.Command{Kind: kind, Target: "teams"}); err == nil {
			t.Errorf("%s hid the failure", kind)
		}
	}
}
