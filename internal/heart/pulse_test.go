package heart

import (
	"testing"
	"time"

	"health-dashboard/internal/model"
)

var steady = &model.Tempo{First: "lift", Lift: 1.5, Top: 0.5, Lower: 2.5, Rest: 0.5}

// pacedSet starts so many seconds after 08:00:00 and takes 5 seconds a rep.
func pacedSet(start int64, reps int) model.Set {
	return model.Set{Reps: reps, StartedAt: clockAt(start), At: clockAt(start + int64(reps)*5)}
}

func byHand(rated int64, reps int) model.Set { return model.Set{Reps: reps, At: clockAt(rated)} }

func clockAt(second int64) string {
	return time.Unix(at("08:00:00")+second, 0).UTC().Format(time.RFC3339)
}

// climb is a reading every 5 seconds: 100 in a rest, 130 around the end of a set at second 50, then falling to 90.
func climb(lose ...[2]int64) []model.Beat {
	var out []model.Beat
	for second := int64(0); second <= 400; second += 5 {
		bpm := int64(100)
		switch {
		case second >= 45 && second <= 70:
			bpm = 130
		case second > 70 && second <= 120:
			bpm = 105
		case second > 120 && second <= 170:
			bpm = 90
		case second > 170:
			bpm = 150 // The next set.
		}
		lost := false
		for _, gap := range lose {
			lost = lost || second > gap[0] && second < gap[1]
		}
		if !lost {
			out = append(out, model.Beat{at("08:00:00") + second, bpm})
		}
	}
	return out
}

func TestSetHeart(t *testing.T) {
	first := pacedSet(0, 10) // Ends at second 50.
	stopped := first
	stopped.Reps = 14 // Four more reps than the pacer ran.
	fixed := first
	fixed.Reps = 9
	next := func(set model.Set) []model.SessionExercise {
		return []model.SessionExercise{{Equipment: model.Equipment{Tempo: steady}, ActualSets: []model.Set{set}}}
	}
	for name, c := range map[string]struct {
		sets      []model.Set
		others    []model.SessionExercise
		beats     []model.Beat
		peak, low int
		drop      int
		noDrop    bool
		doubt     string
	}{
		"a paced set":                         {sets: []model.Set{first, pacedSet(175, 10)}, beats: climb(), peak: 130, low: 90, drop: 25},
		"rated by hand":                       {sets: []model.Set{byHand(50, 10)}, beats: climb(), noDrop: true, doubt: model.DoubtTimes},
		"far more reps than the pacer ran":    {sets: []model.Set{stopped}, beats: climb(), noDrop: true, doubt: model.DoubtTimes},
		"one rep corrected":                   {sets: []model.Set{fixed, pacedSet(175, 10)}, beats: climb(), peak: 130, low: 90, drop: 25},
		"next lift comes later in the queue":  {sets: []model.Set{first}, others: next(pacedSet(175, 10)), beats: climb(), peak: 130, low: 90, drop: 25},
		"next set by hand may start early":    {sets: []model.Set{first, byHand(270, 10)}, beats: climb(), peak: 130, low: 90, drop: 25},
		"next set too soon to see the peak":   {sets: []model.Set{first, pacedSet(70, 10)}, beats: climb(), noDrop: true, doubt: model.DoubtRest},
		"rest too short for a drop":           {sets: []model.Set{first, pacedSet(100, 10)}, beats: climb(), peak: 130, noDrop: true},
		"next set has no time":                {sets: []model.Set{first, {Reps: 10}}, beats: climb(), noDrop: true, doubt: model.DoubtRest},
		"pulse lost at the end of the set":    {sets: []model.Set{first, pacedSet(175, 10)}, beats: climb([2]int64{20, 75}), noDrop: true, doubt: model.DoubtReadings},
		"pulse lost in the rest, not at 60 s": {sets: []model.Set{first, pacedSet(175, 10)}, beats: climb([2]int64{120, 175}), peak: 130, drop: 25, doubt: model.DoubtReadings},
		"no readings after the last set":      {sets: []model.Set{first}, beats: climb([2]int64{50, 500}), noDrop: true, doubt: model.DoubtReadings},
	} {
		t.Run(name, func(t *testing.T) {
			ex := model.SessionExercise{Equipment: model.Equipment{Tempo: steady}, ActualSets: c.sets}
			// The other lift comes first in the queue, as after a skip.
			s := model.Session{Queue: append(c.others, ex)}
			got := setHeart(s, ex, 0, c.beats)
			if got.Peak != c.peak || got.Low != c.low || got.Doubt != c.doubt || (got.Drop == nil) != c.noDrop {
				t.Fatalf("got %+v", got)
			}
			if got.Drop != nil && *got.Drop != c.drop {
				t.Fatalf("drop %d", *got.Drop)
			}
			if known := got.End > 0; known != (c.doubt != model.DoubtTimes) {
				t.Fatalf("times %+v", got)
			}
		})
	}
}

func TestPeakLeavesOutTheRestBefore(t *testing.T) {
	ex := model.SessionExercise{Equipment: model.Equipment{Tempo: steady}, ActualSets: []model.Set{pacedSet(100, 10)}}
	start := at("08:00:00")
	beats := []model.Beat{{start + 100, 145}, {start + 110, 135}, {start + 130, 120}, {start + 145, 124}, {start + 155, 126}, {start + 165, 125}, {start + 175, 121}}
	if got := setHeart(model.Session{Queue: []model.SessionExercise{ex}}, ex, 0, beats); got.Peak != 126 {
		t.Fatalf("peak %d came from the set before", got.Peak)
	}
}

func TestRestedUsesTheRecordedStart(t *testing.T) {
	ex := model.SessionExercise{Equipment: model.Equipment{Tempo: steady}}
	after := pacedSet(140, 10)
	after.Reps = 8 // Corrected afterwards, which must not move the start.
	if got := Rested(ex, pacedSet(0, 10), after); got != 90 {
		t.Fatalf("rested %d", got)
	}
	if got := Rested(ex, pacedSet(0, 10), byHand(190, 10)); got != 90 {
		t.Fatalf("by hand rested %d", got)
	}
}

func TestReadingsAfterTheLastSetAreKept(t *testing.T) {
	workout := &model.WatchWorkout{Start: 1000, End: 5000}
	for name, c := range map[string]struct {
		window  Span
		workout *model.WatchWorkout
		to      int64
	}{
		"no watch workout":          {Span{From: 1000, To: 5000}, nil, 5180},
		"watch stopped at the end":  {Span{From: 1000, To: 5000}, workout, 5180},
		"finish pressed, no times":  {Span{From: 1000, To: 9000, Rough: true}, nil, 9000},
		"finish pressed, a workout": {Span{From: 1000, To: 9000, Rough: true}, workout, 5000},
	} {
		if got := Range(c.window, c.workout); got.To != c.to {
			t.Errorf("%s: kept to %d", name, got.To)
		}
	}
}

func TestSameSecondReadingsDoNotDependOnTheirOrder(t *testing.T) {
	when := stamp("08:00:00")
	for _, values := range []string{"92\n97", "97\n92"} {
		points, err := ParseReadings(model.Readings{Times: when + "\n" + when, Values: values}, 25, 240)
		if beats := Merge(nil, points, Span{To: at("09:00:00")}); err != nil || len(beats) != 1 || beats[0][1] != 97 {
			t.Fatalf("%v %v", beats, err)
		}
	}
}

func TestSummaryForgetsARecoveryItCannotTrust(t *testing.T) {
	ex := model.SessionExercise{Equipment: model.Equipment{Tempo: steady}, ActualSets: []model.Set{byHand(50, 10)}}
	summary := model.HeartSummary{Recovery: 17}
	log := model.HeartLog{Beats: climb()}
	Summarise(&summary, model.Session{Queue: []model.SessionExercise{ex}}, log, Span{From: at("08:00:00"), To: at("08:00:50")})
	if summary.Recovery != 0 || summary.Average != 105 {
		t.Fatalf("%+v", summary)
	}
}

func TestAWarmUpEndsTheRestBeforeIt(t *testing.T) {
	row := model.SessionExercise{Equipment: model.Equipment{Tempo: steady}, ActualSets: []model.Set{pacedSet(0, 10)}}
	warm := pacedSet(85, 6) // 35 seconds after the row, which is too soon to read a full recovery.
	press := model.SessionExercise{Equipment: model.Equipment{Tempo: steady}, ActualSets: []model.Set{pacedSet(200, 10)},
		ActualWarmups: []model.Warmup{{Reps: warm.Reps, StartedAt: warm.StartedAt, At: warm.At}}}
	timed := setHeart(model.Session{Queue: []model.SessionExercise{row, press}}, row, 0, climb())
	if timed.Peak != 130 || timed.Low != 0 || timed.Drop != nil {
		t.Errorf("with a timed warm-up: %+v", timed)
	}
	press.ActualWarmups[0].At, press.ActualWarmups[0].StartedAt = "", ""
	if old := setHeart(model.Session{Queue: []model.SessionExercise{row, press}}, row, 0, climb()); old.Drop == nil {
		t.Errorf("an older log without the time: %+v", old)
	}
}
