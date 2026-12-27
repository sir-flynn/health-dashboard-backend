// Package run finds runs in Apple Health readings and compares them.
package run

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"

	"health-dashboard/internal/heart"
	"health-dashboard/internal/model"
)

const metresInMile = 1609.344

var (
	errCount = errors.New("there must be a start, an end and a unit for every value")
	errUnit  = errors.New("the unit has to be km, mi or m")
)

var units = map[string]float64{"km": 1000, "mi": metresInMile, "m": 1}

// Step is a short stretch of walking or running.
type Step struct {
	From, To int64
	Metres   float64
}

// Parse joins the lists the Shortcut sends.
func Parse(d model.Distance) ([]Step, error) {
	starts, ends, values, given := heart.Lines(d.Starts), heart.Lines(d.Ends), heart.Lines(d.Values), heart.Lines(d.Units)
	if len(starts) != len(ends) || len(starts) != len(values) || len(given) > 0 && len(starts) != len(given) {
		return nil, errCount
	}
	steps := make([]Step, 0, len(starts))
	for i := range starts {
		from, err := heart.ParseTime(starts[i])
		if err != nil {
			return nil, err
		}
		to, err := heart.ParseTime(ends[i])
		if err != nil {
			return nil, err
		}
		number, unit, _ := strings.Cut(values[i], " ")
		if len(given) > 0 {
			unit = given[i]
		}
		scale, ok := units[strings.ToLower(strings.TrimSpace(unit))]
		if !ok {
			return nil, errUnit
		}
		value, err := strconv.ParseFloat(strings.ReplaceAll(number, ",", "."), 64)
		if err != nil || !(value >= 0 && value <= 100_000) {
			continue
		}
		steps = append(steps, Step{From: from, To: to, Metres: value * scale})
	}
	slices.SortFunc(steps, func(a, b Step) int { return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To)) })
	return steps, nil
}
