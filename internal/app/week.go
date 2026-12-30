package app

import (
	"slices"
	"strings"
	"time"

	"health-dashboard/internal/model"
)

const (
	gymDone   = "done"
	gymMissed = "missed"
	gymToday  = "today"
	gymNext   = "next"
	// gymPassed is a weekday that was already over when its workouts were changed, so nothing was missed.
	gymPassed = "passed"
	kindRun   = "run"
)

// weekPlan is the plan's week next to what has been done of it since Sunday.
type weekPlan struct {
	prog     model.Programme
	now      time.Time
	sessions []model.Session // finished workouts since Sunday, oldest first
	recent   map[string]bool // muscles trained yesterday
	slots    []model.WeekSlot
	days     []model.GymDay // one for each slot
}

// planWeek says what has been done this week, what comes next and why.
// The gym days come from the plan, and each can be done on any day. The week starts on Sunday.
func planWeek(prog model.Programme, sessions []model.Session, now time.Time) (text, focus string, days []model.GymDay) {
	w := weekPlan{prog: prog, now: now, sessions: finishedSince(sessions, now.AddDate(0, 0, -int(now.Weekday())))}
	w.recent = trainedYesterday(sessions, now)
	for _, slot := range prog.Week {
		if len(slot.DayIDs) > 0 {
			w.slots = append(w.slots, slot)
		}
	}
	slices.SortStableFunc(w.slots, func(a, b model.WeekSlot) int { return weekdayIndex(a.Weekday) - weekdayIndex(b.Weekday) })
	if len(w.slots) == 0 {
		return "No gym days in the plan yet.", "", nil
	}
	w.states()
	text, at := w.suggest()
	return text, w.slots[at].Weekday, w.days
}

// states works out the state of each gym day, and which workout suits it best when there is a choice.
func (w *weekPlan) states() {
	done := w.doneOn()
	today := int(w.now.Weekday())
	for i, slot := range w.slots {
		state := gymNext
		switch at := weekdayIndex(slot.Weekday); {
		case done[i] != "":
			state = gymDone
		case at == today:
			state = gymToday
		case at < today && slot.Changed > w.now.AddDate(0, 0, at-today).Format(time.DateOnly):
			state = gymPassed
		case at < today:
			state = gymMissed
		}
		best, _ := w.recommend(slot)
		w.days = append(w.days, model.GymDay{ID: slot.Weekday, Title: slot.Title, DayIDs: slot.DayIDs, Best: best, State: state, DoneOn: done[i]})
	}
}

// doneOn gives the date each gym day was done. A workout planned twice a week
// counts for its own weekday first, then for the first day still open.
func (w *weekPlan) doneOn() []string {
	out := make([]string, len(w.slots))
	for _, s := range w.sessions {
		at := -1
		for i, slot := range w.slots {
			if out[i] != "" || !slices.Contains(slot.DayIDs, s.DayID) {
				continue
			}
			if at < 0 || slot.Weekday == weekdayOf(s.Date) {
				at = i
			}
		}
		if at >= 0 {
			out[at] = s.Date
		}
	}
	return out
}

func (w *weekPlan) suggest() (string, int) {
	first := func(state string) int {
		return slices.IndexFunc(w.days, func(d model.GymDay) bool { return d.State == state })
	}
	today, missed, next := first(gymToday), first(gymMissed), first(gymNext)
	trained := slices.ContainsFunc(w.sessions, func(s model.Session) bool { return s.Date == w.now.Format(time.DateOnly) })
	switch {
	case today >= 0 && trained:
		return "Done for today. " + w.name(today) + " is still to do.", today
	case today >= 0:
		return w.todayText(today, missed), today
	case missed >= 0 && trained:
		return "Done for today. " + w.name(missed) + " is still to do.", missed
	case missed >= 0:
		return "You missed " + w.name(missed) + ". You can do it today.", missed
	case next >= 0 && trained:
		return "Done for today. " + w.name(next) + " is next.", next
	case next >= 0:
		if run := w.run(); run != "" {
			return run + ". No gym today.", next
		}
		return "Rest day. " + w.name(next) + " is there if you want it early.", next
	}
	if first(gymPassed) >= 0 {
		return "Nothing else is planned this week. Rest, or something light.", 0
	}
	return "Every gym day this week is done. Rest, or something light.", 0
}

func (w *weekPlan) todayText(at, missed int) string {
	slot := w.slots[at]
	text := "Gym day. " + slot.Title + "."
	if best, why := w.recommend(slot); best != "" {
		return text + " " + w.prog.Day(best).Title + " suits you best, because " + why + "."
	}
	if missed >= 0 {
		return text + " You also missed " + w.name(missed) + ", so pick either."
	}
	return strings.TrimSpace(text + " " + slot.Detail)
}

// run is today's run, if the plan has one.
func (w *weekPlan) run() string {
	for _, slot := range w.prog.Week {
		if slot.Kind == kindRun && weekdayIndex(slot.Weekday) == int(w.now.Weekday()) {
			return slot.Title
		}
	}
	return ""
}

// name reads like "Wednesday's upper body".
func (w *weekPlan) name(at int) string {
	slot := w.slots[at]
	return capitalise(slot.Weekday) + "'s " + lowerFirst(slot.Title)
}

// finishedSince gives the workouts finished on or after a day, oldest first.
func finishedSince(sessions []model.Session, day time.Time) []model.Session {
	start := day.Format(time.DateOnly)
	var out []model.Session
	for _, s := range sessions {
		if s.Kind == kindWorkout && s.Status == "complete" && s.Date >= start {
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b model.Session) int { return strings.Compare(a.Date, b.Date) })
	return out
}

func weekdayIndex(name string) int {
	for day := time.Sunday; day <= time.Saturday; day++ {
		if strings.EqualFold(day.String(), name) {
			return int(day)
		}
	}
	return -1
}

func weekdayOf(date string) string {
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return ""
	}
	return strings.ToLower(day.Weekday().String())
}

func capitalise(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
