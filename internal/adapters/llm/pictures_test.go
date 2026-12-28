package llm

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/deep-muni/voice-assistant/internal/core/models"
)

var lookedAt = models.Question{Conversation: []models.Message{{From: models.User, Text: "draw a house"}, {From: models.Computer, Text: "Drew it.", CallID: "1", Picture: []byte("a picture")}}}

const pictureAsText = "YSBwaWN0dXJl"

func TestClaudeCodeSeesThePicture(t *testing.T) {
	folder := claudeSaying(t, answering(t, "It looks right."))
	model, err := newClaudeCode(claudeSetting)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.Ask(t.Context(), lookedAt); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, folder, "conversation"), `{"type":"image","source":{"type":"base64","media_type":"image/png","data":"`+pictureAsText+`"}}`) {
		t.Error("the picture was not sent")
	}
}

func TestOnlyAModelThatSeesPicturesGetsThem(t *testing.T) {
	for _, sees := range []bool{true, false} {
		var sent string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			if err != nil || !json.Valid(body) {
				t.Errorf("sent %q, %v", body, err)
			}
			sent = string(body)
			if _, err := w.Write([]byte(hello)); err != nil {
				t.Error(err)
			}
		}))
		defer server.Close()
		model, err := newOpenAIStyle(Setting{Address: server.URL, Model: "small", SeesPictures: sees})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := model.Ask(t.Context(), lookedAt); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(sent, "data:image/png;base64,"+pictureAsText) != sees || !strings.Contains(sent, "Drew it.") {
			t.Errorf("with sees_pictures = %v it sent %s", sees, sent)
		}
	}
}
