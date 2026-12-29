package commands

import "testing"

func TestTimersAndRemindersAreUnderstoodByTheirWording(t *testing.T) {
	for sentence, want := range map[string]Command{
		"Set a timer for 10 minutes.":                          {Kind: Remind, Value: "10m0s"},
		"Jarvis, can you set a ten-minute timer please?":       {Kind: Remind, Value: "10m0s"},
		"timer for an hour and a half":                         {Kind: Remind, Value: "1h30m0s"},
		"start a timer for one and a half hours":               {Kind: Remind, Value: "1h30m0s"},
		"set a timer for half an hour":                         {Kind: Remind, Value: "30m0s"},
		"set a timer for a minute":                             {Kind: Remind, Value: "1m0s"},
		"set a timer for 1 hour and 30 minutes":                {Kind: Remind, Value: "1h30m0s"},
		"set a timer for twenty five seconds":                  {Kind: Remind, Value: "25s"},
		"Remind me in 20 minutes to call Mom.":                 {Kind: Remind, Target: "call mom", Value: "20m0s"},
		"remind me to check in with Sam in 5 minutes":          {Kind: Remind, Target: "check in with sam", Value: "5m0s"},
		"remind me to look at the oven at 5 p.m.":              {Kind: Remind, Target: "look at the oven", Value: "17:00"},
		"remind me at 5:30 to leave":                           {Kind: Remind, Target: "leave", Value: "5:30 or 17:30"},
		"remind me at five to leave":                           {Kind: Remind, Target: "leave", Value: "5:00 or 17:00"},
		"remind me at 12 about lunch":                          {Kind: Remind, Target: "lunch", Value: "0:00 or 12:00"},
		"remind me at 17:30 that the shop closes":              {Kind: Remind, Target: "the shop closes", Value: "17:30"},
		"remind me at 5.30 p.m. to leave":                      {Kind: Remind, Target: "leave", Value: "17:30"},
		"remind me to eat at noon":                             {Kind: Remind, Target: "eat", Value: "12:00"},
		"set an alarm for 12 am":                               {Kind: Remind, Value: "0:00"},
		"Wake me up at 7 a.m.":                                 {Kind: Remind, Value: "7:00"},
		"remind me to call mom and then dad at 9 pm, tomorrow": {},
	} {
		if want.Kind == "" {
			expectNotUnderstood(t, sentence)
			continue
		}
		expect(t, sentence, want)
	}
	expect(t, "mute and set a timer for 5 minutes", Command{Kind: ChangeVolume, Value: "mute"}, Command{Kind: Remind, Value: "5m0s"})
}

func TestWhenAReminderIsNotCertainAModelIsAsked(t *testing.T) {
	for _, sentence := range []string{
		"remind me to call mom",
		"remind me to call mom tomorrow at 5 pm",
		"remind me to call mom at 5 pm tomorrow",
		"remind me every day at 9 to stretch",
		"remind me to stretch every hour at 9",
		"remind me to call mom in 10 minutes and again at 5",
		"remind me to buy milk in the shop",
		"remind me to meet Sam at the station",
		"wake me up at 7",
		"set an alarm for 25:00",
		"remind me at 13 pm to leave",
		"remind me at 5:75 to leave",
		"set a timer for ten twenty minutes",
		"set a timer for 10",
		"set a timer for 0 minutes",
		"set a timer for the eggs",
		"set a timer for 10 minutes for the eggs",
	} {
		expectNotUnderstood(t, sentence)
	}
}
