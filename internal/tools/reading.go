package tools

import (
	"regexp"
	"slices"
	"strings"
)

// Every part of a command line is known here, or the line needs a yes. The words of a part are joined by wordEnd to be
// checked. What prints the content of files is left out, because it can show secrets.
const wordEnd = "\x00"

var (
	// sources begin a line and change nothing.
	sources = map[string]*regexp.Regexp{
		"date": regexp.MustCompile(`^(?:\+[^\x00]*)?$`), "uptime": noWords, "whoami": noWords, "hostname": noWords, "pwd": noWords, "nproc": noWords,
		"ls": anyWords, "df": anyWords, "free": anyWords, "du": anyWords, "ps": anyWords, "uname": anyWords, "which": anyWords, "type": anyWords,
		"alias": regexp.MustCompile(`^[^=]*$`), "find": anyWords,
		"docker": regexp.MustCompile(`^(?:ps|images)(?:\x00-a)?$`),
		"git": regexp.MustCompile(`^(?:-C\x00[^\x00]+\x00)?(?:status(?:\x00(?:-s|--short))?|branch(?:\x00-[avr]+)?|diff\x00--stat|` +
			`log(?:\x00(?:--oneline|--stat|-\d+|--(?:since|author|format)=[^\x00]*))*)$`),
	}
	// filters get what the part before them writes. None may name a file, to read or to write.
	filters = map[string]*regexp.Regexp{
		"grep": regexp.MustCompile(`^(?:-[ivEFowcnx]+\x00)*[^\x00-][^\x00]*$`),
		"head": someLines, "tail": someLines,
		"sort": regexp.MustCompile(`^(?:-[rnuhfV]+(?:\x00|$))*$`),
		"uniq": regexp.MustCompile(`^(?:-[cdu]+)?$`),
		"wc":   regexp.MustCompile(`^(?:-[lwc]+)?$`),
	}
	noWords   = regexp.MustCompile(`^$`)
	anyWords  = regexp.MustCompile(`(?s)^.*$`)
	someLines = regexp.MustCompile(`^(?:-n\x00?\d+|-\d+)?$`)
	// acting are the parts of find that run, delete or write something.
	acting = regexp.MustCompile(`^-(?:exec|ok|delete|fprint|fls)`)
	// fromFile makes a command read its work from a file, and complain about what is written there.
	fromFile = regexp.MustCompile(`files0`)

	quietly  = regexp.MustCompile(` 2>(?:\s?/dev/null|&1)([\s|;&]|$)`)
	nextLine = regexp.MustCompile(`^(?:&&|\|\||;)`)
)

// changesNothing is false whenever a line is not understood completely.
func changesNothing(line string) bool {
	lines, isPlain := parts(quietly.ReplaceAllString(line, " $1"))
	if !isPlain {
		return false
	}
	for _, piped := range lines {
		for i, words := range piped {
			if len(words) == 0 {
				return false
			}
			known := sources
			if i > 0 {
				known = filters
			}
			allowed, isKnown := known[words[0]]
			if !isKnown || !allowed.MatchString(strings.Join(words[1:], wordEnd)) || slices.ContainsFunc(words, fromFile.MatchString) ||
				words[0] == "find" && slices.ContainsFunc(words, acting.MatchString) {
				return false
			}
		}
	}
	return true
}

// parts splits a line into commands, those into what is piped, and that into words. It gives up on whatever a shell would
// treat specially, such as a variable, another command inside, or a file to write to.
func parts(line string) (lines [][][]string, isPlain bool) {
	const special = "$`\\\n\r\x00"
	var words []string
	var piped [][]string
	var word strings.Builder
	inWord := false
	endWord := func() {
		if inWord {
			words = append(words, word.String())
		}
		word.Reset()
		inWord = false
	}
	endPart := func() { endWord(); piped = append(piped, words); words = nil }
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case strings.IndexByte(special, c) >= 0:
			return nil, false
		case c == '\'' || c == '"':
			length := strings.IndexByte(line[i+1:], c)
			if length < 0 || strings.ContainsAny(line[i+1:i+1+length], special) {
				return nil, false
			}
			word.WriteString(line[i+1 : i+1+length])
			inWord = true
			i += length + 1
		case c == ' ' || c == '\t':
			endWord()
		case nextLine.MatchString(line[i:]):
			i += len(nextLine.FindString(line[i:])) - 1
			endPart()
			lines, piped = append(lines, piped), nil
		case c == '|':
			endPart()
		case strings.IndexByte("&<>(){}!#", c) >= 0:
			return nil, false
		default:
			word.WriteByte(c)
			inWord = true
		}
	}
	endPart()
	return append(lines, piped), true
}
