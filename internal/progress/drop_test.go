package progress

import (
	"strings"
	"testing"
)

func TestARoughDayOnlyPromisesADropThatHappens(t *testing.T) {
	for fewer, drops := range map[int]bool{0: true, 2: true, 3: false, 4: false} {
		out := Decide(Input{ProgressMode: ModeSeconds, RoughDay: true, Effort: EffortHard, Sets: 5, PlanSets: 5, MinSets: 2, Fewer: fewer, DurationSec: 45})
		if out.Sets != 4 || strings.Contains(out.Summary, "drops") != drops {
			t.Errorf("%d fewer: %d sets, %q", fewer, out.Sets, out.Summary)
		}
	}
}
