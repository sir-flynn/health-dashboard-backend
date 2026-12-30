// Package seeddata holds the plan that a new copy starts with.
package seeddata

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"health-dashboard/internal/model"
)

//go:embed programme.json
var starter []byte

// Starter is the plan for someone who has not made their own yet.
func Starter() (model.Programme, error) {
	return Parse(starter)
}

// Parse reads a plan file and checks its week. Setup is left out, because it is chosen in the app.
func Parse(file []byte) (model.Programme, error) {
	var plan model.Programme
	if err := json.Unmarshal(file, &plan); err != nil {
		return plan, err
	}
	plan.Setup = nil
	if err := checkWeek(plan.Week); err != nil {
		return plan, err
	}
	return plan, checkIDs(plan)
}

// checkIDs catches a lift or workout that is misspelt or there twice, which would only fail once someone started it.
func checkIDs(plan model.Programme) error {
	lifts, workouts := map[string]bool{}, map[string]bool{}
	for _, ex := range plan.Exercises {
		if lifts[ex.ID] {
			return fmt.Errorf("the plan has the lift %q twice", ex.ID)
		}
		lifts[ex.ID] = true
	}
	for _, day := range plan.Days {
		if workouts[day.ID] {
			return fmt.Errorf("the plan has the workout %q twice", day.ID)
		}
		workouts[day.ID] = true
	}
	for _, slot := range plan.Week {
		for _, id := range slot.DayIDs {
			if slices.ContainsFunc(plan.Days, func(day model.Day) bool { return day.ID == id && day.Home }) {
				return fmt.Errorf("%s has the workout %q, which is a home workout", slot.Weekday, id)
			}
			if !workouts[id] {
				return fmt.Errorf("%s has the workout %q, which is not in the plan", slot.Weekday, id)
			}
		}
	}
	for _, day := range plan.Days {
		seen := map[string]bool{}
		for _, slot := range day.Slots {
			if !lifts[slot.ExerciseID] {
				return fmt.Errorf("the workout %q has the lift %q, which is not in the plan", day.ID, slot.ExerciseID)
			}
			if seen[slot.ExerciseID] {
				return fmt.Errorf("the workout %q has the lift %q twice", day.ID, slot.ExerciseID)
			}
			seen[slot.ExerciseID] = true
		}
	}
	return nil
}

// checkWeek puts the weekdays in lower case, and makes sure each is there once.
func checkWeek(week []model.WeekSlot) error {
	missing := map[string]bool{}
	for day := time.Sunday; day <= time.Saturday; day++ {
		missing[strings.ToLower(day.String())] = true
	}
	for i := range week {
		day := strings.ToLower(week[i].Weekday)
		if !missing[day] {
			return fmt.Errorf("the plan's week has %q twice, or it is not a day", week[i].Weekday)
		}
		delete(missing, day)
		week[i].Weekday = day
	}
	if len(missing) > 0 {
		return errors.New("the plan's week needs all seven days, with rest days too")
	}
	return nil
}
