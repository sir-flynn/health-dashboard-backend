package heart

import (
	"slices"

	"health-dashboard/internal/model"
)

const (
	// defaultSet stands in for the length of a set with no tempo.
	defaultSet = 45
	// tapLate is how long after a set the rating can be tapped. By hand, that tap is the only time there is.
	tapLate = 60
	// edited is how far the logged amount may be from the time the pacer ran, in seconds.
	edited = 10
)

// paced is when a set really started and ended. It is not known when the set was timed by hand,
// or when the amount logged does not fit the time the pacer ran.
func paced(ex model.SessionExercise, set model.Set) (Span, bool) {
	span := Span{From: unix(set.StartedAt), To: unix(set.At)}
	if !span.known() {
		return Span{}, false
	}
	off := span.To - span.From - length(ex, set)
	return span, off >= -edited && off <= edited
}

// began is when a set started. Without the pacer it is worked out from the amount done.
func began(ex model.SessionExercise, set model.Set) int64 {
	if from := unix(set.StartedAt); from > 0 {
		return from
	}
	return unix(set.At) - length(ex, set)
}

// restEnds is the last moment known to be before the next set or warm-up, whichever exercise that belongs to.
func restEnds(s model.Session, end int64) int64 {
	until := end + longRest
	for _, ex := range s.Queue {
		for _, set := range slices.Concat(warmups(ex), ex.ActualSets) {
			if unix(set.At) <= end {
				continue
			}
			next := began(ex, set)
			if set.StartedAt == "" {
				next -= tapLate
			}
			until = min(until, next)
		}
	}
	return until
}

func warmups(ex model.SessionExercise) []model.Set {
	var out []model.Set
	for _, w := range ex.ActualWarmups {
		out = append(out, model.Set{Reps: w.Reps, At: w.At, StartedAt: w.StartedAt})
	}
	return out
}

// length estimates how many seconds a set took.
func length(ex model.SessionExercise, set model.Set) int64 {
	switch {
	case set.Seconds > 0:
		return int64(set.Seconds)
	case ex.Tempo != nil && set.Reps > 0:
		t := ex.Tempo
		return int64(float64(set.Reps) * (t.Lift + t.Top + t.Lower + t.Rest))
	}
	return defaultSet
}
