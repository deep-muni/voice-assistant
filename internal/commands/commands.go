// Package commands understands everyday requests by their wording alone, without any AI model.
package commands

import (
	"regexp"
	"strings"
)

type Kind string

const (
	OpenApp       Kind = "open app"
	SwitchTo      Kind = "switch to window"
	Arrange       Kind = "arrange window"
	SwitchDesktop Kind = "switch desktop"
	ChangeVolume  Kind = "change volume"
	ListWindows   Kind = "list windows"
	TellTime      Kind = "tell time"
	TellDate      Kind = "tell date"
)

// ThisWindow is the target of requests such as "maximise this".
const ThisWindow = ""

// Command is one thing to do. Target names an app or window; Value says how, such as "left" or "up".
type Command struct {
	Kind   Kind
	Target string
	Value  string
}

const (
	longestName  = 4
	mostCommands = 5
)

var (
	politeStart = regexp.MustCompile(`^(?:(?:hey|hi|ok|okay|so|and|now|please|jarvis|(?:can|could|would|will) you|i want you to|i'd like you to|let's)[\s,]+)+`)
	politeEnd   = regexp.MustCompile(`(?:[\s,]+(?:please|now|for me|jarvis|thanks|thank you|sir))+$`)
	punctuation = regexp.MustCompile(`[.?!]+$`)
	spaces      = regexp.MustCompile(`\s+`)
	article     = regexp.MustCompile(`^(?:the|my|a|an) `)
	appWord     = regexp.MustCompile(` (?:app|application|window|program)$`)
	pointing    = regexp.MustCompile(`^(?:this|it|that|this one|current|the window|window)$`)
	joining     = regexp.MustCompile(`(?:,\s*)?\b(?:and then|and|then)\b\s*|,\s*`)
	severalAsks = regexp.MustCompile(`\b(?:and|then|but|if|when|after|before)\b`)
)

type rule struct {
	wording *regexp.Regexp
	build   func(words []string) Command
}

var rules = []rule{
	{regexp.MustCompile(`^(?:what(?:'s| is) the time|what time is it|tell me the time)$`), always(Command{Kind: TellTime})},
	{regexp.MustCompile(`^(?:what(?:'s| is) (?:the date|today's date|the date today)|what day is it|what(?:'s| is) today)$`), always(Command{Kind: TellDate})},
	{regexp.MustCompile(`^(?:what(?:'s| is) open|which (?:windows|apps) are open|what (?:windows|apps) are open|list (?:the |my )?(?:open )?windows)$`), always(Command{Kind: ListWindows})},
	{regexp.MustCompile(`^(?:unmute|unmute (?:the )?(?:sound|volume|speakers)|sound on|turn (?:the )?sound (?:back )?on)$`), always(Command{Kind: ChangeVolume, Value: "unmute"})},
	{regexp.MustCompile(`^(?:mute|mute (?:the )?(?:sound|volume|speakers)|sound off|turn (?:the )?sound off)$`), always(Command{Kind: ChangeVolume, Value: "mute"})},
	{regexp.MustCompile(`^(?:volume up|louder|turn it up|(?:turn|raise) (?:up )?(?:the )?(?:volume|sound)(?: up)?|increase (?:the )?volume)$`), always(Command{Kind: ChangeVolume, Value: "up"})},
	{regexp.MustCompile(`^(?:volume down|quieter|turn it down|(?:turn|lower) (?:down )?(?:the )?(?:volume|sound)(?: down)?|decrease (?:the )?volume)$`), always(Command{Kind: ChangeVolume, Value: "down"})},
	{regexp.MustCompile(`^(?:(?:go|switch|move) to )?(?:the )?(next|previous|last) (?:desktop|workspace)$`), func(words []string) Command {
		if words[1] == "next" {
			return Command{Kind: SwitchDesktop, Value: "next"}
		}
		return Command{Kind: SwitchDesktop, Value: "previous"}
	}},
	{regexp.MustCompile(`^(maximi[sz]e|minimi[sz]e) (.+)$`), func(words []string) Command {
		return Command{Kind: Arrange, Target: words[2], Value: words[1][:len("maximi")] + "se"}
	}},
	{regexp.MustCompile(`^(?:put|move|snap) (.+?) (?:on|to) (?:the )?(left|right)(?: side| half)?$`), func(words []string) Command {
		return Command{Kind: Arrange, Target: words[1], Value: words[2]}
	}},
	{regexp.MustCompile(`^(?:switch to|go to|focus on|focus|bring up|show me|show) (.+)$`), target(SwitchTo)},
	{regexp.MustCompile(`^(?:open up|open|launch|start|run) (.+)$`), target(OpenApp)},
}

// Understand returns the commands in a sentence, or false unless it knows every part of it for certain.
func Understand(sentence string) ([]Command, bool) {
	if command, understood := understandOne(sentence, ThisWindow); understood {
		return []Command{command}, true
	}
	parts := joining.Split(tidy(sentence), mostCommands+1)
	if len(parts) < 2 || len(parts) > mostCommands {
		return nil, false
	}
	all, lastNamed := make([]Command, 0, len(parts)), ThisWindow
	for _, part := range parts {
		command, understood := understandOne(part, lastNamed)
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
func understandOne(sentence, it string) (Command, bool) {
	text := tidy(sentence)
	for _, rule := range rules {
		words := rule.wording.FindStringSubmatch(text)
		if words == nil {
			continue
		}
		command := rule.build(words)
		if needsTarget(command.Kind) {
			name, clear := targetName(command.Target)
			if name == ThisWindow {
				name = it
			}
			if !clear || (name == ThisWindow && command.Kind != Arrange) {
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
	text = politeStart.ReplaceAllString(text+" ", "")
	return politeEnd.ReplaceAllString(strings.TrimSpace(text), "")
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
	return kind == OpenApp || kind == SwitchTo || kind == Arrange
}

func always(command Command) func([]string) Command {
	return func([]string) Command { return command }
}

func target(kind Kind) func([]string) Command {
	return func(words []string) Command { return Command{Kind: kind, Target: words[1]} }
}
