package task

import "time"

// Stats are the numbers shown at the top of the app.
type Stats struct {
	TodayDone, TodayTotal int
	Streak                int
	Week                  [7]int // completions per day, today last
}

// TodayPercent is the completed share of today's tasks, from 0 to 1.
func (s Stats) TodayPercent() float64 {
	if s.TodayTotal == 0 {
		return 0
	}
	return float64(s.TodayDone) / float64(s.TodayTotal)
}

// Stats summarizes the data as of now.
func (d Data) Stats(now time.Time) Stats {
	var s Stats
	today := Day(now)
	perDay := make(map[string]int, len(d.History))
	for day, n := range d.History {
		perDay[day] += n
	}
	for _, t := range d.Tasks {
		if t.Done() {
			perDay[t.DoneDay()]++
		}
		// Today's tasks are those added, due or finished today.
		if Day(t.CreatedAt) == today || (t.Due != nil && t.Due.Date == today) || t.DoneDay() == today {
			s.TodayTotal++
			if t.Done() {
				s.TodayDone++
			}
		}
	}
	// A streak survives until the day is over: before the first completion of
	// today it still counts the days up to yesterday.
	day := today
	if perDay[day] == 0 {
		day = AddDays(day, -1)
	}
	for ; perDay[day] > 0; day = AddDays(day, -1) {
		s.Streak++
	}
	for i := range s.Week {
		s.Week[i] = perDay[AddDays(today, i-6)]
	}
	return s
}
