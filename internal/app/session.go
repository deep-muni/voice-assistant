package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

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
	// logsWords also writes down what was asked and answered.
	logsWords bool
}

func newSession(jarvis answerer, show func(screen.State)) *session {
	board := screen.NewBoard(show)
	return &session{jarvis: jarvis, board: board, queue: work.NewQueue(board.Work)}
}

// carryOut returns what to say, which is nothing when the user stopped it, and whether it was done.
func (s *session) carryOut(ctx context.Context, request string) (answer string, worked bool) {
	var reply assistant.Reply
	asked := time.Now()
	err := s.queue.Do(ctx, request, func(ctx context.Context) {
		reply = s.jarvis.Answer(ctx, request)
		if ctx.Err() != nil {
			reply = assistant.Reply{Text: "Stopped.", Worked: true}
		}
		s.board.Result(reply.Text, reply.Worked)
	})
	if err != nil {
		return "", false
	}
	s.log(request, reply, time.Since(asked))
	fmt.Printf("You: %s\nJarvis: %s\n", request, reply.Text)
	return reply.Text, reply.Worked
}

func (s *session) log(request string, reply assistant.Reply, took time.Duration) {
	details := []any{"worked", reply.Worked, "took", took.Round(time.Millisecond)}
	if s.logsWords {
		details = append(details, "request", request, "answer", reply.Text)
	}
	slog.Info("request answered", details...)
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
