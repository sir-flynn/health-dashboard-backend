package heart

import "health-dashboard/internal/model"

// longestRest leaves out gaps where something else was going on.
const longestRest = 15 * 60

// Rest is one gap between sets in seconds, and what the plan asked for.
type Rest struct{ Taken, Planned float64 }

// Rests works out the gaps between sets that have times.
func Rests(s model.Session) []Rest {
	var out []Rest
	for _, ex := range s.Queue {
		for i := 1; i < len(ex.ActualSets); i++ {
			taken := Rested(ex, ex.ActualSets[i-1], ex.ActualSets[i])
			if ex.RestSec == 0 || taken == 0 {
				continue
			}
			out = append(out, Rest{Taken: float64(taken), Planned: float64(ex.RestSec)})
		}
	}
	return out
}

// Rested is the seconds between the end of one set and the start of the next, or 0 when unknown.
func Rested(ex model.SessionExercise, before, after model.Set) int {
	from, to := unix(before.At), unix(after.At)
	taken := began(ex, after) - from
	if from == 0 || to == 0 || taken <= 0 || taken > longestRest {
		return 0
	}
	return int(taken)
}
