package programs

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/deep-muni/voice-assistant/internal/adapters/process"
	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

const (
	cliPatience = 90 * time.Second
)

// cliName is a name that every AI model accepts as part of the name of a tool.
var cliName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,40}$`)

// CLISetting describes a command-line program, so that Jarvis can use it without knowing it.
//
// A pattern is compared with the words before the first option. In it, a * that stands alone is one or more words, and a
// * inside a word is any part of that word.
type CLISetting struct {
	// Program is where to find it, when that is not its name.
	Program string `toml:"program"`
	// About tells the AI model what it is good for.
	About string `toml:"about"`
	// Reads are the commands that change nothing for others. All others need a yes.
	Reads []string `toml:"reads"`
	// ReadsWith are commands that change nothing as long as they have no other options than these. An option can be
	// followed by = and a pattern for its value.
	ReadsWith map[string][]string `toml:"reads_with"`
	// Never are commands that are refused, such as those that print passwords. A pattern of one word also counts when
	// it fits any of the words or options.
	Never       []string          `toml:"never"`
	Environment map[string]string `toml:"environment"`
}

// CLI is a command-line program with the account that is signed in there.
type CLI struct {
	name, program, about string
	reads, never         []*regexp.Regexp
	neverWords           []*regexp.Regexp
	readsWith            []readingWith
	environment          []string
}

func NewCLI(name string, setting CLISetting) (*CLI, error) {
	if !cliName.MatchString(name) {
		return nil, fmt.Errorf("the program %q needs a name of letters, digits, - and _", name)
	}
	cli := &CLI{name: name, program: cmp.Or(setting.Program, name), about: setting.About}
	for _, pattern := range setting.Reads {
		cli.reads = append(cli.reads, wholeCommand(pattern))
	}
	for pattern, options := range setting.ReadsWith {
		with := readingWith{command: wholeCommand(pattern)}
		for _, option := range options {
			with.options = append(with.options, wholeOption(option))
		}
		cli.readsWith = append(cli.readsWith, with)
	}
	for _, pattern := range setting.Never {
		if strings.Contains(pattern, " ") {
			cli.never = append(cli.never, wholeCommand(pattern))
		} else {
			cli.neverWords = append(cli.neverWords, wholeCommand(pattern))
		}
	}
	for variable, value := range setting.Environment {
		cli.environment = append(cli.environment, variable+"="+value)
	}
	return cli, nil
}

// readingWith is a command that only reads with some options.
type readingWith struct {
	command *regexp.Regexp
	options []*regexp.Regexp
}

// wholeOption is compared with an option and its value, joined by =. In a value, a * is any text.
func wholeOption(pattern string) *regexp.Regexp {
	option, value, hasValue := strings.Cut(pattern, "=")
	if !hasValue {
		value = "*"
	}
	return regexp.MustCompile(`(?s)^` + regexp.QuoteMeta(option) + `=` + strings.ReplaceAll(regexp.QuoteMeta(value), `\*`, `.*`) + `$`)
}

func wholeCommand(pattern string) *regexp.Regexp {
	words := strings.Fields(pattern)
	for i, word := range words {
		if word == "*" {
			words[i] = `\S+(?: \S+)*`
		} else {
			words[i] = strings.ReplaceAll(regexp.QuoteMeta(word), `\*`, `\S*`)
		}
	}
	return regexp.MustCompile(`(?i)^` + strings.Join(words, " ") + `$`)
}

// Offers nothing when the program is not installed, so that settings for it do no harm.
func (c *CLI) Offers() []models.Tool {
	if _, err := exec.LookPath(c.program); err != nil {
		return nil
	}
	return []models.Tool{{
		Name:        "run_" + c.name,
		Description: "Run one command of the program " + c.name + ". " + c.about,
		Parameters: tools.Object(map[string]any{
			"arguments": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": `What comes after "` + c.name + `", one part each, such as ["first", "second", "--option", "value"]`},
			"purpose":   map[string]any{"type": "string", "description": tools.PurposeIs},
		}, "arguments", "purpose"),
		Demanding: true,
	}}
}

func (c *CLI) Use(ctx context.Context, call models.Call, agreed string) (tools.Result, error) {
	var asked struct {
		Arguments argumentList `json:"arguments"`
		Purpose   string       `json:"purpose"`
	}
	if err := json.Unmarshal(call.Arguments, &asked); err != nil {
		asked.Arguments = nil
	}
	if len(asked.Arguments) > 0 && asked.Arguments[0] == c.name {
		asked.Arguments = asked.Arguments[1:]
	}
	if len(asked.Arguments) == 0 {
		return tools.Result{Text: `Nothing was done: "arguments" has to be a list with one part each.`, ForModel: true}, nil
	}
	if c.refuses(asked.Arguments) {
		return tools.Result{Text: "Refused: the settings of Jarvis forbid this, because it can show or change passwords or keys.", ForModel: true}, nil
	}
	if !c.onlyReads(asked.Arguments) {
		question := tools.Asking(asked.Purpose, c.name+" "+quoted(asked.Arguments))
		if err := question.Unless(agreed); err != nil {
			return tools.Result{}, err
		}
	}
	command := exec.Command(c.program, asked.Arguments...)
	command.Env = append(os.Environ(), c.environment...)
	started, err := process.Start(command)
	if err != nil {
		return tools.Result{}, fmt.Errorf("start %s: %w", c.name, err)
	}
	ended, err := started.WaitFor(ctx, cliPatience)
	if err != nil {
		return tools.Result{}, err
	}
	if !ended {
		started.Stop()
		return tools.Result{Text: "It took too long and was stopped. It may have been carried out in part.", ForModel: true}, nil
	}
	return started.Result(), nil
}

// Account lets the same rules count when the program is used in a shell or a terminal.
func (c *CLI) Account() tools.Account {
	return tools.Account{Name: filepath.Base(c.program), OnlyReads: func(arguments []string) bool { return !c.refuses(arguments) && c.onlyReads(arguments) }}
}

func (c *CLI) onlyReads(arguments []string) bool {
	words := commandWords(arguments)
	hasSpace := func(word string) bool { return strings.ContainsFunc(word, unicode.IsSpace) }
	if slices.ContainsFunc(words, hasSpace) {
		return false
	}
	line := strings.Join(words, " ")
	if fitsAny(c.reads, line) {
		return true
	}
	return slices.ContainsFunc(c.readsWith, func(with readingWith) bool {
		return with.command.MatchString(line) && !slices.ContainsFunc(options(arguments[len(words):]), func(option string) bool { return !fitsAny(with.options, option) })
	})
}

// options joins each option with the values after it by =.
func options(arguments []string) []string {
	var all []string
	for i := 0; i < len(arguments); {
		option, value, hasValue := strings.Cut(arguments[i], "=")
		var values []string
		if hasValue {
			values = append(values, value)
		}
		for i++; i < len(arguments) && !strings.HasPrefix(arguments[i], "-"); i++ {
			values = append(values, arguments[i])
		}
		all = append(all, option+"="+strings.Join(values, " "))
	}
	return all
}

func (c *CLI) refuses(arguments []string) bool {
	words := commandWords(arguments)
	if fitsAny(c.never, strings.Join(words, " ")) {
		return true
	}
	for i, argument := range arguments {
		isValue := i >= len(words) && !strings.HasPrefix(argument, "-")
		option, _, _ := strings.Cut(argument, "=")
		if !isValue && fitsAny(c.neverWords, option) {
			return true
		}
	}
	return false
}

func fitsAny(patterns []*regexp.Regexp, text string) bool {
	return slices.ContainsFunc(patterns, func(pattern *regexp.Regexp) bool { return pattern.MatchString(text) })
}

// argumentList also takes numbers, because models write the number of a pull request as one.
type argumentList []string

func (l *argumentList) UnmarshalJSON(line []byte) error {
	var parts []any
	numbers := json.NewDecoder(bytes.NewReader(line))
	numbers.UseNumber()
	if err := numbers.Decode(&parts); err != nil {
		return err
	}
	for _, part := range parts {
		switch part := part.(type) {
		case string:
			*l = append(*l, part)
		case json.Number:
			*l = append(*l, part.String())
		default:
			return errors.New("an argument is neither text nor a number")
		}
	}
	return nil
}

// commandWords are the parts that say what to do, before the first option.
func commandWords(arguments []string) []string {
	if first := slices.IndexFunc(arguments, func(part string) bool { return strings.HasPrefix(part, "-") }); first >= 0 {
		return arguments[:first]
	}
	return arguments
}

func quoted(arguments []string) string {
	parts := make([]string, len(arguments))
	for i, argument := range arguments {
		parts[i] = argument
		if argument == "" || strings.ContainsAny(argument, " \t\n'\"$&|;<>()*?[]{}\\") {
			parts[i] = "'" + strings.ReplaceAll(argument, "'", `'\''`) + "'"
		}
	}
	return strings.Join(parts, " ")
}
