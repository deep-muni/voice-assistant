package tools_test

import (
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/tools"
	"github.com/deep-muni/voice-assistant/internal/core/tools/toolstest"
)

// pretendJob goes on until it is stopped.
type pretendJob struct {
	mu         sync.Mutex
	said       string
	isStopped  bool
	isLeft     bool
	outcomes   chan tools.Outcome
	isShowable bool
}

func (p *pretendJob) SoFar() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.said
}

func (p *pretendJob) says(words string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.said = words
}

func (p *pretendJob) Stop()  { p.isStopped = true }
func (p *pretendJob) Leave() { p.isLeft = true }

func (p *pretendJob) Watching() []string {
	if !p.isShowable {
		return nil
	}
	return []string{"watch", "it"}
}

func (p *pretendJob) ends(outcome tools.Outcome) {
	p.outcomes <- outcome
	close(p.outcomes)
}

// begin keeps a job called job1 in a new background.
func begin(t *testing.T) (toolstest.Watched, *pretendJob) {
	t.Helper()
	seen, job := toolstest.Watch(), &pretendJob{outcomes: make(chan tools.Outcome), isShowable: true}
	if id := seen.Keep("try it", job, job.outcomes); id != "job1" {
		t.Fatalf("it is called %s", id)
	}
	if now := toolstest.Next(t, seen.Running); len(now) != 1 || now[0].Title != "try it" {
		t.Fatalf("shows %+v", now)
	}
	return seen, job
}

func TestAJobCanBeStoppedInTheWindowAndByTheModel(t *testing.T) {
	for name, stop := range map[string]func(toolstest.Watched){
		"window": func(seen toolstest.Watched) { seen.Stop("job1") },
		"model":  func(seen toolstest.Watched) { seen.Say(t, "stop_background", "job1") },
	} {
		synctest.Test(t, func(t *testing.T) {
			seen, job := begin(t)
			stop(seen)
			synctest.Wait()
			if now := toolstest.Next(t, seen.Running); len(now) != 0 || !job.isStopped {
				t.Errorf("%s: stopped is %t, and it still shows %+v", name, job.isStopped, now)
			}
			job.ends(tools.Outcome{Said: "it was interrupted"})
			synctest.Wait()
			if len(seen.News) > 0 {
				t.Errorf("%s: told the user what they did themselves", name)
			}
		})
	}
}

func TestTheEndOfAJobIsToldAndCanBeAskedAbout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		seen, job := begin(t)
		if glance := seen.Glance(t.Context()); !strings.Contains(glance, "job1 (try it) goes on since") {
			t.Errorf("the model sees %q", glance)
		}
		job.ends(tools.Outcome{Said: "all good"})
		if news := toolstest.Next(t, seen.News); news.Title != "try it" || news.Said != "all good" || news.NeedsUser {
			t.Errorf("told %+v", news)
		}
		synctest.Wait()
		if said := seen.Say(t, "check_background", "job1"); !strings.Contains(said, "all good") || !strings.Contains(said, "ended") {
			t.Errorf("the model gets %q", said)
		}
	})
}

func TestAJobThatWaitsForTheUserIsNotOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		seen, job := begin(t)
		job.outcomes <- tools.Outcome{Said: "Which one?", NeedsUser: true}
		if news := toolstest.Next(t, seen.News); !news.NeedsUser || news.Said != "Which one?" {
			t.Errorf("told %+v", news)
		}
		if now := toolstest.Next(t, seen.Running); len(now) != 1 || !now[0].Waits {
			t.Errorf("shows %+v", now)
		}
		job.ends(tools.Outcome{Said: "done"})
		toolstest.Next(t, seen.News)
	})
}

func TestAJobIsOpenedInATerminalFromTheWindowAndByTheModel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		seen, job := begin(t)
		seen.Show("job1")
		if line := strings.Join(toolstest.Next(t, seen.Shown), " "); line != "watch it" {
			t.Errorf("shows %q", line)
		}
		if said := seen.Say(t, "show_background", "job1"); !strings.Contains(said, "open in a terminal") || len(seen.Shown) != 1 {
			t.Errorf("the model gets %q", said)
		}
		job.ends(tools.Outcome{})
	})
}

func TestAnUnknownJobIsExplainedToTheModel(t *testing.T) {
	seen := toolstest.Watch()
	for _, tool := range []string{"check_background", "stop_background", "show_background"} {
		if said := seen.Say(t, tool, "job7"); !strings.Contains(said, "no such job") {
			t.Errorf("%s gave %q", tool, said)
		}
	}
	seen.Show("job7")
	seen.Stop("job7")
}

func TestWhatWasWaitedForIsToldWhileTheJobGoesOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		seen, job := begin(t)
		ask := func(words ...string) string {
			result, err := seen.Use(t.Context(), toolstest.Call(t, tools.TellWhen, map[string]any{"id": "job1", "words": words}), "")
			if err != nil {
				t.Fatal(err)
			}
			return result.Text
		}
		if said := ask(" "); !strings.HasPrefix(said, "Nothing is waited for") {
			t.Errorf("without words: %q", said)
		}
		ask("listening on", "started")
		job.says("Migrating")
		time.Sleep(time.Minute)
		if len(seen.News) > 0 {
			t.Errorf("told too early")
		}
		job.says("Migrating\nServer LISTENING on port 1")
		time.Sleep(time.Minute)
		if news := <-seen.News; news.Said != "Server LISTENING on port 1" || !news.GoesOn {
			t.Errorf("told %+v", news)
		}
		if said := ask("listening"); !strings.HasPrefix(said, "It says so already") {
			t.Errorf("afterwards: %q", said)
		}
		job.ends(tools.Outcome{})
	})
}

func TestEveryJobIsLeftWhenJarvisEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		seen, job := begin(t)
		seen.Close()
		if !job.isLeft {
			t.Error("the job was forgotten")
		}
		job.ends(tools.Outcome{})
	})
}

func TestTheBackgroundKeepsToWhatEveryToolDoes(t *testing.T) {
	toolstest.Check(t, toolstest.Watch())
}

func TestWhatHappenedBeforeAnybodyListenedIsToldAfterwards(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		background, job := tools.NewBackground(nil), &pretendJob{outcomes: make(chan tools.Outcome)}
		background.Keep("try it", job, job.outcomes)
		job.ends(tools.Outcome{Said: "It worked."})
		later := &pretendJob{outcomes: make(chan tools.Outcome)}
		background.KeepUntil(time.Now().Add(time.Hour), "later", later, later.outcomes)
		synctest.Wait()
		shown, told := make(chan []tools.Running, 1), make(chan tools.News, 1)
		background.Watch(func(now []tools.Running) { shown <- now }, func(news tools.News) { told <- news })
		if now, news := <-shown, <-told; len(now) != 1 || now[0].Title != "later" || now[0].Due.IsZero() || news.Said != "It worked." {
			t.Errorf("shown %+v, told %+v", now, news)
		}
		background.Watch(func([]tools.Running) {}, func(tools.News) {})
		later.ends(tools.Outcome{})
	})
}
