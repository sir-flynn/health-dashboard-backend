package progress

import (
	"math"
	"math/rand/v2"
	"strings"
	"testing"
)

// gap is reps, reps left, and the seconds rested before the set.
func rested(kg float64, gaps ...[3]int) []Set {
	out := make([]Set, len(gaps))
	for i, g := range gaps {
		out[i] = Set{WeightKg: kg, Reps: g[0], RIR: &gaps[i][1], Rested: g[2]}
	}
	return out
}

func restInput(sets []Set) Input {
	in := stackInput()
	in.RestSec, in.RestMin, in.RestMax, in.Performed = 120, 60, 180, sets
	return in
}

func TestRestLearnsFromTheRestTaken(t *testing.T) {
	cases := []struct {
		name     string
		sets     []Set
		low, top int
	}{
		{"an expected loss changes nothing", rested(18, [3]int{10, 2, 0}, [3]int{10, 1, 120}, [3]int{9, 1, 120}), 115, 125},
		{"a big loss after the planned rest", rested(18, [3]int{11, 1, 0}, [3]int{9, 0, 120}, [3]int{7, 0, 120}), 130, 160},
		{"the same loss after cutting the rest short", rested(18, [3]int{11, 1, 0}, [3]int{9, 0, 60}, [3]int{7, 0, 60}), 100, 125},
		{"no loss after the planned rest", rested(18, [3]int{9, 2, 0}, [3]int{9, 2, 120}, [3]int{9, 2, 120}), 95, 115},
		{"no loss, but only after a very long rest", rested(18, [3]int{9, 2, 0}, [3]int{9, 2, 340}, [3]int{9, 2, 340}), 120, 120},
		{"an interruption", rested(18, [3]int{9, 2, 0}, [3]int{5, 0, 700}), 120, 120},
		{"a change of weight", append(rested(18, [3]int{9, 2, 0}), rested(23, [3]int{5, 0, 120})...), 120, 120},
		{"times that cannot be right", rested(18, [3]int{9, 2, 0}, [3]int{9, 2, 8}), 120, 120},
		{"no times", rested(18, [3]int{11, 1, 0}, [3]int{7, 0, 0}), 120, 120},
		{"fading over the session", rested(18, [3]int{10, 2, 0}, [3]int{10, 1, 120}, [3]int{10, 0, 120}), 120, 135},
		{"four or more left on every set", rested(18, [3]int{10, 4, 0}, [3]int{10, 4, 120}), 120, 120},
		{"a first set that was not a full effort", rested(18, [3]int{8, 0, 0}, [3]int{9, 1, 150}, [3]int{9, 0, 120}), 120, 125},
		{"reps that climb set by set", rested(18, [3]int{8, 0, 0}, [3]int{9, 0, 120}, [3]int{10, 0, 120}), 120, 120},
		{"a drop from four or more", rested(18, [3]int{9, 4, 0}, [3]int{9, 1, 120}), 120, 120},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Decide(restInput(c.sets)).RestSec; got < c.low || got > c.top {
				t.Fatalf("rest %d, want %d to %d", got, c.low, c.top)
			}
		})
	}
}

func TestMissedRepsNeverCutTheRest(t *testing.T) {
	in := restInput(rested(18, [3]int{7, 1, 0}, [3]int{7, 1, 120}, [3]int{7, 1, 120}))
	in.Effort, in.RepMin, in.RepMax = EffortHard, 8, 10
	if got := Decide(in); got.RestSec != 120 || got.WeightKg >= in.PrescribedWeight {
		t.Fatalf("rest %d at %v", got.RestSec, got.WeightKg)
	}
	in.Performed = rested(18, [3]int{10, 0, 0}, [3]int{9, 1, 45}, [3]int{7, 3, 45})
	if got := Decide(in); got.RestSec < 120 {
		t.Fatalf("only the last set fell short, and rest went to %d", got.RestSec)
	}
	in.Performed = rested(18, [3]int{7, 1, 0}, [3]int{7, 1, 120}, [3]int{7, 1, 120})
	in.RepMin = 6 // The same sets inside the range.
	if got := Decide(in); got.RestSec >= 120 {
		t.Fatalf("rest %d", got.RestSec)
	}
}

func TestAMissedHoldNeverCutsTheRest(t *testing.T) {
	left := 1
	in := Input{
		ProgressMode: ModeSeconds, DurationSec: 45, DurationCap: 60, Sets: 2, Effort: EffortHard,
		RestSec: 120, RestMin: 60, RestMax: 180,
		Performed: []Set{{Seconds: 30, RIR: &left}, {Seconds: 30, RIR: &left, Rested: 120}},
	}
	if got := Decide(in); got.RestSec != 120 {
		t.Fatalf("rest %d", got.RestSec)
	}
}

func TestALongerRestSaysWhy(t *testing.T) {
	in := restInput(rested(18, [3]int{10, 3, 0}, [3]int{10, 0, 85}))
	in.RestSec = 100
	if got := Decide(in); got.RestSec <= 100 || !strings.Contains(got.Summary, "set 2 was 3 reps below set 1") {
		t.Fatalf("rest %d: %s", got.RestSec, got.Summary)
	}
}

func TestRestSettlesInsteadOfSwinging(t *testing.T) {
	in := restInput(rested(18, [3]int{11, 1, 0}, [3]int{9, 0, 120}, [3]int{7, 0, 120}))
	before := in.RestSec
	for range 12 {
		in.RestSec = Decide(in).RestSec
		if in.RestSec < before || in.RestSec > in.RestMax {
			t.Fatalf("went from %d to %d", before, in.RestSec)
		}
		before = in.RestSec
	}
}

func TestHoldsLearnTheirRest(t *testing.T) {
	left := []int{1, 0, 2}
	in := Input{
		ProgressMode: ModeSeconds, DurationSec: 45, DurationCap: 60, Sets: 3, Effort: EffortHard,
		RestSec: 60, RestMin: 60, RestMax: 120,
		Performed: []Set{{Seconds: 50, RIR: &left[0]}, {Seconds: 40, RIR: &left[1], Rested: 60}, {Seconds: 35, RIR: &left[1], Rested: 60}},
	}
	if got := Decide(in); got.RestSec <= 60 {
		t.Fatalf("rest stayed at %d", got.RestSec)
	}
	in.RestSec = 90
	in.Performed = []Set{{Seconds: 45, RIR: &left[2]}, {Seconds: 45, RIR: &left[2], Rested: 90}, {Seconds: 45, RIR: &left[2], Rested: 90}}
	if got := Decide(in); got.RestSec >= 90 || got.RestSec < 60 {
		t.Fatalf("rest %d", got.RestSec)
	}
}

func TestRoughDayLeavesTheRest(t *testing.T) {
	in := restInput(rested(18, [3]int{11, 1, 0}, [3]int{7, 0, 120}))
	in.RoughDay = true
	if got := Decide(in); got.RestSec != 120 {
		t.Fatalf("rest %d", got.RestSec)
	}
}

// The simulated lifter gets back what the model says, with ratings a little off.
// The learned rest should average near the need.
func TestRestSettlesNearTheNeed(t *testing.T) {
	const settle, sessions = 30, 400
	for _, need := range []float64{90, 120, 160} {
		for sets := 2; sets <= 4; sets++ {
			random := rand.New(rand.NewPCG(1, 2))
			in := restInput(nil)
			total := 0.0
			for i := range settle + sessions {
				in.Performed = simulate(random, need, float64(in.RestSec), sets)
				in.RestSec = Decide(in).RestSec
				if i >= settle {
					total += float64(in.RestSec)
				}
			}
			average := total / sessions
			t.Logf("%d sets needing %v s average %.0f s", sets, need, average)
			if math.Abs(average-need) > 20 {
				t.Errorf("%d sets needing %v s average %.0f s", sets, need, average)
			}
		}
	}
}

func simulate(random *rand.Rand, need, rest float64, count int) []Set {
	const full, reps = 12.0, 10
	missing := 0.0
	out := make([]Set, count)
	for i := range out {
		if i > 0 {
			missing = (missing + reps) * math.Exp(-rest*restPerRecovery/need)
		}
		spare := int(math.Round(full-missing+random.NormFloat64()*0.6)) - reps
		left := max(0, min(spare, MaxRIR))
		out[i] = Set{WeightKg: 18, Reps: reps + min(0, spare), RIR: &left}
		if i > 0 {
			out[i].Rested = int(rest)
		}
	}
	return out
}
