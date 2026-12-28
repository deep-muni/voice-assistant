package tools

import "regexp"

// onlyReading lists commands that change nothing, whatever follows them. Anything a shell would treat specially, such as
// another command, a variable or a file to write to, is left out, and so is what prints the content of files.
var onlyReading = regexp.MustCompile(`^(?:date(?: \+[\w%:./-]+)?|uptime|whoami|hostname|pwd|nproc|(?:ls|df|free|du|ps|uname|which)(?: [\w./=@%+,: -]+)?|docker (?:ps|images)(?: -a)?|git(?: -C [\w./-]+)? (?:status|branch|log(?: --oneline)?(?: -\d+)?|diff --stat))$`)

func changesNothing(line string) bool { return onlyReading.MatchString(line) }
