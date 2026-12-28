// Jarvis: say or type a request, and it is carried out on this computer.
package main

import (
	"fmt"
	"os"

	"github.com/deep-muni/voice-assistant/internal/app"
)

func main() {
	if err := app.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "jarvis:", err)
		os.Exit(1)
	}
}
