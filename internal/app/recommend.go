package app

import (
	"math"
	"time"

	"health-dashboard/internal/model"
)

// clearlyBetter is how far ahead a workout has to score before it is recommended, as a share of its lifts.
const clearlyBetter = 0.2

// recommend picks the best workout for a day with a choice, and says why.
// Lifts for muscles not trained yet this week count for a workout, and those trained yesterday count against it.
// It gives nothing when no workout is clearly better.
func (w *weekPlan) recommend(slot model.WeekSlot) (id, why string) {
	if len(slot.DayIDs) < 2 || len(w.sessions)+len(w.recent) == 0 {
		return "", ""
	}
	week := map[string]bool{}
	for _, s := range w.sessions {
		addTrained(week, s)
	}
	best, second := math.Inf(-1), math.Inf(-1)
	bestTired, secondTired := 0.0, 0.0
	for _, option := range slot.DayIDs {
		muscles := w.muscles(option)
		if len(muscles) == 0 {
			continue
		}
		fresh, tired := 0.0, 0.0
		for _, muscle := range muscles {
			if !week[muscle] {
				fresh += 1 / float64(len(muscles))
			}
			if w.recent[muscle] {
				tired += 1 / float64(len(muscles))
			}
		}
		if score := fresh - tired; score > best {
			id, best, second = option, score, best
			bestTired, secondTired = tired, bestTired
		} else if score > second {
			second, secondTired = score, tired
		}
	}
	if math.IsInf(second, -1) || best-second < clearlyBetter {
		return "", ""
	}
	if bestTired < secondTired {
		return id, "it repeats less of what you trained yesterday"
	}
	return id, "it covers what you have not trained this week"
}

// muscles lists the muscle of every lift in a workout, so one with two lifts counts twice.
func (w *weekPlan) muscles(dayID string) []string {
	day := w.prog.Day(dayID)
	if day == nil {
		return nil
	}
	var out []string
	for _, slot := range day.Slots {
		if ex := w.prog.Exercise(slot.ExerciseID); ex != nil {
			out = append(out, ex.Muscle)
		}
	}
	return out
}

// trainedYesterday lists the muscles worked yesterday, even when that was last week.
func trainedYesterday(sessions []model.Session, now time.Time) map[string]bool {
	yesterday := now.AddDate(0, 0, -1)
	out := map[string]bool{}
	for _, s := range finishedSince(sessions, yesterday) {
		if s.Date == yesterday.Format(time.DateOnly) {
			addTrained(out, s)
		}
	}
	return out
}

// addTrained counts only the lifts that were logged.
func addTrained(muscles map[string]bool, s model.Session) {
	for _, ex := range s.Queue {
		if ex.Status == "done" {
			muscles[ex.Muscle] = true
		}
	}
}
