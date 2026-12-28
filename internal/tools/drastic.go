package tools

import (
	"errors"
	"regexp"
)

const (
	warning = "Careful, this could break something or can't be undone. "
	refused = "refused: Jarvis never wipes a disk or a whole home or system folder, not even after a yes"
)

var errRefused = errors.New(refused)

var (
	// drastic is looked for here, because the model that words the question could make a dangerous command sound harmless.
	drastic = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:rm|rmdir|unlink|shred|del|delete|remove|remove-item|uninstall|purge|destroy|drop|truncate|wipe|prune|erase|reset|revert|rollback|force|kill|pkill|killall|stop|deallocate|restart|reboot|shutdown|poweroff|disable|detach|failover|regenerate|swap|scale|abandon|complete|completed|push|merge|publish|deploy|release|apply|chmod|chown|sudo|dd|overwrite)(?:$|[^a-z])|(?:^|\s)-(?:f|rf|fr)(?:\s|$)|[^>&0-9]>[^>&]|\|\s*(?:ba|z)?sh\b`)
	wiping  = regexp.MustCompile(`(?i)\brm\s+(?:-\S+\s+)+["']?(?:/|~|\$\{?HOME\}?|/(?:home|etc|usr|var|bin|boot|lib|opt|root|mnt|mnt/[a-z]))/?\*?["']?(?:\s|;|&|\||$)|\bmkfs|\bwipefs\b|\bdd\b.*\bof=/dev/|>\s*/dev/(?:sd|nvme|vd)|\bformat(?:\.com)?\s+[a-z]:|--no-preserve-root|:\(\)\s*\{`)
)

// asking words the question, with a warning of Jarvis itself when the command looks drastic.
func asking(purpose, exactly string) NeedsYes {
	question := "Shall I " + purpose + "?"
	if drastic.MatchString(exactly) {
		question = warning + question
	}
	return NeedsYes{Question: question, Exactly: exactly}
}
