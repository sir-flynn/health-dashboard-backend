package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"health-dashboard/internal/model"
	"health-dashboard/internal/repo"
	"health-dashboard/internal/seeddata"
)

func TestSetupMovesTheGymDaysAndUsesThePlates(t *testing.T) {
	ctx := context.Background()
	mem := repo.NewMemory()
	if err := Seed(ctx, mem); err != nil {
		t.Fatal(err)
	}
	a := New(mem, time.UTC)
	if ov, err := a.Overview(ctx); err != nil || !ov.NeedsSetup {
		t.Fatalf("a new log does not ask for setup, %v", err)
	}
	prog, err := a.SaveSetup(ctx, model.Setup{GymDays: []string{"saturday", "sunday", "tuesday"}, Plates: []float64{5, 20, 10}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for at, want := range map[int]string{0: "monday", 2: "wednesday", 6: "friday-upper"} {
		if ids := prog.Week[at].DayIDs; len(ids) == 0 || ids[0] != want {
			t.Errorf("%s has %v, want %s", prog.Week[at].Weekday, ids, want)
		}
	}
	if len(gymWeekdays(prog.Week)) != 3 || prog.Week[1].Kind != "run" {
		t.Errorf("week %+v", prog.Week)
	}
	if ex := prog.Exercise("rdl"); ex.Increment != 5 || ex.WeightKg != 5 || ex.Plates[0] != 20 || ex.Plates[2] != 5 {
		t.Errorf("rdl %+v", ex)
	}
	if ex := prog.Exercise("leg-press"); ex.Increment != 7 || ex.Plates != nil {
		t.Errorf("leg press %+v", ex)
	}
	if ov, _ := a.Overview(ctx); ov.NeedsSetup {
		t.Error("it still asks for setup")
	}

	// A newer plan keeps the choices, and so does a change back to small plates.
	newer, _ := seeddata.Starter()
	newer.Version++
	if _, err := SavePlan(ctx, mem, newer, false); err != nil {
		t.Fatal(err)
	}
	prog, _ = mem.LoadProgramme(ctx)
	if len(prog.Week[0].DayIDs) == 0 || prog.Exercise("rdl").Increment != 5 || prog.Setup == nil {
		t.Errorf("the new plan lost the setup: %+v", prog.Setup)
	}
	prog, err = a.SaveSetup(ctx, model.Setup{GymDays: []string{"monday", "wednesday", "friday"}, Plates: []float64{20, 1.25}}, nil)
	if err != nil || prog.Exercise("rdl").Increment != 2.5 || len(prog.Week[1].DayIDs) == 0 {
		t.Errorf("changing back gave %+v, %v", prog.Week, err)
	}
}

func TestSetupRefusesWhatDoesNotFit(t *testing.T) {
	ctx := context.Background()
	mem := repo.NewMemory()
	if err := Seed(ctx, mem); err != nil {
		t.Fatal(err)
	}
	days, plates := []string{"monday", "wednesday", "friday"}, []float64{20, 10}
	for name, setup := range map[string]model.Setup{
		"two days":      {GymDays: days[:2], Plates: plates},
		"same day":      {GymDays: []string{"monday", "monday", "friday"}, Plates: plates},
		"unknown day":   {GymDays: []string{"monday", "someday", "friday"}, Plates: plates},
		"no plates":     {GymDays: days},
		"unknown plate": {GymDays: days, Plates: []float64{-1}},
	} {
		var input *InputError
		if _, err := New(mem, time.UTC).SaveSetup(ctx, setup, nil); !errors.As(err, &input) {
			t.Errorf("%s gave %v", name, err)
		}
	}
}

func TestWeightsStayLoadableWhenThePlatesChange(t *testing.T) {
	ctx := context.Background()
	days := []string{"monday", "wednesday", "friday"}
	for name, c := range map[string]struct {
		weight, step         float64
		first, then          []float64
		wantWeight, wantStep float64
	}{
		"typed, then the small plate goes": {6.25, 2.5, gymUnits["kg"].plates, []float64{20, 10, 5, 2.5}, 5, 2.5},
		"another single plate":             {15, 2.5, []float64{15}, []float64{10}, 10, 10},
		"nothing changes":                  {6.25, 2.5, gymUnits["kg"].plates, gymUnits["kg"].plates, 6.25, 2.5},
		"the plan's small step returns":    {20, 1.25, []float64{20, 10, 5}, gymUnits["kg"].plates, 20, 1.25},
		"the plan's big step returns":      {20, 5, []float64{20, 10}, gymUnits["kg"].plates, 20, 5},
	} {
		mem := repo.NewMemory()
		plan, _ := seeddata.Starter()
		plan.Exercise("rdl").WeightKg, plan.Exercise("rdl").Increment = c.weight, c.step
		if err := mem.SaveProgramme(ctx, plan); err != nil {
			t.Fatal(err)
		}
		for _, plates := range [][]float64{c.first, c.then} {
			if _, err := New(mem, time.UTC).SaveSetup(ctx, model.Setup{GymDays: days, Plates: plates}, nil); err != nil {
				t.Fatal(err)
			}
		}
		got, _ := mem.LoadProgramme(ctx)
		if ex := got.Exercise("rdl"); ex.WeightKg != c.wantWeight || ex.Increment != c.wantStep {
			t.Errorf("%s: %v in steps of %v", name, ex.WeightKg, ex.Increment)
		}
	}
}

func TestAnOpenSessionCannotBringBackAWeightThePlatesCannotMake(t *testing.T) {
	ctx := context.Background()
	for _, discard := range []bool{false, true} {
		mem := repo.NewMemory()
		plan, _ := seeddata.Starter()
		plan.Exercise("rdl").WeightKg = 17.5
		if err := mem.SaveProgramme(ctx, plan); err != nil {
			t.Fatal(err)
		}
		a := New(mem, time.UTC)
		s, err := a.CreateSession(ctx, "monday")
		if err != nil {
			t.Fatal(err)
		}
		left := 1
		set := model.Set{WeightKg: 17.5, Reps: 8, RIR: &left}
		log := func() {
			if _, err := a.SaveExercise(ctx, s.ID, "rdl", model.SaveBody{Sets: []model.Set{set, set, set}}); err != nil {
				t.Fatal(err)
			}
		}
		if discard {
			log()
		}
		if _, err := a.SaveSetup(ctx, model.Setup{GymDays: []string{"monday", "wednesday", "friday"}, Plates: []float64{20, 10, 5}}, nil); err != nil {
			t.Fatal(err)
		}
		if discard {
			if err := a.Abandon(ctx, s.ID); err != nil {
				t.Fatal(err)
			}
		} else {
			log()
		}
		got, _ := mem.LoadProgramme(ctx)
		if kg := got.Exercise("rdl").WeightKg; kg != 15 {
			t.Errorf("discard %v left %v a side", discard, kg)
		}
	}
}
