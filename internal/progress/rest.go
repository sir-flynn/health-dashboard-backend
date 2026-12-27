package progress

import (
	"fmt"
	"math"
	"slices"
)

const (
	// lossAllowed is the share of a set's capacity that may be missing from the next one.
	lossAllowed = 0.10
	// usualUse is the share of its capacity that a normal set uses, with one or two reps left.
	usualUse = 0.85
	// restSpread is how far off the current rest may be, as a share. A small one makes a single session count for less.
	restSpread = 0.20
	// holdStep is the seconds in one step of a hold, which count like one rep.
	holdStep = 5.0
	// restMove is the most seconds that one session can change the rest by.
	restMove = 30
	// shortestRest is the least believable gap in seconds. Anything under it means the times are off.
	shortestRest = 20
	// restRound keeps the rest to a round number of seconds.
	restRound = 5.0
	// lateStart is how many reps a later set has to beat the first one by, to show that the first was not a full effort.
	lateStart = 2.0
)

// restPerRecovery is how many recovery times a rest needs before only the allowed loss remains.
var restPerRecovery = math.Log(usualUse / lossAllowed)

// recovery is what one gap between two sets showed.
type recovery struct {
	from int     // the set that showed the full capacity
	to   int     // the set after the rest
	rest float64 // seconds taken
	used float64 // reps of capacity missing as the rest began
	lost float64 // reps of capacity still missing when it ended
	sure float64 // how much to trust it
}

// adjustRest learns the rest from how much came back in the time really taken.
//
// A set's capacity is the reps done plus the reps left, and the first set shows
// the full capacity, unless a later one clearly beats it. Later sets are compared with that one, because tiredness
// adds up. What is missing when a rest begins fades as
// used * exp(-rest / recovery time). The recovery time that fits the session
// best, weighed against the one behind the current rest, gives the next rest.
func adjustRest(out *Result, in Input) {
	if in.RestMax == 0 || in.RestSec == 0 {
		return
	}
	gaps := recoveries(in)
	if len(gaps) == 0 {
		return
	}
	learned := float64(in.RestSec) * bestScale(gaps, float64(in.RestSec)/restPerRecovery)
	next := int(math.Round(learned/restRound) * restRound)
	next = max(in.RestSec-restMove, min(next, in.RestSec+restMove))
	next = max(in.RestMin, min(next, in.RestMax))
	if next < in.RestSec && missed(in) {
		return // This is no time to rest less.
	}
	out.RestSec = next
	switch {
	case next > in.RestSec:
		why := drop(in, gaps)
		if why == "" {
			why = "You needed longer to recover"
		}
		out.Summary += fmt.Sprintf(" %s, so rest goes up to %d seconds.", why, next)
	case next < in.RestSec:
		why := "The later sets held up"
		if drop(in, gaps) != "" {
			why = "You recovered well for the rest you took"
		}
		out.Summary += fmt.Sprintf(" %s, so rest comes down to %d seconds.", why, next)
	}
}

// missed says whether any set ended below its target.
func missed(in Input) bool {
	if in.ProgressMode == ModeSeconds {
		return slices.ContainsFunc(in.Performed, func(s Set) bool { return s.Seconds < in.DurationSec })
	}
	return anyBelow(in)
}

// drop says which set lost the most. It is empty when none lost a whole rep or second.
func drop(in Input, gaps []recovery) string {
	worst := gaps[0]
	for _, gap := range gaps {
		if gap.lost > worst.lost {
			worst = gap
		}
	}
	lost, unit := int(math.Round(worst.lost)), "rep"
	if in.ProgressMode == ModeSeconds {
		lost, unit = int(math.Round(worst.lost*holdStep)), "second"
	}
	if lost < 1 {
		return ""
	}
	if lost > 1 {
		unit += "s"
	}
	return fmt.Sprintf("Counting what you had left, set %d was %d %s below set %d", worst.to+1, lost, unit, worst.from+1)
}

// bestScale finds how many times longer or shorter the recovery time is than expected.
func bestScale(gaps []recovery, expected float64) float64 {
	best, lowest := 1.0, math.Inf(1)
	for step := -100; step <= 100; step++ {
		change := float64(step) / 100
		scale := math.Exp(change)
		cost := math.Pow(change/restSpread, 2)
		for _, gap := range gaps {
			miss := gap.lost - gap.used*math.Exp(-gap.rest/(expected*scale))
			cost += miss * miss * gap.sure
		}
		if cost < lowest {
			best, lowest = scale, cost
		}
	}
	return best
}

func recoveries(in Input) []recovery {
	var out []recovery
	first, kept := 0, 0 // kept is how many gaps came before the first set
	for i := 1; i < len(in.Performed); i++ {
		before, after := in.Performed[i-1], in.Performed[i]
		if !almost(before.WeightKg, after.WeightKg) {
			first, kept = i, len(out)
			continue
		}
		fresh := in.Performed[first]
		if fresh.RIR == nil || before.RIR == nil || after.RIR == nil {
			continue
		}
		if capacity(in, after)-capacity(in, fresh) >= lateStart {
			first, out = i, out[:kept] // The gaps so far were measured against a weak start.
			continue
		}
		// A very long gap was an interruption, and says nothing about the rest needed.
		if after.Rested < shortestRest || after.Rested > 2*in.RestMax {
			continue
		}
		// "Four or more" left hides how much there was, so nothing can be measured from it.
		if *fresh.RIR == MaxRIR || *before.RIR == MaxRIR {
			continue
		}
		used := amount(in, before) + max(0, capacity(in, fresh)-capacity(in, before))
		if used <= 0 {
			continue
		}
		// People judge the reps left less well when the set is far from the limit.
		spread := 1 + 0.25*float64(max(*before.RIR, *after.RIR))
		out = append(out, recovery{
			from: first,
			to:   i,
			rest: float64(after.Rested),
			used: used,
			lost: capacity(in, fresh) - capacity(in, after),
			sure: 1 / (spread * spread),
		})
	}
	return out
}

// capacity is the most the set could have been. The set must be rated.
func capacity(in Input, s Set) float64 {
	return amount(in, s) + float64(*s.RIR)
}

// amount is the reps done, or the steps held.
func amount(in Input, s Set) float64 {
	if in.ProgressMode == ModeSeconds {
		return float64(s.Seconds) / holdStep
	}
	return float64(s.Reps)
}
