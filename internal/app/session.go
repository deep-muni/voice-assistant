package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/deep-muni/voice-assistant/internal/assistant"
	"github.com/deep-muni/voice-assistant/internal/screen"
	"github.com/deep-muni/voice-assistant/internal/work"
)

type answerer interface {
	Answer(ctx context.Context, request string) assistant.Reply
}

type listener interface {
	Wake()
	Quiet()
}

// session is one run of Jarvis with a screen: spoken and typed requests share one work list.
type session struct {
	jarvis answerer
	board  *screen.Board
	queue  *work.Queue
	voice  listener
}

func newSession(jarvis answerer, show func(screen.State)) *session {
	board := screen.NewBoard(show)
	return &session{jarvis: jarvis, board: board, queue: work.NewQueue(board.Work)}
}

// carryOut returns what to say, which is nothing when the user stopped it.
func (s *session) carryOut(ctx context.Context, request string) string {
	var reply assistant.Reply
	err := s.queue.Do(ctx, request, func(ctx context.Context) bool {
		reply = s.jarvis.Answer(ctx, request)
		if ctx.Err() != nil {
			reply = assistant.Reply{Text: "Stopped.", Worked: true}
		}
		s.board.Result(reply.Text, reply.Worked)
		return reply.Worked
	})
	if err != nil {
		return ""
	}
	fmt.Printf("You: %s\nJarvis: %s\n", request, reply.Text)
	return reply.Text
}

var errWindowLost = errors.New("the window disappeared")

// follow does what the user presses until they close Jarvis. A window that disappears by itself is an error.
func (s *session) follow(ctx context.Context, presses <-chan screen.Press) error {
	for press := range presses {
		if press.Did == "close" {
			return nil
		}
		s.obey(ctx, press)
	}
	return errWindowLost
}

func (s *session) obey(ctx context.Context, press screen.Press) {
	switch press.Did {
	case "ask":
		go s.carryOut(ctx, press.Text)
	case "listen":
		s.voice.Wake()
	case "stop":
		s.voice.Quiet()
		s.queue.StopCurrent()
	case "cancel":
		s.queue.Stop(press.ID)
	case "toggleList":
		s.board.ToggleList()
	default:
		slog.Warn("the window sent an unknown press", "did", press.Did)
	}
}
