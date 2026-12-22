package app

import (
	"slices"

	"health-dashboard/internal/model"
)

// keepEdits puts what someone changed in the app into a new plan: their workouts, their week and their lifts.
func keepEdits(current model.Programme, plan *model.Programme) {
	plan.Removed = current.Removed
	if current.OwnWeek {
		plan.Week, plan.OwnWeek = slices.Clone(current.Week), true
	}
	for _, id := range current.Removed {
		drop(plan, id)
		unplan(plan, id)
	}
	renamed := map[string]bool{}
	for _, day := range current.Days {
		to := plan.Day(day.ID)
		if !day.Own && (to != nil || len(weekdaysOf(*plan, day.ID)) == 0) {
			continue
		}
		renamed[day.ID] = to != nil && to.Title != day.Title
		if to == nil { // The new plan does not have it, but this person's week does, or they made it theirs.
			plan.Days = append(plan.Days, day)
		} else {
			*to = day
		}
		for _, slot := range day.Slots {
			if ex := current.Exercise(slot.ExerciseID); ex != nil && plan.Exercise(ex.ID) == nil {
				plan.Exercises = append(plan.Exercises, *ex)
			}
		}
		makeRoom(plan, day)
	}
	for _, day := range plan.Days { // The names need every workout to be there.
		if day.Own {
			describe(plan, day, renamed[day.ID])
		} else if old := current.Day(day.ID); current.OwnWeek && old != nil && old.Title != day.Title {
			describe(plan, day, true) // The new plan renamed it, and the week is from before.
		}
	}
	for _, ex := range current.Exercises {
		if ex.Own && plan.Exercise(ex.ID) == nil {
			plan.Exercises = append(plan.Exercises, ex)
		}
	}
}

// unplan takes a removed workout off the week of a new plan.
func unplan(plan *model.Programme, dayID string) {
	for i := range plan.Week {
		if slot := &plan.Week[i]; slices.Contains(slot.DayIDs, dayID) {
			fill(*plan, slot, without(slot.DayIDs, dayID))
			setupDays(plan)
		}
	}
}
