package commands

import (
	"regexp"
	"slices"
	"strings"
)

// Site is a website that can be searched. About tells an AI model when to choose it, such as "for music".
type Site struct{ Name, About string }

// Sites are the websites that can be searched by name. Usual is searched when the user names none, and Media when they want
// something played. Either may be empty.
type Sites struct {
	All   []Site
	Usual string
	Media string
}

func (s Sites) Names() []string {
	names := make([]string, len(s.All))
	for i, site := range s.All {
		names[i] = site.Name
	}
	return names
}

var spokenAddress = regexp.MustCompile(`^[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,}$`)

// fileName ends like a file or a program, such as "services.msc". No website does.
var fileName = regexp.MustCompile(`\.(?:exe|msc|cpl|msi|bat|cmd|lnk|dll|txt|log|docx?|xlsx?|pptx?|pdf|csv|json|ya?ml|toml|ini|html?|js|png|jpe?g)$`)

// IsAddress reports whether a name is the address of a website, such as "bbc.com".
func IsAddress(name string) bool {
	name = strings.ToLower(name)
	return spokenAddress.MatchString(name) && !fileName.MatchString(name)
}

// Reader understands everyday requests, including those that name one of its sites.
type Reader struct{ rules []rule }

func NewReader(sites Sites) *Reader {
	return &Reader{rules: slices.Concat(remindingRules, firstRules, searching(sites), lastRules)}
}

func searching(sites Sites) []rule {
	var rules []rule
	if len(sites.All) > 0 {
		named := `(` + anyOf(sites.Names()...) + `)`
		rules = append(rules,
			rule{regexp.MustCompile(`^(?:open (?:up )?|search |go to )(?:on )?` + named + ` (?:with|for|(?:and|to) (?:search(?: for)?|play|find|look up)) (.+)$`), func(words []string) Command {
				return Command{Kind: SearchWeb, Target: words[2], Value: words[1]}
			}},
			rule{regexp.MustCompile(`^(?:search(?: for)?|look up|find|play|show me) (.+) (?:on|in) ` + named + `$`), func(words []string) Command {
				return Command{Kind: SearchWeb, Target: words[1], Value: words[2]}
			}})
	}
	if sites.Usual != "" {
		rules = append(rules,
			rule{regexp.MustCompile(`^(?:` + anyOf(sites.Usual) + `|look up|search (?:(?:the )?(?:web|internet) |online )?(?:for )?)\s*(.+)$`), search(sites.Usual)},
			rule{regexp.MustCompile(`^(?:what(?:'s| is|) |how(?:'s| is) |tell me |show me )?(?:the )?((?:current )?(?:weather|temperature|forecast|news)\b.*)$`), search(sites.Usual)})
	}
	if sites.Media != "" {
		rules = append(rules, rule{regexp.MustCompile(`^play (.+)$`), search(sites.Media)})
	}
	return rules
}

func anyOf(names ...string) string {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = regexp.QuoteMeta(strings.ToLower(name))
	}
	return strings.Join(quoted, "|")
}

func search(site string) func([]string) Command {
	return func(words []string) Command { return Command{Kind: SearchWeb, Target: words[1], Value: site} }
}
