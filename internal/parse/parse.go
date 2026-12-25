// Package parse turns "call mom tomorrow 5pm #family !" into a task.
package parse

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/SeriousGooseDevelopment/todo/internal/task"
)

// Result is what was understood from a line of text.
type Result struct {
	Title  string
	Tags   []string
	Urgent bool
	Due    *task.Due
}

// Apply copies the result onto a task.
func (r Result) Apply(t *task.Task) {
	t.Title, t.Tags, t.Urgent, t.Due = r.Title, slices.Clone(r.Tags), r.Urgent, r.Due
}

// Task builds a new task from the result.
func (r Result) Task(now time.Time) task.Task {
	t := task.Task{ID: task.NewID(), CreatedAt: now}
	r.Apply(&t)
	return t
}

func (r Result) equal(o Result) bool {
	sameDue := r.Due == nil && o.Due == nil ||
		r.Due != nil && o.Due != nil && *r.Due == *o.Due
	return r.Title == o.Title && r.Urgent == o.Urgent && sameDue && slices.Equal(r.Tags, o.Tags)
}

// token is one word of the input.
type token struct {
	raw  string // as it will appear in the title
	norm string // lower case, without trailing punctuation
	lit  bool   // quoted or escaped: never interpreted
}

var tagRE = regexp.MustCompile(`^#(\p{L}[\p{L}\p{N}_-]*)$`)

// Text parses a line. Words that are not understood stay in the title.
// "Quoted words" and \escaped words are always taken literally.
func Text(s string, now time.Time) Result {
	var r Result
	var words []token
	for _, t := range tokenize(s, now) {
		if t.lit {
			words = append(words, t)
			continue
		}
		if strings.Trim(t.raw, "!") == "" {
			r.Urgent = true
			continue
		}
		if m := tagRE.FindStringSubmatch(strings.TrimRight(t.raw, ".,;:")); m != nil {
			tag := strings.ToLower(m[1])
			if tag == "urgent" {
				r.Urgent = true
			} else if !slices.Contains(r.Tags, tag) {
				r.Tags = append(r.Tags, tag)
			}
			continue
		}
		words = append(words, t)
	}
	var used []bool
	r.Due, used = findDue(words, now)
	var title []string
	for i, w := range words {
		if used[i] {
			continue
		}
		if !w.lit && i+1 < len(words) && used[i+1] {
			w.raw = strings.TrimRight(w.raw, ",;") // "call mom, tomorrow"
		}
		if w.raw != "" {
			title = append(title, w.raw)
		}
	}
	r.Title = strings.Join(title, " ")
	return r
}

func tokenize(s string, now time.Time) []token {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r):
			return -1
		case r == '“' || r == '”':
			return '"'
		}
		return r
	}, s)
	fields := strings.Fields(s)
	var out []token
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if len(f) > 1 && f[0] == '\\' {
			out = append(out, token{raw: f[1:], lit: true})
			continue
		}
		if f[0] == '"' {
			if j := closingQuote(fields, i); j >= 0 {
				quoted := strings.Join(fields[i:j+1], " ")
				inner := strings.TrimSpace(quoted[1 : len(quoted)-1])
				// Drop the quotes only if they were needed to protect the
				// words: read "Dune" keeps them, "Read Friday book" does not.
				if inner != "" {
					if !Text(inner, now).equal(Result{Title: inner}) {
						quoted = inner
					}
					for _, w := range strings.Fields(quoted) {
						out = append(out, token{raw: w, lit: true})
					}
					i = j
					continue
				}
			}
		}
		out = append(out, token{raw: f, norm: strings.TrimRight(strings.ToLower(f), ".,;:")})
	}
	return out
}

func closingQuote(fields []string, i int) int {
	for j := i; j < len(fields); j++ {
		if strings.HasSuffix(fields[j], `"`) && (j > i || len(fields[j]) > 1) {
			return j
		}
	}
	return -1
}

// Format writes a task back as text that parses to the same task, for editing.
func Format(t task.Task, now time.Time) string {
	want := Result{Title: t.Title, Tags: t.Tags, Urgent: t.Urgent, Due: t.Due}
	var last string
	for _, title := range []string{t.Title, `"` + t.Title + `"`, escape(t.Title)} {
		for _, due := range dueTexts(t.Due, now) {
			parts := []string{title}
			if due != "" {
				parts = append(parts, due)
			}
			for _, tag := range t.Tags {
				parts = append(parts, "#"+tag)
			}
			if t.Urgent {
				parts = append(parts, "!")
			}
			last = strings.Join(parts, " ")
			if Text(last, now).equal(want) {
				return last
			}
		}
	}
	return last
}

func escape(title string) string {
	words := strings.Fields(title)
	for i, w := range words {
		words[i] = `\` + w
	}
	return strings.Join(words, " ")
}

// dueTexts lists ways to write a deadline, friendliest first.
func dueTexts(d *task.Due, now time.Time) []string {
	if d == nil {
		return []string{""}
	}
	day, err := time.Parse(task.DateLayout, d.Date)
	if err != nil {
		return []string{d.Date}
	}
	var out []string
	switch d.Date {
	case task.Day(now):
		out = append(out, "today")
	case task.AddDays(task.Day(now), 1):
		out = append(out, "tomorrow")
	}
	out = append(out, strings.ToLower(day.Format("Jan 2")), strings.ToLower(day.Format("Jan 2 2006")), d.Date)
	if d.Time != "" {
		for i := range out {
			out[i] += " " + task.ClockLabel(d.Time)
		}
	}
	return out
}
