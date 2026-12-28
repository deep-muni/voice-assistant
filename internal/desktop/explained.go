package desktop

import (
	"fmt"
	"regexp"
)

// Explained is a failure in words that are meant for the user. All others are only for the log.
type Explained string

func (e Explained) Error() string { return string(e) }

// technical failures begin with the name of what went wrong in the desktop helper, such as "IOException: ".
var technical = regexp.MustCompile(`^\w+: `)

func failureOf(action, told string) error {
	if technical.MatchString(told) {
		return fmt.Errorf("desktop helper, %s: %s", action, told)
	}
	return Explained(told)
}
