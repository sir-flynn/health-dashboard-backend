package debrief

import (
	"fmt"
	"math"
	"slices"
	"time"

	"health-dashboard/internal/heart"
	"health-dashboard/internal/model"
)

const (
	// points is how many sessions make a trend, and moved is how many beats it has to cover.
	points = 3
	moved  = 8
	// shift is when a different time of day starts to matter to the heart rate.
	shift = 4
	// fewRests is how many gaps it takes to judge the rests.
	fewRests  = 3
	shortRest = 0.7
	slowRest  = 1.5
)

// changes compares each lift with the last time, on the same gym day when there is one.
func changes(s model.Session, sessions []model.Session) []string {
	up, down := moves(s, sessions)
	out := []string{}
	if len(up) > 0 {
		out = append(out, "Up on last time: "+names(up)+".")
	}
	if len(down) > 0 {
		out = append(out, "Down on last time: "+names(down)+".")
	}
	return out
}

func moves(s model.Session, sessions []model.Session) (up, down []string) {
	for _, ex := range s.Queue {
		if ex.Status != done {
			continue
		}
		before := last(ex, s, sessions)
		if before == nil {
			continue
		}
		switch step(*before, ex) {
		case 1:
			up = append(up, ex.Name)
		case -1:
			down = append(down, ex.Name)
		}
	}
	return up, down
}

// last is the lift the last time this gym day came round, because its place in the workout changes the reps.
// A lift that is new to the day is compared with the last time it was done at all.
func last(ex model.SessionExercise, s model.Session, sessions []model.Session) *model.SessionExercise {
	var latest *model.SessionExercise
	for _, other := range sessions { // Newest first.
		if other.Date >= s.Date {
			continue
		}
		for _, was := range other.Queue {
			if was.ExerciseID != ex.ExerciseID || was.Status != done || len(was.ActualSets) == 0 || was.LoadMode != ex.LoadMode {
				continue // A different load mode means the weight was counted differently.
			}
			if other.DayID == s.DayID {
				return &was
			}
			if latest == nil {
				latest = &was
			}
		}
	}
	return latest
}

// step is 1 when the lift went up, -1 when it went down, and 0 when it held. A harder version counts first, then weight, then reps.
// Only as many sets as both have are compared, because reps fall from set to set.
func step(before, now model.SessionExercise) int {
	if before.BaselineStage != now.BaselineStage {
		return sign(float64(now.BaselineStage - before.BaselineStage))
	}
	heavyBefore, setsBefore := best(before)
	heavyNow, setsNow := best(now)
	if change := heavyNow - heavyBefore; math.Abs(change) > slack(now, heavyBefore) {
		return sign(change)
	}
	both := min(len(setsBefore), len(setsNow))
	if both == 0 {
		return 0
	}
	change := 0.0
	for i := range both {
		change += setsNow[i] - setsBefore[i]
	}
	if math.Abs(change)/float64(both) >= 0.5 {
		return sign(change)
	}
	return 0
}

// slack is how far apart two weights can be and still count as the same one.
// Old logs of a stack were a little off its pins, so there it is half the gap between the pins either side.
func slack(ex model.SessionExercise, weight float64) float64 {
	for i := 1; i < len(ex.Weights); i++ {
		if weight < ex.Weights[i] || i == len(ex.Weights)-1 {
			return (ex.Weights[i] - ex.Weights[i-1]) / 2
		}
	}
	return 0.05
}

func sign(v float64) int {
	if v < 0 {
		return -1
	}
	return 1
}

// best is the heaviest weight, and the reps of each set at it. Five seconds of a hold count as one rep.
func best(ex model.SessionExercise) (weight float64, work []float64) {
	for _, set := range ex.ActualSets {
		weight = max(weight, set.WeightKg)
	}
	for _, set := range ex.ActualSets {
		if set.WeightKg == weight {
			work = append(work, float64(set.Reps)+float64(set.Seconds)/5)
		}
	}
	return weight, work
}

// held says whether a session did every lift an earlier one did, with at least as many sets and no less weight,
// and how many of them lost reps.
func held(now, before model.Session) (all bool, down int) {
	for _, was := range before.Queue {
		if was.Status != done {
			continue
		}
		i := slices.IndexFunc(now.Queue, func(ex model.SessionExercise) bool {
			return ex.ExerciseID == was.ExerciseID && ex.Status == done && ex.LoadMode == was.LoadMode && len(ex.ActualSets) >= len(was.ActualSets)
		})
		if i < 0 {
			return false, 0
		}
		if step(was, now.Queue[i]) < 0 {
			if lighter(was, now.Queue[i]) {
				return false, 0
			}
			down++
		}
	}
	return true, down
}

func lighter(before, now model.SessionExercise) bool {
	was, _ := best(before)
	is, _ := best(now)
	return was-is > slack(now, was)
}

// fitter explains a falling heart rate, or returns nothing when less work could be the cause.
func fitter(run []model.Session) string {
	worst := 0
	for _, before := range run[1:] {
		all, down := held(run[0], before)
		if !all {
			return ""
		}
		worst = max(worst, down)
	}
	up, _ := moves(run[0], run[1:])
	switch {
	case worst == 0:
		return " Doing the same work or more at a lower heart rate usually means you are getting fitter."
	case worst == 1 && len(up) > 1:
		return " Nearly every lift held or went up too, which usually means you are getting fitter."
	}
	return ""
}

// trend looks at the average heart rate over the last few sessions of the same gym day.
func trend(s model.Session, sessions []model.Session) []string {
	if s.Heart == nil || s.Heart.Average == 0 {
		return nil
	}
	run := []model.Session{s}
	for _, other := range sessions { // Newest first.
		if other.Date < s.Date && other.DayID == s.DayID && other.Heart != nil && other.Heart.Average > 0 && len(run) < points {
			run = append(run, other)
		}
	}
	if len(run) < points {
		return nil
	}
	now, middle, first := run[0].Heart.Average, run[1].Heart.Average, run[2].Heart.Average
	text := fmt.Sprintf("Your average heart rate on this day has gone %d, %d, %d bpm.", first, middle, now)
	switch {
	case first > middle && middle > now && first-now >= moved && fitter(run) != "":
		text += fitter(run)
	case first < middle && middle < now && now-first >= moved:
		text += " That can mean harder work, shorter rests or building tiredness."
	default:
		return nil
	}
	if differentHours(run) {
		text += " These were at different times of day, which also changes it."
	}
	return []string{text}
}

func differentHours(run []model.Session) bool {
	early, late := 24, 0
	for _, s := range run {
		at, err := time.Parse(time.RFC3339, s.StartedAt)
		if err != nil {
			continue
		}
		early, late = min(early, at.Hour()), max(late, at.Hour())
	}
	return late-early >= shift
}

// rests compares the time between sets with the plan.
func rests(s model.Session) (difference, bool) {
	gaps := heart.Rests(s)
	if len(gaps) < fewRests {
		return difference{}, false
	}
	var taken, planned, ratio []float64
	for _, gap := range gaps {
		taken = append(taken, gap.Taken)
		planned = append(planned, gap.Planned)
		ratio = append(ratio, gap.Taken/gap.Planned)
	}
	text := fmt.Sprintf("You rested about %s between sets, against %s planned.", clock(heart.Median(taken)), clock(heart.Median(planned)))
	switch r := heart.Median(ratio); {
	case r < shortRest:
		return difference{score: matters, harder: true, finding: model.Finding{
			Text: text, Meaning: "Resting for longer is the easiest way to get more reps.", Weight: word(matters),
		}}, true
	case r > slowRest:
		return difference{score: 1, finding: model.Finding{
			Text: text, Meaning: "That does no harm, but the workout takes longer.", Weight: word(1),
		}}, true
	}
	return difference{}, false
}

func clock(seconds float64) string {
	s := int(seconds/5+0.5) * 5
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
