package heart

import (
	"slices"

	"health-dashboard/internal/model"
)

// minDrops is how many rests it takes to call a recovery usual.
const minDrops = 5

// Detail lines readings up with each exercise, and with each set that has a time.
func Detail(s model.Session, log model.HeartLog) model.HeartDetail {
	out := model.HeartDetail{Beats: log.Beats, Exercises: []model.ExerciseHeart{}}
	if len(log.Beats) == 0 {
		out.Beats = []model.Beat{}
		return out
	}
	out.Start = log.Beats[0][0]
	for _, ex := range s.Queue {
		to := doneAt(ex)
		if to == 0 {
			continue
		}
		from := previous(s, to)
		peak, _, average := stats(log.Beats, from, to+lag)
		if peak == 0 {
			continue
		}
		out.Exercises = append(out.Exercises, model.ExerciseHeart{
			ExerciseID: ex.ExerciseID, From: from, To: to, Average: average, Peak: peak, Sets: sets(s, ex, log.Beats),
		})
	}
	return out
}

// previous is when the heart rate from the exercise before has peaked, or when the session started.
func previous(s model.Session, to int64) int64 {
	from := unix(s.StartedAt)
	for _, ex := range s.Queue {
		if at := doneAt(ex); at < to {
			from = max(from, at+lag)
		}
	}
	return from
}

// sets is nothing when no set has a time.
func sets(s model.Session, ex model.SessionExercise, beats []model.Beat) []model.SetHeart {
	out := make([]model.SetHeart, len(ex.ActualSets))
	timed := false
	for i, set := range ex.ActualSets {
		out[i] = setHeart(s, ex, i, beats)
		timed = timed || unix(set.At) > 0
	}
	if !timed {
		return nil
	}
	return out
}

// Summarise fills in the figures that come from the readings and the watch workout.
func Summarise(summary *model.HeartSummary, s model.Session, log model.HeartLog, window Span) {
	summary.Readings = len(log.Beats)
	if len(log.Beats) > 0 {
		first, last := log.Beats[0][0], log.Beats[len(log.Beats)-1][0]
		summary.Peak, _, _ = stats(log.Beats, first, last)
		if log.Workout == nil && window.known() {
			last = window.To // The readings kept from the last rest would pull it down.
		}
		_, _, summary.Average = stats(log.Beats, first, last)
		if window.Rough && log.Workout == nil {
			summary.Average = 0 // It may include hours after the gym.
		}
	}
	if window.known() && !window.Rough {
		summary.Minutes = minutes(window.From, window.To)
	}
	var drops []float64
	for _, ex := range Detail(s, log).Exercises {
		for _, set := range ex.Sets {
			if set.Low > 0 && set.Peak > set.Low {
				drops = append(drops, float64(set.Peak-set.Low))
			}
		}
	}
	summary.Recovery = 0
	if len(drops) >= minDrops {
		summary.Recovery = int(Median(drops) + 0.5)
	}
	if log.Workout != nil {
		if window.From == 0 || window.Rough {
			summary.Minutes = minutes(log.Workout.Start, log.Workout.End)
		}
		if log.Workout.Kcal > 0 {
			summary.Kcal = int(log.Workout.Kcal + 0.5)
		}
	}
}

func minutes(from, to int64) int { return int((to - from + 30) / 60) }

// Median is the middle value.
func Median(values []float64) float64 {
	values = slices.Sorted(slices.Values(values))
	half := len(values) / 2
	if len(values)%2 == 1 {
		return values[half]
	}
	return (values[half-1] + values[half]) / 2
}
