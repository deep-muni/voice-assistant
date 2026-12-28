package tools

import (
	"regexp"
	"strings"
	"time"
)

const (
	tellWhen = "tell_when_background_says"
	// awaitPace is how often a job is asked what it says.
	awaitPace = 2 * time.Second
	// mostAwaited words can be waited for at once.
	mostAwaited = 10
)

// await tells the user once a job says one of the words, unless it ends or is stopped before.
func (b *Background) await(found *kept, words []string) Result {
	awaited := anyOf(words)
	if awaited == nil {
		return Result{Text: "Nothing is waited for: give the words that the job will say, such as \"listening on\".", ForModel: true, Failed: true}
	}
	if line := awaited.FindString(found.job.SoFar()); line != "" {
		return Result{Text: "It says so already: " + line, ForModel: true}
	}
	go func() {
		for b.goesOn(found) {
			time.Sleep(awaitPace)
			line := awaited.FindString(found.job.SoFar())
			if line == "" || !b.goesOn(found) {
				continue
			}
			b.mu.Lock()
			tell := b.tell
			b.mu.Unlock()
			tell(News{Title: found.Title, Outcome: Outcome{Said: line, GoesOn: true}})
			return
		}
	}()
	return Result{Text: "The user is told by itself as soon as it says that, and also if it ends before.", ForModel: true}
}

func (b *Background) goesOn(job *kept) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return job.endedAt.IsZero() && !job.isStopped
}

// anyOf finds the whole line with one of the words, in capitals or not. It is nil without words.
func anyOf(words []string) *regexp.Regexp {
	var wanted []string
	for _, word := range words {
		if word = strings.TrimSpace(word); word != "" && len(wanted) < mostAwaited {
			wanted = append(wanted, regexp.QuoteMeta(word))
		}
	}
	if len(wanted) == 0 {
		return nil
	}
	return regexp.MustCompile(`(?i)[^\n]*(?:` + strings.Join(wanted, "|") + `)[^\n]*`)
}
