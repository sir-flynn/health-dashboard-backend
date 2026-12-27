package debrief

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
)

func lift(name, effort string, weight float64, reps int) model.SessionExercise {
	return model.SessionExercise{ExerciseID: name, Name: name, Status: done, Effort: effort, LoadMode: "kg",
		ActualSets: []model.Set{{WeightKg: weight, Reps: reps}, {WeightKg: weight, Reps: reps}}}
}

func session(day int, heart *model.HeartSummary, lifts ...model.SessionExercise) model.Session {
	return model.Session{ID: fmt.Sprint(day), DayID: "monday", Kind: workout, Date: fmt.Sprintf("2026-12-%02d", day),
		StartedAt: fmt.Sprintf("2026-12-%02dT08:00:00Z", day), Heart: heart, Queue: lifts}
}

var now = time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)

func TestDebriefReactsToEffort(t *testing.T) {
	usual := past(model.HeartSummary{SleepMin: 420, RestingBPM: 54})
	tired := &model.HeartSummary{SleepMin: 300, RestingBPM: 62}
	rested := &model.HeartSummary{SleepMin: 425, RestingBPM: 54}
	for _, c := range []struct {
		name           string
		s              model.Session
		headline, text string
	}{
		{"hard and tired", session(21, tired, lift("Row", progress.EffortHard, 50, 8)), "likely reason", "run down"},
		{"hard and rested", session(21, rested, lift("Row", progress.EffortHard, 50, 8)), "A hard one.", "the weights themselves"},
		{"hard, no data yet", session(21, nil, lift("Row", progress.EffortHard, 50, 8)), "A hard one.", "Hard today: Row."},
		{"easy", session(21, rested, lift("Row", progress.EffortEasy, 50, 8)), "more in you", "1 of 1 lifts had reps to spare"},
		{"easy and tired", session(21, tired, lift("Row", progress.EffortEasy, 50, 8)), "signs against you", "run down"},
		{"solid", session(21, rested, lift("Row", progress.EffortSolid, 50, 8)), "A solid session.", ""},
	} {
		d := Build(c.s, usual, nil, now)
		if !strings.Contains(d.Headline, c.headline) || !strings.Contains(d.Text, c.text) {
			t.Errorf("%s: %q %q", c.name, d.Headline, d.Text)
		}
		if d.Waiting != (c.s.Heart == nil) {
			t.Errorf("%s: waiting %v", c.name, d.Waiting)
		}
	}
	rough := session(21, nil, lift("Row", progress.EffortSolid, 50, 8))
	rough.RoughDay = true
	if d := Build(rough, usual, nil, now); !strings.Contains(d.Headline, "rough day") {
		t.Errorf("rough day: %q", d.Headline)
	}
	if d := Build(session(1, nil, lift("Row", progress.EffortSolid, 50, 8)), nil, nil, now); d.Waiting {
		t.Error("an old session is still waiting for the watch")
	}
}

func TestProgressAndTrend(t *testing.T) {
	before := []model.Session{
		session(14, &model.HeartSummary{Average: 113}, lift("Row", "solid", 51, 8), lift("Curl", "solid", 30, 8), lift("Press", "solid", 40, 8)),
		session(7, &model.HeartSummary{Average: 124}, lift("Row", "solid", 45, 8)),
	}
	s := session(21, &model.HeartSummary{Average: 104}, lift("Row", "solid", 50, 8), lift("Curl", "solid", 32.5, 8), lift("Press", "solid", 40, 9))
	s.Queue[0].Weights = []float64{45, 50, 54} // The old log was a little off the pin.
	d := Build(s, before, nil, now)
	if len(d.Progress) != 2 || d.Progress[0] != "Up on last time: Curl and Press." || !strings.Contains(d.Progress[1], "124, 113, 104 bpm. Doing") {
		t.Fatalf("progress %q", d.Progress)
	}
	before[1].StartedAt = "2026-12-07T18:00:00Z"
	if d := Build(s, before, nil, now); !strings.Contains(d.Progress[1], "different times of day") {
		t.Fatalf("progress %q", d.Progress)
	}
	s.Queue[0] = lift("Row", "solid", 40, 8)
	if d := Build(s, before, nil, now); len(d.Progress) != 2 || d.Progress[1] != "Down on last time: Row." {
		t.Fatalf("a drop in weight still counted as fitter: %q", d.Progress)
	}
}

func TestShortRestsAreAReason(t *testing.T) {
	row := lift("Row", progress.EffortHard, 50, 8)
	row.RestSec, row.ActualSets = 120, nil
	for i := range 4 {
		row.ActualSets = append(row.ActualSets, model.Set{WeightKg: 50, Reps: 8, At: time.Date(2026, 12, 21, 8, 2*i, 0, 0, time.UTC).Format(time.RFC3339)})
	}
	d := Build(session(21, nil, row), nil, nil, now)
	if !d.Explains || d.Findings[0].Text != "You rested about 1:15 between sets, against 2:00 planned." {
		t.Fatalf("%+v", d)
	}
}

func TestProgressComparesTheSameGymDay(t *testing.T) {
	midweek := session(19, nil, lift("Row", "solid", 60, 8))
	midweek.DayID = "wednesday"
	s := session(21, nil, lift("Row", "solid", 55, 8))
	if d := Build(s, []model.Session{midweek, session(14, nil, lift("Row", "solid", 50, 8))}, nil, now); len(d.Progress) != 1 || d.Progress[0] != "Up on last time: Row." {
		t.Fatalf("progress %q", d.Progress)
	}
	if d := Build(s, []model.Session{midweek}, nil, now); len(d.Progress) != 1 || d.Progress[0] != "Down on last time: Row." {
		t.Fatalf("a lift new to the day: %q", d.Progress)
	}
}

func TestSetCountsDoNotReverseProgress(t *testing.T) {
	reps := func(all ...int) model.SessionExercise {
		ex := lift("Row", "solid", 50, 0)
		ex.ActualSets = nil
		for _, r := range all {
			ex.ActualSets = append(ex.ActualSets, model.Set{WeightKg: 50, Reps: r})
		}
		return ex
	}
	for _, c := range []struct {
		now  model.SessionExercise
		want int
	}{{reps(10, 9), 0}, {reps(10, 9, 8, 6), 0}, {reps(11, 10, 8), 1}, {reps(9, 8, 7), -1}} {
		if got := step(reps(10, 9, 8), c.now); got != c.want {
			t.Errorf("%+v gave %d", c.now.ActualSets, got)
		}
	}
}

func TestDebriefDoesNotContradictItself(t *testing.T) {
	usual := past(model.HeartSummary{SleepMin: 420, RestingBPM: 54, Recovery: 30})
	slightly := session(21, &model.HeartSummary{SleepMin: 420, RestingBPM: 60}, lift("Row", progress.EffortHard, 50, 8))
	if d := Build(slightly, usual, nil, now); len(d.Findings) != 1 || strings.Contains(d.Text, "Nothing in your health") {
		t.Errorf("said nothing stood out above a finding: %+v", d)
	}
	rough := session(21, &model.HeartSummary{SleepMin: 420}, lift("Row", progress.EffortEasy, 50, 8))
	rough.RoughDay = true
	if d := Build(rough, usual, nil, now); strings.Contains(d.Text, "weights themselves") {
		t.Errorf("blamed weights that were easy: %q", d.Text)
	}
	tired := session(21, &model.HeartSummary{SleepMin: 300}, lift("Row", progress.EffortSolid, 40, 8))
	if d := Build(tired, append(usual, session(7, nil, lift("Row", "solid", 50, 8))), nil, now); strings.Contains(d.Headline, "steady") {
		t.Errorf("held steady with a lift down: %+v", d)
	}
}

func TestLessWorkIsNotFitter(t *testing.T) {
	full := []model.SessionExercise{lift("Row", "solid", 50, 8), lift("Curl", "solid", 30, 8)}
	before := []model.Session{session(14, &model.HeartSummary{Average: 113}, full...), session(7, &model.HeartSummary{Average: 124}, full...)}
	if d := Build(session(21, &model.HeartSummary{Average: 98}, full[0]), before, nil, now); len(d.Progress) != 0 {
		t.Fatalf("half a workout counted as fitter: %q", d.Progress)
	}
}

func TestOneLiftLosingRepsStillCounts(t *testing.T) {
	day := func(d, average, plank, row int, curl float64) model.Session {
		return session(d, &model.HeartSummary{Average: average}, lift("Plank", "solid", 0, plank), lift("Row", "solid", 50, row), lift("Curl", "solid", curl, 8), lift("Press", "solid", curl, 8))
	}
	before := []model.Session{day(14, 106, 9, 8, 30), day(7, 116, 12, 8, 25)}
	if d := Build(day(21, 100, 9, 8, 35), before, nil, now); !strings.Contains(d.Progress[len(d.Progress)-1], "Nearly every lift") {
		t.Fatalf("progress %q", d.Progress)
	}
	if d := Build(day(21, 100, 9, 6, 35), before, nil, now); strings.Contains(strings.Join(d.Progress, " "), "fitter") {
		t.Fatalf("two lifts down counted as fitter: %q", d.Progress)
	}
}

func TestAHarderVersionHeldForLessIsStillUp(t *testing.T) {
	hold := func(stage, seconds int) model.SessionExercise {
		return model.SessionExercise{BaselineStage: stage, LoadMode: "seconds", ActualSets: []model.Set{{Seconds: seconds}, {Seconds: seconds}}}
	}
	if got := step(hold(0, 60), hold(1, 30)); got != 1 {
		t.Errorf("harder version gave %d", got)
	}
	if got := step(hold(1, 40), hold(1, 30)); got != -1 {
		t.Errorf("shorter hold gave %d", got)
	}
}
