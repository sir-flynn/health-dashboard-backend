package app

import (
	"context"
	"fmt"
	"math"
	"slices"

	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
)

// SaveSetup puts the workouts on someone's own gym days and works with the plates their gym has.
// From is the gym days when the page was opened, so an old page cannot move workouts back. Without it, nothing is compared.
func (a *App) SaveSetup(ctx context.Context, setup model.Setup, from []string) (model.Programme, error) {
	prog, err := a.repo.LoadProgramme(ctx)
	if err != nil {
		return prog, err
	}
	setup.Unit = model.UnitOr(setup.Unit)
	if err := checkSetup(prog, setup); err != nil {
		return prog, err
	}
	if stored := gymWeekdays(prog.Week); from != nil && !sameDays(stored, from) && !sameDays(stored, setup.GymDays) {
		return prog, &InputError{Msg: "Your gym days were changed somewhere else. Close this page, open it again and make your change there."}
	}
	sessions, err := a.repo.ListSessions(ctx)
	if err != nil {
		return prog, err
	}
	if unit := unitOf(prog); unit != setup.Unit {
		if len(sessions) > 0 {
			return prog, &InputError{Msg: "This log is in " + unit + ". That can only change before the first workout."}
		}
		if setup.Unit == model.UnitLB {
			toPounds(&prog)
		} else {
			toKilos(&prog)
		}
	}
	fresh := prog.Setup == nil && len(sessions) == 0
	before := slices.Clone(prog.Week)
	applySetup(&prog, setup)
	a.markChanged(before, prog.Week)
	if fresh { // Nothing was missed before the log began.
		for i := range prog.Week {
			prog.Week[i].Changed = a.today()
		}
	}
	if len(sessions) == 0 {
		for i := range prog.Exercises {
			prog.Exercises[i].Finding = prog.Exercises[i].ProgressMode == progress.ModeLoad
		}
	}
	if err := a.repo.SaveProgramme(ctx, prog); err != nil {
		return prog, err
	}
	return a.repo.LoadProgramme(ctx)
}

func checkSetup(prog model.Programme, setup model.Setup) error {
	unit, ok := gymUnits[setup.Unit]
	if !ok {
		return &InputError{Msg: "Choose kg or lb."}
	}
	for i, day := range setup.GymDays {
		if slices.Contains(setup.GymDays[:i], day) || !slices.ContainsFunc(prog.Week, func(s model.WeekSlot) bool { return s.Weekday == day }) {
			return &InputError{Msg: "Those gym days are not valid."}
		}
	}
	if want := len(gymWeekdays(prog.Week)); len(setup.GymDays) != want {
		return &InputError{Msg: fmt.Sprintf("This plan needs %d gym days a week.", want)}
	}
	if len(setup.Plates) == 0 {
		return &InputError{Msg: "Choose at least one plate size."}
	}
	for i, plate := range setup.Plates {
		if !slices.Contains(unit.plates, plate) || slices.Contains(setup.Plates[:i], plate) {
			return &InputError{Msg: "Those plate sizes are not valid."}
		}
	}
	return nil
}

func applySetup(prog *model.Programme, setup model.Setup) {
	setup.Plates = slices.Clone(setup.Plates)
	slices.SortFunc(setup.Plates, func(a, b float64) int { return int(math.Copysign(1, b-a)) })
	if len(setup.GymDays) == len(gymWeekdays(prog.Week)) { // A newer plan may train more or less often.
		if prog.OwnWeek {
			moveWorkouts(prog, setup.GymDays)
		} else {
			prog.Week = moveGymDays(prog.Week, setup.GymDays)
		}
	}
	for i := range prog.Exercises {
		if ex := &prog.Exercises[i]; ex.LoadMode == progress.LoadPerSide {
			usePlates(ex, setup.Plates)
		}
	}
	prog.Setup = &setup
}

// usePlates makes each step one that the plates allow, starting from the step the plan asks for.
func usePlates(ex *model.Exercise, plates []float64) {
	ex.PlanIncrement = planIncrement(*ex)
	ex.Plates = plates
	smallest := plates[len(plates)-1]
	ex.Increment = max(1, math.Ceil(ex.PlanIncrement/smallest-0.001)) * smallest
	ex.WeightKg = loadable(*ex, ex.WeightKg)
}

// planIncrement is the step before the plates changed it.
func planIncrement(ex model.Exercise) float64 {
	if ex.PlanIncrement > 0 {
		return ex.PlanIncrement
	}
	return ex.Increment
}

// loadable rounds a weight down to one the chosen plates can make, which is any multiple of the smallest.
// Without a choice of plates it stays as it is.
func loadable(ex model.Exercise, weight float64) float64 {
	if ex.LoadMode != progress.LoadPerSide || len(ex.Plates) == 0 {
		return weight
	}
	smallest := ex.Plates[len(ex.Plates)-1]
	return math.Floor(weight/smallest+0.001) * smallest
}

// moveGymDays keeps the workouts in order, and the other days in order around them.
func moveGymDays(week []model.WeekSlot, days []string) []model.WeekSlot {
	var gym, other []model.WeekSlot
	for _, slot := range week {
		if len(slot.DayIDs) > 0 {
			gym = append(gym, slot)
		} else {
			other = append(other, slot)
		}
	}
	out := make([]model.WeekSlot, len(week))
	for i, slot := range week {
		from := &other
		if slices.Contains(days, slot.Weekday) {
			from = &gym
		}
		out[i], *from = (*from)[0], (*from)[1:]
		out[i].Weekday = slot.Weekday
	}
	return out
}

// gymWeekdays lists the weekdays with a workout, in the order of the week.
func gymWeekdays(week []model.WeekSlot) []string {
	var out []string
	for _, slot := range week {
		if len(slot.DayIDs) > 0 {
			out = append(out, slot.Weekday)
		}
	}
	return out
}

func sameDays(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}
