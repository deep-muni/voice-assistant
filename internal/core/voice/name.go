package voice

import (
	"regexp"
	"strings"
)

const (
	likenessWithSameInitial  = 0.61
	likenessWithOtherInitial = 0.8
)

var opening = regexp.MustCompile(`(?i)^\W*(?:(?:hey|hay|hang|hi|here|hear|k|ok|okay|uh|um)\b\W*)?([\w']+)\W*`)

// addressed returns what follows the assistant's name, allowing for near misses such as "Javis".
func addressed(text, name string) (request string, isAddressed bool) {
	start := opening.FindStringSubmatchIndex(text)
	if start == nil || !soundsLike(strings.ToLower(text[start[2]:start[3]]), strings.ToLower(name)) {
		return strings.TrimSpace(text), false
	}
	return strings.TrimSpace(text[start[1]:]), true
}

func soundsLike(word, name string) bool {
	if word == "java" || strings.HasPrefix(word, "java'") {
		return false
	}
	required := likenessWithOtherInitial
	if word[0] == name[0] {
		required = likenessWithSameInitial
	}
	return 2*float64(shared(word, name))/float64(len(word)+len(name)) >= required
}

// shared counts the letters in the longest common piece, and in those to the left and right of it.
func shared(a, b string) int {
	longest, inA, inB := 0, 0, 0
	for i := range len(a) {
		for j := range len(b) {
			length := 0
			for i+length < len(a) && j+length < len(b) && a[i+length] == b[j+length] {
				length++
			}
			if length > longest {
				longest, inA, inB = length, i, j
			}
		}
	}
	if longest == 0 {
		return 0
	}
	return longest + shared(a[:inA], b[:inB]) + shared(a[inA+longest:], b[inB+longest:])
}
