package app

import (
	"context"

	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
)

// maxPins is more than any stack has.
const maxPins = 60

// SaveStack takes the weights on someone's own machine, lightest first, for this session and the plan.
func (a *App) SaveStack(ctx context.Context, sessionID, exerciseID string, weights []float64) (model.Session, error) {
	return a.retry(func() (model.Session, error) {
		sess, ex, err := a.openExercise(ctx, sessionID, exerciseID)
		if err != nil {
			return model.Session{}, err
		}
		if err := checkStack(*ex, weights); err != nil {
			return model.Session{}, err
		}
		prog, err := a.repo.LoadProgramme(ctx)
		if err != nil {
			return model.Session{}, err
		}
		ex.Weights = weights
		// The plan keeps the weight it had, so correcting a typo in the list loses nothing.
		weight := ex.BaselineWeight
		if pe := prog.Exercise(exerciseID); pe != nil && pe.LoadMode == progress.LoadKG {
			pe.Weights, pe.OwnWeights = weights, true
			weight = pe.WeightKg
			ex.Warm = ex.Warm || len(ex.Warmups) > 0
			if ex.Warm {
				ex.Warmups = warmupsFor(*pe)
			}
		}
		ex.BaselineWeight = progress.SnapDown(weights, weight)
		if err := a.repo.SaveSession(ctx, sess); err != nil {
			return model.Session{}, err
		}
		if err := a.repo.SaveProgramme(ctx, prog); err != nil {
			return model.Session{}, err
		}
		return sess, nil
	})
}

// fitted is the weight to load. On someone's own machine that is one of its pins.
func fitted(ex model.Exercise) float64 {
	if !ex.OwnWeights {
		return ex.WeightKg
	}
	return progress.SnapDown(ex.Weights, ex.WeightKg)
}

func checkStack(ex model.SessionExercise, weights []float64) error {
	if ex.Status == "done" {
		return &InputError{Msg: "This lift is already logged."}
	}
	if ex.LoadMode != progress.LoadKG {
		return &InputError{Msg: "This lift does not use a machine's stack."}
	}
	if len(weights) < 2 || len(weights) > maxPins {
		return &InputError{Msg: "Enter between 2 and 60 weights."}
	}
	most := gymUnits[model.UnitOr(ex.Unit)].most
	rising := true
	for i := 1; i < len(weights); i++ {
		rising = rising && weights[i] > weights[i-1]
	}
	if !rising || weights[0] <= 0 || weights[len(weights)-1] > most {
		return &InputError{Msg: "Enter the weights from lightest to heaviest, each one once."}
	}
	return nil
}
