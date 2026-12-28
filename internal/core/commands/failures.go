package commands

import (
	"errors"
	"fmt"
	"strings"
)

const mostNamed = 5

// ErrUnknownName means nothing on this computer goes by the name in the request.
var ErrUnknownName = errors.New("nothing here goes by that name")

// ErrNotHere means that this computer can't be controlled in that way.
var ErrNotHere = errors.New("that is not known for this computer")

// WhichOneError means several apps fit the name, so the user has to choose.
type WhichOneError struct{ Apps []string }

func (e WhichOneError) Error() string { return "Which one: " + Listed(e.Apps) + "?" }

// Explained is a failure in words that are meant for the user. All others are only for the log.
type Explained string

func (e Explained) Error() string { return string(e) }

// Listed is how names are said one after another.
func Listed(names []string) string {
	if len(names) > mostNamed {
		return strings.Join(names[:mostNamed], ", ") + fmt.Sprintf(" and %d more", len(names)-mostNamed)
	}
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}
