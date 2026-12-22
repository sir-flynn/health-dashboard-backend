package progress

// MaxRIR is the top of the scale and means "this many or more".
const MaxRIR = 4

// EffortFrom turns reps in reserve into an effort for the exercise. Only the
// working-weight sets count, so a lighter step-up set does not make it easy.
// It reports false when a set has no rating.
func EffortFrom(sets []Set, loadMode string) (string, bool) {
	if len(sets) == 0 {
		return "", false
	}
	for _, s := range sets {
		if s.RIR == nil {
			return "", false
		}
	}
	if w, ok := modalWeight(sets, loadMode == LoadPerSide); ok {
		sets = setsAt(sets, w)
	}
	lowest := MaxRIR
	for _, s := range sets {
		lowest = min(lowest, *s.RIR)
	}
	switch {
	case lowest == 0:
		return EffortHard, true
	case lowest >= 3:
		return EffortEasy, true
	default:
		return EffortSolid, true
	}
}

// EffortAtLast is the effort at the weight someone ended on, for a lift that was finding its weight.
func EffortAtLast(sets []Set, loadMode string) (string, bool) {
	if len(sets) == 0 {
		return "", false
	}
	return EffortFrom(setsAt(sets, sets[len(sets)-1].WeightKg), loadMode)
}

func setsAt(sets []Set, w float64) []Set {
	out := make([]Set, 0, len(sets))
	for _, s := range sets {
		if almost(s.WeightKg, w) {
			out = append(out, s)
		}
	}
	return out
}
