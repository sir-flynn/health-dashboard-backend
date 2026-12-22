package heart

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"health-dashboard/internal/model"
)

const (
	// margin allows for starting the watch before the app, and stopping it after.
	margin = 15 * 60
	// maxOpen is how long a session still open is taken to be running.
	maxOpen = 4 * 3600
	// maxBeats keeps one session well inside the size of a stored item.
	maxBeats = 6000
	// evening is how long before midnight last night's sleep can start.
	evening = 6 * 3600
	// weighIn is how old a body weight can be and still count.
	weighIn = 7 * 24 * 3600
)

// Span is a stretch of time in Unix seconds.
type Span struct {
	From, To int64
	// Rough means the end came from the Finish button, which is sometimes pressed hours later.
	Rough bool
}

func (s Span) known() bool { return s.From > 0 && s.To > s.From }

func (s Span) overlap(from, to int64) int64 { return min(s.To, to) - max(s.From, from) }

// Window is when a session took place. It ends at the last logged set when that is known.
func Window(s model.Session, now time.Time) Span {
	from, err := ParseTime(s.StartedAt)
	if err != nil {
		return Span{}
	}
	var last int64
	for _, ex := range s.Queue {
		last = max(last, doneAt(ex))
	}
	if s.Status == "in_progress" {
		last = max(last, min(now.Unix(), from+maxOpen))
	}
	if last == 0 {
		return Span{From: from, To: min(unix(s.CompletedAt), from+maxOpen), Rough: true}
	}
	return Span{From: from, To: last}
}

// doneAt is when an exercise ended. The save time only stands in for sets with no time,
// because sets left unsaved are saved by the Finish button.
func doneAt(ex model.SessionExercise) int64 {
	var last int64
	for _, set := range ex.ActualSets {
		last = max(last, unix(set.At))
	}
	if last == 0 {
		return unix(ex.LoggedAt)
	}
	return last
}

func unix(text string) int64 {
	at, err := ParseTime(text)
	if err != nil {
		return 0
	}
	return at
}

// Day is the whole of a session's date, for old sessions that never stored a time.
func Day(date string, loc *time.Location) Span {
	from, err := time.ParseInLocation("2006-01-02", date, loc)
	if err != nil {
		return Span{}
	}
	return Span{From: from.Unix(), To: from.AddDate(0, 0, 1).Unix()}
}

// PickWorkout finds the watch workout that belongs to the session. With a start time, half of the shorter one has to overlap.
// With only a date it has to be strength training.
func PickWorkout(workouts []model.WatchWorkout, window, day Span) *model.WatchWorkout {
	var best *model.WatchWorkout
	var most int64
	for i, w := range workouts {
		score := day.overlap(w.Start, w.End)
		if window.From > 0 {
			score = window.overlap(w.Start, w.End)
			if score*2 < min(window.To-window.From, w.End-w.Start) {
				continue
			}
		} else if !strength(w.Type) {
			continue
		}
		if strength(w.Type) {
			score *= 2
		}
		if score > most {
			best, most = &workouts[i], score
		}
	}
	return best
}

func strength(kind string) bool {
	return strings.Contains(kind, "Strength") || strings.Contains(kind, "CoreTraining")
}

// Range is the stretch of readings to keep. It includes the rest after the last set. A watch left running does not stretch it past the margin.
func Range(window Span, workout *model.WatchWorkout) Span {
	last := window.To
	if window.known() && !window.Rough {
		last += longRest
	}
	switch {
	case workout == nil:
		return Span{From: window.From, To: last, Rough: window.Rough}
	case !window.known():
		return Span{From: workout.Start, To: workout.End}
	case window.Rough:
		window.To = min(window.To, workout.End)
		last = window.To
	}
	return Span{
		From: max(min(window.From, workout.Start), window.From-margin),
		To:   min(max(last, workout.End), window.To+margin),
	}
}

// Merge adds new readings to the stored ones. Sending the same ones twice changes nothing.
func Merge(stored []model.Beat, points []Point, keep Span) []model.Beat {
	byTime := map[int64]int64{}
	for _, beat := range stored {
		byTime[beat[0]] = beat[1]
	}
	for _, p := range points {
		byTime[p.At] = int64(p.Value + 0.5)
	}
	out := make([]model.Beat, 0, len(byTime))
	for at, bpm := range byTime {
		if at >= keep.From && at <= keep.To {
			out = append(out, model.Beat{at, bpm})
		}
	}
	slices.SortFunc(out, func(a, b model.Beat) int { return cmp.Compare(a[0], b[0]) })
	return out[:min(len(out), maxBeats)]
}

// Latest is the last reading in the week up to the given time, or zero.
func Latest(points []Point, at int64) float64 {
	value := 0.0
	for _, p := range points {
		if p.At <= at && p.At > at-weighIn {
			value = p.Value
		}
	}
	return value
}

// OnDay is the last reading on the day. The watch settles on a resting heart rate late in the day.
func OnDay(points []Point, day Span) float64 {
	value := 0.0
	for _, p := range points {
		if p.At >= day.From && p.At < day.To {
			value = p.Value
		}
	}
	return value
}

// Total adds up the readings inside a stretch of time.
func Total(points []Point, in Span) float64 {
	total := 0.0
	for _, p := range points {
		if p.At >= in.From && p.At <= in.To {
			total += p.Value
		}
	}
	return total
}

// SleepBefore adds up sleep from the evening before the day until a time. Overlapping records count once.
func SleepBefore(spans []Span, day Span, at int64) int {
	spans = slices.Clone(spans)
	slices.SortFunc(spans, func(a, b Span) int { return cmp.Compare(a.From, b.From) })
	var total int64
	done := day.From - evening
	for _, s := range spans {
		from, to := max(s.From, done), min(s.To, at)
		if to > from {
			total += to - from
			done = to
		}
	}
	return int(total / 60)
}
