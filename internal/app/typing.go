package app

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/deep-muni/voice-assistant/internal/core/assistant"
)

func converseTyping(ctx context.Context, jarvis *assistant.Assistant, in io.Reader, out io.Writer) error {
	fmt.Fprintln(out, `Type what you want, such as "open notepad". Ctrl+C ends.`)
	requests := typed(ctx, in)
	for {
		fmt.Fprint(out, "> ")
		select {
		case <-ctx.Done():
			return nil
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
