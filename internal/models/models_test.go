package models

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serviceSaying(t *testing.T, status int, body string, seen *http.Request, sent *chatRequest) Setting {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seen != nil {
			*seen = *r
		}
		if sent != nil {
			if err := json.NewDecoder(r.Body).Decode(sent); err != nil {
				t.Error(err)
			}
		}
		w.WriteHeader(status)
		if _, err := w.Write([]byte(body)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return Setting{Type: "openai", Address: server.URL + "/v1/", Model: "small"}
}

func ask(t *testing.T, setting Setting) (Answer, error) {
	t.Helper()
	models, err := Choose(map[string]Setting{"one": setting}, []string{"one"})
	if err != nil {
		t.Fatal(err)
	}
	return models.Ask(context.Background(), Question{Instructions: "Be brief.", Conversation: []Message{{From: User, Text: "Hello"}}, Tools: []Tool{{Name: "open_app"}}})
}

const hello = `{"choices":[{"message":{"content":" Hello. "}}]}`

func TestAModelAnswersInWords(t *testing.T) {
	var sent chatRequest
	answer, err := ask(t, serviceSaying(t, 200, hello, nil, &sent))
	if err != nil || answer.Text != "Hello." {
		t.Errorf("got %+v, %v", answer, err)
	}
	if sent.Model != "small" || len(sent.Messages) != 2 || sent.Messages[0].Content != "Be brief." || sent.MaxTokens != usualAnswerTokens {
		t.Errorf("sent %+v", sent)
	}
}

func TestAModelCanAskForSomethingToBeDone(t *testing.T) {
	answer, err := ask(t, serviceSaying(t, 200, `{"choices":[{"message":{"content":null,"tool_calls":[{"function":{"name":"open_app","arguments":"{\"name\":\"Paint\"}"}}]}}]}`, nil, nil))
	if err != nil || len(answer.Calls) != 1 || answer.Calls[0].Tool != "open_app" || string(answer.Calls[0].Arguments) != `{"name":"Paint"}` {
		t.Errorf("got %+v, %v", answer, err)
	}
}

func TestACallWrittenAsTextIsStillACall(t *testing.T) {
	answer, err := ask(t, serviceSaying(t, 200, `{"choices":[{"message":{"content":"{\"name\": \"switch_desktop\", \"arguments\": {\"direction\":\"next\"}}"}}]}`, nil, nil))
	if err != nil || answer.Text != "" || len(answer.Calls) != 1 || answer.Calls[0].Tool != "switch_desktop" || string(answer.Calls[0].Arguments) != `{"direction":"next"}` {
		t.Errorf("got %+v, %v", answer, err)
	}
}

func TestTheModelIsToldHowItsRequestWent(t *testing.T) {
	var sent chatRequest
	model, err := newOpenAIStyle(serviceSaying(t, 200, hello, nil, &sent))
	if err != nil {
		t.Fatal(err)
	}
	asked := Call{ID: "c1", Tool: "open_app", Arguments: json.RawMessage(`{"name":"Paint"}`)}
	_, err = model.Ask(context.Background(), Question{Conversation: []Message{{From: Assistant, Calls: []Call{asked}}, {From: Computer, Text: "Opening Paint.", CallID: "c1"}}})
	if err != nil {
		t.Fatal(err)
	}
	request, result := sent.Messages[1], sent.Messages[2]
	if len(request.ToolCalls) != 1 || request.ToolCalls[0].ID != "c1" || request.ToolCalls[0].Function.Arguments != `{"name":"Paint"}` {
		t.Errorf("sent the request as %+v", request)
	}
	if result.Role != "tool" || result.CallID != "c1" || result.Content != "Opening Paint." {
		t.Errorf("sent the result as %+v", result)
	}
}

func TestAKeyIsSentOnlyWhenTheModelHasOne(t *testing.T) {
	var seen http.Request
	setting := serviceSaying(t, 200, hello, &seen, nil)
	if _, err := ask(t, setting); err != nil || seen.Header.Get("Authorization") != "" {
		t.Errorf("sent %q, %v", seen.Header.Get("Authorization"), err)
	}
	t.Setenv("JARVIS_TEST_KEY", "abc")
	setting.KeyVariable = "JARVIS_TEST_KEY"
	if _, err := ask(t, setting); err != nil || seen.Header.Get("Authorization") != "Bearer abc" {
		t.Errorf("sent %q, %v", seen.Header.Get("Authorization"), err)
	}
}

func TestAModelIsToldHowMuchToThinkOnlyWhenItIsSet(t *testing.T) {
	for _, reasoning := range []string{"", "none"} {
		var sent chatRequest
		setting := serviceSaying(t, 200, hello, nil, &sent)
		setting.Reasoning = reasoning
		if _, err := ask(t, setting); err != nil || sent.Reasoning != reasoning {
			t.Errorf("sent %q, want %q, %v", sent.Reasoning, reasoning, err)
		}
	}
}

func TestExamplesComeBeforeTheConversation(t *testing.T) {
	var sent chatRequest
	model, err := newOpenAIStyle(serviceSaying(t, 200, hello, nil, &sent))
	if err != nil {
		t.Fatal(err)
	}
	question := Question{Examples: []Message{{From: User, Text: "example"}}, Conversation: []Message{{From: User, Text: "real"}}}
	if _, err := model.Ask(t.Context(), question); err != nil {
		t.Fatal(err)
	}
	if len(sent.Messages) != 3 || sent.Messages[1].Content != "example" || sent.Messages[2].Content != "real" {
		t.Errorf("sent %+v", sent.Messages)
	}
}

func TestTheNextModelIsAskedWhenTheFirstFails(t *testing.T) {
	settings := map[string]Setting{"online": serviceSaying(t, 429, "", nil, nil), "laptop": serviceSaying(t, 200, hello, nil, nil)}
	models, err := Choose(settings, []string{"online", "laptop"})
	if err != nil {
		t.Fatal(err)
	}
	if answer, err := models.Ask(context.Background(), Question{}); err != nil || answer.Text != "Hello." {
		t.Errorf("got %+v, %v", answer, err)
	}
}

func TestAnUnusableAnswerCountsAsNoAnswer(t *testing.T) {
	for _, body := range []string{"", "not json", `{"choices":[]}`, `{"choices":[{"message":{"content":""}}]}`} {
		if _, err := ask(t, serviceSaying(t, 200, body, nil, nil)); !errors.Is(err, ErrNoModel) {
			t.Errorf("%q gave %v", body, err)
		}
	}
}

func TestJarvisCanRunWithoutAnyModel(t *testing.T) {
	models, err := Choose(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.Ask(context.Background(), Question{}); !errors.Is(err, ErrNoModel) {
		t.Errorf("got %v", err)
	}
}

func TestAMistakeInTheSettingsIsNamed(t *testing.T) {
	settings := map[string]Setting{"odd": {Type: "telepathy"}, "half": {Type: "openai", Model: "some"}, "empty": {Type: "claude-code"}}
	for name, want := range map[string]string{"missing": "[models.missing]", "odd": "telepathy", "half": "needs an address", "empty": "needs a model"} {
		if _, err := Choose(settings, []string{name}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s gave %v, want a mention of %q", name, err, want)
		}
	}
}
