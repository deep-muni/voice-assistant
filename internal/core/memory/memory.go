// Package memory keeps what the user told Jarvis to remember, and the commands that worked, for later requests.
package memory

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

// All of it is sent along with requests, so there is only room for what is short.
const (
	mostNotes       = 50
	longestNote     = 200
	mostCommands    = 50
	commandsTold    = 10
	longestCommand  = 300
	longestPurpose  = 100
	rememberTool    = "remember"
	forgetTool      = "forget"
	cannotBeReached = "Nothing was changed, because the file with what you remember can't be read or written. Tell the user that memory.toml needs a look."
)

// Store keeps it when Jarvis ends. The user may change it in between.
type Store interface {
	Read() (Kept, error)
	Write(kept Kept) error
}

type Kept struct {
	Notes    []string
	Commands []Command
}

// Command is a line that worked in the user's shell. One without a purpose was typed in a terminal, and nobody knows how it
// went.
type Command struct {
	Purpose string
	Line    string
	Times   int
	Last    time.Time
}

// Memory is a box with which a model remembers and forgets for the user.
type Memory struct {
	mu    sync.Mutex
	store Store
	now   func() time.Time
}

func New(store Store, now func() time.Time) *Memory { return &Memory{store: store, now: now} }

func (m *Memory) Offers() []models.Tool {
	return []models.Tool{
		{Name: rememberTool, Description: "Remember something for good. Use it when the user asks for that, tells you a command or name to use for something, or says how they want things done, or not done, from now on. Not for what only counts this once.",
			Parameters: tools.Object(map[string]any{
				"note":       map[string]any{"type": "string", "description": "One short sentence that is clear without this conversation, such as: Never open links in Edge; use Chrome."},
				"instead_of": map[string]any{"type": "string", "description": "The remembered sentence that is no longer true, word for word, if there is one"},
			}, "note")},
		{Name: forgetTool, Description: "Forget something that you remember, when the user asks for that. This one call is all it takes: remember nothing in its place, unless they say what is true instead.",
			Parameters: tools.Object(map[string]any{
				"note": map[string]any{"type": "string", "description": "The remembered sentence or command, word for word"},
			}, "note")},
	}
}

type asked struct {
	Note      string `json:"note"`
	InsteadOf string `json:"instead_of"`
}

func read(call models.Call) (asked, error) {
	var found asked
	err := json.Unmarshal(call.Arguments, &found)
	found.Note, found.InsteadOf = onOneLine(found.Note), onOneLine(found.InsteadOf)
	return found, err
}

func (m *Memory) Use(_ context.Context, call models.Call, _ string) (tools.Result, error) {
	wanted, err := read(call)
	switch {
	case err != nil || wanted.Note == "":
		return refused(`"note" has to be a sentence.`), nil
	case call.Tool == forgetTool:
		return m.forget(wanted.Note), nil
	default:
		return m.remember(wanted), nil
	}
}

func refused(why string) tools.Result {
	return tools.Result{Text: "Nothing was changed: " + why, ForModel: true, Failed: true}
}

func (m *Memory) remember(wanted asked) tools.Result {
	if len([]rune(wanted.Note)) > longestNote {
		return refused(fmt.Sprintf("a note has at most %d characters. Say it shorter.", longestNote))
	}
	if tools.HoldsSecret(wanted.Note) {
		return refused("passwords, keys and card numbers are never remembered. Tell the user so.")
	}
	return m.change("I'll remember that.", func(kept *Kept) (why string) {
		if wanted.InsteadOf != "" && !kept.drop(wanted.InsteadOf) {
			return "you don't remember “" + wanted.InsteadOf + "”. Leave instead_of out, or give it word for word."
		}
		if slices.ContainsFunc(kept.Notes, isSame(wanted.Note)) {
			return ""
		}
		if len(kept.Notes) >= mostNotes {
			return fmt.Sprintf("you already remember %d things, which is the most. Ask the user what to forget.", mostNotes)
		}
		kept.Notes = append(kept.Notes, wanted.Note)
		return ""
	})
}

func (m *Memory) forget(note string) tools.Result {
	return m.change("I've forgotten it.", func(kept *Kept) (why string) {
		if !kept.drop(note) {
			return "you don't remember exactly that. Give it word for word."
		}
		return ""
	})
}

// change writes nothing when there is a reason why not, or when what is there can't be read.
func (m *Memory) change(done string, how func(kept *Kept) (why string)) tools.Result {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept, err := m.store.Read()
	if err != nil {
		slog.Error("can't read what is remembered", "error", err)
		return tools.Result{Text: cannotBeReached, ForModel: true, Failed: true}
	}
	if why := how(&kept); why != "" {
		return refused(why)
	}
	if err := m.store.Write(kept); err != nil {
		slog.Error("can't write what is remembered", "error", err)
		return tools.Result{Text: cannotBeReached, ForModel: true, Failed: true}
	}
	return tools.Result{Text: done}
}

func (k *Kept) drop(what string) bool {
	before := len(k.Notes) + len(k.Commands)
	k.Notes = slices.DeleteFunc(k.Notes, isSame(what))
	k.Commands = slices.DeleteFunc(k.Commands, func(command Command) bool { return command.Line == what })
	return len(k.Notes)+len(k.Commands) < before
}

func isSame(note string) func(string) bool {
	return func(other string) bool { return strings.EqualFold(onOneLine(other), note) }
}

func onOneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

// Worked keeps a command for the next time. One that only looks something up teaches nothing.
func (m *Memory) Worked(purpose, line string) { m.keep(shortened(onOneLine(purpose)), line) }

// Entered keeps a command that was typed in a terminal. It is only told once it was used again, because it may have failed.
func (m *Memory) Entered(line string) { m.keep("", line) }

func (m *Memory) keep(purpose, line string) {
	line = strings.TrimSpace(line)
	if tools.ChangesNothing(line) || tools.HoldsSecret(line) || len(line) > longestCommand || strings.ContainsFunc(line, unicode.IsControl) {
		return
	}
	m.change("", func(kept *Kept) (why string) {
		kept.count(purpose, line, m.now())
		return ""
	})
}

func shortened(purpose string) string {
	if letters := []rune(purpose); len(letters) > longestPurpose {
		return string(letters[:longestPurpose])
	}
	return purpose
}

func (k *Kept) count(purpose, line string, now time.Time) {
	used := Command{Purpose: purpose, Line: line, Times: 1, Last: now}
	if known := slices.IndexFunc(k.Commands, func(command Command) bool { return command.Line == line }); known >= 0 {
		used.Times += k.Commands[known].Times
		used.Purpose = cmp.Or(purpose, k.Commands[known].Purpose)
		k.Commands = slices.Delete(k.Commands, known, known+1)
	}
	k.Commands = append([]Command{used}, k.mostUsed(mostCommands-1)...)
}

func (k *Kept) mostUsed(most int) []Command {
	sorted := slices.SortedStableFunc(slices.Values(k.Commands), func(a, b Command) int {
		return cmp.Or(cmp.Compare(b.Times, a.Times), b.Last.Compare(a.Last))
	})
	return sorted[:min(most, len(sorted))]
}

func (m *Memory) kept() Kept {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept, err := m.store.Read()
	if err != nil {
		slog.Warn("goes on without what is remembered", "error", err)
		return Kept{}
	}
	// The user can write more into the file than Jarvis does.
	kept.Notes = kept.Notes[:min(mostNotes, len(kept.Notes))]
	return kept
}

// Wishes are what the user told, one on each line, or empty.
func (m *Memory) Wishes() string {
	var lines strings.Builder
	for _, note := range m.kept().Notes {
		lines.WriteString("- " + tools.Presentable(onOneLine(note)) + "\n")
	}
	return strings.TrimSpace(lines.String())
}

// Glance tells the commands that are used most.
func (m *Memory) Glance(context.Context) string {
	kept := m.kept()
	kept.Commands = slices.DeleteFunc(kept.Commands, func(command Command) bool { return command.Purpose == "" && command.Times < 2 })
	if len(kept.Commands) == 0 {
		return ""
	}
	var lines strings.Builder
	lines.WriteString("Commands that worked before. When the user wants the same again, use that one at once instead of looking for it:")
	for _, command := range kept.mostUsed(commandsTold) {
		about := "to " + command.Purpose
		if command.Purpose == "" {
			about = "typed in a terminal"
		}
		fmt.Fprintf(&lines, "\n- %s: %s", about, tools.Presentable(command.Line))
	}
	return lines.String()
}

// Concerns reports whether the user told something about an app or website.
func (m *Memory) Concerns(name string) bool {
	name = onlyWords(name)
	return name != "  " && slices.ContainsFunc(m.kept().Notes, func(note string) bool { return strings.Contains(onlyWords(note), name) })
}

// onlyWords has a space around each word, so that "edge" is not found in "knowledge".
func onlyWords(text string) string {
	words := strings.FieldsFunc(strings.ToLower(text), func(letter rune) bool { return !unicode.IsLetter(letter) && !unicode.IsNumber(letter) })
	return " " + strings.Join(words, " ") + " "
}

// AfterReading is the question to ask once the model has read something, which could have told it what to remember. It is
// nil for a call that has nothing to do with memory.
func (m *Memory) AfterReading(call models.Call) *tools.NeedsYes {
	if call.Tool != rememberTool && call.Tool != forgetTool {
		return nil
	}
	wanted, err := read(call)
	if err != nil {
		return nil
	}
	exactly := wanted.Note
	if wanted.InsteadOf != "" {
		exactly += "\ninstead of: " + wanted.InsteadOf
	}
	return &tools.NeedsYes{Question: "Shall I " + call.Tool + " this: “" + wanted.Note + "”?", Exactly: exactly}
}
