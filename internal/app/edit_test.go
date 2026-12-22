package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"health-dashboard/internal/model"
	"health-dashboard/internal/repo"
	"health-dashboard/internal/seeddata"
)

func daySlots(t *testing.T, r repo.Repo, id string) []model.Slot {
	t.Helper()
	prog, err := r.LoadProgramme(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	slots := slices.Clone(prog.Day(id).Slots)
	for i := range slots {
		if slots[i].Sets == 0 {
			slots[i].Sets = plannedSets(*prog.Exercise(slots[i].ExerciseID))
		}
	}
	return slots
}

// saveSlots changes only the lifts of a workout.
func saveSlots(t *testing.T, a *App, r repo.Repo, id string, from, to []model.Slot) (model.Programme, error) {
	t.Helper()
	prog, err := r.LoadProgramme(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	before := model.Workout{Title: prog.Day(id).Title, Weekdays: weekdaysOf(prog, id), Slots: from}
	after := before
	after.Slots = to
	return a.SaveDay(context.Background(), id, before, after)
}

func TestSomeonesOwnWorkout(t *testing.T) {
	ctx, mem, a, s := newLog(t)
	prog, err := a.AddLift(ctx, model.NewLift{Name: "  Hip   thrust ", Muscle: "Hamstrings", Kind: "bar", Weight: 10, RepMin: 8, RepMax: 12})
	if err != nil {
		t.Fatal(err)
	}
	thrust := prog.Exercise("own-hip-thrust")
	if thrust == nil || thrust.Name != "Hip thrust" || thrust.BarKg != 20 || !thrust.Finding || len(thrust.Plates) == 0 {
		t.Fatalf("new lift %+v", thrust)
	}
	slots := []model.Slot{{ExerciseID: "own-hip-thrust", Sets: 3}, {ExerciseID: "plank", Sets: 5}, {ExerciseID: "leg-press", Sets: 2}}
	if _, err := saveSlots(t, a, mem, "monday", daySlots(t, mem, "monday"), slots); err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		prog, _ := mem.LoadProgramme(ctx)
		if got := prog.Day("monday").Slots; len(got) != 3 || got[0].ExerciseID != "own-hip-thrust" || got[2].Sets != 2 {
			t.Errorf("%s: monday is %+v", when, got)
		}
		if prog.Exercise("own-hip-thrust") == nil || prog.Exercise("plank").Sets != 5 {
			t.Errorf("%s: a lift is missing, or plank has %d sets", when, prog.Exercise("plank").Sets)
		}
		wednesday := prog.Day("wednesday").Slots
		if at := slices.IndexFunc(wednesday, func(s model.Slot) bool { return s.ExerciseID == "plank" }); wednesday[at].Sets != 3 {
			t.Errorf("%s: wednesday's plank has %d sets", when, wednesday[at].Sets)
		}
	}
	check("saved")
	for _, force := range []bool{false, true} {
		plan, _ := seeddata.Starter()
		plan.Version += 5
		if _, err := SavePlan(ctx, mem, plan, force); err != nil {
			t.Fatal(err)
		}
		check("after a new plan")
	}

	// The open session is as it was, and the next one has the new lifts.
	if open, _ := a.GetSession(ctx, s.ID); len(open.Queue) != 9 {
		t.Errorf("the open session has %d lifts", len(open.Queue))
	}
	if err := a.Abandon(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	next, err := a.CreateSession(ctx, "monday")
	if err != nil {
		t.Fatal(err)
	}
	if q := next.Queue; len(q) != 3 || q[1].Sets != 5 || q[2].Sets != 2 || len(q[0].Warmups) == 0 {
		t.Errorf("next session %+v", q)
	}
}

func TestEditsThatDoNotFit(t *testing.T) {
	ctx, mem, a, _ := newLog(t)
	var input *InputError
	for name, slots := range map[string][]model.Slot{
		"empty":   {},
		"twice":   {{ExerciseID: "rdl", Sets: 3}, {ExerciseID: "rdl", Sets: 3}},
		"unknown": {{ExerciseID: "nope", Sets: 3}},
		"no sets": {{ExerciseID: "rdl"}},
		"nine":    {{ExerciseID: "rdl", Sets: 9}},
	} {
		if _, err := saveSlots(t, a, mem, "monday", daySlots(t, mem, "monday"), slots); !errors.As(err, &input) {
			t.Errorf("%s gave %v", name, err)
		}
	}
	good := model.NewLift{Name: "Lunge", Muscle: "Quads", Kind: "machine", Weight: 10, RepMin: 8, RepMax: 10}
	for name, change := range map[string]func(*model.NewLift){
		"no name":        func(l *model.NewLift) { l.Name = " " },
		"taken":          func(l *model.NewLift) { l.Name = "leg PRESS" },
		"no muscle":      func(l *model.NewLift) { l.Muscle = "" },
		"no kind":        func(l *model.NewLift) { l.Kind = "" },
		"no weight":      func(l *model.NewLift) { l.Weight = 0 },
		"reps backwards": func(l *model.NewLift) { l.RepMin = 12 },
		"long hold":      func(l *model.NewLift) { l.Kind, l.Seconds = "hold", 301 },
	} {
		lift := good
		change(&lift)
		if _, err := a.AddLift(ctx, lift); !errors.As(err, &input) {
			t.Errorf("%s gave %v", name, err)
		}
	}
	// Names without plain letters still get ids of their own.
	for _, name := range []string{"深蹲", "硬拉"} {
		good.Name = name
		if _, err := a.AddLift(ctx, good); err != nil {
			t.Errorf("%s gave %v", name, err)
		}
	}
}

func TestAnOldPageCannotUndoANewerChange(t *testing.T) {
	_, mem, a, _ := newLog(t)
	old := daySlots(t, mem, "monday")
	if _, err := saveSlots(t, a, mem, "monday", old, []model.Slot{{ExerciseID: "rdl", Sets: 3}, {ExerciseID: "plank", Sets: 3}}); err != nil {
		t.Fatal(err)
	}
	var input *InputError
	if _, err := saveSlots(t, a, mem, "monday", old, []model.Slot{{ExerciseID: "leg-press", Sets: 3}}); !errors.As(err, &input) {
		t.Errorf("the old page gave %v", err)
	}
	if got := daySlots(t, mem, "monday"); len(got) != 2 {
		t.Errorf("monday is %+v", got)
	}
}

func TestRaisedSets(t *testing.T) {
	ctx, mem, a, s := newLog(t)
	raise := func(id string) {
		t.Helper()
		from := daySlots(t, mem, "monday")
		to := slices.Clone(from)
		for i := range to {
			if to[i].ExerciseID == id {
				to[i].Sets = 5
			}
		}
		if _, err := saveSlots(t, a, mem, "monday", from, to); err != nil {
			t.Fatal(err)
		}
	}
	sets := func(s model.Session, id string) int { return s.Queue[indexOf(s.Queue, id)].Sets }
	log := func(s model.Session, left int) model.Session {
		t.Helper()
		set := model.Set{Seconds: 45, RIR: &left}
		s, err := a.SaveExercise(ctx, s.ID, "plank", model.SaveBody{Sets: []model.Set{set, set, set}})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	start := func(id string) model.Session {
		t.Helper()
		s, err := a.CreateSession(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	// An open session, logged or discarded, does not take the raise back.
	log(s, 1)
	raise("plank")
	raise("smith-bench")
	if err := a.Abandon(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	s = start("monday")
	if got := sets(s, "plank"); got != 5 {
		t.Errorf("monday has %d planks", got)
	}

	// Another version of the lift gets the same sets, and so does going back.
	for _, to := range [][2]string{{"smith-bench", "flat-bench"}, {"flat-bench", "smith-bench"}} {
		var err error
		if s, err = a.SwapExercise(ctx, s.ID, to[0], to[1]); err != nil || sets(s, to[1]) != 5 {
			t.Errorf("%s has %d sets, %v", to[1], sets(s, to[1]), err)
		}
	}
	if err := a.Abandon(ctx, s.ID); err != nil {
		t.Fatal(err)
	}

	// A hard, rough day takes a set off each workout, and says so.
	s = start("wednesday")
	if got := sets(s, "plank"); got != 3 {
		t.Errorf("wednesday has %d planks", got)
	}
	if _, err := a.SetRoughDay(ctx, s.ID, true); err != nil {
		t.Fatal(err)
	}
	s = log(s, 0)
	if text := s.Queue[indexOf(s.Queue, "plank")].Adjustment; !strings.Contains(text, "2 sets") {
		t.Error(text)
	}
	if _, err := a.Complete(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	s = start("wednesday")
	if got := sets(s, "plank"); got != 2 {
		t.Errorf("after a rough day wednesday has %d planks", got)
	}
}

func TestAnEditedWorkoutOutlivesItsPlan(t *testing.T) {
	ctx, mem, a, _ := newLog(t)
	if _, err := saveSlots(t, a, mem, "friday-full", daySlots(t, mem, "friday-full"), []model.Slot{{ExerciseID: "rdl", Sets: 3}}); err != nil {
		t.Fatal(err)
	}
	plan, _ := seeddata.Starter()
	plan.Version++
	plan.Days = plan.Days[:3]
	plan.Week[5].DayIDs = plan.Week[5].DayIDs[:1]
	if _, err := SavePlan(ctx, mem, plan, false); err != nil {
		t.Fatal(err)
	}
	if got := daySlots(t, mem, "friday-full"); len(got) != 1 {
		t.Errorf("friday-full is %+v", got)
	}
}

func TestTwoPagesOpenBeforeTheFirstChange(t *testing.T) {
	_, mem, a, _ := newLog(t)
	monday, wednesday := daySlots(t, mem, "monday"), daySlots(t, mem, "wednesday")
	withSets := func(slots []model.Slot, id string, sets int) []model.Slot {
		out := slices.Clone(slots)
		out[slices.IndexFunc(out, func(s model.Slot) bool { return s.ExerciseID == id })].Sets = sets
		return out
	}
	raised := withSets(monday, "plank", 5)
	for range 2 { // The second is the same save sent again.
		if _, err := saveSlots(t, a, mem, "monday", monday, raised); err != nil {
			t.Fatal(err)
		}
	}
	var input *InputError
	if _, err := saveSlots(t, a, mem, "monday", monday, withSets(monday, "leg-press", 2)); !errors.As(err, &input) {
		t.Errorf("the old monday page gave %v", err)
	}
	if got := daySlots(t, mem, "monday"); !slices.EqualFunc(got, raised, func(a, b model.Slot) bool { return a.ExerciseID == b.ExerciseID && a.Sets == b.Sets }) {
		t.Errorf("monday is %+v", got)
	}
	if _, err := saveSlots(t, a, mem, "wednesday", wednesday, withSets(wednesday, "curl", 2)); err != nil {
		t.Errorf("wednesday did not change, but gave %v", err)
	}
}

func TestSwappingAfterARoughDayKeepsTheSets(t *testing.T) {
	ctx, mem, a, s := newLog(t)
	if err := a.Abandon(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	prog, _ := mem.LoadProgramme(ctx)
	raise(&prog, prog.Exercise("smith-bench"), 5)
	raise(&prog, prog.Exercise("flat-bench"), 5)
	day := prog.Day("monday")
	day.Slots[slices.IndexFunc(day.Slots, func(s model.Slot) bool { return s.ExerciseID == "smith-bench" })].Sets = 5
	prog.Exercise("smith-bench").Sets = 4 // A rough day took one off.
	if err := mem.SaveProgramme(ctx, prog); err != nil {
		t.Fatal(err)
	}
	s, err := a.CreateSession(ctx, "monday")
	if err != nil {
		t.Fatal(err)
	}
	for _, to := range [][2]string{{"smith-bench", "flat-bench"}, {"flat-bench", "smith-bench"}, {"smith-bench", "flat-bench"}} {
		if s, err = a.SwapExercise(ctx, s.ID, to[0], to[1]); err != nil {
			t.Fatal(err)
		}
		if got := s.Queue[indexOf(s.Queue, to[1])].Sets; got != 4 {
			t.Errorf("%s has %d sets", to[1], got)
		}
	}
}

func TestAWorkoutNeverHasNoSets(t *testing.T) {
	ex := model.Exercise{Sets: 4, PlanSets: 5, Raised: true}
	if got := setsNow(ex, model.Slot{Sets: 1}); got != 1 {
		t.Errorf("%d sets", got)
	}
}
