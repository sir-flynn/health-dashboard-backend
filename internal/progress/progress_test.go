package progress

import "testing"

func sets(weight float64, reps ...int) []Set {
	out := make([]Set, len(reps))
	for i, r := range reps {
		out[i] = Set{WeightKg: weight, Reps: r}
	}
	return out
}

func baseLoad() Input {
	return Input{
		LoadMode:         LoadKG,
		ProgressMode:     ModeLoad,
		PrescribedWeight: 66,
		Increment:        5,
		Sets:             3,
		MinSets:          2,
		RepMin:           8,
		RepMax:           10,
		Performed:        sets(66, 8, 8, 9),
		Effort:           EffortSolid,
	}
}

func TestSolidHoldsUntilTopOfRange(t *testing.T) {
	got := Decide(baseLoad())
	if got.WeightKg != 66 {
		t.Fatalf("weight %v", got.WeightKg)
	}
	if got.Summary == "" {
		t.Fatal("missing summary")
	}
}

func TestSolidAtTopAddsWeight(t *testing.T) {
	in := baseLoad()
	in.Performed = sets(66, 10, 10, 10)
	got := Decide(in)
	if got.WeightKg != 71 {
		t.Fatalf("weight %v summary %s", got.WeightKg, got.Summary)
	}
}

func TestEasyAddsWeightInsideRange(t *testing.T) {
	in := baseLoad()
	in.Effort = EffortEasy
	in.Performed = sets(66, 8, 9, 9)
	got := Decide(in)
	if got.WeightKg != 71 {
		t.Fatalf("weight %v", got.WeightKg)
	}
}

func TestHardBelowRangeDrops(t *testing.T) {
	in := baseLoad()
	in.Effort = EffortHard
	in.Performed = sets(66, 6, 6, 5)
	got := Decide(in)
	if got.WeightKg != 61 {
		t.Fatalf("weight %v", got.WeightKg)
	}
}

func TestHardInsideRangeHolds(t *testing.T) {
	in := baseLoad()
	in.Effort = EffortHard
	in.Performed = sets(66, 8, 8, 8)
	got := Decide(in)
	if got.WeightKg != 66 {
		t.Fatalf("weight %v", got.WeightKg)
	}
}

func TestActualWeightIsTheBase(t *testing.T) {
	in := baseLoad()
	in.Performed = sets(60, 10, 10, 10)
	got := Decide(in)
	if got.WeightKg != 65 {
		t.Fatalf("weight %v", got.WeightKg)
	}
}

func TestPerSideIncrement(t *testing.T) {
	in := baseLoad()
	in.LoadMode = LoadPerSide
	in.PrescribedWeight = 15
	in.Increment = 2.5
	in.Performed = sets(15, 10, 10, 10)
	got := Decide(in)
	if got.WeightKg != 17.5 {
		t.Fatalf("weight %v", got.WeightKg)
	}
}

func TestRoughDayDoesNotIncrease(t *testing.T) {
	in := baseLoad()
	in.RoughDay = true
	in.Effort = EffortEasy
	in.Performed = sets(66, 10, 10, 10)
	got := Decide(in)
	if got.WeightKg != 66 || got.Sets != 3 {
		t.Fatalf("%+v", got)
	}
}

func TestRoughHardDropsAPlankSet(t *testing.T) {
	in := Input{
		ProgressMode: ModeSeconds,
		Sets:         3,
		MinSets:      1,
		DurationSec:  45,
		Increment:    5,
		DurationCap:  90,
		RoughDay:     true,
		Effort:       EffortHard,
		Performed:    []Set{{Seconds: 45}, {Seconds: 45}, {Seconds: 40}},
	}
	got := Decide(in)
	if got.Sets != 2 || got.DurationSec != 45 {
		t.Fatalf("%+v", got)
	}
}

func TestRoughHardDropsASet(t *testing.T) {
	in := baseLoad()
	in.RoughDay = true
	in.Effort = EffortHard
	got := Decide(in)
	if got.Sets != 2 || got.WeightKg != 66 {
		t.Fatalf("%+v", got)
	}
}

func TestRoughDoesNotDropBelowMinSets(t *testing.T) {
	in := baseLoad()
	in.Sets = 2
	in.MinSets = 2
	in.RoughDay = true
	in.Effort = EffortHard
	got := Decide(in)
	if got.Sets != 2 {
		t.Fatalf("sets %d", got.Sets)
	}
}

func TestEditingUsesPrescribedBaseline(t *testing.T) {
	// Caller always passes the session baseline, not the already-adjusted weight.
	in := baseLoad()
	in.Performed = sets(66, 10, 10, 10)
	first := Decide(in)
	in.Effort = EffortHard
	in.Performed = sets(66, 5, 5, 5)
	second := Decide(in)
	if first.WeightKg != 71 || second.WeightKg != 61 {
		t.Fatalf("first %v second %v", first.WeightKg, second.WeightKg)
	}
}

func TestPlankAddsTimeUnlessItShook(t *testing.T) {
	in := Input{
		LoadMode:     LoadSeconds,
		ProgressMode: ModeSeconds,
		DurationSec:  45,
		Increment:    5,
		Sets:         3,
		MinSets:      2,
		Effort:       EffortSolid,
		Performed:    []Set{{Seconds: 45}, {Seconds: 45}, {Seconds: 45}},
	}
	if got := Decide(in); got.DurationSec != 50 {
		t.Fatalf("solid %d", got.DurationSec)
	}
	in.Effort = EffortHard
	if got := Decide(in); got.DurationSec != 45 {
		t.Fatalf("hard %d", got.DurationSec)
	}
	in.Effort = EffortEasy
	if got := Decide(in); got.DurationSec != 50 {
		t.Fatalf("easy %d", got.DurationSec)
	}
}

func TestPullUpRepsClimbThenCap(t *testing.T) {
	in := Input{
		LoadMode:     LoadBodyweight,
		ProgressMode: ModeReps,
		Sets:         3,
		MinSets:      2,
		RepMin:       5,
		RepMax:       8,
		RepCap:       12,
		Effort:       EffortSolid,
		Performed:    sets(0, 8, 8, 8),
	}
	got := Decide(in)
	if got.RepMin != 6 || got.RepMax != 9 {
		t.Fatalf("%+v", got)
	}
	in.RepMin, in.RepMax = 11, 12
	in.Performed = sets(0, 12, 12, 12)
	got = Decide(in)
	if got.RepMax != 12 {
		t.Fatalf("cap %+v", got)
	}
}

func TestHardAtLighterWeightAdoptsIt(t *testing.T) {
	in := baseLoad()
	in.Effort = EffortHard
	in.Performed = sets(60, 8, 8, 8)
	got := Decide(in)
	if got.WeightKg != 60 {
		t.Fatalf("weight %v %s", got.WeightKg, got.Summary)
	}
}
