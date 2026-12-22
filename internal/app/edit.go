package app

import (
	"context"
	"slices"

	"health-dashboard/internal/model"
)

const (
	maxLifts    = 15
	maxPlanSets = 8
)

var errChanged = &InputError{Msg: "This workout was changed somewhere else. Close it, open it again and make your change there."}

// SaveDay changes a workout: its name, its weekdays, and its lifts with their order and sets.
// An open session keeps the lifts it started with.
// From is what the workout was when the change began, so an old page cannot undo a newer change.
func (a *App) SaveDay(ctx context.Context, dayID string, from, to model.Workout) (model.Programme, error) {
	to.Title = tidyName(to.Title)
	return a.editPlan(ctx, func(prog *model.Programme) error {
		day := prog.Day(dayID)
		if day == nil {
			return &InputError{Msg: "Unknown workout."}
		}
		if sameWorkout(*prog, *day, to) {
			return nil // The same save again, after an answer that never arrived.
		}
		if !sameWorkout(*prog, *day, from) {
			return errChanged
		}
		if err := checkWorkout(*prog, dayID, to); err != nil {
			return err
		}
		return change(prog, day, to)
	})
}

// editPlan reads the plan, changes it and stores it.
func (a *App) editPlan(ctx context.Context, change func(*model.Programme) error) (model.Programme, error) {
	var out model.Programme
	err := a.retryErr(func() error {
		prog, err := a.repo.LoadProgramme(ctx)
		if err != nil {
			return err
		}
		before := slices.Clone(prog.Week)
		if err := change(&prog); err != nil {
			return err
		}
		a.markChanged(before, prog.Week)
		if err := a.repo.SaveProgramme(ctx, prog); err != nil {
			return err
		}
		out, err = a.repo.LoadProgramme(ctx)
		return err
	})
	return out, err
}

// sameSlots compares the lifts, their order and their sets with what a page sent.
// The page has to give every count, because the usual one may have changed since it was opened.
func sameSlots(prog model.Programme, stored, sent []model.Slot) bool {
	sets := func(slot model.Slot) int {
		if ex := prog.Exercise(slot.ExerciseID); slot.Sets == 0 && ex != nil {
			return plannedSets(*ex)
		}
		return slot.Sets
	}
	return slices.EqualFunc(stored, sent, func(a, b model.Slot) bool { return a.ExerciseID == b.ExerciseID && sets(a) == b.Sets })
}

func checkSlots(prog model.Programme, slots []model.Slot) error {
	if len(slots) == 0 || len(slots) > maxLifts {
		return &InputError{Msg: "A workout needs between 1 and 15 lifts."}
	}
	seen := map[string]bool{}
	for i, slot := range slots {
		if prog.Exercise(slot.ExerciseID) == nil || seen[slot.ExerciseID] {
			return &InputError{Msg: "Each lift has to be in the plan, and only once in a workout."}
		}
		if slot.Sets < 1 || slot.Sets > maxPlanSets {
			return &InputError{Msg: "Choose between 1 and 8 sets."}
		}
		seen[slot.ExerciseID] = true
		slots[i].Warmups = nil // They are worked out from the weight.
	}
	return nil
}

// makeRoom raises the sets of a lift, and of the ones it swaps with, when a workout asks for more than it has.
// The other workouts stay at what they had.
func makeRoom(prog *model.Programme, day model.Day) {
	for _, slot := range day.Slots {
		lift := prog.Exercise(slot.ExerciseID)
		if lift == nil {
			continue
		}
		for i := range prog.Exercises {
			ex := &prog.Exercises[i]
			if ex.ID == lift.ID || (lift.SwapGroup != "" && ex.SwapGroup == lift.SwapGroup) {
				raise(prog, ex, slot.Sets)
			}
		}
	}
}

func raise(prog *model.Programme, ex *model.Exercise, sets int) {
	had := plannedSets(*ex)
	if sets <= had {
		return
	}
	for i := range prog.Days {
		for j := range prog.Days[i].Slots {
			if other := &prog.Days[i].Slots[j]; other.ExerciseID == ex.ID && other.Sets == 0 {
				other.Sets = had
			}
		}
	}
	ex.Sets, ex.PlanSets, ex.Raised = ex.Sets+sets-had, sets, true
}

// setsNow is the sets of a lift in one workout, after what a rough day took off.
func setsNow(ex model.Exercise, slot model.Slot) int {
	switch {
	case slot.Sets == 0:
		return ex.Sets
	case ex.Raised:
		return max(1, min(ex.MinSets, slot.Sets), slot.Sets-(plannedSets(ex)-ex.Sets))
	default:
		return min(slot.Sets, ex.Sets)
	}
}

// plannedSets is the sets on a normal day, when a rough one has not taken one off.
func plannedSets(ex model.Exercise) int {
	return max(ex.Sets, ex.PlanSets)
}
