package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/deep-muni/voice-assistant/internal/models"
)

const (
	azureProgram  = "az"
	azurePatience = 90 * time.Second

	purposeIs = `What it does, in a few words that finish the question "Shall I ...?"`
)

var (
	// onlyReads are the last words of az commands that change nothing.
	onlyReads = regexp.MustCompile(`^(?:show|list|(?:show|list|get)-[a-z-]+)$`)
	// showsSecrets are parts of az commands that print passwords or keys. A model has no business with those.
	showsSecrets = regexp.MustCompile(`key|secret|token|credential|password|connection-string|appsettings|sas`)
	// spillsSecrets also makes harmless commands print the sign-in.
	spillsSecrets = []string{"--debug", "--verbose"}
)

// Azure is the az program, with the account that is signed in there.
type Azure struct{}

func (Azure) Offers() []models.Tool {
	return []models.Tool{{
		Name:        "azure_cli",
		Description: "Run one Azure CLI (az) command, also for Azure DevOps: pull requests, pipelines and boards. Use --query to get only what you need.",
		Parameters: object(map[string]any{
			"arguments": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": `What comes after "az", one part each, such as ["group", "list", "--query", "[].name"]`},
			"purpose":   map[string]any{"type": "string", "description": purposeIs},
		}, "arguments", "purpose"),
		Demanding: true,
	}}
}

func (Azure) Use(ctx context.Context, call models.Call, agreed string) (Result, error) {
	var asked struct {
		Arguments argumentList `json:"arguments"`
		Purpose   string       `json:"purpose"`
	}
	if err := json.Unmarshal(call.Arguments, &asked); err != nil || len(asked.Arguments) == 0 {
		return Result{Text: `Nothing was done: "arguments" has to be a list with one part each.`, ForModel: true}, nil
	}
	if asked.Arguments[0] == azureProgram {
		asked.Arguments = asked.Arguments[1:]
	}
	words := commandWords(asked.Arguments)
	if slices.ContainsFunc(words, showsSecrets.MatchString) && !isHarmless(words) || slices.ContainsFunc(asked.Arguments, isSpilling) {
		return Result{Text: "Refused: Jarvis never reads or changes passwords and keys.", ForModel: true}, nil
	}
	if !isReading(words) {
		question := asking(asked.Purpose, azureProgram+" "+quoted(asked.Arguments))
		if err := question.Unless(agreed); err != nil {
			return Result{}, err
		}
	}
	command := exec.Command(azureProgram, asked.Arguments...)
	command.Env = append(os.Environ(), "AZURE_CORE_ONLY_SHOW_ERRORS=true", "AZURE_CORE_NO_COLOR=true", "AZURE_EXTENSION_USE_DYNAMIC_INSTALL=no")
	started, err := start(command)
	if err != nil {
		return Result{}, fmt.Errorf("start the Azure CLI: %w", err)
	}
	ended, err := started.waitFor(ctx, azurePatience)
	if err != nil {
		return Result{}, err
	}
	if !ended {
		started.stop()
		return Result{Text: "It took too long and was stopped. It may have been carried out in part.", ForModel: true}, nil
	}
	return started.result(), nil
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

func isReading(words []string) bool {
	return len(words) > 1 && onlyReads.MatchString(words[len(words)-1])
}

// isHarmless allows looking at the key vaults themselves, but at nothing inside them.
func isHarmless(words []string) bool {
	return len(words) == 2 && words[0] == "keyvault" && (words[1] == "list" || words[1] == "show")
}

func isSpilling(argument string) bool { return slices.Contains(spillsSecrets, argument) }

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

func object(properties map[string]any, required ...string) map[string]any {
	return map[string]any{"type": "object", "properties": properties, "required": required}
}
