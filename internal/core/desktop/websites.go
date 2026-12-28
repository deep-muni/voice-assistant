package desktop

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/commands"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

// Website can be opened by its name in the settings. Search is where to look something up; the words go at its end.
type Website struct {
	Address string `toml:"address"`
	Search  string `toml:"search"`
}

var spokenAddress = regexp.MustCompile(`^[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,}$`)

// website finds a site by its name, or by an address such as "bbc.com".
func (c *Control) website(name string) (Website, bool) {
	name = strings.ToLower(name)
	if site, known := c.websites[name]; known {
		return site, true
	}
	return Website{Address: "https://" + name}, spokenAddress.MatchString(name)
}

func (c *Control) searchWeb(ctx context.Context, words, name string) (string, error) {
	site, known := c.website(name)
	if !known || site.Search == "" {
		return "", fmt.Errorf("searching %q: %w", name, commands.ErrUnknownName)
	}
	return "Here is what I found.", c.browse(ctx, name, site.Search+url.QueryEscape(words))
}

// browse shows an address in the browser the user has chosen.
func (c *Control) browse(ctx context.Context, name, address string) error {
	before, err := c.system.Windows(ctx)
	if err != nil {
		return err
	}
	if err := c.system.Browse(ctx, address); err != nil {
		return err
	}
	c.opened = time.Now()
	_, err = c.show(ctx, name, before)
	return err
}

func (c *Control) openPage(ctx context.Context, address string) (string, error) {
	page, err := url.Parse(address)
	if err != nil || page.Scheme != "https" || page.Host == "" {
		return "", fmt.Errorf("%w: the address %q", tools.ErrMadeUp, address)
	}
	return "Here it is.", c.browse(ctx, page.Host, page.String())
}

// openWebsite reports false when the name belongs to an app instead.
func (c *Control) openWebsite(ctx context.Context, name string) (said string, isWebsite bool, err error) {
	site, known := c.website(name)
	if !known {
		return "", false, nil
	}
	apps, err := c.system.Apps(ctx, false)
	if err != nil {
		return "", true, err
	}
	if matches := appsNamed(apps, strings.ToLower(name)); len(matches) == 1 && strings.EqualFold(matches[0].Name, name) {
		return "", false, nil
	}
	return "Opening " + name + ".", true, c.browse(ctx, name, site.Address)
}
