// Package commands understands everyday requests by their wording alone, without any AI model.
package commands

import (
	"cmp"
	"regexp"
	"strings"
)

type Kind string

const (
	OpenApp         Kind = "open app"
	SwitchTo        Kind = "switch to window"
	SearchWeb       Kind = "search the web"
	OpenPage        Kind = "open page"
	Close           Kind = "close window"
	ChangeWallpaper Kind = "change wallpaper"
	Arrange         Kind = "arrange window"
	SwitchDesktop   Kind = "switch desktop"
	ChangeVolume    Kind = "change volume"
	ControlMedia    Kind = "control media"
	ListWindows     Kind = "list windows"
	TellTime        Kind = "tell time"
	TellDate        Kind = "tell date"
)

// ThisWindow is the target of requests such as "maximise this".
const ThisWindow = ""

// Command is one thing to do. Target names an app, a window or what to search for; Value says how or where, such as
// "left", "up" or the website to search.
type Command struct {
	Kind   Kind
	Target string
	Value  string
	// Agreed is the question the user said yes to, if there was one.
	Agreed string
}

const (
	longestName  = 4
	mostCommands = 5

	// playing is what "the music" can be. Without an article, "play music" is a search for some.
	playing = `(?:the|this|that|my) (?:music|song|track|video|playback|movie|film|podcast|episode)`
	skipped = `(?:song|track|video|episode)`

	level = `(\d{1,3}|half|full|maximum|max|twenty|thirty|forty|fifty|sixty|seventy|eighty|ninety)(?: ?%| percent)?`
)

var (
	politeStart = regexp.MustCompile(`^(?:(?:hey|hi|ok|okay|so|uh|um|well|and|now|please|jarvis|(?:can|could|would|will) you|i want you to|i'd like you to|let's)[\s,]+)+`)
	politeEnd   = regexp.MustCompile(`(?:[\s,]+(?:please|right now|now|for me|jarvis|thanks|thank you|sir))+$`)
	punctuation = regexp.MustCompile(`[.?!]+$`)
	spaces      = regexp.MustCompile(`\s+`)
	article     = regexp.MustCompile(`^(?:the|my|a|an) `)
	appWord     = regexp.MustCompile(` (?:app|application|window|program)$`)
	pointing    = regexp.MustCompile(`^(?:this|it|that|this one|current|the window|window)$`)
	joining     = regexp.MustCompile(`(?:,\s*)?\b(?:and then|and|then)\b\s*|,\s*`)
	anotherAsk  = regexp.MustCompile(`\b(?:and|then) (?:open|close|play|search|put|mute|unmute|switch|go to|maximi[sz]e|minimi[sz]e)\b`)
	severalAsks = regexp.MustCompile(`\b(?:and|then|but|if|when|after|before)\b`)
)

var namedLevels = map[string]string{
	"half": "50", "full": "100", "maximum": "100", "max": "100",
	"twenty": "20", "thirty": "30", "forty": "40", "fifty": "50", "sixty": "60", "seventy": "70", "eighty": "80", "ninety": "90",
}

var namedNumbers = map[string]string{"one": "1", "two": "2", "three": "3", "four": "4", "five": "5", "six": "6", "seven": "7", "eight": "8", "nine": "9"}

type rule struct {
	wording *regexp.Regexp
	// build gives a command without a kind when the words fit but say something else.
	build func(words []string) Command
}

var firstRules = []rule{
	{regexp.MustCompile(`^(?:what(?:'s| is) the time|what time is it|tell me the time)(?: now| right now)?$`), always(Command{Kind: TellTime})},
	{regexp.MustCompile(`^(?:what(?:'s| is) (?:the date|today's date|the date today)|what day is it|what(?:'s| is) today)$`), always(Command{Kind: TellDate})},
	{regexp.MustCompile(`^(?:what(?:'s| is) open|which (?:windows|apps) are open|what (?:windows|apps) are open|list (?:the |my )?(?:open )?windows)$`), always(Command{Kind: ListWindows})},
	{regexp.MustCompile(`^(?:pause|(?:pause|stop) (?:playing )?(?:music|` + playing + `)|pause (?:it|this)|stop playing)$`), always(Command{Kind: ControlMedia, Value: "pause"})},
	{regexp.MustCompile(`^(?:resume|unpause|(?:resume|unpause|continue) (?:playing )?(?:music|` + playing + `)|(?:unpause|resume) (?:it|this)|continue playing|play ` + playing + `(?: again)?)$`), always(Command{Kind: ControlMedia, Value: "play"})},
	{regexp.MustCompile(`^(?:(?:(?:play|skip to|go to) )?(?:the )?next ` + skipped + `|skip (?:the |this )?` + skipped + `)$`), always(Command{Kind: ControlMedia, Value: "next"})},
	{regexp.MustCompile(`^(?:(?:play|go (?:back )?to) )?(?:the )?(?:previous|last) ` + skipped + `(?: again)?$`), always(Command{Kind: ControlMedia, Value: "previous"})},
	{regexp.MustCompile(`^(?:unmute|unmute (?:the )?(?:sound|volume|speakers)|sound on|turn (?:the )?sound (?:back )?on)$`), always(Command{Kind: ChangeVolume, Value: "unmute"})},
	{regexp.MustCompile(`^(?:mute|mute (?:the )?(?:sound|volume|speakers)|sound off|turn (?:the )?sound off)$`), always(Command{Kind: ChangeVolume, Value: "mute"})},
	{regexp.MustCompile(`^(?:(?:set|make|put|turn|change|bring) )?(?:the )?(?:volume|sound) (?:up |down )?(?:(?:to|at) )?(?:the )?` + level + `$`), func(words []string) Command {
		return Command{Kind: ChangeVolume, Value: cmp.Or(namedLevels[words[1]], words[1])}
	}},
	{regexp.MustCompile(`^(?:volume up|louder|turn it up|(?:turn|raise) (?:up )?(?:the )?(?:volume|sound)(?: up)?|increase (?:the )?volume)$`), always(Command{Kind: ChangeVolume, Value: "up"})},
	{regexp.MustCompile(`^(?:volume down|quieter|turn it down|(?:turn|lower) (?:down )?(?:the )?(?:volume|sound)(?: down)?|decrease (?:the )?volume)$`), always(Command{Kind: ChangeVolume, Value: "down"})},
	{regexp.MustCompile(`^(?:(?:go|switch|move) to )?(?:the )?(next|previous|last) (?:desktop|workspace)$`), func(words []string) Command {
		if words[1] == "next" {
			return Command{Kind: SwitchDesktop, Value: "next"}
		}
		return Command{Kind: SwitchDesktop, Value: "previous"}
	}},
	{regexp.MustCompile(`^(?:(?:go|switch|move) to )?(?:the )?(?:desktop|workspace) (?:number )?([1-9]|one|two|three|four|five|six|seven|eight|nine)$`), func(words []string) Command {
		return Command{Kind: SwitchDesktop, Value: cmp.Or(namedNumbers[words[1]], words[1])}
	}},
	{regexp.MustCompile(`^(maximi[sz]e|minimi[sz]e) (.+)$`), func(words []string) Command {
		return Command{Kind: Arrange, Target: words[2], Value: words[1][:len("maximi")] + "se"}
	}},
	{regexp.MustCompile(`^(?:put|move|snap) (.+?) (?:on|to) (?:the )?(left|right)(?: side| half)?$`), func(words []string) Command {
		return Command{Kind: Arrange, Target: words[1], Value: words[2]}
	}},
}

// lastRules take almost any words, so what names a website is looked at before them.
var lastRules = []rule{
	{regexp.MustCompile(`^(?:switch to|go to|focus on|focus|bring up|show me|show) (.+)$`), target(SwitchTo)},
	{regexp.MustCompile(`^(?:change|switch) (?:the |my )?(?:wallpaper|background|desktop background)$`), always(Command{Kind: ChangeWallpaper})},
	{regexp.MustCompile(`^(?:close|quit|exit) (.+)$`), target(Close)},
	{regexp.MustCompile(`^(?:open up|open|launch|start|run) (.+)$`), target(OpenApp)},
}

// Understand returns the commands in a sentence, or false unless it knows every part of it for certain.
func (r *Reader) Understand(sentence string) ([]Command, bool) {
	if command, understood := r.understandOne(sentence, ThisWindow); understood {
		return []Command{command}, true
	}
	parts := joining.Split(tidy(sentence), mostCommands+1)
	if len(parts) < 2 || len(parts) > mostCommands {
		return nil, false
	}
	all, lastNamed := make([]Command, 0, len(parts)), ThisWindow
	for _, part := range parts {
		command, understood := r.understandOne(part, lastNamed)
		if !understood {
			return nil, false
		}
		if needsTarget(command.Kind) {
			lastNamed = command.Target
		}
		all = append(all, command)
	}
	return all, true
}

// understandOne takes what "it" stands for, which is the app or window named just before.
func (r *Reader) understandOne(sentence, it string) (Command, bool) {
	text := tidy(sentence)
	for _, rule := range r.rules {
		words := rule.wording.FindStringSubmatch(text)
		if words == nil {
			continue
		}
		command := rule.build(words)
		if command.Kind == "" {
			continue
		}
		if command.Kind == SearchWeb && anotherAsk.MatchString(command.Target) {
			return Command{}, false
		}
		if needsTarget(command.Kind) {
			name, clear := targetName(command.Target)
			if name == ThisWindow {
				name = it
			}
			if !clear || (name == ThisWindow && command.Kind != Arrange && command.Kind != Close) {
				return Command{}, false
			}
			command.Target = name
		}
		return command, true
	}
	return Command{}, false
}

func tidy(sentence string) string {
	text := strings.ToLower(strings.ReplaceAll(sentence, "’", "'"))
	text = spaces.ReplaceAllString(strings.TrimSpace(text), " ")
	text = punctuation.ReplaceAllString(text, "")
	text = withoutStutter(politeStart.ReplaceAllString(text+" ", ""))
	return politeEnd.ReplaceAllString(strings.TrimSpace(text), "")
}

// withoutStutter turns "what what is" into "what is".
func withoutStutter(text string) string {
	first, rest, _ := strings.Cut(text, " ")
	if strings.HasPrefix(rest, first+" ") {
		return rest
	}
	return text
}

// targetName rejects anything longer or more involved than a name; that needs real understanding.
func targetName(text string) (string, bool) {
	if pointing.MatchString(text) {
		return ThisWindow, true
	}
	name := appWord.ReplaceAllString(article.ReplaceAllString(text, ""), "")
	return name, name != "" && len(strings.Fields(name)) <= longestName && !severalAsks.MatchString(name)
}

func needsTarget(kind Kind) bool {
	return kind == OpenApp || kind == SwitchTo || kind == Arrange || kind == Close
}

func always(command Command) func([]string) Command {
	return func([]string) Command { return command }
}

func target(kind Kind) func([]string) Command {
	return func(words []string) Command { return Command{Kind: kind, Target: words[1]} }
}

// OnlyTells means that the command answers something and changes nothing.
func (kind Kind) OnlyTells() bool {
	return kind == TellTime || kind == TellDate || kind == ListWindows
}
