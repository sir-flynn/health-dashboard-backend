package progress

import "fmt"

const defaultDurationCap = 60

// decideSeconds lengthens a hold until the cap, then moves to the next, harder
// stage at its shorter starting time. A hold that shook never adds time.
func decideSeconds(out *Result, in Input) {
	if in.RoughDay {
		if sets, ok := dropSet(out, in); ok {
			out.Summary = fmt.Sprintf("Rough day. Holding %d seconds, next session drops to %d sets.", out.DurationSec, sets)
			return
		}
		out.Summary = fmt.Sprintf("Rough day. Holding %d seconds.", out.DurationSec)
		return
	}
	if in.Effort == EffortHard {
		out.Summary = fmt.Sprintf("Nothing left at the end. Holding %d seconds.", out.DurationSec)
		return
	}
	for _, s := range in.Performed {
		if s.Seconds < in.DurationSec {
			out.Summary = fmt.Sprintf("A set came up short. Holding %d seconds.", out.DurationSec)
			return
		}
	}
	limit := in.DurationCap
	if limit == 0 {
		limit = defaultDurationCap
	}
	if in.DurationSec >= limit {
		if in.Stage+1 < len(in.StageSecs) {
			out.Stage = in.Stage + 1
			out.DurationSec = in.StageSecs[out.Stage]
			out.Summary = fmt.Sprintf("%d seconds on every set. Next time a harder version, from %d seconds.", in.DurationSec, out.DurationSec)
			return
		}
		out.Summary = fmt.Sprintf("Top of the range. Holding %d seconds.", out.DurationSec)
		return
	}
	step := int(in.Increment)
	if step <= 0 {
		step = 5
	}
	out.DurationSec = min(in.DurationSec+step, limit)
	out.Summary = fmt.Sprintf("Every set held. Next time %d seconds.", out.DurationSec)
}
