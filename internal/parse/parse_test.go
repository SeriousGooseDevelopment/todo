package parse

import (
	"strings"
	"testing"
	"time"

	"github.com/SeriousGooseDevelopment/todo/internal/task"
)

// Wednesday, June 10 2026, 2:30 in the afternoon.
var now = time.Date(2026, 6, 10, 14, 30, 0, 0, time.Local)

// describe writes a result as "title | date time | #tags | !".
func describe(r Result) string {
	s := r.Title
	if r.Due != nil {
		s += " | " + strings.TrimSpace(r.Due.Date+" "+r.Due.Time)
	}
	for _, t := range r.Tags {
		s += " #" + t
	}
	if r.Urgent {
		s += " !"
	}
	return s
}

func TestText(t *testing.T) {
	for in, want := range map[string]string{
		"call mom tomorrow 5pm #family !": "call mom | 2026-06-11 17:00 #family !",
		"buy milk":                        "buy milk",
		"  buy   milk  ":                  "buy milk",

		// Days
		"buy milk today":                 "buy milk | 2026-06-10",
		"Buy milk Tomorrow.":             "Buy milk | 2026-06-11",
		"tomorrow buy milk":              "buy milk | 2026-06-11",
		"call mom, tomorrow":             "call mom | 2026-06-11",
		"party the day after tomorrow":   "party | 2026-06-12",
		"dinner tonight":                 "dinner | 2026-06-10 20:00",
		"dinner tonight at 9pm":          "dinner | 2026-06-10 21:00",
		"gym friday":                     "gym | 2026-06-12",
		"gym wednesday":                  "gym | 2026-06-17",
		"gym this wednesday":             "gym | 2026-06-10",
		"gym next friday":                "gym | 2026-06-19",
		"gym next monday":                "gym | 2026-06-15",
		"plan next week":                 "plan | 2026-06-15",
		"plan next month":                "plan | 2026-07-01",
		"hike this weekend":              "hike | 2026-06-13",
		"hike next weekend":              "hike | 2026-06-20",
		"report due by friday":           "report | 2026-06-12",
		"monday deck by friday":          "monday deck | 2026-06-12",
		"call mom tomorrow about friday": "call mom about friday | 2026-06-11",
		"run friday morning":             "run | 2026-06-12 09:00",
		"run this evening":               "run | 2026-06-10 18:00",
		"in 3 days water plants":         "water plants | 2026-06-13",
		"renew in two weeks":             "renew | 2026-06-24",
		"renew in a month":               "renew | 2026-07-10",
		"check oven in 20 minutes":       "check oven | 2026-06-10 14:50",
		"check oven in 2h":               "check oven | 2026-06-10 16:30",
		"check oven in 10 hours":         "check oven | 2026-06-11 00:30",
		"pay rent on the 1st":            "pay rent | 2026-07-01",
		"pay rent on the 31st":           "pay rent | 2026-07-31",

		// Calendar dates
		"taxes dec 26":            "taxes | 2026-12-26",
		"taxes December 26th":     "taxes | 2026-12-26",
		"taxes 26 dec":            "taxes | 2026-12-26",
		"taxes 26th of december":  "taxes | 2026-12-26",
		"taxes jan 5":             "taxes | 2027-01-05",
		"taxes jan 5, 2028":       "taxes | 2028-01-05",
		"party feb 29":            "party | 2028-02-29",
		"taxes 12/26":             "taxes | 2026-12-26",
		"taxes 12/26/27":          "taxes | 2027-12-26",
		"taxes 2026-12-26 at 9am": "taxes | 2026-12-26 09:00",
		"taxes on 12/26 with Amy": "taxes with Amy | 2026-12-26",

		// Times
		"gym 5pm":                 "gym | 2026-06-10 17:00",
		"gym 5:30 pm":             "gym | 2026-06-10 17:30",
		"gym 5 p.m.":              "gym | 2026-06-10 17:00",
		"gym 9am":                 "gym | 2026-06-11 09:00", // 9am has passed
		"gym 2:30pm":              "gym | 2026-06-11 14:30", // so has this minute
		"gym 12am":                "gym | 2026-06-11 00:00",
		"gym 12pm tomorrow":       "gym | 2026-06-11 12:00",
		"gym 17:45":               "gym | 2026-06-10 17:45",
		"gym at 5":                "gym | 2026-06-10 17:00",
		"gym @5pm":                "gym | 2026-06-10 17:00",
		"gym at 07:15 tomorrow":   "gym | 2026-06-11 07:15",
		"lunch at noon tomorrow":  "lunch | 2026-06-11 12:00",
		"tomorrow gym at 6:15am":  "gym | 2026-06-11 06:15",
		"submit by midnight":      "submit | 2026-06-10 23:59",
		"lunch sat at 1":          "lunch | 2026-06-13 13:00",
		"lunch sun with Amy at 1": "lunch sun with Amy | 2026-06-11 13:00",

		// Tags and urgent
		"fix sink #home #diy":     "fix sink #home #diy",
		"fix sink #Home #home":    "fix sink #home",
		"! fix sink":              "fix sink !",
		"fix sink !!!":            "fix sink !",
		"fix sink #urgent":        "fix sink !",
		"fix sink!":               "fix sink!",
		"answer issue #42":        "answer issue #42",
		"tomorrow #home fix sink": "fix sink | 2026-06-11 #home",

		// Words that only look like dates
		"buy sun cream":            "buy sun cream",
		"wed Amy in style":         "wed Amy in style",
		"buy 1/2 cup sugar":        "buy 1/2 cup sugar",
		"support 24/7":             "support 24/7",
		"read John 3:16":           "read John 3:16",
		"read John 3:16 tomorrow":  "read John | 2026-06-11 15:16",
		"look at 5 houses":         "look at 5 houses",
		"march 10 miles with Joe":  "march 10 miles with Joe",
		"you may 5 times":          "you may 5 times",
		"gym every monday":         "gym every monday",
		"review last friday notes": "review last friday notes",
		"shop black friday deals":  "shop black friday deals",
		"plan weekend trip":        "plan weekend trip",
		"dates feb 31":             "dates feb 31",
		"buy 25:00 clock":          "buy 25:00 clock",

		// Quotes
		`"Read Friday book" tomorrow`: "Read Friday book | 2026-06-11",
		`read "Dune" tomorrow`:        `read "Dune" | 2026-06-11`,
		`read “may 5” notes`:          "read may 5 notes",
		`buy 5" pipe`:                 `buy 5" pipe`,
		`watch \Friday`:               "watch Friday",

		// Nothing left to name the task
		"tomorrow 5pm": " | 2026-06-11 17:00",
		"!":            " !",
		"":             "",

		"bad\x1b[31m\nline": "bad[31m line",
	} {
		if got := describe(Text(in, now)); got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestEndOfMonthAndYear(t *testing.T) {
	for _, c := range []struct{ day, in, want string }{
		{"2026-12-31", "a tomorrow", "2027-01-01"},
		{"2026-01-31", "a in a month", "2026-02-28"},
		{"2028-02-28", "a tomorrow", "2028-02-29"},
		{"2026-12-15", "a next month", "2027-01-01"},
		{"2026-12-25", "a dec 25", "2026-12-25"},
		{"2026-12-25", "a dec 24", "2027-12-24"},
		{"2026-06-14", "a next friday", "2026-06-19"}, // from a sunday
	} {
		at, _ := time.ParseInLocation(task.DateLayout, c.day, time.Local)
		r := Text(c.in, at.Add(12*time.Hour))
		if r.Due == nil || r.Due.Date != c.want {
			t.Errorf("%s on %s: got %v, want %s", c.in, c.day, r.Due, c.want)
		}
	}
}

// Editing must never change a task by itself: the text put in the command bar
// has to parse back to the very same task.
func TestFormatRoundTrip(t *testing.T) {
	titles := []string{
		"call mom", "Read Friday book", "buy sun", "at 5", "tomorrow", "!", "#home", `read "Dune"`,
		`"quoted"`, `say "see you friday" loudly`, `\odd`, "5pm", "John 3:16", "12/26", "may", "by",
		"comma,", "due", "in 3 days", `"`, `" monday`, "gym every", "next", "the 5th", "17:00",
	}
	dues := []*task.Due{
		nil, {Date: "2026-06-10"}, {Date: "2026-06-11", Time: "17:00"}, {Date: "2026-06-09", Time: "09:05"},
		{Date: "2026-12-26"}, {Date: "2025-01-02", Time: "00:00"}, {Date: "2031-02-28", Time: "23:59"},
		{Date: "2026-05-04"}, {Date: "2026-06-13", Time: "12:00"},
	}
	for _, title := range titles {
		for _, due := range dues {
			for _, tags := range [][]string{nil, {"home", "diy"}} {
				for _, urgent := range []bool{false, true} {
					in := task.Task{Title: title, Due: due, Tags: tags, Urgent: urgent}
					text := Format(in, now)
					want := Result{Title: title, Due: due, Tags: tags, Urgent: urgent}
					if got := Text(text, now); !got.equal(want) {
						t.Errorf("%q wrote %q, which reads as %q", describe(want), text, describe(got))
					}
				}
			}
		}
	}
	if got := Format(task.Task{Title: "call mom", Due: dues[2], Tags: []string{"family"}, Urgent: true}, now); got != "call mom tomorrow 5pm #family !" {
		t.Errorf("friendly form is %q", got)
	}
}

func FuzzRoundTrip(f *testing.F) {
	for _, s := range []string{"call mom tomorrow 5pm #family !", `"Read Friday book" sat at 5`, `\a "b`, "due by 1/2"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		r := Text(s, now)
		if r.Title == "" {
			return
		}
		text := Format(r.Task(now), now)
		if got := Text(text, now); !got.equal(r) {
			t.Errorf("%q reads as %q, but its edit text %q reads as %q", s, describe(r), text, describe(got))
		}
	})
}
