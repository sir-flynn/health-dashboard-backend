package app

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
	"health-dashboard/internal/repo"
	"health-dashboard/internal/seeddata"
)

func TestALogInPounds(t *testing.T) {
	ctx := context.Background()
	mem := repo.NewMemory()
	if err := Seed(ctx, mem); err != nil {
		t.Fatal(err)
	}
	a := New(mem, time.UTC)
	kilos := model.Setup{GymDays: []string{"monday", "wednesday", "friday"}, Plates: []float64{20, 10, 5, 2.5}}
	pounds := model.Setup{Unit: "lb", GymDays: kilos.GymDays, Plates: []float64{45, 25, 10, 5}}

	// Before the first workout it can go back and forth, and kg comes back as it was.
	before, _ := mem.LoadProgramme(ctx)
	for _, setup := range []model.Setup{pounds, kilos, pounds} {
		prog, err := a.SaveSetup(ctx, setup, nil)
		if err != nil {
			t.Fatal(err)
		}
		for i, ex := range prog.Exercises {
			ex.Plates, ex.PlanIncrement, ex.Finding = nil, 0, false
			if setup.Unit == "" && !reflect.DeepEqual(ex, before.Exercises[i]) {
				t.Errorf("%s came back as %+v", ex.ID, ex)
			}
		}
	}
	prog, _ := mem.LoadProgramme(ctx)
	press, rdl := prog.Exercise("leg-press"), prog.Exercise("rdl")
	if !slices.Equal(press.Weights[:5], []float64{10, 25, 40, 55, 70}) || press.WeightKg != 85 || press.Unit != "lb" {
		t.Errorf("leg press %+v", press)
	}
	if rdl.WeightKg != 10 || rdl.Increment != 5 || rdl.BarKg != 45 || rdl.Plates[0] != 45 {
		t.Errorf("rdl %+v", rdl)
	}

	s, err := a.CreateSession(ctx, "monday")
	if err != nil {
		t.Fatal(err)
	}
	left := 3
	set := model.Set{WeightKg: 85, Reps: 10, RIR: &left}
	if s.Unit != "lb" {
		t.Errorf("the session is in %q", s.Unit)
	}
	var tooMuch *InputError
	heavy := model.Set{WeightKg: 1101, Reps: 1, RIR: &left}
	if _, err := a.SaveExercise(ctx, s.ID, "leg-press", model.SaveBody{Sets: []model.Set{heavy}}); !errors.As(err, &tooMuch) {
		t.Errorf("1101 lb gave %v", err)
	}
	s, err = a.SaveExercise(ctx, s.ID, "leg-press", model.SaveBody{Sets: []model.Set{set, set, set, set}})
	if err != nil {
		t.Fatal(err)
	}
	if text := s.Queue[0].Adjustment; !strings.Contains(text, "100 lb") || strings.Contains(text, "kg") {
		t.Errorf("adjustment %q", text)
	}

	// From then on the unit is fixed, but the rest can change.
	var input *InputError
	if _, err := a.SaveSetup(ctx, kilos, nil); !errors.As(err, &input) {
		t.Errorf("changing the unit gave %v", err)
	}
	pounds.Plates = []float64{45, 10}
	if _, err := a.SaveSetup(ctx, pounds, nil); err != nil {
		t.Fatal(err)
	}

	// A newer plan is written in kg, and joins the log in pounds.
	newer, _ := seeddata.Starter()
	newer.Version++
	if _, err := SavePlan(ctx, mem, newer, false); err != nil {
		t.Fatal(err)
	}
	prog, _ = mem.LoadProgramme(ctx)
	if ex := prog.Exercise("leg-press"); ex.WeightKg != 100 || ex.Weights[1] != 25 || ex.Unit != "lb" {
		t.Errorf("after the new plan %+v", ex)
	}
	if ex := prog.Exercise("rdl"); ex.WeightKg != 10 || ex.Increment != 10 || unitOf(prog) != "lb" {
		t.Errorf("after the new plan %+v", ex)
	}
	forced, _ := seeddata.Starter()
	if _, err := SavePlan(ctx, mem, forced, true); err != nil {
		t.Fatal(err)
	}
	if prog, _ = mem.LoadProgramme(ctx); prog.Exercise("leg-press").WeightKg != 85 || unitOf(prog) != "lb" {
		t.Errorf("a forced plan lost the unit: %+v", prog.Setup)
	}
}

func TestAKiloLogRefusesATypo(t *testing.T) {
	left := 1
	set := model.Set{WeightKg: 800, Reps: 8, RIR: &left}
	if _, err := checkSave(model.SaveBody{Sets: []model.Set{set}}, progress.LoadKG, ""); err == nil {
		t.Error("800 kg was accepted")
	}
}

func TestAnOwnLiftFollowsTheUnit(t *testing.T) {
	plan, err := seeddata.Starter()
	if err != nil {
		t.Fatal(err)
	}
	toPounds(&plan)
	plan.Setup = &model.Setup{Unit: "lb", Plates: gymUnits["lb"].plates}
	plan.Exercises = append(plan.Exercises, newLift(plan, model.NewLift{Name: "Hip thrust", Muscle: "Hamstrings", Kind: "bar", Weight: 45, RepMin: 8, RepMax: 10}))
	if ex := plan.Exercise("own-hip-thrust"); ex.Unit != "lb" || ex.BarKg != 45 || ex.Increment != 5 {
		t.Errorf("in pounds %+v", ex)
	}
	toKilos(&plan)
	if ex := plan.Exercise("own-hip-thrust"); ex.Unit != "" || ex.BarKg != 20 || ex.WeightKg != 20 || ex.Increment != 2.5 {
		t.Errorf("in kilos %+v", ex)
	}
}
