package voice

import "regexp"

var (
	// noRequest is what people say while they think, or to confirm what they heard.
	noRequest = regexp.MustCompile(`(?i)^\W*(?:(?:m+|h+m+|u+h+|u+m+|a+h+|oh|yeah|yep|yes|ok|okay|right|alright|cool|great|nice)\W*)+$`)
	dismissal = regexp.MustCompile(`(?i)^\W*(?:(?:please|(?:can|could|would|will) you)\W+)*(?:(?:go (?:in|on|to|into)|be (?:in|on)) stand ?by(?: mode)?|stop(?: (?:it|talking|listening))?|quiet|be quiet|shut up|enough|cancel|never ?mind|that's all|that is all|that will be all|goodbye|good bye|bye|go to sleep|stand ?by(?: mode)?|thanks|thank you)(?:\W+(?:jarvis|sir|please|now|bye))*\W*$`)
)

func isNoRequest(sentence string) bool { return noRequest.MatchString(sentence) }

// isDismissal is a request to be left alone.
func isDismissal(request string) bool { return dismissal.MatchString(request) }
