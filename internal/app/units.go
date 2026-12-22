package app

import (
	"math"

	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
)

// gymUnit is how weights come in a gym that uses this unit. A log only ever holds one unit.
type gymUnit struct {
	// plates are the usual sizes, heaviest first.
	plates []float64
	// most is the heaviest weight the log accepts, which is far beyond any set.
	most float64
	// bar is the usual one, and step the usual jump for a new lift.
	bar, step float64
}

var gymUnits = map[string]gymUnit{
	model.UnitKG: {plates: []float64{25, 20, 15, 10, 5, 2.5, 1.25}, most: 500, bar: 20, step: 2.5},
	model.UnitLB: {plates: []float64{45, 35, 25, 10, 5, 2.5}, most: 1100, bar: 45, step: 5},
}

const (
	poundsPerKilo = 2.20462262
	// poundStep is the smallest jump between weights in lb, and what the pins are rounded to.
	poundStep = 2.5
	// poundBar is what a bar is rounded to, so a 20 kg one becomes 45 lb.
	poundBar = 5
)

func unitOf(prog model.Programme) string {
	if prog.Setup == nil {
		return model.UnitKG
	}
	return model.UnitOr(prog.Setup.Unit)
}

// sessionUnit is left empty for kg, as in every log from before there was a choice.
func sessionUnit(prog model.Programme) string {
	if unit := unitOf(prog); unit != model.UnitKG {
		return unit
	}
	return ""
}

// toPounds gives a plan in kg the weights a gym in pounds would have. It keeps the old ones, because rounding cannot be undone.
func toPounds(prog *model.Programme) {
	for i := range prog.Exercises {
		ex := &prog.Exercises[i]
		if ex.LoadMode != progress.LoadKG && ex.LoadMode != progress.LoadPerSide {
			continue
		}
		ex.Kilos = &model.Load{WeightKg: ex.WeightKg, Increment: planIncrement(*ex), BarKg: ex.BarKg, Weights: ex.Weights, OwnWeights: ex.OwnWeights}
		ex.Unit = model.UnitLB
		ex.Plates, ex.PlanIncrement, ex.OwnWeights = nil, 0, false
		ex.Increment = max(poundStep, nearest(ex.Kilos.Increment*poundsPerKilo, poundStep))
		ex.BarKg = nearest(ex.BarKg*poundsPerKilo, poundBar)
		ex.Weights = make([]float64, len(ex.Kilos.Weights))
		for j, pin := range ex.Kilos.Weights {
			ex.Weights[j] = nearest(pin*poundsPerKilo, poundStep)
		}
		ex.WeightKg = progress.Snap(ex.Weights, ex.Increment, ex.WeightKg*poundsPerKilo)
	}
}

// toKilos undoes toPounds. It is only for a log with no workouts, as it forgets what training has moved.
func toKilos(prog *model.Programme) {
	for i := range prog.Exercises {
		ex := &prog.Exercises[i]
		if ex.Unit != model.UnitLB {
			continue
		}
		if ex.Kilos == nil { // Added in the app while the log was in pounds.
			kg := gymUnits[model.UnitKG]
			ex.Kilos = &model.Load{WeightKg: nearest(ex.WeightKg/poundsPerKilo, kg.step), Increment: kg.step}
			if ex.BarKg > 0 {
				ex.Kilos.BarKg = kg.bar
			}
		}
		ex.WeightKg, ex.Increment, ex.BarKg, ex.Weights = ex.Kilos.WeightKg, ex.Kilos.Increment, ex.Kilos.BarKg, ex.Kilos.Weights
		ex.OwnWeights = ex.Kilos.OwnWeights
		ex.Unit, ex.Plates, ex.PlanIncrement, ex.Kilos = "", nil, 0, nil
	}
}

func nearest(value, grain float64) float64 {
	return math.Round(value/grain) * grain
}
