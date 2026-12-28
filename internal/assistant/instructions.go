package assistant

import (
	"encoding/json"

	"github.com/deep-muni/voice-assistant/internal/models"
)

const instructions = `You are Jarvis, a voice assistant that controls the user's computer.
First decide what the user wants:
1. Something done or shown on the computer: reply only with a tool call, until every part of the request is done. Never describe what you will do; the tool call does it.
2. Something that changes over time, such as weather, news, sport results or prices: call search_web.
3. Anything else, such as a question or a chat: answer in one or two short plain sentences, without lists or symbols, because your words are spoken aloud.
When no tool can do it, such as drawing or writing in an app, say that you can't do that yet.`

func (a *Assistant) instructions() string {
	if a.callsYou == "" {
		return instructions
	}
	return instructions + "\nAddress the user as \"" + a.callsYou + "\", sparingly."
}

// examples show a small model that it has to call a tool, instead of saying that it will do something.
func (a *Assistant) examples() []models.Message {
	quieter := models.Call{ID: "example1", Tool: "change_volume", Arguments: json.RawMessage(`{"change":"down"}`)}
	jazz := models.Call{ID: "example2", Tool: "search_web", Arguments: json.RawMessage(`{"query":"jazz music","site":"youtube"}`)}
	done := Address("Done.", a.callsYou)
	return []models.Message{
		{From: models.User, Text: "Turn it down a bit"},
		{From: models.Assistant, Calls: []models.Call{quieter}},
		{From: models.Computer, Text: "Done.", CallID: quieter.ID},
		{From: models.Assistant, Text: done},
		{From: models.User, Text: "I'd like to hear some jazz"},
		{From: models.Assistant, Calls: []models.Call{jazz}},
		{From: models.Computer, Text: "Done.", CallID: jazz.ID},
		{From: models.Assistant, Text: done},
		{From: models.User, Text: "How far is the moon?"},
		{From: models.Assistant, Text: Address("About 384,000 kilometres away.", a.callsYou)},
	}
}
