package debrief

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"health-dashboard/internal/heart"
	"health-dashboard/internal/model"
)

const (
	// enough is how many earlier sessions it takes to know what is usual, and recent is how many to look back.
	enough = 3
	recent = 10
	// maxRatio stops one extreme reading from outranking a measure that matters more.
	maxRatio = 2

	matters   = 3.0
	mayMatter = 1.5
	pullUp    = "pull-up"
	done      = "done"
	sleep     = "sleep"
	resting   = "resting"
	recovery  = "recovery"
)

// factor is one thing that can explain a session. Weight is how much the evidence says it matters.
type factor struct {
	name   string
	weight float64
	// notable is the smallest difference worth mentioning.
	notable float64
	// sameDay compares only with the same gym day, because days differ in how hard they are.
	sameDay bool
	// supporting factors are only shown beside a stronger one.
	supporting bool
	value      func(model.HeartSummary) float64
	// harder is the direction that makes a session harder: 1 for more, -1 for less, 0 for neither.
	harder float64
	text   func(value, diff float64) string
	more   string
	less   string
}

var factors = []factor{
	{
		name: sleep, weight: 3, notable: 60,
		value: func(h model.HeartSummary) float64 { return float64(h.SleepMin) }, harder: -1,
		text: func(v, d float64) string {
			return fmt.Sprintf("You slept %s, %s than usual", duration(v), apart(duration, d, "more", "less"))
		},
		more: "A good night helps most with the later sets.",
		less: "Short sleep tends to cost reps, more so later in the day.",
	},
	{
		name: recovery, weight: 3, notable: 8, sameDay: true,
		value: func(h model.HeartSummary) float64 { return float64(h.Recovery) }, harder: -1,
		text: func(v, d float64) string {
			return fmt.Sprintf("Your heart rate dropped %s between sets, %s than usual for this day", bpm(v), apart(bpm, d, "more", "less"))
		},
		more: "You were recovering well.",
		less: "The rests may have been too short for the work.",
	},
	{
		weight: 2, notable: 8, sameDay: true,
		value: func(h model.HeartSummary) float64 { return float64(h.Average) }, harder: 1,
		text: func(v, d float64) string {
			return fmt.Sprintf("Your heart rate averaged %s, %s than usual for this day", bpm(v), apart(bpm, d, "higher", "lower"))
		},
		more: "The same work took more out of you, or the rests were shorter.",
		less: "The work was easier on you, or the rests were longer.",
	},
	{
		name: resting, weight: 1, notable: 5,
		value: func(h model.HeartSummary) float64 { return float64(h.RestingBPM) }, harder: 1,
		text: func(v, d float64) string {
			return fmt.Sprintf("Your resting heart rate was %s, %s than usual", bpm(v), apart(bpm, d, "higher", "lower"))
		},
		more: "It can mean tiredness, stress or a cold coming. On its own it says little.",
		less: "Usually a sign of being rested. On its own it says little.",
	},
	{
		weight: 0.5, notable: 10, sameDay: true, supporting: true,
		value: func(h model.HeartSummary) float64 { return float64(h.Minutes) },
		text: func(v, d float64) string {
			return fmt.Sprintf("The session took %s, %s than usual", duration(v), apart(duration, d, "longer", "shorter"))
		},
		more: "Longer rests or waiting for machines.",
		less: "Less rest between sets, or fewer sets.",
	},
	{
		weight: 0.5, notable: 60, sameDay: true, supporting: true,
		value: func(h model.HeartSummary) float64 { return float64(h.Kcal) },
		text: func(v, d float64) string {
			return fmt.Sprintf("The watch estimated %s, %s than usual", kcal(v), apart(kcal, d, "more", "less"))
		},
		more: "Only a rough guide for lifting.",
		less: "Only a rough guide for lifting.",
	},
}

func bodyWeight(unit string) factor {
	mass := func(v float64) string { return BodyWeight(v, unit) }
	return factor{
		weight: 1.5, notable: 1,
		value: func(h model.HeartSummary) float64 { return h.BodyKg }, harder: 1,
		text: func(v, d float64) string {
			return fmt.Sprintf("You weighed %s, %s than usual", mass(v), apart(mass, d, "more", "less"))
		},
		more: "Pull-ups are harder at the same strength.",
		less: "Pull-ups are easier at the same strength.",
	}
}

// differences lists what was unusual about a session, most important first.
func differences(s model.Session, sessions []model.Session, runs []model.Run) []difference {
	var found []difference
	if d, ok := ran(s, runs); ok {
		found = append(found, d)
	}
	rest, rested := rests(s)
	if rested {
		found = append(found, rest)
	}
	if s.Heart != nil {
		use := slices.Clone(factors)
		if slices.ContainsFunc(s.Queue, func(ex model.SessionExercise) bool { return ex.ExerciseID == pullUp && ex.Status == done }) {
			use = append(use, bodyWeight(s.Unit))
		}
		for _, f := range use {
			if d, ok := f.compare(s, sessions); ok {
				if d.name == recovery && d.harder && rested && !rest.harder {
					d.finding.Meaning = "That was with long rests, so the work itself took a lot out of you."
				}
				found = append(found, d)
			}
		}
	}
	slices.SortStableFunc(found, func(a, b difference) int { return cmp.Compare(b.score, a.score) })
	return found
}

type difference struct {
	name               string
	score              float64
	harder, supporting bool
	finding            model.Finding
}

// compare says how far one measure is from usual, when that is far enough to mention.
func (f factor) compare(s model.Session, sessions []model.Session) (difference, bool) {
	value := f.value(*s.Heart)
	usual, ok := f.usual(s, sessions)
	diff := value - usual
	if value == 0 || !ok || math.Abs(diff) < f.notable {
		return difference{}, false
	}
	meaning := f.more
	if diff < 0 {
		meaning = f.less
	}
	score := f.weight * min(math.Abs(diff)/f.notable, maxRatio)
	return difference{
		name: f.name, score: score, harder: diff*f.harder > 0, supporting: f.supporting,
		finding: model.Finding{Text: f.text(value, diff) + ".", Meaning: meaning, Weight: word(score)},
	}, true
}

func word(score float64) string {
	switch {
	case score >= matters:
		return "Matters most"
	case score >= mayMatter:
		return "May matter"
	}
	return "Minor"
}

// usual is the middle value of the sessions before this one.
func (f factor) usual(s model.Session, sessions []model.Session) (float64, bool) {
	var values []float64
	for _, other := range sessions { // Newest first.
		if other.Heart == nil || other.ID == s.ID || other.Date >= s.Date || f.sameDay && other.DayID != s.DayID {
			continue
		}
		if v := f.value(*other.Heart); v > 0 && len(values) < recent {
			values = append(values, v)
		}
	}
	if len(values) < enough {
		return 0, false
	}
	return heart.Median(values), true
}

func apart(show func(float64) string, diff float64, more, less string) string {
	if diff < 0 {
		return show(-diff) + " " + less
	}
	return show(diff) + " " + more
}

func duration(minutes float64) string {
	m := int(minutes + 0.5)
	switch {
	case m < 60:
		return fmt.Sprintf("%d min", m)
	case m%60 == 0:
		return fmt.Sprintf("%d h", m/60)
	}
	return fmt.Sprintf("%d h %d min", m/60, m%60)
}

func bpm(v float64) string  { return fmt.Sprintf("%.0f bpm", v) }
func kcal(v float64) string { return fmt.Sprintf("%.0f kcal", v) }

// BodyWeight tells a weight from Apple Health, which is always in kg, in the unit of the log.
func BodyWeight(kg float64, unit string) string {
	if unit == model.UnitLB {
		return fmt.Sprintf("%.0f lb", kg*2.20462262)
	}
	return fmt.Sprintf("%.1f kg", kg)
}
