package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"health-dashboard/internal/model"
	"health-dashboard/internal/repo"
	"health-dashboard/internal/seeddata"
)

func weekSlot(prog model.Programme, weekday string) model.WeekSlot {
	return prog.Week[slices.IndexFunc(prog.Week, func(s model.WeekSlot) bool { return s.Weekday == weekday })]
}

func stored(t *testing.T, r repo.Repo, id string) model.Workout {
	t.Helper()
	prog, err := r.LoadProgramme(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if prog.Day(id) == nil {
		return model.Workout{}
	}
	return model.Workout{Title: prog.Day(id).Title, Weekdays: weekdaysOf(prog, id), Slots: daySlots(t, r, id)}
}

func remove(t *testing.T, a *App, r repo.Repo, id string) (model.Programme, error) {
	t.Helper()
	return a.RemoveDay(context.Background(), id, stored(t, r, id))
}

func TestWholeWorkouts(t *testing.T) {
	ctx, mem, a, _ := newLog(t)
	if _, err := a.SaveSetup(ctx, model.Setup{GymDays: []string{"monday", "wednesday", "friday"}, Plates: []float64{20, 10, 5, 2.5}}, nil); err != nil {
		t.Fatal(err)
	}
	arms := model.Workout{Title: " Arm  day ", Weekdays: []string{"sunday", "wednesday"}, Slots: []model.Slot{{ExerciseID: "curl", Sets: 4}, {ExerciseID: "triceps", Sets: 3}}}
	if _, err := a.AddDay(ctx, arms); err != nil {
		t.Fatal(err)
	}
	arms.Title = "Arm day"
	prog, err := a.AddDay(ctx, arms) // The same save again.
	if err != nil || len(prog.Days) != 5 {
		t.Fatalf("%d workouts, %v", len(prog.Days), err)
	}
	if sunday := weekSlot(prog, "sunday"); sunday.Title != "Arm day" || sunday.Kind != "gym" {
		t.Errorf("sunday %+v", sunday)
	}
	if got := weekSlot(prog, "wednesday").Title; got != "Upper body or Arm day" {
		t.Errorf("wednesday is %q", got)
	}
	if len(prog.Setup.GymDays) != 4 {
		t.Errorf("gym days %v", prog.Setup.GymDays)
	}

	// Rename it, and take it off Sunday, which goes back to the run.
	moved := arms
	moved.Title, moved.Weekdays = "Arms", []string{"wednesday"}
	if prog, err = a.SaveDay(ctx, "own-arm-day", arms, moved); err != nil {
		t.Fatal(err)
	}
	if sunday := weekSlot(prog, "sunday"); sunday.Kind != kindRun || sunday.Title != "Easy run or walk" || sunday.Off != nil {
		t.Errorf("sunday %+v", sunday)
	}
	if got := weekSlot(prog, "wednesday").Title; got != "Upper body or Arms" {
		t.Errorf("wednesday is %q", got)
	}
	var input *InputError
	if _, err := a.SaveDay(ctx, "own-arm-day", arms, model.Workout{Title: "Old page", Weekdays: arms.Weekdays, Slots: arms.Slots}); !errors.As(err, &input) {
		t.Errorf("the old page gave %v", err)
	}

	for range 2 { // The second is the same one sent again.
		if _, err := remove(t, a, mem, "friday-full"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := remove(t, a, mem, "monday"); err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		prog, _ := mem.LoadProgramme(ctx)
		if prog.Day("friday-full") != nil || prog.Day("monday") != nil || prog.Day("own-arm-day") == nil {
			t.Errorf("%s: the wrong workouts are there", when)
		}
		if got := weekSlot(prog, "monday"); len(got.DayIDs) != 0 || got.Kind != "rest" {
			t.Errorf("%s: monday %+v", when, got)
		}
		if got := weekSlot(prog, "friday"); got.Title != "Upper body with pull-ups" {
			t.Errorf("%s: friday %+v", when, got)
		}
		if got := weekSlot(prog, "wednesday").DayIDs; len(got) != 2 {
			t.Errorf("%s: wednesday %v", when, got)
		}
		if !slices.Equal(prog.Setup.GymDays, []string{"wednesday", "friday"}) {
			t.Errorf("%s: gym days %v", when, prog.Setup.GymDays)
		}
	}
	check("removed")
	for _, force := range []bool{false, true} {
		plan, _ := seeddata.Starter()
		plan.Version += 5
		if _, err := SavePlan(ctx, mem, plan, force); err != nil {
			t.Fatal(err)
		}
		check("after a new plan")
	}
	if prog, err = a.SaveSetup(ctx, model.Setup{GymDays: []string{"tuesday", "saturday"}, Plates: []float64{20, 10, 5, 2.5}}, nil); err != nil {
		t.Fatal(err)
	}
	if got := weekSlot(prog, "tuesday").DayIDs; len(got) != 2 {
		t.Errorf("after moving, tuesday %v", got)
	}
	if _, err := a.Overview(ctx); err != nil {
		t.Error(err)
	}
}

func TestWorkoutsThatDoNotFit(t *testing.T) {
	ctx, mem, a, _ := newLog(t)
	good := model.Workout{Title: "Arms", Weekdays: []string{"tuesday"}, Slots: []model.Slot{{ExerciseID: "curl", Sets: 3}}}
	var input *InputError
	for name, edit := range map[string]func(*model.Workout){
		"no name":    func(w *model.Workout) { w.Title = " " },
		"taken":      func(w *model.Workout) { w.Title = "UPPER body" },
		"no lifts":   func(w *model.Workout) { w.Slots = nil },
		"odd day":    func(w *model.Workout) { w.Weekdays = []string{"someday"} },
		"day twice":  func(w *model.Workout) { w.Weekdays = []string{"tuesday", "tuesday"} },
		"upper case": func(w *model.Workout) { w.Weekdays = []string{"Tuesday"} },
	} {
		workout := good
		edit(&workout)
		if _, err := a.AddDay(ctx, workout); !errors.As(err, &input) {
			t.Errorf("%s gave %v", name, err)
		}
	}
	for _, id := range []string{"monday", "wednesday", "friday-upper"} {
		if _, err := remove(t, a, mem, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := remove(t, a, mem, "friday-full"); !errors.As(err, &input) {
		t.Errorf("removing the last one gave %v", err)
	}
}

var plates = []float64{20, 10, 5, 2.5}

func arms(weekdays ...string) model.Workout {
	return model.Workout{Title: "Arms", Weekdays: weekdays, Slots: []model.Slot{{ExerciseID: "curl", Sets: 3}}}
}

func TestMovingGymDaysLeavesTheRunOnSunday(t *testing.T) {
	ctx, mem, a, _ := newLog(t)
	if _, err := a.AddDay(ctx, arms("sunday")); err != nil {
		t.Fatal(err)
	}
	prog, err := a.SaveSetup(ctx, model.Setup{GymDays: []string{"monday", "tuesday", "wednesday", "friday"}, Plates: plates}, []string{"sunday", "monday", "wednesday", "friday"})
	if err != nil {
		t.Fatal(err)
	}
	if got := weekSlot(prog, "sunday"); got.Kind != kindRun || len(got.DayIDs) > 0 {
		t.Errorf("sunday %+v", got)
	}
	if got := weekSlot(prog, "monday"); got.Title != "Arms" {
		t.Errorf("monday %+v", got)
	}
	if prog, err = remove(t, a, mem, "own-arms"); err != nil {
		t.Fatal(err)
	}
	if got := weekSlot(prog, "monday"); got.Kind != "rest" {
		t.Errorf("monday %+v", got)
	}

	// The page that was opened before all this cannot put the days back.
	var input *InputError
	old := []string{"sunday", "monday", "wednesday", "friday"}
	if _, err := a.SaveSetup(ctx, model.Setup{GymDays: []string{"monday", "wednesday", "friday"}, Plates: plates}, old); !errors.As(err, &input) {
		t.Errorf("the old page gave %v", err)
	}
}

func TestAMergeNamesADayAfterAllItsWorkouts(t *testing.T) {
	ctx, mem, a, _ := newLog(t)
	from := stored(t, mem, "monday")
	to := from
	to.Title = "Legs"
	if _, err := a.SaveDay(ctx, "monday", from, to); err != nil {
		t.Fatal(err)
	}
	if _, err := a.AddDay(ctx, arms("monday")); err != nil {
		t.Fatal(err)
	}
	plan, _ := seeddata.Starter()
	plan.Version++
	plan.Day("wednesday").Title = "Push and pull"
	if _, err := SavePlan(ctx, mem, plan, false); err != nil {
		t.Fatal(err)
	}
	prog, _ := mem.LoadProgramme(ctx)
	if got := weekSlot(prog, "monday").Title; got != "Legs or Arms" {
		t.Errorf("monday is %q", got)
	}
	if got := weekSlot(prog, "wednesday").Title; got != "Push and pull" {
		t.Errorf("wednesday is %q", got)
	}
}

func TestANameFromThePlanIsFineAsItIs(t *testing.T) {
	ctx, mem, a, _ := newLog(t)
	prog, _ := mem.LoadProgramme(ctx)
	prog.Day("monday").Title = strings.Repeat("Long name ", 5) + " end"
	prog.Day("wednesday").Title = prog.Day("friday-full").Title
	if err := mem.SaveProgramme(ctx, prog); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"monday", "wednesday"} {
		from := stored(t, mem, id)
		to := from
		to.Slots = []model.Slot{{ExerciseID: "plank", Sets: 2}}
		if _, err := a.SaveDay(ctx, id, from, to); err != nil {
			t.Errorf("%s gave %v", id, err)
		}
	}
}

func TestARemovedWorkoutStaysOutOfANewWeek(t *testing.T) {
	ctx, mem, a, _ := newLog(t)
	prog, _ := mem.LoadProgramme(ctx)
	for i := range prog.Week {
		if prog.Week[i].Weekday == "friday" {
			prog.Week[i].DayIDs = []string{"friday-upper"}
		}
	}
	if err := mem.SaveProgramme(ctx, prog); err != nil {
		t.Fatal(err)
	}
	old := stored(t, mem, "friday-full")
	changed := old
	changed.Slots = old.Slots[:2]
	if _, err := a.SaveDay(ctx, "friday-full", old, changed); err != nil {
		t.Fatal(err)
	}
	var input *InputError
	if _, err := a.RemoveDay(ctx, "friday-full", old); !errors.As(err, &input) {
		t.Errorf("removing from an old page gave %v", err)
	}
	if _, err := remove(t, a, mem, "friday-full"); err != nil {
		t.Fatal(err)
	}
	plan, _ := seeddata.Starter()
	plan.Version++
	if _, err := SavePlan(ctx, mem, plan, false); err != nil {
		t.Fatal(err)
	}
	prog, _ = mem.LoadProgramme(ctx)
	if got := weekSlot(prog, "friday").DayIDs; !slices.Equal(got, []string{"friday-upper"}) {
		t.Errorf("friday has %v", got)
	}
}

func TestADayAddedAfterItHasPassedIsNotMissed(t *testing.T) {
	ctx, mem, a, _ := newLog(t)
	thursday := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	a.now = func() time.Time { return thursday }
	state := func(at time.Time) string {
		prog, _ := mem.LoadProgramme(ctx)
		_, _, days := planWeek(prog, nil, at)
		return days[slices.IndexFunc(days, func(d model.GymDay) bool { return d.ID == "tuesday" })].State
	}
	if _, err := a.AddDay(ctx, arms("tuesday")); err != nil {
		t.Fatal(err)
	}
	if got := state(thursday); got != gymPassed {
		t.Errorf("this week it is %q", got)
	}
	prog, _ := mem.LoadProgramme(ctx)
	for i := range prog.Week {
		if prog.Week[i].Weekday != "tuesday" {
			prog.Week[i].DayIDs = nil
		}
	}
	if text, _, _ := planWeek(prog, nil, thursday); !strings.HasPrefix(text, "Nothing else is planned") {
		t.Error(text)
	}
	if got := state(thursday.AddDate(0, 0, 7)); got != gymMissed {
		t.Errorf("next week it is %q", got)
	}
}
