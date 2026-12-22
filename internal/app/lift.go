package app

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
)

// The kinds of lift someone can add.
const (
	kindMachine    = "machine"
	kindBar        = "bar"
	kindPlates     = "plates"
	kindBodyweight = "bodyweight"
	kindHold       = "hold"
)

const (
	maxPlanLifts = 100
	maxName      = 40
	// spareReps is how far a bodyweight lift may climb past its range.
	spareReps = 5
	holdStep  = 5
	longHold  = 300
)

var errNotOwn = &InputError{Msg: "Only a lift you added yourself can be changed."}

// trainable are the muscles a lift can work, as the recommendation compares them.
var trainable = []string{"Quads", "Hamstrings", "Calves", "Back", "Chest", "Shoulders", "Biceps", "Triceps", "Core"}

// AddLift adds someone's own lift to the plan. It is not in a workout until it is put in one.
func (a *App) AddLift(ctx context.Context, lift model.NewLift) (model.Programme, error) {
	return a.editPlan(ctx, func(prog *model.Programme) error {
		lift.Name = tidyName(lift.Name)
		if err := checkLift(*prog, lift); err != nil {
			return err
		}
		prog.Exercises = append(prog.Exercises, newLift(*prog, lift))
		return nil
	})
}

func checkLift(prog model.Programme, lift model.NewLift) error {
	if err := checkLiftName(prog, "", lift.Name); err != nil {
		return err
	}
	if len(prog.Exercises) >= maxPlanLifts {
		return &InputError{Msg: "The plan has as many lifts as it can hold."}
	}
	if !slices.Contains(trainable, lift.Muscle) {
		return &InputError{Msg: "Choose the main muscle."}
	}
	switch lift.Kind {
	case kindMachine, kindBar, kindPlates:
		if lift.Weight < 0 || lift.Weight > gymUnits[unitOf(prog)].most || (lift.Kind == kindMachine && lift.Weight == 0) {
			return &InputError{Msg: "Enter a light weight to start with."}
		}
	case kindBodyweight:
	case kindHold:
		if lift.Seconds < holdStep || lift.Seconds > longHold {
			return &InputError{Msg: "Choose between 5 and 300 seconds."}
		}
		return nil
	default:
		return &InputError{Msg: "Choose what kind of lift it is."}
	}
	if lift.RepMin < 1 || lift.RepMax < lift.RepMin || lift.RepMax > 30 {
		return &InputError{Msg: "Choose between 1 and 30 reps, with the lower number first."}
	}
	return nil
}

func checkLiftName(prog model.Programme, id, name string) error {
	if length := utf8.RuneCountInString(name); length == 0 || length > maxName {
		return &InputError{Msg: "Give the lift a name of up to 40 letters."}
	}
	if slices.ContainsFunc(prog.Exercises, func(ex model.Exercise) bool { return ex.ID != id && strings.EqualFold(ex.Name, name) }) {
		return &InputError{Msg: "There is already a lift with that name."}
	}
	return nil
}

// RenameLift changes the name of someone's own lift. Finished workouts keep the name they were logged with.
func (a *App) RenameLift(ctx context.Context, id, name string) (model.Programme, error) {
	name = tidyName(name)
	return a.editPlan(ctx, func(prog *model.Programme) error {
		ex := prog.Exercise(id)
		if ex == nil || !ex.Own {
			return errNotOwn
		}
		if err := checkLiftName(*prog, id, name); err != nil {
			return err
		}
		ex.Name = name
		return nil
	})
}

// RemoveLift takes out someone's own lift that was never used, such as one added by mistake.
func (a *App) RemoveLift(ctx context.Context, id string) (model.Programme, error) {
	return a.editPlan(ctx, func(prog *model.Programme) error {
		ex := prog.Exercise(id)
		if ex == nil {
			return nil // It is gone already, such as when the first answer never arrived.
		}
		if !ex.Own {
			return errNotOwn
		}
		for _, day := range prog.Days {
			if slices.ContainsFunc(day.Slots, func(slot model.Slot) bool { return slot.ExerciseID == id }) {
				return &InputError{Msg: "Take it out of " + day.Title + " first."}
			}
		}
		sessions, err := a.repo.ListSessions(ctx)
		if err != nil {
			return err
		}
		for _, s := range sessions {
			if indexOf(s.Queue, id) >= 0 {
				return &InputError{Msg: "It is in a workout you have logged, so it has to stay."}
			}
		}
		prog.Exercises = slices.DeleteFunc(prog.Exercises, func(ex model.Exercise) bool { return ex.ID == id })
		return nil
	})
}

func newLift(prog model.Programme, lift model.NewLift) model.Exercise {
	ex := model.Exercise{
		ID: ownID(lift.Name, func(id string) bool { return prog.Exercise(id) != nil }), Name: lift.Name, Muscle: lift.Muscle, Own: true,
		Sets: 3, PlanSets: 3, MinSets: 2, RepMin: lift.RepMin, RepMax: lift.RepMax,
		RestSec: 90, RestMin: 60, RestMax: 180,
	}
	pace := &model.Tempo{First: "lift", Lift: 1.5, Top: 0.5, Lower: 2.5, Rest: 0.5}
	switch lift.Kind {
	case kindBodyweight:
		ex.LoadMode, ex.ProgressMode = progress.LoadBodyweight, progress.ModeReps
		ex.RepCap, ex.Tempo = lift.RepMax+spareReps, pace
		return ex
	case kindHold:
		ex.LoadMode, ex.ProgressMode = progress.LoadSeconds, progress.ModeSeconds
		ex.DurationSec, ex.DurationCap, ex.Increment = lift.Seconds, longHold, holdStep
		return ex
	}
	unit := unitOf(prog)
	ex.ProgressMode, ex.LoadMode, ex.Tempo = progress.ModeLoad, progress.LoadPerSide, pace
	ex.Unit, ex.Increment, ex.WeightKg = sessionUnit(prog), gymUnits[unit].step, lift.Weight
	ex.Finding, ex.WarmGroup, ex.WarmSets = true, strings.ToLower(lift.Muscle), 1
	switch lift.Kind {
	case kindMachine:
		ex.LoadMode = progress.LoadKG
	case kindBar:
		ex.BarKg = gymUnits[unit].bar
	}
	if ex.LoadMode == progress.LoadPerSide && prog.Setup != nil {
		usePlates(&ex, prog.Setup.Plates)
	}
	return ex
}

// ownID makes an id from a name, for something added in the app. Taken says whether an id is in use.
func ownID(name string, taken func(id string) bool) string {
	id := "own-" + strings.Trim(strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return r
		}
		return '-'
	}, strings.ToLower(name)), "-")
	free := id
	for n := 2; taken(free); n++ {
		free = id + "-" + strconv.Itoa(n)
	}
	return free
}
