package parse

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/SeriousGooseDevelopment/todo/internal/task"
)

// match is a possible date or time in words[start:end]. Some words are only
// sometimes dates ("sun", "1/2", "at 5"). Those are weak: they count only in a
// telling position, so that "buy sun cream" stays as it is.
type match struct {
	start, end int
	date, time string
	weak       bool
	notAtEnd   bool     // weak, and the end of the line is not enough either
	preps      []string // prepositions that make a weak match count
	prep       string   // the preposition found in front, if any
	ok         bool
}

var (
	weekdays = map[string]time.Weekday{
		"sunday": 0, "monday": 1, "tuesday": 2, "wednesday": 3, "thursday": 4, "friday": 5, "saturday": 6,
		"sun": 0, "mon": 1, "tue": 2, "tues": 2, "wed": 3, "thu": 4, "thur": 4, "thurs": 4, "fri": 5, "sat": 6,
	}
	wordlike = []string{"sun", "mon", "wed", "sat"}
	months   = map[string]time.Month{
		"january": 1, "february": 2, "march": 3, "april": 4, "may": 5, "june": 6, "july": 7,
		"august": 8, "september": 9, "october": 10, "november": 11, "december": 12,
		"jan": 1, "feb": 2, "mar": 3, "apr": 4, "jun": 6, "jul": 7, "aug": 8,
		"sep": 9, "sept": 9, "oct": 10, "nov": 11, "dec": 12,
	}
	partOfDay = map[string]string{
		"morning": "09:00", "afternoon": "14:00", "evening": "18:00", "night": "20:00",
	}
	numbers = map[string]int{
		"a": 1, "an": 1, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5,
		"six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
	}

	datePreps = []string{"on", "by", "due", "before", "at", "@", "for"}
	timePreps = []string{"at", "@", "by", "before", "for"}
	// "every monday", "last friday" and "black friday" are not deadlines.
	blockers = []string{"every", "each", "last", "since", "black", "good", "cyber"}

	clockRE    = regexp.MustCompile(`^(@?)(\d{1,2})(?::(\d{2}))?([ap]m)?$`)
	ordinalRE  = regexp.MustCompile(`^(\d{1,2})(st|nd|rd|th)?$`)
	numericRE  = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})(?:/(\d{2}|\d{4}))?$`)
	durationRE = regexp.MustCompile(`^(\d{1,4})([a-z]+)$`)
)

// findDue picks the deadline out of the words and marks the words it used.
func findDue(words []token, now time.Time) (*task.Due, []bool) {
	used := make([]bool, len(words))
	p := &finder{words: words, now: now}
	var ms []match
	for i := 0; i < len(words); {
		m, found := p.dateAt(i)
		if !found {
			m, found = p.timeAt(i)
		}
		if !found || p.blocked(i) {
			i++
			continue
		}
		ms = append(ms, p.takePrep(m))
		i = m.end
	}
	settle(ms, len(words))

	var date, clock *match
	for i := range ms {
		m := &ms[i]
		// "monday deck by friday" is due on friday.
		if m.ok && m.date != "" && (date == nil || date.prep == "" && slices.Contains([]string{"by", "due", "before"}, m.prep)) {
			date = m
		}
	}
	for i := range ms {
		m := &ms[i]
		if !m.ok || m.date != "" || m.time == "" {
			continue
		}
		if clock == nil || date != nil && !touch(*clock, *date) && touch(*m, *date) {
			clock = m
		}
	}
	if date == nil && clock == nil {
		return nil, used
	}

	var due task.Due
	if clock != nil {
		due.Time = clock.time
		mark(used, *clock)
	}
	if date != nil {
		due.Date = date.date
		if due.Time == "" {
			due.Time = date.time
		}
		mark(used, *date)
	} else {
		// A time on its own means the next time the clock shows it.
		due.Date = task.Day(now)
		if due.Time <= now.Format(task.TimeLayout) {
			due.Date = task.AddDays(due.Date, 1)
		}
	}
	return &due, used
}

func mark(used []bool, m match) {
	for i := m.start; i < m.end; i++ {
		used[i] = true
	}
}

func touch(a, b match) bool { return a.end == b.start || b.end == a.start }

// settle decides which weak matches count. Accepting one can support its
// neighbor ("sat at 5"), so repeat until nothing changes.
func settle(ms []match, n int) {
	for changed := true; changed; {
		changed = false
		for i := range ms {
			m := &ms[i]
			if m.ok {
				continue
			}
			ok := !m.weak || slices.Contains(m.preps, m.prep) || m.end == n && !m.notAtEnd
			for j := range ms {
				ok = ok || j != i && ms[j].ok && touch(*m, ms[j])
			}
			if ok {
				m.ok, changed = true, true
			}
		}
	}
}

type finder struct {
	words []token
	now   time.Time
}

// at returns the normalized word i, or "" if there is none to interpret.
func (p *finder) at(i int) string {
	if i < 0 || i >= len(p.words) || p.words[i].lit {
		return ""
	}
	return p.words[i].norm
}

func (p *finder) blocked(i int) bool { return slices.Contains(blockers, p.at(i-1)) }

// takePrep extends a match over the preposition in front of it.
func (p *finder) takePrep(m match) match {
	preps := datePreps
	if m.date == "" {
		preps = timePreps
	}
	for range 2 { // "due by friday"
		w := p.at(m.start - 1)
		if w == "" || !slices.Contains(preps, w) {
			break
		}
		if m.prep == "" || m.prep == "on" {
			m.prep = w
		}
		m.start--
	}
	return m
}

func (p *finder) dateAt(i int) (match, bool) {
	today := task.Day(p.now)
	w, next := p.at(i), p.at(i+1)
	hit := func(n int, date string) (match, bool) {
		m := match{start: i, end: i + n, date: date}
		if t, ok := partOfDay[p.at(m.end)]; ok { // "friday night"
			m.time = t
			m.end++
		}
		return m, true
	}
	weak := func(m match, preps ...string) (match, bool) {
		// "sat morning" is clear enough by itself.
		m.weak, m.preps = m.time == "", preps
		return m, true
	}

	switch w {
	case "":
		return match{}, false
	case "today":
		return hit(1, today)
	case "tonight":
		return match{start: i, end: i + 1, date: today, time: "20:00"}, true
	case "tomorrow", "tmr", "tmrw":
		return hit(1, task.AddDays(today, 1))
	case "the", "day":
		j := i
		if w == "the" {
			j++
		}
		if p.at(j) == "day" && p.at(j+1) == "after" && p.at(j+2) == "tomorrow" {
			return hit(j+3-i, task.AddDays(today, 2))
		}
		if w == "the" {
			if m := ordinalRE.FindStringSubmatch(next); m != nil && m[2] != "" {
				if date, ok := p.nextDayOfMonth(atoi(m[1])); ok {
					d, _ := hit(2, date)
					d.notAtEnd = true
					return weak(d, "on", "by", "due", "before")
				}
			}
		}
	case "this":
		if t, ok := partOfDay[next]; ok {
			return match{start: i, end: i + 2, date: today, time: t}, true
		}
		if next == "weekend" {
			return hit(2, p.weekday(time.Saturday, true))
		}
		if wd, ok := weekdays[next]; ok {
			return hit(2, p.weekday(wd, true))
		}
	case "next":
		monday := p.weekday(time.Monday, false)
		switch next {
		case "week":
			return hit(2, monday)
		case "weekend":
			return hit(2, task.AddDays(monday, 5))
		case "month":
			first := time.Date(p.now.Year(), p.now.Month()+1, 1, 0, 0, 0, 0, time.UTC)
			return hit(2, task.Day(first))
		}
		// "next friday" is the friday of next week.
		if wd, ok := weekdays[next]; ok {
			return hit(2, task.AddDays(monday, (int(wd)+6)%7))
		}
	case "weekend":
		m, _ := hit(1, p.weekday(time.Saturday, true))
		return weak(m, "by", "due", "before")
	case "in":
		return p.durationAt(i)
	}

	if wd, ok := weekdays[w]; ok {
		m, _ := hit(1, p.weekday(wd, false))
		if slices.Contains(wordlike, w) {
			return weak(m, "by", "due", "before")
		}
		return m, true
	}
	if mon, ok := months[w]; ok {
		if d := ordinalRE.FindStringSubmatch(next); d != nil {
			n, year := 2, 0
			if y := p.at(i + 2); len(y) == 4 && atoi(y) >= 2000 && atoi(y) < 2100 {
				n, year = 3, atoi(y)
			}
			if date, ok := p.monthDay(year, mon, atoi(d[1])); ok {
				m, _ := hit(n, date)
				if (w == "may" || w == "march" || w == "mar") && year == 0 { // "march 10 miles"
					return weak(m, datePreps...)
				}
				return m, true
			}
		}
		return match{}, false
	}
	if d := ordinalRE.FindStringSubmatch(w); d != nil {
		n := 1
		if next == "of" {
			n = 2
		}
		if mon, ok := months[p.at(i+n)]; ok {
			n++
			year := 0
			if y := p.at(i + n); len(y) == 4 && atoi(y) >= 2000 && atoi(y) < 2100 {
				year = atoi(y)
				n++
			}
			if date, ok := p.monthDay(year, mon, atoi(d[1])); ok {
				m, _ := hit(n, date)
				return weak(m, datePreps...)
			}
		}
		return match{}, false
	}
	if t, err := time.Parse(task.DateLayout, w); err == nil {
		return hit(1, task.Day(t))
	}
	if d := numericRE.FindStringSubmatch(w); d != nil {
		year := 0
		if d[3] != "" {
			if year = atoi(d[3]); year < 100 {
				year += 2000
			}
		}
		if date, ok := p.monthDay(year, time.Month(atoi(d[1])), atoi(d[2])); ok {
			m, _ := hit(1, date)
			if year != 0 {
				return m, true
			}
			return weak(m, datePreps...)
		}
	}
	return match{}, false
}

// durationAt reads "in 3 days", "in an hour" and "in 20min".
func (p *finder) durationAt(i int) (match, bool) {
	w := p.at(i + 1)
	n, unit, end := 0, "", i+3
	if d := durationRE.FindStringSubmatch(w); d != nil {
		n, unit, end = atoi(d[1]), d[2], i+2
	} else {
		var ok bool
		if n, ok = numbers[w]; !ok {
			var err error
			if n, err = strconv.Atoi(w); err != nil || n < 0 || n > 9999 {
				return match{}, false
			}
		}
		unit = p.at(i + 2)
		if len(unit) == 1 { // "in 5 m" is too vague
			return match{}, false
		}
	}
	m := match{start: i, end: end}
	today := task.Day(p.now)
	switch strings.TrimSuffix(unit, "s") {
	case "m", "min", "minute":
		t := p.now.Add(time.Duration(n) * time.Minute)
		m.date, m.time = task.Day(t), t.Format(task.TimeLayout)
	case "h", "hr", "hour":
		t := p.now.Add(time.Duration(n) * time.Hour)
		m.date, m.time = task.Day(t), t.Format(task.TimeLayout)
	case "d", "day":
		m.date = task.AddDays(today, n)
	case "w", "week":
		m.date = task.AddDays(today, 7*n)
	case "month":
		first := time.Date(p.now.Year(), p.now.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
		// "in a month" from January 31 is the last day of February.
		last := first.AddDate(0, 1, -1).Day()
		m.date = task.Day(first.AddDate(0, 0, min(p.now.Day(), last)-1))
	default:
		return match{}, false
	}
	return m, true
}

func (p *finder) timeAt(i int) (match, bool) {
	w := p.at(i)
	switch w {
	case "":
		return match{}, false
	case "noon":
		return match{start: i, end: i + 1, time: "12:00", weak: true, preps: timePreps}, true
	case "midnight": // the end of that day, not its first minute
		return match{start: i, end: i + 1, time: "23:59", weak: true, preps: timePreps}, true
	}
	c := clockRE.FindStringSubmatch(strings.ReplaceAll(strings.ReplaceAll(w, "p.m", "pm"), "a.m", "am"))
	if c == nil {
		return match{}, false
	}
	hour, minute, half, n := atoi(c[2]), atoi(c[3]), c[4], 1
	if half == "" {
		switch p.at(i + 1) { // "5 pm"
		case "am", "a.m":
			half, n = "am", 2
		case "pm", "p.m":
			half, n = "pm", 2
		}
	}
	m := match{start: i, end: i + n}
	if minute > 59 || hour > 23 {
		return match{}, false
	}
	if half != "" {
		if hour < 1 || hour > 12 {
			return match{}, false
		}
		hour %= 12
		if half == "pm" {
			hour += 12
		}
	} else {
		marked := c[1] == "@" || p.at(i-1) == "at" || p.at(i-1) == "@"
		m.weak = true
		if c[3] == "" { // a bare "5" needs "at" and a telling position
			if !marked {
				return match{}, false
			}
		} else {
			m.preps = []string{"at", "@", "by", "before"}
			// "17:00" ends a line as a time, but "John 3:16" does not.
			m.notAtEnd = hour < 13 && !marked
		}
		if hour >= 1 && hour <= 7 && c[2][0] != '0' {
			hour += 12 // "at 5" is in the afternoon
		}
	}
	m.time = fmt.Sprintf("%02d:%02d", hour, minute)
	return m, true
}

// weekday returns the next such day after today, or today itself if allowed.
func (p *finder) weekday(wd time.Weekday, orToday bool) string {
	n := (int(wd) - int(p.now.Weekday()) + 7) % 7
	if n == 0 && !orToday {
		n = 7
	}
	return task.AddDays(task.Day(p.now), n)
}

// monthDay returns the given date. Without a year it is the next such day.
func (p *finder) monthDay(year int, mon time.Month, day int) (string, bool) {
	if year != 0 {
		return validDate(year, mon, day)
	}
	for y := p.now.Year(); y <= p.now.Year()+8; y++ { // 8 years reach any Feb 29
		if s, ok := validDate(y, mon, day); ok && s >= task.Day(p.now) {
			return s, true
		}
	}
	return "", false
}

func (p *finder) nextDayOfMonth(day int) (string, bool) {
	for i := range 12 {
		first := time.Date(p.now.Year(), p.now.Month()+time.Month(i), 1, 0, 0, 0, 0, time.UTC)
		if s, ok := validDate(first.Year(), first.Month(), day); ok && s >= task.Day(p.now) {
			return s, true
		}
	}
	return "", false
}

func validDate(y int, m time.Month, d int) (string, bool) {
	t := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return task.Day(t), t.Month() == m && t.Day() == d && y == t.Year()
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
