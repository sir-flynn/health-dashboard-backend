package debrief

import (
	"strings"
	"testing"

	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
)

func TestDebriefMentionsOnlyAnUnusualRun(t *testing.T) {
	const day = 24 * 3600
	started := now.Unix() - 3600 // Sessions start at 08:00.
	last := func(metres float64, seconds, ago int64) []model.Run {
		var runs []model.Run
		for i := int64(4); i > 0; i-- {
			at := started - day - i*7*day
			runs = append(runs, model.Run{Start: at, End: at + 1700, Metres: 5000, Seconds: 1700})
		}
		return append(runs, model.Run{Start: started - ago - seconds, End: started - ago, Metres: metres, Seconds: seconds})
	}
	squat, row := lift("Squat", progress.EffortHard, 60, 8), lift("Row", progress.EffortHard, 60, 8)
	squat.Muscle, row.Muscle = "Quads", "Back"
	for _, c := range []struct {
		name string
		lift model.SessionExercise
		runs []model.Run
		want string
	}{
		{"usual", squat, last(5000, 1690, 20*3600), ""},
		{"further", squat, last(8000, 2720, 20*3600), "You ran 8.0 km shortly before this, 3.0 km further than usual."},
		{"faster", squat, last(5000, 1560, 20*3600), "You ran 5.0 km in 26:00 shortly before this, faster than usual."},
		{"short and fast", squat, last(2000, 600, 20*3600), ""},
		{"too long ago", squat, last(8000, 2720, 2*day), ""},
		{"no leg lifts", row, last(8000, 2720, 20*3600), ""},
		{"too few to compare", squat, last(8000, 2720, 20*3600)[3:], ""},
		{"none", squat, nil, ""},
	} {
		d := Build(session(21, nil, c.lift), nil, c.runs, now)
		if c.want == "" {
			if len(d.Findings) != 0 {
				t.Errorf("%s: %+v", c.name, d.Findings)
			}
			continue
		}
		if len(d.Findings) != 1 || d.Findings[0].Text != c.want || !strings.Contains(d.Headline, "likely reason") {
			t.Errorf("%s: %q %+v", c.name, d.Headline, d.Findings)
		}
	}
}
