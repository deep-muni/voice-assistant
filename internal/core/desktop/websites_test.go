package desktop

import (
	"errors"
	"slices"
	"testing"

	"github.com/deep-muni/voice-assistant/internal/core/commands"
)

var sites = map[string]Website{
	"google":  {Address: "https://www.google.com/", Search: "https://www.google.com/search?q="},
	"youtube": {Address: "https://www.youtube.com/"},
}

func expectBrowsed(t *testing.T, on *computer, want ...string) {
	t.Helper()
	if !slices.Equal(on.browsed, want) || len(on.opened) != 0 {
		t.Errorf("browsed %q and opened %q, want %q", on.browsed, on.opened, want)
	}
}

func TestAWebsiteIsOpenedByNameAndBroughtToTheFront(t *testing.T) {
	pc := office()
	pc.apps = append(pc.apps, App{"6", "Google Chrome"})
	expectSaid(t, do(t, pc, commands.Command{Kind: commands.OpenApp, Target: "google"}), "Opening google.")
	expectBrowsed(t, pc, "https://www.google.com/")
	if pc.front != 11 {
		t.Errorf("window %d is in front", pc.front)
	}
}

func TestAnAppWinsOverAWebsiteWithTheSameName(t *testing.T) {
	pc := office()
	pc.apps = append(pc.apps, App{"6", "YouTube"})
	do(t, pc, commands.Command{Kind: commands.OpenApp, Target: "youtube"})
	if !slices.Equal(pc.opened, []string{"YouTube"}) {
		t.Errorf("opened %q", pc.opened)
	}
}

func TestAWebsiteIsOpenedByItsAddress(t *testing.T) {
	pc := office()
	do(t, pc, commands.Command{Kind: commands.OpenApp, Target: "bbc.com"})
	expectBrowsed(t, pc, "https://bbc.com")
}

func TestTheNameOfAFileIsNoWebsite(t *testing.T) {
	for _, name := range []string{"services.msc", "Notes.txt"} {
		pc := office()
		_, err := NewControl(pc, nil, sites).Do(t.Context(), commands.Command{Kind: commands.OpenApp, Target: name})
		if !errors.Is(err, commands.ErrUnknownName) || len(pc.browsed) > 0 {
			t.Errorf("%s: browsed %q, %v", name, pc.browsed, err)
		}
	}
}

func TestWhatIsSearchedForCannotChangeTheAddress(t *testing.T) {
	pc := office()
	do(t, pc, commands.Command{Kind: commands.SearchWeb, Target: "salt & pepper?x=1", Value: "google"})
	expectBrowsed(t, pc, "https://www.google.com/search?q=salt+%26+pepper%3Fx%3D1")
}

func TestAWebsiteThatCannotBeSearchedIsUnknown(t *testing.T) {
	_, err := NewControl(office(), nil, sites).Do(t.Context(), commands.Command{Kind: commands.SearchWeb, Target: "cats", Value: "youtube"})
	if !errors.Is(err, commands.ErrUnknownName) {
		t.Errorf("got %v", err)
	}
}
