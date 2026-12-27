package heart

import (
	"strings"

	"health-dashboard/internal/model"
)

// asleep are the sleep stages that count, as words or as HealthKit's numbers. In bed and awake do not.
var asleep = []string{"asleep", "core", "deep", "rem", "1", "3", "4", "5"}

// ReadReport splits the Shortcut's text into its parts. Anything after a heading belongs to it until the next one,
// whether it is on the same line or below, because that is easy to get wrong when building the Shortcut.
func ReadReport(body *model.HeartSync) error {
	parts := map[string]*strings.Builder{}
	for _, name := range []string{
		"HEART DATES", "HEART VALUES", "RESTING DATES", "RESTING VALUES", "WEIGHT DATES", "WEIGHT VALUES", "WEIGHT UNITS",
		"ENERGY DATES", "ENERGY VALUES", "ENERGY UNITS", "SLEEP STARTS", "SLEEP ENDS", "SLEEP VALUES",
		"DISTANCE STARTS", "DISTANCE ENDS", "DISTANCE VALUES", "DISTANCE UNITS",
	} {
		parts[name] = &strings.Builder{}
	}
	text := body.Report
	for name := range parts {
		text = strings.ReplaceAll(text, name, "\n"+name+"\n")
	}
	var current *strings.Builder
	for line := range strings.Lines(text) {
		if next, ok := parts[strings.TrimSpace(line)]; ok {
			current = next
		} else if current != nil {
			current.WriteString(strings.TrimSpace(line) + "\n")
		}
	}
	readings := func(name string) model.Readings {
		return model.Readings{Times: parts[name+" DATES"].String(), Values: parts[name+" VALUES"].String()}
	}
	body.Heart, body.Resting = readings("HEART"), readings("RESTING")
	body.Weight, body.Energy = readings("WEIGHT"), readings("ENERGY")
	body.Weight.Units, body.Energy.Units = parts["WEIGHT UNITS"].String(), parts["ENERGY UNITS"].String()

	body.Distance = model.Distance{
		Starts: parts["DISTANCE STARTS"].String(), Ends: parts["DISTANCE ENDS"].String(),
		Values: parts["DISTANCE VALUES"].String(), Units: parts["DISTANCE UNITS"].String(),
	}

	starts, ends, stages := Lines(parts["SLEEP STARTS"].String()), Lines(parts["SLEEP ENDS"].String()), Lines(parts["SLEEP VALUES"].String())
	if len(starts) != len(ends) || len(starts) != len(stages) {
		return ErrCount
	}
	for i := range starts {
		if isAsleep(stages[i]) {
			body.Sleep = append(body.Sleep, model.Span{Start: starts[i], End: ends[i]})
		}
	}
	return nil
}

func isAsleep(stage string) bool {
	stage = strings.ToLower(stage)
	for _, name := range asleep {
		if stage == name || len(name) > 1 && strings.Contains(stage, name) {
			return true
		}
	}
	return false
}
