package app

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"health-dashboard/internal/model"
	"health-dashboard/internal/repo"
	"health-dashboard/internal/seeddata"
)

// newLog is a log that has just been set up, with a lower day open.
func newLog(t *testing.T) (context.Context, *repo.Memory, *App, model.Session) {
	t.Helper()
	ctx := context.Background()
	mem := repo.NewMemory()
	if err := Seed(ctx, mem); err != nil {
		t.Fatal(err)
	}
	a := New(mem, time.UTC)
	a.now = func() time.Time { return time.Date(2026, 11, 18, 8, 0, 0, 0, time.UTC) }
	if _, err := a.SaveSetup(ctx, model.Setup{GymDays: []string{"monday", "wednesday", "friday"}, Plates: gymUnits["kg"].plates}, nil); err != nil {
		t.Fatal(err)
	}
	s, err := a.CreateSession(ctx, "monday")
	if err != nil {
		t.Fatal(err)
	}
	return ctx, mem, a, s
}

func TestTheFirstWorkoutFindsTheWeight(t *testing.T) {
	ctx, mem, a, s := newLog(t)
	for _, ex := range s.Queue {
		if ex.Finding != (ex.ProgressMode == "load") {
			t.Errorf("%s finding %v", ex.ExerciseID, ex.Finding)
		}
	}
	set := func(kg float64, left int) model.Set { return model.Set{WeightKg: kg, Reps: 8, RIR: &left} }
	sets := []model.Set{set(39, 4), set(39, 4), set(59, 3), set(66, 1)}
	if _, err := a.SaveExercise(ctx, s.ID, "leg-press", model.SaveBody{Sets: sets}); err != nil {
		t.Fatal(err)
	}
	prog, _ := mem.LoadProgramme(ctx)
	if ex := prog.Exercise("leg-press"); ex.WeightKg != 66 || ex.Finding {
		t.Errorf("found %v, still finding %v", ex.WeightKg, ex.Finding)
	}
	if err := a.Abandon(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	prog, _ = mem.LoadProgramme(ctx)
	if ex := prog.Exercise("leg-press"); ex.WeightKg != 39 || !ex.Finding {
		t.Errorf("after discarding it is %v, finding %v", ex.WeightKg, ex.Finding)
	}
}

func TestALogWithWorkoutsDoesNotStartFinding(t *testing.T) {
	ctx, mem, a, s := newLog(t)
	left := 1
	set := model.Set{WeightKg: 39, Reps: 8, RIR: &left}
	if _, err := a.SaveExercise(ctx, s.ID, "leg-press", model.SaveBody{Sets: []model.Set{set}}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SaveSetup(ctx, model.Setup{GymDays: []string{"monday", "tuesday", "friday"}, Plates: []float64{20, 5}}, nil); err != nil {
		t.Fatal(err)
	}
	prog, _ := mem.LoadProgramme(ctx)
	if prog.Exercise("leg-press").Finding {
		t.Error("a found weight is being looked for again")
	}
	newer, _ := seeddata.Starter()
	newer.Version++
	if _, err := SavePlan(ctx, mem, newer, false); err != nil {
		t.Fatal(err)
	}
	prog, _ = mem.LoadProgramme(ctx)
	if prog.Exercise("leg-press").Finding || !prog.Exercise("rdl").Finding {
		t.Error("the new plan changed which weights are still to be found")
	}
}

func TestSomeonesOwnStack(t *testing.T) {
	ctx, mem, a, s := newLog(t)
	own := []float64{5, 15, 25, 35, 50}
	s, err := a.SaveStack(ctx, s.ID, "leg-press", own)
	if err != nil {
		t.Fatal(err)
	}
	if ex := s.Queue[0]; ex.BaselineWeight != 35 || !slices.Equal(ex.Weights, own) || !slices.Contains(own, ex.Warmups[0].WeightKg) {
		t.Errorf("session has %+v", ex)
	}
	newer, _ := seeddata.Starter()
	newer.Version++
	if _, err := SavePlan(ctx, mem, newer, false); err != nil {
		t.Fatal(err)
	}
	prog, _ := mem.LoadProgramme(ctx)
	if ex := prog.Exercise("leg-press"); fitted(*ex) != 35 || !slices.Equal(ex.Weights, own) {
		t.Errorf("plan has %+v", ex)
	}
	for name, c := range map[string]struct {
		lift    string
		weights []float64
	}{
		"falling":  {"leg-press", []float64{10, 5}},
		"twice":    {"leg-press", []float64{5, 5}},
		"zero":     {"leg-press", []float64{0, 5}},
		"too many": {"leg-press", make([]float64, 61)},
		"too much": {"leg-press", []float64{5, 501}},
		"a bar":    {"rdl", own},
	} {
		var input *InputError
		if _, err := a.SaveStack(ctx, s.ID, c.lift, c.weights); !errors.As(err, &input) {
			t.Errorf("%s gave %v", name, err)
		}
	}
}

func TestCorrectingAStackLosesNothing(t *testing.T) {
	ctx, mem, a, s := newLog(t)
	var err error
	for _, weights := range [][]float64{{5, 10}, {39, 50}, {5, 15, 25, 35, 45}} {
		if s, err = a.SaveStack(ctx, s.ID, "leg-press", weights); err != nil {
			t.Fatal(err)
		}
	}
	if ex := s.Queue[0]; ex.BaselineWeight != 35 || len(ex.Warmups) != 2 {
		t.Errorf("session has %v with warm-ups %v", ex.BaselineWeight, ex.Warmups)
	}
	ov, err := a.Overview(ctx)
	if err != nil || ov.Programme.Exercise("leg-press").WeightKg != 35 {
		t.Errorf("home shows %v, %v", ov.Programme.Exercise("leg-press").WeightKg, err)
	}
	forced, _ := seeddata.Starter()
	if _, err := SavePlan(ctx, mem, forced, true); err != nil {
		t.Fatal(err)
	}
	prog, _ := mem.LoadProgramme(ctx)
	if ex := prog.Exercise("leg-press"); !ex.OwnWeights || !ex.Finding {
		t.Errorf("a forced plan lost the stack or the mark: %+v", ex)
	}
	toPounds(&prog)
	toKilos(&prog)
	if ex := prog.Exercise("leg-press"); !ex.OwnWeights || len(ex.Weights) != 5 {
		t.Errorf("switching units lost the stack: %+v", ex)
	}
}

func TestARoughDayDoesNotKeepAWeightThatWasFailed(t *testing.T) {
	ctx, mem, a, s := newLog(t)
	set := func(kg float64, reps, left int) model.Set { return model.Set{WeightKg: kg, Reps: reps, RIR: &left} }
	if _, err := a.SetRoughDay(ctx, s.ID, true); err != nil {
		t.Fatal(err)
	}
	sets := []model.Set{set(39, 8, 4), set(45, 8, 4), set(52, 8, 4), set(59, 2, 0)}
	if _, err := a.SaveExercise(ctx, s.ID, "leg-press", model.SaveBody{Sets: sets}); err != nil {
		t.Fatal(err)
	}
	prog, _ := mem.LoadProgramme(ctx)
	if kg := prog.Exercise("leg-press").WeightKg; kg != 52 {
		t.Errorf("next time is %v", kg)
	}
}
