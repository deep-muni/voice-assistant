package tools

import (
	"regexp"
	"strings"
)

const (
	longestResult = 12000
	hidden        = "[hidden]"
)

var secrets = []*regexp.Regexp{
	regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(?:-----END [A-Z ]*PRIVATE KEY-----|$)`),
	regexp.MustCompile(`\beyJ[\w-]{8,}\.[\w-]{8,}(?:\.[\w-]*)?`),
	regexp.MustCompile(`\b(?:gh[pousr]_\w{20,}|sk-[\w-]{20,}|xox[abprs]-[\w-]{10,}|AKIA[0-9A-Z]{16})`),
	regexp.MustCompile(`[A-Za-z0-9+/]{86}==`),
	// Bank cards and social security numbers.
	regexp.MustCompile(`\b(?:\d{4}[ -]){3}\d{4}\b`),
	regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`),
}

// The name stays visible, so it is clear what was hidden.
var namedSecrets = regexp.MustCompile(`(?i)([\w.-]*(?:password|passwd|pwd|secret|token|api[ _-]?key|access[ _-]?key|account[ _-]?key|shared[_-]?access[_-]?signature|connection[_-]?string|\bsig)[\w.-]*"?\s*[:=]\s*)("(?:[^"\\]|\\.)+"|'[^']+'|[^\s,;&"'}]+)`)

// Presentable hides passwords, keys and tokens, and shortens what is too long for a model to read quickly.
func Presentable(text string) string {
	text = withoutSecrets(text)
	if len(text) > longestResult {
		return text[:longestResult] + "\n[the rest was left out]"
	}
	return text
}

// newest is like Presentable, but keeps the end, which is what matters while something runs or when it failed.
func newest(text string) string {
	text = withoutSecrets(text)
	if extra := len(text) - longestResult; extra > 0 {
		return "[what came before was left out]\n" + strings.ToValidUTF8(text[extra:], "")
	}
	return text
}

// HoldsSecret reports whether there is something in the text that Presentable hides.
func HoldsSecret(text string) bool { return withoutSecrets(text) != text }

func withoutSecrets(text string) string {
	for _, secret := range secrets {
		text = secret.ReplaceAllString(text, hidden)
	}
	return namedSecrets.ReplaceAllString(text, "${1}"+hidden)
}
