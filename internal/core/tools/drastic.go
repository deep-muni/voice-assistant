package tools

import (
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

const (
	Warning = "Careful, this could break something or can't be undone. "
	Refused = "refused: Jarvis never wipes a disk or a whole home or system folder, not even after a yes"
)

var errRefused = errors.New(Refused)

var (
	// drastic is looked for here, because the model that words the question could make a dangerous command sound harmless.
	drastic = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:rm|rmdir|rd|rmtree|rmsync|unlink|unlinksync|shred|del|delete|remove|remove-item|clear-content|format-volume|uninstall|purge|destroy|drop|truncate|wipe|prune|erase|reset|revert|rollback|force|kill|pkill|killall|taskkill|stop|deallocate|restart|reboot|shutdown|poweroff|disable|detach|failover|regenerate|swap|scale|abandon|complete|completed|push|merge|publish|deploy|release|apply|chmod|chown|sudo|doas|dd|overwrite)(?:$|[^a-z])|` +
		`(?:^|\s)-(?:f|rf|fr)(?:\s|$)|\bcrontab\s+-r|\bcompose\b.*\sdown\b|\|\s*(?:\S*/)?(?:ba|z|da)?sh\b|` +
		`\bgit\b.*\s(?:clean|restore|rebase|stash\s+clear|branch\s.*-d|checkout\s(?:.*\s)?(?:--|\.))(?:\s|$)`)
	// hiddenSettings are files such as ~/.zshrc, which decide what other programs do later.
	hiddenSettings = regexp.MustCompile(`(?i)(?:>|\btee\s(?:\s*-a\s)?)\s*(?:\S*/)?\.[a-z]`)
	wiping         = regexp.MustCompile(`(?i)\brm\s+(?:-\S+\s+)+["']?(?:/|~|\$\{?HOME\}?|/(?:home|etc|usr|var|bin|boot|lib|opt|root|mnt|mnt/[a-z]))/?\*?["']?(?:\s|;|&|\||$)|\bmkfs|\bwipefs\b|\bdd\b.*\bof=/dev/|>\s*/dev/(?:sd|nvme|vd)|\bformat(?:\.com)?\s+[a-z]:|--no-preserve-root|:\(\)\s*\{`)

	// reaching are the commands that others notice, or that take something off this computer.
	reaching = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:send|sendmail|mail|mailx|mutt|post|reply|invite|comment|approve|ssh|scp|sftp|ftp|nc|ncat|netcat|socat|telnet)(?:$|[^a-z])|\brsync\b.*\S:`)
	fetching = regexp.MustCompile(`(?i)\b(?:curl|wget|invoke-webrequest|invoke-restmethod|iwr|irm)\b`)
	address  = regexp.MustCompile(`(?i)\b(?:https?|ftp|wss?)://[^\s;|&<>()]+`)
	thisHost = []string{"localhost", "127.0.0.1", "::1"}

	// disguised lines run something that can't be read in the line itself.
	disguised = regexp.MustCompile(`(?i)\beval\b|(?:^|[;&|(]\s*)\$|\$'|\\x[0-9a-f]|\bbase64\s+(?:.*\s)?-(?:d|-decode)\b|-enc(?:odedcommand)?\b|` +
		`\|\s*(?:\S*/)?(?:python|node|perl|ruby|php)|` +
		`\b(?:python[\d.]*|node|perl|ruby|php)\b[^;&|]*(?:\s-[a-z]*[cer]\b|\s--eval\b|<<)`)
	// environment lists variables, which often hold keys.
	environment = regexp.MustCompile(`(?:^|[;&|]\s*)(?:env|export|set)\s*(?:$|[;&|])|\bprintenv\b`)

	quoting = strings.NewReplacer(`'`, "", `"`, "", `\`, "")
	// commitMessage is only text, whatever it is about.
	commitMessage = regexp.MustCompile("(\\bgit\\b[^;&|]*\\scommit\\b[^;&|\"']*\\s-[a-z]*m\\s*)(?:\"[^\"$`\\\\]*\"|'[^']*')")
	nowhere       = regexp.MustCompile(`&?\d?>>?\s*/dev/null`)
)

// Asking words the question, with a warning of Jarvis itself when the command looks drastic.
func Asking(purpose, exactly string) NeedsYes {
	question := "Shall I " + purpose + "?"
	if isDrastic(exactly) {
		question = Warning + question
	}
	return NeedsYes{Question: question, Exactly: exactly}
}

// IsRisky reports whether the words are about something that can't be undone, stops something, or reaches other people.
func IsRisky(words string) bool { return isDrastic(words) || reaching.MatchString(words) }

func isDrastic(words string) bool {
	return drastic.MatchString(words) || hiddenSettings.MatchString(words)
}

// Account is a program that works in the user's name, so what it changes is seen by others.
type Account struct {
	Name string
	// OnlyReads judges what comes after the name.
	OnlyReads func(arguments []string) bool
}

// Rules tell which command lines need a yes.
type Rules struct{ Accounts []Account }

// ToRun gives the question to ask before a shell runs a line, or nil when nothing serious can come of it. What never runs
// is an error.
func (r Rules) ToRun(purpose, line string) (question *NeedsYes, err error) {
	bare := quoting.Replace(line)
	if wiping.MatchString(line) || wiping.MatchString(bare) {
		return nil, errRefused
	}
	if changesNothing(line) || !r.isRisky(line) {
		return nil, nil
	}
	asked := Asking(purpose, line)
	return &asked, nil
}

// isRisky also looks at the line without its quotes, because a shell takes r"m" for rm.
func (r Rules) isRisky(line string) bool {
	line = nowhere.ReplaceAllString(commitMessage.ReplaceAllString(line, "$1"), " ")
	bare := quoting.Replace(line)
	return IsRisky(line) || IsRisky(bare) || disguised.MatchString(line) || leavesComputer(bare) || r.changesAccount(line) ||
		environment.MatchString(line) || slices.ContainsFunc(strings.Fields(bare), secretFiles.MatchString)
}

// leavesComputer is about web addresses too, because an address can carry what was read here to a stranger.
func leavesComputer(line string) bool {
	addresses := address.FindAllString(line, -1)
	isAway := func(found string) bool {
		page, err := url.Parse(found)
		return err != nil || !slices.Contains(thisHost, strings.ToLower(page.Hostname()))
	}
	if len(addresses) == 0 {
		return fetching.MatchString(line)
	}
	return slices.ContainsFunc(addresses, isAway)
}

func (r Rules) changesAccount(line string) bool {
	all, isPlain := split(quietly.ReplaceAllString(line, " $1"))
	return slices.ContainsFunc(r.Accounts, func(account Account) bool {
		if !isPlain {
			return account.isNamedIn(line)
		}
		return slices.ContainsFunc(slices.Concat(all...), func(words []string) bool {
			named := slices.IndexFunc(words, account.isNamedIn)
			return named > 0 || named == 0 && !account.OnlyReads(words[1:])
		})
	})
}

func (a Account) isNamedIn(text string) bool {
	return regexp.MustCompile(`(?i)(?:^|[^\w.-])` + regexp.QuoteMeta(a.Name) + `(?:\.exe)?(?:$|[^\w.-])`).MatchString(text)
}
