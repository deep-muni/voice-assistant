package tools

import (
	"regexp"
	"slices"
	"strings"
)

// Every part of a command line is known here, or the line needs a yes. The words of a part are joined by wordEnd to be
// checked, with anyFile for each sign outside quotes that a shell replaces by the names of files.
const (
	wordEnd = "\x00"
	anyFile = "\x01"

	// aFile does not begin like an option, and is named completely.
	aFile = `[^\x00\x01-][^\x00\x01]*`
	files = aFile + `(?:\x00` + aFile + `)*`
	lines = `(?:-n\x00?\+?\d+\x00|-\d+\x00)?`
	parts = `(?:\d+(?:,(?:\d+|\$))?p;?)+`
	seeks = `(?:(?:-[ivEFowcnxrRlhHs]+|-[ABCm]\x00?\d+|--(?:include|exclude|exclude-dir)=[^\x00\x01]+)\x00)*` + aFile
)

var (
	// sources begin a line and change nothing.
	sources = map[string]*regexp.Regexp{
		"date": regexp.MustCompile(`^(?:\+[^\x00]*)?$`), "uptime": noWords, "whoami": noWords, "hostname": noWords, "pwd": noWords, "nproc": noWords,
		"echo": anyWords, "ls": anyWords, "df": anyWords, "free": anyWords, "du": anyWords, "ps": anyWords, "uname": anyWords, "which": anyWords, "type": anyWords,
		"alias": regexp.MustCompile(`^[^=]*$`), "find": anyWords, "cd": regexp.MustCompile(`^` + aFile + `$`),
		"docker": regexp.MustCompile(`^(?:ps|images)(?:\x00-a)?$`),
		"git": regexp.MustCompile(`^(?:-C\x00[^\x00]+\x00)?(?:status(?:\x00(?:-s|--short))?|branch(?:\x00-[avr]+)?|remote\x00-v|` +
			`(?:diff|show)(?:\x00(?:--stat|--name-only|--cached|--|` + aFile + `))*|log(?:\x00(?:--oneline|--stat|-\d+|--(?:since|author|format)=[^\x00]*))*)$`),
		"cat": regexp.MustCompile(`^(?:-[nbs]+\x00)?` + files + `$`), "head": regexp.MustCompile(`^` + lines + files + `$`), "tail": regexp.MustCompile(`^` + lines + files + `$`),
		"wc": regexp.MustCompile(`^(?:-[lwcm]+\x00)?` + files + `$`), "sed": regexp.MustCompile(`^-n\x00` + parts + `\x00` + files + `$`),
		"grep": regexp.MustCompile(`^` + seeks + `(?:\x00` + aFile + `)*$`), "stat": regexp.MustCompile(`^` + files + `$`), "realpath": regexp.MustCompile(`^` + files + `$`),
	}
	// filters get what the part before them writes. None may name a file, to read or to write.
	filters = map[string]*regexp.Regexp{
		"grep": regexp.MustCompile(`^(?:-[ivEFowcnx]+\x00)*` + aFile + `$`),
		"head": someLines, "tail": someLines,
		"sed":  regexp.MustCompile(`^-n\x00` + parts + `$`),
		"sort": regexp.MustCompile(`^(?:-[rnuhfV]+(?:\x00|$))*$`),
		"uniq": regexp.MustCompile(`^(?:-[cdu]+)?$`),
		"wc":   regexp.MustCompile(`^(?:-[lwcm]+)?$`),
	}
	noWords   = regexp.MustCompile(`^$`)
	anyWords  = regexp.MustCompile(`(?s)^.*$`)
	someLines = regexp.MustCompile(`^(?:-n\x00?\d+|-\d+)?$`)
	// acting are the parts of find that run, delete or write something.
	acting = regexp.MustCompile(`^-(?:exec|ok|delete|fprint|fls)`)
	// fromFile makes a command read its work from a file, and complain about what is written there.
	fromFile = regexp.MustCompile(`files0`)

	// telling are the commands that show what is in files.
	telling = []string{"cat", "head", "tail", "sed", "grep", "git"}
	// secretFiles hold passwords and keys more often than not. Looking into them needs a yes.
	secretFiles = regexp.MustCompile(`(?i)\.env\b|(?:^|[/:])\.(?:ssh|netrc|aws|azure|kube|gnupg|npmrc|pypirc|docker|pgpass|claude|config/gh)\b|_history\b|secret|credential|passw|shadow|token|` +
		`(?:api|private|access)[_-]?key|id_(?:rsa|dsa|ecdsa|ed25519)|\.(?:key|pem|pfx|p12|jks|keystore|tfstate|tfvars)\b|appsettings|kubeconfig|^/(?:proc|dev|sys)\b`)

	quietly  = regexp.MustCompile(` 2>(?:\s?/dev/null|&1)([\s|;&]|$)`)
	nextLine = regexp.MustCompile(`^(?:&&|\|\||;)`)
)

// ChangesNothing reports whether a line only reads. It is false whenever a line is not understood completely, or could show secrets.
func ChangesNothing(line string) bool {
	all, isPlain := split(quietly.ReplaceAllString(line, " $1"))
	if !isPlain {
		return false
	}
	isTelling, isSecret := false, false
	for _, piped := range all {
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
			isTelling = isTelling || slices.Contains(telling, words[0])
			isSecret = isSecret || slices.ContainsFunc(words, secretFiles.MatchString)
		}
	}
	return !isTelling || !isSecret
}

// split divides a line into commands, those into what is piped, and that into words. It gives up on whatever a shell would
// treat specially, such as a variable, another command inside, or a file to write to.
func split(line string) (all [][][]string, isPlain bool) {
	const special = "$`\\\n\r\x00\x01"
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
			all, piped = append(all, piped), nil
		case c == '|':
			endPart()
		case strings.IndexByte("&<>(){}!#", c) >= 0:
			return nil, false
		case strings.IndexByte("*?[^", c) >= 0:
			word.WriteString(anyFile)
			inWord = true
		default:
			word.WriteByte(c)
			inWord = true
		}
	}
	endPart()
	return append(all, piped), true
}
