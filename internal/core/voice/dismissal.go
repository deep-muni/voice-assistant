package voice

import "regexp"

const (
	leadIn  = `(?i)^\W*(?:(?:ok|okay|alright|all right|right|well|so|and|now|thanks|thank you|please|jarvis|you can|you may|(?:can|could|would|will) you)\W+)*`
	alone   = `(?:don't|do not|stop) (?:listen(?:ing)?|talk(?:ing)?|respond(?:ing)?|reply(?:ing)?|answer(?:ing)?)(?: to (?:me|us|anything|this))?|leave me alone`
	leadOut = `(?:\W+(?:` + alone + `|jarvis|sir|please|now|then|for now|bye|thanks|thank you))*\W*$`
)

var (
	// noRequest is what people say while they think, or to confirm what they heard.
	noRequest = regexp.MustCompile(`(?i)^\W*(?:(?:m+|h+m+|u+h+|u+m+|a+h+|oh|yeah|yep|yes|ok|okay|right|alright|cool|great|nice)\W*)+$`)
	hush      = regexp.MustCompile(leadIn + `(?:stop(?: (?:it|talking|listening))?|quiet|be quiet|shut up|` + alone + `|enough|cancel|never ?mind|thanks|thank you)` + leadOut)
	farewell  = regexp.MustCompile(leadIn + `(?:(?:(?:go|be|stay|get|put yourself) (?:back )?(?:in|on|to|into) (?:the )?)?(?:stand|strand|stan)[ -]?by(?: mode)?|good ?bye|bye|bye[ -]?bye|by by|see you(?: later| soon| tomorrow)?|good ?night|go (?:back )?to sleep|that's all|that is all|that will be all|that'll be all)` + leadOut)
)

func isNoRequest(sentence string) bool { return noRequest.MatchString(sentence) }

// isDismissal is a request to be left alone.
func isDismissal(request string) bool { return hush.MatchString(request) || isFarewell(request) }

// isFarewell is a dismissal that deserves a word in return.
func isFarewell(request string) bool { return farewell.MatchString(request) }
