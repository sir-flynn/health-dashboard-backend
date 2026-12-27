package debrief

import (
	"fmt"
	"math"
	"slices"

	"health-dashboard/internal/heart"
	"health-dashboard/internal/model"
	"health-dashboard/internal/run"
)

const (
	// tiredFor is how many seconds a run can still be felt in the legs.
	tiredFor = 36 * 3600
	// further and faster are the shares over the usual run that are worth mentioning.
	further = 0.2
	faster  = 0.05
	// runWeight makes a run that only just counts "May matter".
	runWeight = 1.5
)

var legs = []string{"Quads", "Hamstrings", "Calves"}

// ran mentions the run before a session with leg lifts, but only when it took more out of the legs than usual.
func ran(s model.Session, runs []model.Run) (difference, bool) {
	started, err := heart.ParseTime(s.StartedAt)
	if err != nil || !slices.ContainsFunc(s.Queue, func(ex model.SessionExercise) bool { return ex.Status == done && slices.Contains(legs, ex.Muscle) }) {
		return difference{}, false
	}
	runs = slices.DeleteFunc(slices.Clone(runs), func(r model.Run) bool { return r.End > started })
	at := len(runs) - 1
	if at < enough || started-runs[at].End > tiredFor {
		return difference{}, false
	}
	last, before := runs[at], runs[max(0, at-recent):at]
	middle := func(value func(model.Run) float64) float64 {
		var values []float64
		for _, r := range before {
			values = append(values, value(r))
		}
		return heart.Median(values)
	}
	pace := func(r model.Run) float64 { return float64(r.Seconds) / r.Metres }
	usual := middle(func(r model.Run) float64 { return r.Metres })
	extra := last.Metres/usual - 1
	quicker := 1 - pace(last)/middle(pace)
	text, ratio := "", 0.0
	switch {
	case extra >= further:
		text = fmt.Sprintf("You ran %s shortly before this, %s further than usual.", run.Far(last.Metres, s.Unit), run.Far(last.Metres-usual, s.Unit))
		ratio = extra / further
	case quicker >= faster && extra > -further:
		text = fmt.Sprintf("You ran %s shortly before this, faster than usual.", run.Words(last, s.Unit))
		ratio = quicker / faster
	default:
		return difference{}, false
	}
	score := runWeight * math.Min(ratio, maxRatio)
	return difference{name: "run", score: score, harder: true, finding: model.Finding{Text: text, Meaning: "Tired legs can cost reps on leg lifts.", Weight: word(score)}}, true
}
