package progress

import "math"

// bigStepRatio is the jump that needs the top of the rep range first, even
// when the sets felt easy. Light pins on a stack can be 20% or more apart.
const bigStepRatio = 0.15

func stepUp(in Input, w float64) float64 {
	if len(in.Weights) == 0 {
		return round2(w + in.Increment)
	}
	for _, pin := range in.Weights {
		if pin > w+0.05 {
			return pin
		}
	}
	return w
}

func stepDown(in Input, w float64) float64 {
	if len(in.Weights) == 0 {
		next := round2(w - in.Increment)
		if in.LoadMode == LoadPerSide {
			return max(0, next) // A bar or machine can be lifted with no plates.
		}
		if next < in.Increment {
			return w
		}
		return next
	}
	for i := len(in.Weights) - 1; i >= 0; i-- {
		if in.Weights[i] < w-0.05 {
			return in.Weights[i]
		}
	}
	return w
}

func bigStep(in Input, from, to float64) bool {
	if in.LoadMode == LoadPerSide {
		from, to = 2*from+in.BarKg, 2*to+in.BarKg
	}
	return from > 0 && (to-from)/from > bigStepRatio
}

// Snap returns the closest weight that can be loaded. A tie goes to the lighter one.
func Snap(weights []float64, increment, w float64) float64 {
	if len(weights) == 0 {
		if increment <= 0 {
			return w
		}
		return round2(math.Round(w/increment) * increment)
	}
	best := weights[0]
	for _, pin := range weights {
		if math.Abs(pin-w) < math.Abs(best-w)-0.001 {
			best = pin
		}
	}
	return best
}

// SnapDown returns the heaviest pin that is no heavier, or the lightest one.
func SnapDown(pins []float64, w float64) float64 {
	best := pins[0]
	for _, pin := range pins {
		if pin <= w+0.05 {
			best = pin
		}
	}
	return best
}
