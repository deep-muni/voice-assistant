package app

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/deep-muni/voice-assistant/internal/core/assistant"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

func converseTyping(ctx context.Context, jarvis *assistant.Assistant, jobs *tools.Background, in io.Reader, out io.Writer) error {
	fmt.Fprintln(out, `Type what you want, such as "open notepad". Ctrl+C ends.`)
	requests, news := typed(ctx, in), make(chan tools.News, mostNews)
	jobs.Watch(func([]tools.Running) {}, func(each tools.News) {
		select {
		case news <- each:
		default:
			slog.Warn("too much news to tell")
		}
	})
	for {
		fmt.Fprint(out, "> ")
		select {
		case <-ctx.Done():
			return nil
		case each := <-news:
			fmt.Fprintln(out, "\n"+jarvis.Report(ctx, each))
		case request, open := <-requests:
			if !open {
				return nil
			}
			if request != "" {
				fmt.Fprintln(out, jarvis.Answer(ctx, request).Text)
			}
		}
	}
}

// typed reads in the background, because waiting for a line cannot be interrupted.
func typed(ctx context.Context, in io.Reader) <-chan string {
	requests := make(chan string)
	go func() {
		defer close(requests)
		lines := bufio.NewScanner(in)
		for lines.Scan() {
			select {
			case requests <- strings.TrimSpace(lines.Text()):
			case <-ctx.Done():
				return
			}
		}
	}()
	return requests
}
