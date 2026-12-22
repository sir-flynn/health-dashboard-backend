package app

import (
	"context"
	"errors"
	"slices"

	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
	"health-dashboard/internal/repo"
	"health-dashboard/internal/seeddata"
)

// Seed gives an empty store the starter plan. A stored plan is always left alone.
func Seed(ctx context.Context, r repo.Repo) error {
	_, err := r.LoadProgramme(ctx)
	if !errors.Is(err, repo.ErrNotFound) {
		return err
	}
	plan, err := seeddata.Starter()
	if err != nil {
		return err
	}
	return r.SaveProgramme(ctx, plan)
}

// SavePlan stores someone's own plan. A newer version is merged into the stored
// one and keeps the weights that training has moved. Force replaces it, except for the choices made in the app.
// It says whether anything was stored.
func SavePlan(ctx context.Context, r repo.Repo, plan model.Programme, force bool) (bool, error) {
	current, err := r.LoadProgramme(ctx)
	if errors.Is(err, repo.ErrNotFound) {
		return true, r.SaveProgramme(ctx, plan)
	}
	if err != nil {
		return false, err
	}
	switch {
	case force:
		plan.Generation = current.Generation
		keepSetup(current, &plan)
		return true, r.SaveProgramme(ctx, plan)
	case current.Version < plan.Version:
		return true, r.SaveProgramme(ctx, upgrade(current, plan))
	default:
		return false, nil
	}
}

// keepSetup makes a plan file, which is in kg, fit what someone chose in the app.
func keepSetup(current model.Programme, plan *model.Programme) {
	if unitOf(current) == model.UnitLB {
		toPounds(plan)
	}
	if current.Setup != nil {
		applySetup(plan, *current.Setup)
	}
	for i := range plan.Exercises {
		ex := &plan.Exercises[i]
		if old := current.Exercise(ex.ID); old != nil {
			keepStack(ex, *old)
			ex.Finding = old.Finding && ex.ProgressMode == progress.ModeLoad
		}
	}
	keepEdits(current, plan)
}

// upgrade takes the new plan and carries over what training has moved.
func upgrade(current, seed model.Programme) model.Programme {
	seed.Generation = current.Generation
	seed.Updated = current.Updated
	if unitOf(current) == model.UnitLB {
		toPounds(&seed) // Plan files are in kg.
	}
	for i := range seed.Exercises {
		ex := &seed.Exercises[i]
		if old := current.Exercise(ex.ID); old != nil {
			carry(ex, *old)
		}
	}
	for _, old := range current.Exercises {
		if seed.Exercise(old.ID) == nil {
			seed.Exercises = append(seed.Exercises, old)
		}
	}
	if current.Setup != nil {
		applySetup(&seed, *current.Setup)
	}
	keepEdits(current, &seed)
	return seed
}

// keepStack keeps the weights typed in for someone's own machine.
func keepStack(ex *model.Exercise, old model.Exercise) {
	if old.OwnWeights && ex.LoadMode == old.LoadMode {
		ex.Weights, ex.OwnWeights = old.Weights, true
	}
}

// carry keeps what training has moved. A lift that now progresses in another way starts from the new plan.
func carry(ex *model.Exercise, old model.Exercise) {
	keepStack(ex, old)
	// Rest is only a learned value once the old plan had a range for it.
	if old.RestMax > 0 && old.RestSec >= ex.RestMin && old.RestSec <= ex.RestMax {
		ex.RestSec = old.RestSec
	}
	if ex.ProgressMode != old.ProgressMode {
		return
	}
	switch ex.ProgressMode {
	case progress.ModeSeconds:
		setStage(ex, old.Stage)
		if old.DurationSec > 0 {
			ex.DurationSec = old.DurationSec
		}
	case progress.ModeReps:
		ex.RepMin, ex.RepMax = old.RepMin, old.RepMax
	default:
		ex.WeightKg = carryWeight(*ex, old)
		ex.Finding = old.Finding
	}
}

// carryWeight keeps the weight exactly, unless it is counted differently now or the equipment has changed.
func carryWeight(ex, old model.Exercise) float64 {
	weight := old.WeightKg
	switch {
	case old.LoadMode == progress.LoadKG && ex.LoadMode == progress.LoadPerSide:
		weight /= 2 // The total becomes the plates on each side.
	case old.LoadMode == progress.LoadPerSide && ex.LoadMode == progress.LoadKG:
		weight *= 2
	case slices.Equal(ex.Weights, old.Weights) && ex.Increment == planIncrement(old):
		return weight
	}
	return progress.Snap(ex.Weights, ex.Increment, weight)
}
