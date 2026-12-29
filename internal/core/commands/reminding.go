package commands

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Remind has what to remind of as its target, which is empty for a timer or an alarm. Its value is how long from now, such
// as "10m0s", or the time of day, such as "17:00". It is "5:00 or 17:00" when the user did not say which, and
// "17:00 every day" or "9:00 every monday and friday" when it repeats.
const Remind Kind = "remind"

const (
	dayOfWeek = `(?:mon|tues|wednes|thurs|fri|satur|sun)day`
	andDay    = `(?:,|,? and) ` + dayOfWeek
	// eachOf are the days on which something repeats. "On Monday" is only one day, but "on Mondays" is each.
	eachOf = `(daily|every (?:day|weekday|` + dayOfWeek + `(?:` + andDay + `)*)|(?:on|every) (?:weekdays|` + dayOfWeek + `s(?:` + andDay + `s)*))`
)

var (
	// anotherDay is in requests about more than the next time a clock shows something, or more than one time.
	anotherDay = regexp.MustCompile(`\b(?:today|tomorrow|tonight|morning|afternoon|evening|night|every|each|daily|weekly|hourly|again|then|next|(?:mon|tues|wednes|thurs|fri|satur|sun)days?|weeks?|months?|years?)\b`)
	// dotted is a time such as "10.23am", which is how speech is often written down.
	dotted    = regexp.MustCompile(`^(\d{1,2})\.(\d{2})`)
	timeOfDay = regexp.MustCompile(`^(\d{1,2}|[a-z]+)(?:[: ](\d{2}))? ?([ap] ?m)?$`)

	spokenNumbers = map[string]int{
		"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
		"eleven": 11, "twelve": 12, "thirteen": 13, "fourteen": 14, "fifteen": 15, "sixteen": 16, "seventeen": 17, "eighteen": 18, "nineteen": 19,
		"twenty": 20, "thirty": 30, "forty": 40, "fifty": 50, "sixty": 60, "ninety": 90,
	}
	spokenUnits = map[string]time.Duration{
		"second": time.Second, "seconds": time.Second, "sec": time.Second, "secs": time.Second,
		"minute": time.Minute, "minutes": time.Minute, "min": time.Minute, "mins": time.Minute,
		"hour": time.Hour, "hours": time.Hour,
	}
)

// remindingRules leave to a model whatever they are not certain about.
var remindingRules = []rule{
	{regexp.MustCompile(`^remind me ` + eachOf + ` at (.+?) (?:to|that|about) (.+)$`), func(words []string) Command {
		return repeating(words[3], words[2], words[1])
	}},
	{regexp.MustCompile(`^remind me at (.+?) ` + eachOf + ` (?:to|that|about) (.+)$`), func(words []string) Command {
		return repeating(words[3], words[1], words[2])
	}},
	{regexp.MustCompile(`^` + eachOf + ` at (.+?),? remind me (?:to|that|about) (.+)$`), func(words []string) Command {
		return repeating(words[3], words[2], words[1])
	}},
	// "Remind me that the shop opens every day at 9 am" is left out here, because what repeats there may be the shop.
	{regexp.MustCompile(`^remind me (?:to|about) (.+) ` + eachOf + ` at (.+)$`), func(words []string) Command {
		return repeating(words[1], words[3], words[2])
	}},
	{regexp.MustCompile(`^remind me (?:to|about) (.+) at (.+?) ` + eachOf + `$`), func(words []string) Command {
		return repeating(words[1], words[2], words[3])
	}},
	{regexp.MustCompile(`^(?:(?:set|make) (?:an |the |my )?alarm (?:for|at)|wake me(?: up)? at) (.+?) ` + eachOf + `$`), func(words []string) Command {
		return repeating("", words[1], words[2])
	}},
	{regexp.MustCompile(`^(?:(?:set|make) (?:an |the |my )?alarm|wake me(?: up)?) ` + eachOf + ` (?:at|for) (.+)$`), func(words []string) Command {
		return repeating("", words[2], words[1])
	}},
	{regexp.MustCompile(`^(?:(?:set|start|make|create|give me) )?(?:a |an |another )?(?:timer|countdown) (?:for|of) (.+)$`), func(words []string) Command {
		return reminding("", spokenLength(words[1]))
	}},
	{regexp.MustCompile(`^(?:set|start|make|create|give me) (?:a |an |another )?(.+)[ -](?:timer|countdown)$`), func(words []string) Command {
		return reminding("", spokenLength(words[1]))
	}},
	{regexp.MustCompile(`^(?:(?:set|make) (?:an |the |my )?alarm (?:for|at)|wake me(?: up)? at) (.+)$`), func(words []string) Command {
		when := spokenTime(words[1])
		if strings.Contains(when, " or ") {
			return Command{}
		}
		return reminding("", when)
	}},
	{regexp.MustCompile(`^remind me (in|at) (.+?) (?:to|that|about) (.+)$`), func(words []string) Command {
		return reminding(words[3], spokenWhen(words[1], words[2]))
	}},
	{regexp.MustCompile(`^remind me (?:to|that|about) (.+) (in|at) (.+)$`), func(words []string) Command {
		return reminding(words[1], spokenWhen(words[2], words[3]))
	}},
}

func reminding(about, when string) Command {
	if when == "" || anotherDay.MatchString(about) {
		return Command{}
	}
	return Command{Kind: Remind, Target: about, Value: when}
}

// repeating needs to know which half of the day is meant, because the next one is no answer for all the days after it.
func repeating(about, clock, days string) Command {
	clock = spokenTime(clock)
	if clock == "" || strings.Contains(clock, " or ") {
		return Command{}
	}
	if days == "daily" {
		days = "every day"
	}
	_, days, _ = strings.Cut(days, " ")
	return reminding(about, clock+" every "+days)
}

func spokenWhen(word, when string) string {
	if word == "in" {
		return spokenLength(when)
	}
	return spokenTime(when)
}

// spokenLength reads "1 hour and 30 minutes", "half an hour" or "an hour and a half". It is empty for anything else.
func spokenLength(text string) string {
	var total, latest time.Duration
	number, isHalf := 0, false
	words := strings.Fields(strings.ReplaceAll(text, "-", " "))
	for i, word := range words {
		unit, isUnit := spokenUnits[word]
		value, isNumber := spokenNumber(word)
		switch {
		case word == "and":
		case word == "a" || word == "an":
			// The article of "half an hour" and "and a half" is no one.
			if !isHalf && (i+1 == len(words) || words[i+1] != "half") {
				number++
			}
		case word == "half":
			isHalf = true
		case isUnit && (number > 0 || isHalf):
			total += time.Duration(number) * unit
			if isHalf {
				total += unit / 2
			}
			latest, number, isHalf = unit, 0, false
		case isNumber && (number == 0 || number >= 20 && number%10 == 0 && value < 10):
			number += value
		default:
			return ""
		}
	}
	if isHalf {
		total += latest / 2
	}
	if number > 0 || total <= 0 {
		return ""
	}
	return total.String()
}

func spokenNumber(word string) (number int, isNumber bool) {
	if number, isNumber = spokenNumbers[word]; isNumber {
		return number, true
	}
	number, err := strconv.Atoi(word)
	return number, err == nil && number > 0 && number < 1000
}

// spokenTime reads "5 pm", "17:30", "5.30 p.m." or "noon". It is empty for anything else.
func spokenTime(text string) string {
	text = strings.TrimSuffix(strings.ReplaceAll(dotted.ReplaceAllString(text, "$1:$2"), ".", ""), " o'clock")
	switch text {
	case "noon", "midday":
		return "12:00"
	case "midnight":
		return "0:00"
	}
	parts := timeOfDay.FindStringSubmatch(text)
	if parts == nil {
		return ""
	}
	hour, isNumber := spokenNumbers[parts[1]]
	if !isNumber {
		var err error
		if hour, err = strconv.Atoi(parts[1]); err != nil {
			return ""
		}
	}
	minutes, half := cmp.Or(parts[2], "00"), parts[3]
	isTwelve := hour >= 1 && hour <= 12
	switch {
	case hour > 23 || minutes > "59" || half != "" && !isTwelve:
		return ""
	case half != "":
		hour %= 12
		if half[0] == 'p' {
			hour += 12
		}
	case isTwelve && len(parts[1]) > 1 && parts[1][0] == '0', !isTwelve:
	default:
		return fmt.Sprintf("%d:%s or %d:%s", hour%12, minutes, hour%12+12, minutes)
	}
	return fmt.Sprintf("%d:%s", hour, minutes)
}
