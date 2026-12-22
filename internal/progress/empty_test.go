package progress

import "testing"

func TestNoPlatesIsARealWeight(t *testing.T) {
	at := func(weight float64, left int, reps ...int) []Set {
		var out []Set
		for _, r := range reps {
			out = append(out, Set{WeightKg: weight, Reps: r, RIR: &left})
		}
		return out
	}
	for name, c := range map[string]struct {
		planned, want float64
		sets          []Set
	}{
		"too heavy with the smallest plates": {2.5, 0, at(2.5, 0, 5, 4, 4)},
		"easy with an empty bar":             {2.5, 2.5, at(0, 3, 10, 10, 10)},
		"top of the range with an empty bar": {5, 2.5, at(0, 2, 10, 10, 10)},
		"plates taken off after one set":     {5, 2.5, append(at(5, 0, 4), at(0, 2, 10, 10)...)},
		"failing with an empty bar":          {0, 0, at(0, 0, 4, 4, 3)},
	} {
		effort, ok := EffortFrom(c.sets, LoadPerSide)
		if !ok {
			t.Fatal(name)
		}
		out := Decide(Input{ProgressMode: ModeLoad, LoadMode: LoadPerSide, BarKg: 20, Increment: 2.5, PrescribedWeight: c.planned,
			Sets: 3, PlanSets: 3, MinSets: 2, RepMin: 6, RepMax: 10, Effort: effort, Performed: c.sets})
		if out.WeightKg != c.want {
			t.Errorf("%s: next is %v, want %v (%s)", name, out.WeightKg, c.want, out.Summary)
		}
	}
	// A machine's stack always has weight on it, so 0 there is a set nobody filled in.
	mixed := append(at(39, 0, 10), at(0, 4, 10, 10)...)
	effort, _ := EffortFrom(mixed, LoadKG)
	out := Decide(Input{ProgressMode: ModeLoad, LoadMode: LoadKG, Increment: 6, PrescribedWeight: 39, Sets: 3, RepMin: 8, RepMax: 10, Effort: effort, Performed: mixed})
	if effort != EffortHard || out.WeightKg != 39 {
		t.Errorf("stack: %s, next is %v", effort, out.WeightKg)
	}
}
