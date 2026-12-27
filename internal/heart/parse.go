// Package heart pairs Apple Health readings with logged sessions.
package heart

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"health-dashboard/internal/model"
)

var (
	ErrTime  = errors.New("dates must be ISO 8601 with the time included")
	ErrCount = errors.New("there must be one date for every value")
)

var layouts = []string{time.RFC3339, "2006-01-02T15:04:05Z0700", "2006-01-02 15:04:05 -0700"}

// units turns what Health may show into kg and kcal.
var units = map[string]float64{"lb": 0.45359237, "st": 6.35029318, "kJ": 1 / 4.184}

// Point is one reading of anything, with its time in Unix seconds.
type Point struct {
	At    int64
	Value float64
}

func ParseTime(text string) (int64, error) {
	for _, layout := range layouts {
		if at, err := time.Parse(layout, strings.TrimSpace(text)); err == nil {
			return at.Unix(), nil
		}
	}
	return 0, ErrTime
}

// ParseReadings joins the two lists and drops values outside min to max. "92 count/min" reads as 92.
func ParseReadings(r model.Readings, low, high float64) ([]Point, error) {
	times, values := Lines(r.Times), Lines(r.Values)
	if len(times) != len(values) {
		return nil, ErrCount
	}
	if given := Lines(r.Units); len(given) == len(values) {
		for i := range values {
			number, _, _ := strings.Cut(values[i], " ")
			values[i] = number + " " + given[i]
		}
	}
	points := make([]Point, 0, len(times))
	for i := range times {
		at, err := ParseTime(times[i])
		if err != nil {
			return nil, err
		}
		number, unit, _ := strings.Cut(values[i], " ")
		value, err := strconv.ParseFloat(strings.ReplaceAll(number, ",", "."), 64)
		if scale, ok := units[strings.TrimSpace(unit)]; ok {
			value *= scale
		}
		if err != nil || !(value >= low && value <= high) {
			continue
		}
		points = append(points, Point{At: at, Value: value})
	}
	// Two readings in one second are put in order of size, so a repeated import always keeps the same one.
	slices.SortFunc(points, func(a, b Point) int { return cmp.Or(cmp.Compare(a.At, b.At), cmp.Compare(a.Value, b.Value)) })
	return points, nil
}

// Lines gives every line that is not empty, without the space around it.
func Lines(text string) []string {
	out := []string{}
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}
