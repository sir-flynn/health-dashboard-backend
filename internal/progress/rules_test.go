package progress

import (
	"strings"
	"testing"
)

var pins = []float64{4.5, 9, 14, 18, 23, 27, 32}

func rated(weight float64, pairs ...[2]int) []Set {
	out := make([]Set, len(pairs))
	for i, p := range pairs {
		rir := p[1]
		out[i] = Set{WeightKg: weight, Reps: p[0], RIR: &rir}
	}
	return out
}

func stackInput() Input {
	in := baseLoad()
	in.Weights = pins
	in.PrescribedWeight = 18
	in.RepMin, in.RepMax = 8, 12
	in.RestSec, in.RestMin, in.RestMax = 90, 60, 120
	return in
}

func TestStackMovesOnePin(t *testing.T) {
	in := stackInput()
	in.Performed = sets(18, 12, 12, 12)
	if got := Decide(in); got.WeightKg != 23 {
		t.Fatalf("up %v", got.WeightKg)
	}
	in.Effort = EffortHard
	in.Performed = sets(18, 6, 6, 6)
	if got := Decide(in); got.WeightKg != 14 {
		t.Fatalf("down %v", got.WeightKg)
	}
}

func TestStackEndsHold(t *testing.T) {
	in := stackInput()
	in.Performed = sets(32, 12, 12, 12)
	if got := Decide(in); got.WeightKg != 32 {
		t.Fatalf("top %v", got.WeightKg)
	}
	in.Effort = EffortHard
	in.Performed = sets(4.5, 5, 5, 5)
	if got := Decide(in); got.WeightKg != 4.5 {
		t.Fatalf("bottom %v", got.WeightKg)
	}
}

func TestBigPinJumpWaitsForTheTopOfTheRange(t *testing.T) {
	in := stackInput()
	in.Effort = EffortEasy
	in.Performed = sets(18, 10, 10, 10)
	if got := Decide(in); got.WeightKg != 18 || !strings.Contains(got.Summary, "23 kg") {
		t.Fatalf("%v %s", got.WeightKg, got.Summary)
	}
	in.Performed = sets(18, 12, 12, 12)
	if got := Decide(in); got.WeightKg != 23 {
		t.Fatalf("%v", got.WeightKg)
	}
}

func TestLighterStepUpSetDoesNotBlockProgress(t *testing.T) {
	in := stackInput()
	in.Performed = append(sets(14, 6), sets(18, 12, 12)...)
	if got := Decide(in); got.WeightKg != 23 {
		t.Fatalf("%v %s", got.WeightKg, got.Summary)
	}
}

func TestEffortFromRepsInReserve(t *testing.T) {
	for _, c := range []struct {
		sets []Set
		want string
	}{
		{rated(18, [2]int{10, 4}, [2]int{10, 3}), EffortEasy},
		{rated(18, [2]int{10, 3}, [2]int{10, 2}), EffortSolid},
		{rated(18, [2]int{10, 2}, [2]int{8, 0}), EffortHard},
		{append(rated(9, [2]int{8, 0}), rated(18, [2]int{10, 3}, [2]int{10, 3})...), EffortEasy},
	} {
		if got, ok := EffortFrom(c.sets, LoadKG); !ok || got != c.want {
			t.Fatalf("got %q want %q", got, c.want)
		}
	}
	if _, ok := EffortFrom(sets(18, 10), LoadKG); ok {
		t.Fatal("an unrated set produced an effort")
	}
}

func TestDroppedSetComesBackAfterARoughDay(t *testing.T) {
	in := baseLoad()
	in.Sets, in.PlanSets = 2, 3
	if got := Decide(in); got.Sets != 3 {
		t.Fatalf("sets %d", got.Sets)
	}
}

func TestHoldMovesToAHarderStageAtTheCap(t *testing.T) {
	in := Input{
		ProgressMode: ModeSeconds, DurationSec: 60, DurationCap: 60, Increment: 5, Sets: 3,
		Effort: EffortSolid, StageSecs: []int{45, 30},
		Performed: []Set{{Seconds: 60}, {Seconds: 60}, {Seconds: 61}},
	}
	if got := Decide(in); got.Stage != 1 || got.DurationSec != 30 {
		t.Fatalf("%+v", got)
	}
	in.Stage = 1
	if got := Decide(in); got.Stage != 1 || got.DurationSec != 60 {
		t.Fatalf("last stage %+v", got)
	}
}

func TestSnapPicksTheClosestPin(t *testing.T) {
	if got := Snap(pins, 5, 19); got != 18 {
		t.Fatalf("%v", got)
	}
	if got := Snap(nil, 2.5, 16); got != 15 {
		t.Fatalf("%v", got)
	}
}

func TestFailedSetOnQuarterPlatesGoesDown(t *testing.T) {
	in := baseLoad()
	in.LoadMode, in.Increment, in.PrescribedWeight = LoadPerSide, 2.5, 18.75
	in.RepMin, in.RepMax = 6, 10
	in.Performed = rated(18.75, [2]int{4, 0}, [2]int{4, 0}, [2]int{3, 0})
	effort, ok := EffortFrom(in.Performed, in.LoadMode)
	if !ok || effort != EffortHard {
		t.Fatalf("effort %q", effort)
	}
	in.Effort = effort
	if got := Decide(in); got.WeightKg != 16.25 {
		t.Fatalf("%v %s", got.WeightKg, got.Summary)
	}
}

func TestBarCountsTowardsTheSizeOfAStep(t *testing.T) {
	in := baseLoad()
	in.LoadMode, in.BarKg, in.Increment, in.Effort = LoadPerSide, 20, 2.5, EffortEasy
	in.Performed = sets(12.5, 8, 8, 8)
	if got := Decide(in); got.WeightKg != 15 {
		t.Fatalf("%v %s", got.WeightKg, got.Summary)
	}
}

func TestOneTiredLastSetKeepsTheWeight(t *testing.T) {
	in := stackInput()
	in.Effort = EffortHard
	in.Performed = rated(18, [2]int{9, 3}, [2]int{9, 1}, [2]int{7, 0})
	if got := Decide(in); got.WeightKg != 18 || !strings.Contains(got.Summary, "later sets") {
		t.Fatalf("%v kg, %s", got.WeightKg, got.Summary)
	}
	in.Performed = rated(18, [2]int{7, 0}, [2]int{9, 0}, [2]int{9, 0})
	if got := Decide(in); got.WeightKg != 14 {
		t.Fatalf("the first set missed, but %v kg stayed", got.WeightKg)
	}
}

func TestATiredHeavierDayDoesNotRaiseTheWeight(t *testing.T) {
	in := stackInput()
	in.Effort = EffortHard
	in.Performed = rated(23, [2]int{9, 1}, [2]int{9, 1}, [2]int{7, 0})
	if got := Decide(in); got.WeightKg != 18 {
		t.Fatalf("%v kg, %s", got.WeightKg, got.Summary)
	}
}

func TestAHeavierDayInRangeBecomesTheWeight(t *testing.T) {
	in := stackInput()
	in.Effort = EffortHard
	in.Performed = rated(23, [2]int{9, 1}, [2]int{9, 0}, [2]int{8, 0})
	if got := Decide(in); got.WeightKg != 23 {
		t.Fatalf("%v kg, %s", got.WeightKg, got.Summary)
	}
}
