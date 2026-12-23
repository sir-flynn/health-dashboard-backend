package app

import (
	"context"
	"strings"
	"testing"

	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
	"health-dashboard/internal/repo"
	"health-dashboard/internal/seeddata"
)

// versionOne is the shape the live table held before the plan changed.
func versionOne() model.Programme {
	return model.Programme{
		Goal: "old",
		Exercises: []model.Exercise{
			{ID: "leg-press", LoadMode: "kg", ProgressMode: "load", WeightKg: 40, Sets: 3, RepMin: 8, RepMax: 10, RestSec: 120},
			{ID: "rdl", LoadMode: "kg", ProgressMode: "load", WeightKg: 20, Sets: 3, RestSec: 120},
			{ID: "incline-press", LoadMode: "kg", ProgressMode: "load", WeightKg: 50, Sets: 3, RestSec: 120},
			{ID: "smith-bench", LoadMode: "per_side", ProgressMode: "load", WeightKg: 7.5, Sets: 3},
			{ID: "pull-up", LoadMode: "bodyweight", ProgressMode: "reps", RepMin: 6, RepMax: 9, Sets: 3},
			{ID: "plank", LoadMode: "seconds", ProgressMode: "seconds", DurationSec: 50, Sets: 3},
			{ID: "extra", LoadMode: "kg", ProgressMode: "load", WeightKg: 10},
		},
	}
}

func TestSeedUpgradesThePlanAndKeepsProgress(t *testing.T) {
	ctx := context.Background()
	newer, err := seeddata.Starter()
	if err != nil {
		t.Fatal(err)
	}
	mem := repo.NewMemory()
	if err := mem.SaveProgramme(ctx, versionOne()); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second run must change nothing
		if _, err := SavePlan(ctx, mem, newer, false); err != nil {
			t.Fatal(err)
		}
	}
	prog, _ := mem.LoadProgramme(ctx)
	for id, want := range map[string]float64{"leg-press": 39, "rdl": 10, "incline-press": 25, "smith-bench": 7.5, "extra": 10} {
		if got := prog.Exercise(id).WeightKg; got != want {
			t.Errorf("%s %v want %v", id, got, want)
		}
	}
	if prog.Exercise("pull-up").RepMin != 6 || prog.Exercise("plank").DurationSec != 50 || prog.Exercise("calf-press") == nil {
		t.Fatal("progress or new lifts missing")
	}
	if prog.Generation != 2 {
		t.Fatalf("written %d times", prog.Generation)
	}
}

func TestSessionFromAnOlderPlanLeavesTheNewOneAlone(t *testing.T) {
	prog := model.Programme{Version: 2, Exercises: []model.Exercise{{ID: "incline-press", WeightKg: 30, Sets: 3}}}
	ex := model.SessionExercise{ExerciseID: "incline-press"}
	apply(&prog, model.Session{}, ex, progress.Result{WeightKg: 60, Sets: 2})
	if prog.Exercises[0].WeightKg != 30 || prog.Exercises[0].Sets != 3 {
		t.Fatalf("%+v", prog.Exercises[0])
	}
	apply(&prog, model.Session{PlanVersion: 2}, ex, progress.Result{WeightKg: 32.5, Sets: 3})
	if prog.Exercises[0].WeightKg != 32.5 {
		t.Fatalf("%+v", prog.Exercises[0])
	}
}

func TestEveryPlannedWeightCanBeLoaded(t *testing.T) {
	ctx := context.Background()
	a := newTestApp(t)
	prog, _ := a.repo.LoadProgramme(ctx)
	for _, ex := range prog.Exercises {
		if got := progress.Snap(ex.Weights, ex.Increment, ex.WeightKg); got != ex.WeightKg {
			t.Errorf("%s starts at %v, closest is %v", ex.ID, ex.WeightKg, got)
		}
		if ex.SwapGroup != "" && len(swapsFor(prog, ex)) < 2 {
			t.Errorf("%s has nothing to swap with", ex.ID)
		}
	}
}

func TestSwapKeepsEachVersionsWeight(t *testing.T) {
	ctx := context.Background()
	a := newTestApp(t)
	sess, err := a.CreateSession(ctx, "monday")
	if err != nil {
		t.Fatal(err)
	}
	at := indexOf(sess.Queue, "low-row")
	sess, err = a.SwapExercise(ctx, sess.ID, "low-row", "cable-row")
	if err != nil {
		t.Fatal(err)
	}
	row := sess.Queue[at]
	if row.ExerciseID != "cable-row" || row.BaselineWeight != 23 || len(row.Warmups) != 2 || len(row.Swaps) != 2 {
		t.Fatalf("swapped %+v", row)
	}
	two := 2
	body := model.SaveBody{Sets: []model.Set{{WeightKg: 27, Reps: 12, RIR: &two}, {WeightKg: 27, Reps: 12, RIR: &two}}, Feedback: " Felt good "}
	sess, err = a.SaveExercise(ctx, sess.ID, "cable-row", body)
	if err != nil {
		t.Fatal(err)
	}
	if sess.Queue[at].Effort != "solid" || sess.Queue[at].Feedback != "Felt good" {
		t.Fatalf("saved %+v", sess.Queue[at])
	}
	prog, _ := a.repo.LoadProgramme(ctx)
	if prog.Exercise("cable-row").WeightKg != 32 || prog.Exercise("low-row").WeightKg != 25 {
		t.Fatal("the two rows share a weight")
	}
	if _, err := a.SwapExercise(ctx, sess.ID, "cable-row", "low-row"); err == nil {
		t.Fatal("swapped a logged lift")
	}
	if _, err := a.SwapExercise(ctx, sess.ID, "triceps", "cable-curl"); err == nil {
		t.Fatal("swapped across groups")
	}
}

func TestUnratedSetIsRejected(t *testing.T) {
	ctx := context.Background()
	a := newTestApp(t)
	sess, _ := a.CreateSession(ctx, "monday")
	one := 1
	body := model.SaveBody{Sets: []model.Set{{WeightKg: 39, Reps: 8, RIR: &one}, {WeightKg: 39, Reps: 8}}}
	if _, err := a.SaveExercise(ctx, sess.ID, "leg-press", body); err == nil {
		t.Fatal("accepted a set with no rating")
	}
}

func TestLongNotesAreRejected(t *testing.T) {
	long := strings.Repeat("a", maxNoteChars+1)
	one := 1
	sets := []model.Set{{Reps: 8, RIR: &one}}
	if _, err := checkSave(model.SaveBody{Sets: sets, Feedback: long}, progress.LoadKG, ""); err == nil {
		t.Fatal("accepted long feedback")
	}
	if _, err := checkSave(model.SaveBody{Sets: sets, Warmups: []model.Warmup{{Note: long}}}, progress.LoadKG, ""); err == nil {
		t.Fatal("accepted a long warm-up note")
	}
}

func TestNotesSurviveCompletion(t *testing.T) {
	ctx := context.Background()
	a := newTestApp(t)
	sess, _ := a.CreateSession(ctx, "monday")
	if _, err := a.Complete(ctx, sess.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetNotes(ctx, sess.ID, " Legs heavy "); err != nil {
		t.Fatal(err)
	}
	got, _ := a.GetSession(ctx, sess.ID)
	if got.Notes != "Legs heavy" || got.Status != "complete" {
		t.Fatalf("%+v", got)
	}
}

func TestTargetIsOneMoreThanTheWeakestSet(t *testing.T) {
	ex := model.Exercise{LoadMode: "kg", WeightKg: 40, RepMin: 8, RepMax: 10}
	prev := model.SessionExercise{LoadMode: "kg", ActualSets: []model.Set{{WeightKg: 30, Reps: 12}, {WeightKg: 41, Reps: 9}, {WeightKg: 41, Reps: 8}}}
	if got := targetReps(ex, prev); got != 9 {
		t.Fatalf("got %d", got)
	}
	ex.WeightKg = 45
	if got := targetReps(ex, prev); got != 8 {
		t.Fatalf("heavier now, got %d", got)
	}
}

func TestAPlanChangeKeepsTheExactWeight(t *testing.T) {
	lift := func(load string, kg, step float64) model.Exercise {
		return model.Exercise{ProgressMode: "load", LoadMode: load, WeightKg: kg, Increment: step}
	}
	for name, c := range map[string]struct {
		old, plan model.Exercise
		want      float64
	}{
		"typed between two steps":  {lift("kg", 22.5, 5), lift("kg", 10, 5), 22.5},
		"a new step":               {lift("kg", 22, 2.5), lift("kg", 10, 5), 20},
		"total to each side":       {lift("kg", 40, 5), lift("per_side", 10, 5), 20},
		"each side to total":       {lift("per_side", 30, 5), lift("kg", 10, 5), 60},
		"bodyweight to a weighted": {model.Exercise{ProgressMode: "reps", LoadMode: "bodyweight", RepMin: 5}, lift("kg", 20, 5), 20},
	} {
		if carry(&c.plan, c.old); c.plan.WeightKg != c.want {
			t.Errorf("%s: %v, want %v", name, c.plan.WeightKg, c.want)
		}
	}
}

func TestWarmupTimesAreCheckedLikeSetTimes(t *testing.T) {
	left := 2
	body, err := checkSave(model.SaveBody{Sets: []model.Set{{Reps: 8, RIR: &left}}, Warmups: []model.Warmup{
		{Reps: 6, StartedAt: "2026-12-23T07:10:00Z", At: "2026-12-23T07:10:30Z"},
		{Reps: 4, StartedAt: "2026-12-23T07:12:30Z", At: "2026-12-23T07:12:00Z"},
		{Reps: 4, StartedAt: "2026-12-23T07:12:30Z", At: "soon"},
	}}, progress.LoadKG, "")
	if err != nil {
		t.Fatal(err)
	}
	if w := body.Warmups[0]; w.StartedAt == "" || w.At == "" {
		t.Errorf("good times were dropped: %+v", w)
	}
	if w := body.Warmups[1]; w.StartedAt != "" || w.At == "" {
		t.Errorf("a start after the end was kept: %+v", w)
	}
	if w := body.Warmups[2]; w.StartedAt != "" || w.At != "" {
		t.Errorf("a time that is not one was kept: %+v", w)
	}
}
