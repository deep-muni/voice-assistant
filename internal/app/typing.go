package app

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/deep-muni/voice-assistant/internal/core/assistant"
)

func converseTyping(ctx context.Context, jarvis *assistant.Assistant) error {
	fmt.Println(`Type what you want, such as "open notepad". Ctrl+C ends.`)
	requests := typed(ctx)
	for {
		fmt.Print("> ")
		select {
		case <-ctx.Done():
			return nil
		case request, open := <-requests:
			if !open {
				return nil
			}
			if request != "" {
				fmt.Println(jarvis.Answer(ctx, request).Text)
			}
		}
	}
}

// typed reads in the background, because waiting for a line cannot be interrupted.
func typed(ctx context.Context) <-chan string {
	requests := make(chan string)
	go func() {
		defer close(requests)
		lines := bufio.NewScanner(os.Stdin)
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
