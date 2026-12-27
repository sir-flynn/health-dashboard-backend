package run

import (
	"fmt"
	"math"
	"slices"

	"health-dashboard/internal/heart"
	"health-dashboard/internal/model"
)

const (
	// alike is how much two distances may differ, as a share, for their times to be compared.
	alike = 0.05
	// steady is how much the time may differ, as a share, and still be about the same.
	steady = 0.01
	// group is how many runs make up the newer and the older half of a trend.
	group = 3
)

// Kept leaves out the removed runs.
func Kept(runs []model.Run) []model.Run {
	return slices.DeleteFunc(slices.Clone(runs), func(r model.Run) bool { return r.Off })
}

// Words says how far and how long, such as "5.0 km in 28:31".
func Words(r model.Run, unit string) string {
	return Far(r.Metres, unit) + " in " + clock(float64(r.Seconds))
}

// Far gives a distance in miles for a log in pounds, and in km otherwise.
func Far(metres float64, unit string) string {
	if unit == model.UnitLB {
		return fmt.Sprintf("%.1f miles", metres/metresInMile)
	}
	return fmt.Sprintf("%.1f km", metres/1000)
}

// Latest is the last run in words, with the best time and the direction over the same distance.
func Latest(runs []model.Run, unit string) string {
	last := runs[len(runs)-1]
	same := alikeTo(last, runs)
	text := Words(last, unit) + "."
	if len(same) < 2 {
		return text
	}
	if best := slices.Min(same); best == float64(last.Seconds) {
		text += " Your best yet."
	} else {
		text += " Best " + clock(best) + "."
	}
	return text + " " + direction(same)
}

// alikeTo gives the time of every run over about the same distance, oldest first.
// Each is scaled to the distance of the last one, so a slightly shorter run does not look faster.
func alikeTo(last model.Run, runs []model.Run) []float64 {
	var out []float64
	for _, r := range runs {
		if math.Abs(r.Metres-last.Metres) <= alike*last.Metres {
			out = append(out, float64(r.Seconds)*last.Metres/r.Metres)
		}
	}
	return out
}

func direction(times []float64) string {
	n := len(times)
	if n < 2*group {
		change := times[n-1] - times[n-2]
		switch {
		case math.Abs(change) <= steady*times[n-2]:
			return "About the same as the time before."
		case change < 0:
			return clock(-change) + " faster than the time before."
		}
		return clock(change) + " slower than the time before."
	}
	newer, older := heart.Median(times[n-group:]), heart.Median(times[n-2*group:n-group])
	switch {
	case math.Abs(newer-older) <= steady*older:
		return "Holding steady."
	case newer < older:
		return "Getting faster."
	}
	return "Getting slower."
}

func clock(seconds float64) string {
	s := int(seconds + 0.5)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
