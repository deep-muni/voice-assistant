package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/assistant"
	"github.com/deep-muni/voice-assistant/internal/core/consent"
	"github.com/deep-muni/voice-assistant/internal/core/screen"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
	"github.com/deep-muni/voice-assistant/internal/core/voice"
	"github.com/deep-muni/voice-assistant/internal/core/work"
)

// mostNews is far more than can end while nobody listens.
const mostNews = 50

type answerer interface {
	Answer(ctx context.Context, request string) assistant.Reply
	Report(ctx context.Context, news tools.News) string
}

type listener interface {
	Wake()
	Quiet()
	Settled()
}

// background is work that goes on while Jarvis does something else.
type background interface {
	Stop(id string)
	Show(id string)
}

// session is one run of Jarvis with a screen: spoken and typed requests share one work list.
type session struct {
	jarvis answerer
	board  *screen.Board
	queue  *work.Queue
	voice  listener
	jobs   background
	// asked counts the questions, so an old one cannot take a new one away.
	asked atomic.Int64
	// wanted is the request that a question was asked for. A "yes" goes on with it.
	wanted atomic.Pointer[string]
	// news are told by voice when nobody is talking.
	news chan func(ctx context.Context) string
	// logsWords also writes down what was asked and answered.
	logsWords bool
}

func newSession(jarvis answerer, show func(screen.State)) *session {
	board := screen.NewBoard(show)
	return &session{jarvis: jarvis, board: board, queue: work.NewQueue(board.Work), news: make(chan func(ctx context.Context) string, mostNews)}
}

// answerAloud is for spoken requests, whose answers are only written when the user wants to see words.
func (s *session) answerAloud(ctx context.Context, request string) voice.Reply {
	return s.carryOut(ctx, request, s.board.ShowsWords)
}

// carryOut returns what to say, which is nothing when the user stopped it.
func (s *session) carryOut(ctx context.Context, request string, isWritten bool) voice.Reply {
	var reply assistant.Reply
	asked := time.Now()
	s.settle()
	title := request
	if before := s.wanted.Swap(nil); before != nil && consent.IsYes(request) {
		title = *before
	}
	err := s.queue.Do(ctx, title, func(ctx context.Context) {
		reply = s.jarvis.Answer(ctx, request)
		if ctx.Err() != nil {
			reply = assistant.Reply{Text: "Stopped.", Worked: true}
		}
		if reply.Asks != nil {
			s.wanted.Store(&title)
			s.ask(*reply.Asks)
			return
		}
		written := ""
		if isWritten {
			written = reply.Text
		}
		s.board.Result(written, reply.Worked)
	})
	if err != nil {
		return voice.Reply{}
	}
	s.log(request, reply, time.Since(asked))
	fmt.Printf("You: %s\nJarvis: %s\n", request, reply.Text)
	return voice.Reply{Text: reply.Text, Unclear: reply.Unclear, Asks: reply.Asks != nil, Rests: reply.Rests}
}

// ask shows a question with its buttons until it is answered or too old.
func (s *session) ask(needs tools.NeedsYes) {
	number := s.asked.Add(1)
	s.board.Asks(work.Item{
		ID: fmt.Sprintf("question%d", number), Status: work.NeedsYou, Title: needs.Question,
		Ask: &work.Ask{Question: needs.Question, Exactly: needs.Exactly, Yes: "Yes"},
	})
	time.AfterFunc(consent.Patience, func() {
		if s.asked.Load() == number {
			s.board.Settled()
		}
	})
}

func (s *session) settle() {
	s.asked.Add(1)
	s.board.Settled()
}

func (s *session) showRunning(commands []tools.Running) {
	items := make([]work.Item, len(commands))
	for i, each := range commands {
		items[i] = work.Item{ID: each.ID, Status: work.Doing, Title: each.Title, Detail: work.Since(each.Since)}
		if !each.Due.IsZero() {
			items[i].Detail = work.Due(each.Due, time.Now())
		}
		if each.Waits {
			items[i].Detail = "Waits for you"
		}
	}
	s.board.Running(items)
}

// tell lets the user know about something in the background.
func (s *session) tell(news tools.News) {
	if news.InWords {
		// It is seen on time, also when it can't be said yet, such as during a call.
		s.board.Result(news.Said, true)
	}
	select {
	case s.news <- func(ctx context.Context) string { return s.report(ctx, news) }:
	default:
		slog.Warn("too much news to tell")
	}
}

func (s *session) report(ctx context.Context, news tools.News) (text string) {
	err := s.queue.Do(ctx, news.Title, func(ctx context.Context) { text = s.jarvis.Report(ctx, news) })
	if err != nil {
		return ""
	}
	s.log(news.Title, assistant.Reply{Text: text, Worked: true}, 0)
	return text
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
			slog.Info("closed in its window")
			return nil
		}
		s.obey(ctx, press)
	}
	return errWindowLost
}

func (s *session) obey(ctx context.Context, press screen.Press) {
	switch press.Did {
	case "ask":
		// Nobody says the answer to what was typed, so it is always written.
		go s.carryOut(ctx, press.Text, true)
	case "listen":
		s.voice.Wake()
	case "stop":
		s.voice.Quiet()
		s.queue.StopCurrent()
	case "answer":
		s.voice.Settled()
		go s.carryOut(ctx, press.Text, true)
	case "cancel":
		if s.jobs != nil {
			s.jobs.Stop(press.ID)
		}
	case "open":
		if s.jobs != nil {
			s.jobs.Show(press.ID)
		}
	case "toggleList":
		s.board.ToggleList()
	case "closeList":
		s.board.CloseList()
	default:
		slog.Warn("the window sent an unknown press", "did", press.Did)
	}
}
