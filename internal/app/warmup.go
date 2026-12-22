package app

import (
	"math"

	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
)

type ramp struct {
	share float64
	reps  int
	note  string
}

// Few reps, so the warm-up does not cost any of the working sets.
var ramps = map[int][]ramp{
	1: {{0.65, 5, "Groove the movement. It should feel easy."}},
	2: {{0.55, 6, "Easy and smooth."}, {0.75, 4, "Step up. Stop well short of tired."}},
}

// planWarmups gives the first lift for each muscle area its lighter sets.
func planWarmups(prog model.Programme, slots []model.Slot) []model.Slot {
	warm := map[string]bool{}
	out := make([]model.Slot, len(slots))
	for i, slot := range slots {
		out[i] = slot
		out[i].Warmups = nil
		ex := prog.Exercise(slot.ExerciseID)
		if ex == nil || ex.WarmGroup == "" || warm[ex.WarmGroup] {
			continue
		}
		warm[ex.WarmGroup] = true
		out[i].Warmups = warmupsFor(*ex)
	}
	return out
}

func warmupsFor(ex model.Exercise) []model.Warmup {
	if ex.LoadMode == progress.LoadBodyweight {
		return []model.Warmup{{Reps: 5, Note: "Hang and pull the shoulder blades down, arms straight. Or a light pulldown."}}
	}
	// The bar is part of the load, so the plates are worked out from the total.
	work := fitted(ex)
	total := work + ex.BarKg/2
	var out []model.Warmup
	for _, step := range ramps[ex.WarmSets] {
		weight := progress.Snap(ex.Weights, ex.Increment, math.Max(0, total*step.share-ex.BarKg/2))
		if weight >= work || (len(out) > 0 && weight <= out[len(out)-1].WeightKg) {
			continue
		}
		out = append(out, model.Warmup{WeightKg: weight, Reps: step.reps, Note: step.note})
	}
	return out
}
