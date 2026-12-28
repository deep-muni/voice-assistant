package llm

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/models/modelstest"
)

// standIns gives each kind of connection something to talk to. A new kind has to be added here.
var standIns = map[string]func(t *testing.T, service modelstest.Service) Setting{
	"openai": func(t *testing.T, service modelstest.Service) Setting {
		closed := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if service.Hangs {
				<-closed
			}
			if service.Fails {
				w.WriteHeader(http.StatusInternalServerError)
			}
			message := map[string]any{"role": "assistant", "content": service.Text, "tool_calls": written(service.Calls)}
			if err := json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": message}}}); err != nil {
				t.Error(err)
			}
		}))
		t.Cleanup(server.Close)
		t.Cleanup(func() { close(closed) })
		return Setting{Address: server.URL}
	},
	"claude-code": func(t *testing.T, service modelstest.Service) Setting {
		text := service.Text
		for _, call := range callsAsWritten(service.Calls) {
			line, err := json.Marshal(call)
			if err != nil {
				t.Fatal(err)
			}
			text += string(line) + "\n"
		}
		script := answering(t, text)
		if service.Fails {
			script = strings.Replace(script, `"is_error":false`, `"is_error":true`, 1)
		}
		if service.Hangs {
			script = "exec sleep 20"
		}
		claudeSaying(t, script)
		return Setting{}
	},
}

func TestEveryConnectionBehavesAlike(t *testing.T) {
	if kinds := slices.Sorted(maps.Keys(connections)); !slices.Equal(kinds, slices.Sorted(maps.Keys(standIns))) {
		t.Fatalf("there are connections for %q, and not all are tested", kinds)
	}
	for kind, standIn := range standIns {
		t.Run(kind, func(t *testing.T) {
			modelstest.Check(t, func(t *testing.T, service modelstest.Service) models.Model {
				setting := standIn(t, service)
				setting.Type, setting.Model = kind, "any"
				model, err := connect(map[string]Setting{"it": setting}, "it")
				if err != nil {
					t.Fatal(err)
				}
				return model
			})
		})
	}
}
