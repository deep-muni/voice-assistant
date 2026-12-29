package assistant

import (
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/deep-muni/voice-assistant/internal/core/commands"
	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

var (
	webAddress = regexp.MustCompile("(?i)https?://[^\\s\"'<>()\\[\\]{}|\\\\^`,]+")
	hostName   = regexp.MustCompile(`(?i)[a-z0-9-]+(?:\.[a-z0-9-]+)+`)
)

// beforeOpening asks before a page is opened once something was read. What was read could have told the model to send it to a
// stranger, inside an address. No question is needed for an address that can't do that.
func (s *steps) beforeOpening(call models.Call, own []string) (question *tools.NeedsYes) {
	address, isPage := pageOf(call)
	if !isPage || !s.hasSeen {
		return nil
	}
	page, err := url.Parse(address)
	if err != nil || page.Host == "" {
		return &tools.NeedsYes{Question: "Shall I open that page?", Exactly: address}
	}
	if !leadsElsewhere(page) && (slices.Contains(own, hostOf(page)) || s.isNamedByUser(hostOf(page))) {
		return nil
	}
	// Choosing between many links could spell something out, so only the first is free.
	if !s.hasFollowed && slices.Contains(s.links, address) {
		s.hasFollowed = true
		return nil
	}
	return &tools.NeedsYes{Question: "Shall I open " + page.Host + "?", Exactly: address}
}

// pageOf is the address that a call would open. An app can be named like one too, such as "bbc.com".
func pageOf(call models.Call) (address string, isPage bool) {
	if call.Tool != openPage && call.Tool != openApp {
		return "", false
	}
	// Read in the same way as when it is carried out, so that no other address can open than the one that is judged.
	arguments, err := spelledOut(call.Arguments)
	if err != nil {
		return string(call.Arguments), true
	}
	if call.Tool == openPage {
		return arguments["address"], true
	}
	return "https://" + strings.ToLower(arguments["name"]), commands.IsAddress(arguments["name"])
}

func hostOf(page *url.URL) string { return withoutWWW(page.Host) }

func withoutWWW(host string) string { return strings.TrimPrefix(strings.ToLower(host), "www.") }

// leadsElsewhere is true for an address with another one inside, because many websites pass their visitors on to it.
func leadsElsewhere(page *url.URL) bool {
	rest := strings.TrimPrefix(page.String(), page.Scheme+"://")
	for range 3 {
		if strings.Contains(rest, "//") {
			return true
		}
		plain, err := url.QueryUnescape(rest)
		if err != nil {
			return true
		}
		rest = plain
	}
	return strings.Contains(rest, "//")
}

func (s *steps) isNamedByUser(host string) bool {
	return slices.ContainsFunc(s.conversation, func(message models.Message) bool {
		return message.From == models.User && slices.ContainsFunc(hostName.FindAllString(message.Text, -1), func(named string) bool { return withoutWWW(named) == host })
	})
}

func linksIn(text string) []string {
	found := webAddress.FindAllString(text, -1)
	for i, link := range found {
		found[i] = strings.TrimRight(link, ".;:!?")
	}
	return found
}

// ownHosts are the websites the user put in the settings.
func ownHosts(world World) []string {
	var hosts []string
	for _, link := range linksIn(strings.Join(append(slices.Clone(world.Addresses), world.Notes), "\n")) {
		if page, err := url.Parse(link); err == nil {
			hosts = append(hosts, hostOf(page))
		}
	}
	return hosts
}
