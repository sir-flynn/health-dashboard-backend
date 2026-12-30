package app

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"health-dashboard/internal/model"
)

const (
	maxWorkouts = 20
	kindGym     = "gym"
	// A session at home does not count for the gym week, and is not matched with the watch.
	kindWorkout = "workout"
	kindHome    = "home"
)

func sessionKind(day model.Day) string {
	if day.Home {
		return kindHome
	}
	return kindWorkout
}

// AddDay puts a new workout in the plan, on the weekdays chosen for it.
func (a *App) AddDay(ctx context.Context, to model.Workout) (model.Programme, error) {
	to.Title = tidyName(to.Title)
	return a.editPlan(ctx, func(prog *model.Programme) error {
		if slices.ContainsFunc(prog.Days, func(day model.Day) bool { return sameWorkout(*prog, day, to) }) {
			return nil // The same save again, after an answer that never arrived.
		}
		if len(prog.Days) >= maxWorkouts {
			return &InputError{Msg: "The plan has as many workouts as it can hold."}
		}
		day := model.Day{ID: ownID(to.Title, func(id string) bool { return prog.Day(id) != nil || slices.Contains(prog.Removed, id) })}
		if err := checkWorkout(*prog, day.ID, to); err != nil {
			return err
		}
		prog.Days = append(prog.Days, day)
		return change(prog, prog.Day(day.ID), to)
	})
}

// RemoveDay takes a workout out of the plan. Its lifts and everything logged stay.
// From is what the workout was on the page, so one that has changed since is not lost.
func (a *App) RemoveDay(ctx context.Context, dayID string, from model.Workout) (model.Programme, error) {
	return a.editPlan(ctx, func(prog *model.Programme) error {
		if slices.Contains(prog.Removed, dayID) {
			return nil
		}
		day := prog.Day(dayID)
		if day == nil {
			return &InputError{Msg: "Unknown workout."}
		}
		if !sameWorkout(*prog, *day, from) {
			return errChanged
		}
		if err := place(prog, *day, nil); err != nil {
			return err
		}
		drop(prog, dayID)
		prog.Removed = append(prog.Removed, dayID)
		return nil
	})
}

func drop(prog *model.Programme, dayID string) {
	prog.Days = slices.DeleteFunc(prog.Days, func(day model.Day) bool { return day.ID == dayID })
}

// tidyName takes out spare spaces.
func tidyName(name string) string {
	return strings.Join(strings.Fields(name), " ")
}

// checkWorkout makes sure the workout can be stored. A name that came with the plan is fine as it is.
func checkWorkout(prog model.Programme, dayID string, to model.Workout) error {
	if err := checkName(prog, dayID, to.Title); err != nil {
		return err
	}
	if day := prog.Day(dayID); day != nil && day.Home && len(to.Weekdays) > 0 {
		return &InputError{Msg: "A home workout can be done on any day, so it is not part of the week."}
	}
	for i, weekday := range to.Weekdays {
		if weekdayIndex(weekday) < 0 || weekday != strings.ToLower(weekday) || slices.Contains(to.Weekdays[:i], weekday) {
			return &InputError{Msg: "Those days are not valid."}
		}
	}
	return checkSlots(prog, to.Slots)
}

func checkName(prog model.Programme, dayID, title string) error {
	if day := prog.Day(dayID); day != nil && tidyName(day.Title) == title {
		return nil
	}
	if length := utf8.RuneCountInString(title); length == 0 || length > maxName {
		return &InputError{Msg: "Give the workout a name of up to 40 letters."}
	}
	if slices.ContainsFunc(prog.Days, func(day model.Day) bool { return day.ID != dayID && strings.EqualFold(day.Title, title) }) {
		return &InputError{Msg: "There is already a workout with that name."}
	}
	return nil
}

// change makes a workout what someone asked for. What the plan said about it only stays while it is still true.
func change(prog *model.Programme, day *model.Day, to model.Workout) error {
	renamed := tidyName(day.Title) != to.Title
	if renamed || !sameLifts(day.Slots, to.Slots) {
		day.Minutes = ""
		if !day.Home { // There it says how often to do it, which stays true.
			day.Detail = ""
		}
	}
	day.Title, day.Slots, day.Own = to.Title, to.Slots, true
	makeRoom(prog, *day)
	if err := place(prog, *day, to.Weekdays); err != nil {
		return err
	}
	describe(prog, *day, renamed)
	return nil
}

func sameLifts(a, b []model.Slot) bool {
	ids := func(slots []model.Slot) []string {
		var out []string
		for _, slot := range slots {
			out = append(out, slot.ExerciseID)
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(ids(a), ids(b))
}

// sameWorkout compares a stored workout with what a page sent.
func sameWorkout(prog model.Programme, day model.Day, sent model.Workout) bool {
	return tidyName(day.Title) == tidyName(sent.Title) &&
		sameDays(weekdaysOf(prog, day.ID), sent.Weekdays) &&
		sameSlots(prog, day.Slots, sent.Slots)
}

func weekdaysOf(prog model.Programme, dayID string) []string {
	var out []string
	for _, slot := range prog.Week {
		if slices.Contains(slot.DayIDs, dayID) {
			out = append(out, slot.Weekday)
		}
	}
	return out
}

// place puts a workout on its weekdays and takes it off the others.
// A weekday left without one goes back to what it was before.
func place(prog *model.Programme, day model.Day, weekdays []string) error {
	for i := range prog.Week {
		slot := &prog.Week[i]
		has, want := slices.Contains(slot.DayIDs, day.ID), slices.Contains(weekdays, slot.Weekday)
		if has == want {
			continue
		}
		prog.OwnWeek = true
		if want {
			fill(*prog, slot, append(slices.Clone(slot.DayIDs), day.ID))
		} else {
			fill(*prog, slot, without(slot.DayIDs, day.ID))
		}
	}
	if len(gymWeekdays(prog.Week)) == 0 {
		return &InputError{Msg: "Keep at least one workout in the week."}
	}
	setupDays(prog)
	return nil
}

// setupDays keeps the gym days in the setup in step with the week.
func setupDays(prog *model.Programme) {
	if prog.Setup != nil {
		setup := *prog.Setup
		setup.GymDays = gymWeekdays(prog.Week)
		prog.Setup = &setup
	}
}

// moveWorkouts puts the workouts of a changed week on other weekdays, in the same order.
// What a weekday is without one stays with that weekday.
func moveWorkouts(prog *model.Programme, weekdays []string) {
	var workouts [][]string
	for _, slot := range prog.Week {
		if len(slot.DayIDs) > 0 {
			workouts = append(workouts, slot.DayIDs)
		}
	}
	for i := range prog.Week {
		slot := &prog.Week[i]
		var next []string
		if slices.Contains(weekdays, slot.Weekday) {
			next, workouts = workouts[0], workouts[1:]
		}
		if !slices.Equal(slot.DayIDs, next) {
			fill(*prog, slot, next)
		}
	}
}

// fill gives a weekday its workouts, and remembers what it was before it had any.
func fill(prog model.Programme, slot *model.WeekSlot, dayIDs []string) {
	if len(slot.DayIDs) == 0 {
		slot.Off = &model.DayOff{Title: slot.Title, Detail: slot.Detail, Kind: slot.Kind}
	}
	slot.DayIDs = dayIDs
	label(prog, slot)
}

func without(dayIDs []string, id string) []string {
	return slices.DeleteFunc(slices.Clone(dayIDs), func(other string) bool { return other == id })
}

// markChanged dates the weekdays whose workouts are different now, so they are not called missed the same week.
func (a *App) markChanged(before, week []model.WeekSlot) {
	for i := range week {
		if !slices.Equal(before[i].DayIDs, week[i].DayIDs) {
			week[i].Changed = a.today()
		}
	}
}

// describe keeps the week's wording in step with a changed workout.
func describe(prog *model.Programme, day model.Day, renamed bool) {
	for i := range prog.Week {
		if slot := &prog.Week[i]; slices.Contains(slot.DayIDs, day.ID) && (renamed || len(slot.DayIDs) == 1) {
			label(*prog, slot)
		}
	}
}

// label names a weekday after its workouts.
func label(prog model.Programme, slot *model.WeekSlot) {
	slot.Kind, slot.Detail = kindGym, ""
	switch len(slot.DayIDs) {
	case 0:
		off := model.DayOff{Title: "Rest", Detail: "Full rest, or a light walk.", Kind: "rest"}
		if slot.Off != nil {
			off = *slot.Off
		}
		slot.Title, slot.Detail, slot.Kind, slot.Off = off.Title, off.Detail, off.Kind, nil
	case 1:
		if day := prog.Day(slot.DayIDs[0]); day != nil {
			slot.Title, slot.Detail = day.Title, day.Detail
		}
	default:
		var titles []string
		for _, id := range slot.DayIDs {
			if day := prog.Day(id); day != nil {
				titles = append(titles, day.Title)
			}
		}
		slot.Title = strings.Join(titles, " or ")
	}
}
