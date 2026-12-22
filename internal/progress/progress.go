package progress

import (
	"fmt"
	"math"
	"strings"

	"health-dashboard/internal/model"
)

const (
	LoadKG         = "kg"
	LoadPerSide    = "per_side"
	LoadBodyweight = "bodyweight"
	LoadSeconds    = "seconds"

	ModeLoad    = "load"
	ModeReps    = "reps"
	ModeSeconds = "seconds"

	EffortEasy  = "easy"
	EffortSolid = "solid"
	EffortHard  = "hard"
)

// Input is one logged exercise. Prescribed* is the snapshot from when the
// session started, so editing the log does not compound the adjustment.
type Input struct {
	LoadMode         string
	ProgressMode     string
	PrescribedWeight float64
	Increment        float64
	Sets             int
	MinSets          int
	RepMin           int
	RepMax           int
	RepCap           int
	DurationSec      int
	DurationCap      int
	Effort           string
	RoughDay         bool
	Performed        []Set

	// Finding means the weight went up or down between sets to find the right one, so only the last one counts.
	Finding   bool
	Unit      string
	Weights   []float64
	BarKg     float64
	PlanSets  int
	Fewer     int // how many sets this workout has below Sets
	RestSec   int
	RestMin   int
	RestMax   int
	Stage     int
	StageSecs []int // starting hold for each stage
}

type Set struct {
	WeightKg float64
	Reps     int
	Seconds  int
	RIR      *int
	Rested   int // seconds since the set before, or 0 when unknown
}

type Result struct {
	WeightKg    float64
	Sets        int
	RepMin      int
	RepMax      int
	DurationSec int
	RestSec     int
	Stage       int
	Summary     string
}

// Decide applies double progression.
//
// Easy means more than two reps were left, so the load goes up one step.
// Solid means one or two reps were left: add a rep, and add load only when
// every set is already at the top of the range. Hard drops one step when the
// first set or the average is below the range. A step is the next pin on the stack, or the increment without one.
// A rough day never adds load; a hard rough day drops a set, and the next
// normal day brings it back.
func Decide(in Input) Result {
	out := Result{
		WeightKg:    in.PrescribedWeight,
		Sets:        in.Sets,
		RepMin:      in.RepMin,
		RepMax:      in.RepMax,
		DurationSec: in.DurationSec,
		RestSec:     in.RestSec,
		Stage:       in.Stage,
	}
	if !in.RoughDay && in.PlanSets > 0 {
		out.Sets = in.PlanSets
	}
	if out.Sets == 0 {
		out.Sets = 1
	}
	if in.MinSets <= 0 {
		in.MinSets = 1
	}

	switch in.ProgressMode {
	case ModeSeconds:
		decideSeconds(&out, in)
	case ModeReps:
		decideReps(&out, in)
	default:
		decideLoad(&out, in)
	}
	if !in.RoughDay {
		adjustRest(&out, in)
	}
	return out
}

// dropSet takes a set off after a hard, rough day. It gives what this workout has next time,
// and whether that is fewer than now, because a short one may already be at its lowest.
func dropSet(out *Result, in Input) (int, bool) {
	if in.Effort != EffortHard || in.Sets <= in.MinSets {
		return 0, false
	}
	out.Sets = in.Sets - 1
	sets := out.Sets - in.Fewer
	return sets, sets >= in.MinSets
}

func decideLoad(out *Result, in Input) {
	base := in.PrescribedWeight
	if in.Finding && len(in.Performed) > 0 {
		base = in.Performed[len(in.Performed)-1].WeightKg
		in.Performed = setsAt(in.Performed, base)
		in.PrescribedWeight = base // Nothing was right before, so there is nothing to go back to.
	} else if w, ok := modalWeight(in.Performed, in.LoadMode == LoadPerSide); ok {
		base = w
		in.Performed = setsAt(in.Performed, w)
	}
	up := stepUp(in, base)
	label := func(w float64) string { return formatLoad(in.LoadMode, in.Unit, w) }

	if in.RoughDay {
		out.WeightKg = in.PrescribedWeight
		if in.Finding && short(in) {
			out.WeightKg = stepDown(in, base)
			out.Summary = fmt.Sprintf("Rough day, and that was too heavy. Next time %s.", label(out.WeightKg))
			return
		}
		if sets, ok := dropSet(out, in); ok {
			out.Summary = fmt.Sprintf("Rough day. %s stays, and the next session drops to %d sets.", label(out.WeightKg), sets)
			return
		}
		out.Summary = fmt.Sprintf("Rough day. %s stays.", label(out.WeightKg))
		return
	}

	switch in.Effort {
	case EffortEasy:
		if anyBelow(in) {
			out.WeightKg = in.PrescribedWeight
			out.Summary = fmt.Sprintf("Marked easy, but a set missed the range. %s stays.", label(out.WeightKg))
			return
		}
		if bigStep(in, base, up) && !allAtTop(in) {
			out.WeightKg = base
			out.Summary = fmt.Sprintf("Easy, but the next step is %s, a big jump. Reach %d reps on every set first.", label(up), in.RepMax)
			return
		}
		out.WeightKg = up
		out.Summary = fmt.Sprintf("Easy, with reps left. Next time %s.", label(out.WeightKg))
	case EffortSolid:
		if allAtTop(in) && up > base {
			out.WeightKg = up
			out.Summary = fmt.Sprintf("Every set hit the top of the range. Next time %s.", label(out.WeightKg))
			return
		}
		if !almost(base, in.PrescribedWeight) {
			out.WeightKg = round2(base)
			out.Summary = fmt.Sprintf("Working weight is now %s. Add a rep before adding weight.", label(out.WeightKg))
			return
		}
		out.WeightKg = in.PrescribedWeight
		out.Summary = fmt.Sprintf("%s stays. Add a rep next time.", label(out.WeightKg))
	case EffortHard:
		if short(in) {
			next := stepDown(in, base)
			if next >= base {
				out.WeightKg = round2(base)
				out.Summary = fmt.Sprintf("Below the range. %s is already the bottom step, so it stays.", label(out.WeightKg))
				return
			}
			out.WeightKg = next
			out.Summary = fmt.Sprintf("Below the range. Next time %s.", label(out.WeightKg))
			return
		}
		if anyBelow(in) {
			out.WeightKg = round2(min(base, in.PrescribedWeight))
			out.Summary = fmt.Sprintf("Hard, and only the later sets fell short. %s stays.", label(out.WeightKg))
			return
		}
		if base+0.05 < in.PrescribedWeight {
			out.WeightKg = round2(base)
			out.Summary = fmt.Sprintf("Hard at a lighter weight. Next time starts at %s.", label(out.WeightKg))
			return
		}
		if base > in.PrescribedWeight+0.05 {
			out.WeightKg = round2(base)
			out.Summary = fmt.Sprintf("Hard, but the reps were in range. Working weight is now %s.", label(out.WeightKg))
			return
		}
		out.WeightKg = in.PrescribedWeight
		out.Summary = fmt.Sprintf("Hard, but the reps were in range. %s stays.", label(out.WeightKg))
	default:
		out.Summary = "No effort logged. Nothing changes."
	}
}

func decideReps(out *Result, in Input) {
	if in.RoughDay {
		if sets, ok := dropSet(out, in); ok {
			out.Summary = fmt.Sprintf("Rough day. Reps stay at %s, next session drops to %d sets.", repRange(out.RepMin, out.RepMax), sets)
			return
		}
		out.Summary = fmt.Sprintf("Rough day. Reps stay at %s.", repRange(out.RepMin, out.RepMax))
		return
	}
	capMax := in.RepCap
	if capMax == 0 {
		capMax = in.RepMax
	}
	switch in.Effort {
	case EffortEasy, EffortSolid:
		if allAtTop(in) && out.RepMax < capMax {
			out.RepMin++
			out.RepMax++
			out.Summary = fmt.Sprintf("Every set hit the top. Next time %s.", repRange(out.RepMin, out.RepMax))
			return
		}
		if allAtTop(in) {
			out.Summary = fmt.Sprintf("Top of the range (%s). Stay at bodyweight.", repRange(out.RepMin, out.RepMax))
			return
		}
		out.Summary = fmt.Sprintf("%s stays. Add a rep next time.", repRange(out.RepMin, out.RepMax))
	case EffortHard:
		if short(in) && out.RepMin > 3 {
			out.RepMin--
			out.RepMax--
			out.Summary = fmt.Sprintf("Short of the range. Next time %s.", repRange(out.RepMin, out.RepMax))
			return
		}
		out.Summary = fmt.Sprintf("Hold %s.", repRange(out.RepMin, out.RepMax))
	default:
		out.Summary = "No effort logged. Nothing changes."
	}
}

func allAtTop(in Input) bool {
	if len(in.Performed) == 0 {
		return false
	}
	for _, s := range in.Performed {
		if s.Reps < in.RepMax {
			return false
		}
	}
	return true
}

func anyBelow(in Input) bool {
	for _, s := range in.Performed {
		if s.Reps < in.RepMin {
			return true
		}
	}
	return false
}

// short says whether the weight was too heavy: the first set missed the range, or the sets did on average.
// A last set that fades is about rest and tiredness, not the weight.
func short(in Input) bool {
	if len(in.Performed) == 0 {
		return false
	}
	total := 0
	for _, s := range in.Performed {
		total += s.Reps
	}
	return in.Performed[0].Reps < in.RepMin || total < in.RepMin*len(in.Performed)
}

// modalWeight is the weight most sets were done at. Nothing added only counts when that is a real load, such as an empty bar.
func modalWeight(sets []Set, empty bool) (float64, bool) {
	counts := map[int]int{}
	var order []int
	last := 0
	seen := false
	for _, s := range sets {
		if s.WeightKg < 0 || (s.WeightKg == 0 && !empty) {
			continue
		}
		k := int(math.Round(s.WeightKg * 100))
		if counts[k] == 0 {
			order = append(order, k)
		}
		counts[k]++
		last = k
		seen = true
	}
	if !seen {
		return 0, false
	}
	best := order[0]
	for _, k := range order {
		if counts[k] > counts[best] {
			best = k
		}
	}
	if counts[last] == counts[best] {
		best = last
	}
	return float64(best) / 100, true
}

func almost(a, b float64) bool {
	return math.Abs(a-b) < 0.05
}

func round2(w float64) float64 {
	return math.Round(w*100) / 100
}

func formatLoad(mode, unit string, w float64) string {
	n := trim(w) + " " + model.UnitOr(unit)
	if mode == LoadPerSide {
		return n + " each side"
	}
	return n
}

func trim(w float64) string {
	return strconvFormat(round2(w))
}

func strconvFormat(w float64) string {
	s := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", w), "0"), ".")
	return s
}

func repRange(min, max int) string {
	if min == max {
		return fmt.Sprintf("%d", min)
	}
	return fmt.Sprintf("%d–%d", min, max)
}
