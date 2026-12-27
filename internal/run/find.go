package run

import (
	"slices"

	"health-dashboard/internal/model"
)

const (
	// jog is the slowest speed that counts as running, in metres a second. It is about 8:45 a km, faster than people walk.
	jog = 1.9
	// sprint is faster than anyone keeps up for long, so the distance is wrong.
	sprint = 7.0
	// around is how many seconds either side of a step its speed is taken over, because one step on its own is too rough.
	around = 30
	// pause is the longest stop inside one run, such as a road crossing.
	pause = 120
	// shortest leaves out running for the bus.
	shortest = 1500.0
	// longest and longStep are far more seconds than a real run or a real reading takes.
	longest, longStep = 12 * 3600, 3600
	// stood is how many seconds without any distance count as a stop, which is left out like a pause on the watch.
	stood = 10
)

// Find picks the runs out of a day's walking and running. The steps must be in order.
func Find(steps []Step) []model.Run {
	steps = tidy(steps)
	var runs []model.Run
	first, last := -1, -1
	finish := func() {
		if first >= 0 {
			if r, ok := join(steps[first : last+1]); ok {
				runs = append(runs, r)
			}
		}
	}
	low := 0
	for i := range steps {
		for steps[low].To < steps[i].From-around {
			low++
		}
		if speed(steps, low, i) < jog {
			continue
		}
		if first < 0 || steps[i].From-steps[last].To > pause {
			finish()
			first = i
		}
		last = i
	}
	finish()
	return runs
}

// tidy counts each moment once, because a phone and a watch can both count the same steps.
func tidy(steps []Step) []Step {
	out := make([]Step, 0, len(steps))
	var covered int64
	for _, s := range steps {
		if s.To < s.From || s.To-s.From > longStep || s.To < covered {
			continue
		}
		if s.To == s.From { // It took less than a second.
			if len(out) > 0 && out[len(out)-1].To == s.From {
				out[len(out)-1].Metres += s.Metres
			}
			continue
		}
		if s.From < covered {
			s.Metres *= float64(s.To-covered) / float64(s.To-s.From)
			s.From = covered
		}
		if s.To > s.From {
			out = append(out, s)
			covered = s.To
		}
	}
	return out
}

// speed is the metres a second around one step. Low is the first step that can be near enough.
func speed(steps []Step, low, i int) float64 {
	if length := steps[i].To - steps[i].From; length >= 2*around {
		return steps[i].Metres / float64(length)
	}
	from, to := steps[i].From-around, steps[i].To+around
	metres, seconds := 0.0, 0.0
	for _, s := range steps[low:] {
		if s.From > to {
			break
		}
		inside := float64(min(s.To, to) - max(s.From, from))
		metres += s.Metres * inside / float64(s.To-s.From)
		seconds += inside
	}
	return metres / seconds
}

func join(steps []Step) (model.Run, bool) {
	r := model.Run{Start: steps[0].From, End: steps[len(steps)-1].To}
	r.Seconds = r.End - r.Start
	last := r.Start
	for _, s := range steps {
		r.Metres += s.Metres
		if stop := s.From - last; stop > stood {
			r.Seconds -= stop
		}
		last = s.To
	}
	return r, r.Metres >= shortest && r.End-r.Start <= longest && plausible(r)
}

func plausible(r model.Run) bool {
	return r.Seconds > 0 && r.Metres/float64(r.Seconds) <= sprint
}

// Exact turns a run from the export into one to keep, if it makes sense.
func Exact(from, to int64, metres, seconds float64) (model.Run, bool) {
	r := model.Run{Start: from, End: to, Metres: metres, Seconds: int64(seconds + 0.5), Exact: true}
	return r, to > from && metres >= shortest && metres <= 1_000_000 && r.Seconds <= to-from+1 && plausible(r)
}

// Merge adds runs to the stored ones and says how many are new or better.
// A run from the workout itself wins, and otherwise the longer one, because a first try may have come before all of it had arrived.
func Merge(stored, found []model.Run) ([]model.Run, int) {
	out, changed := slices.Clone(stored), 0
	for _, r := range found {
		same := func(s model.Run) bool { return overlap(s, r) }
		if slices.ContainsFunc(out, func(s model.Run) bool { return same(s) && !better(r, s) }) {
			continue
		}
		out = append(slices.DeleteFunc(out, same), r)
		changed++
	}
	slices.SortFunc(out, func(a, b model.Run) int { return int(a.Start - b.Start) })
	return out, changed
}

func overlap(a, b model.Run) bool {
	return 2*(min(a.End, b.End)-max(a.Start, b.Start)) > min(a.End-a.Start, b.End-b.Start)
}

func better(r, stored model.Run) bool {
	switch {
	case stored.Off:
		return false
	case r.Exact != stored.Exact:
		return r.Exact
	}
	return r.Metres > stored.Metres+1
}
