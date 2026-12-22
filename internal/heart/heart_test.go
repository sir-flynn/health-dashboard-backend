package heart

import (
	"testing"
	"time"

	"health-dashboard/internal/model"
)

func at(clock string) int64 {
	t, err := time.Parse("2006-01-02 15:04:05", "2026-11-14 "+clock)
	if err != nil {
		panic(err)
	}
	return t.Unix()
}

func stamp(clock string) string { return time.Unix(at(clock), 0).UTC().Format(time.RFC3339) }

func TestReadingsFromAShortcutAndAnExport(t *testing.T) {
	points, err := ParseReadings(model.Readings{
		Times:  "2026-11-14T08:00:05Z\n2026-11-14T09:00:00+01:00\n\n2026-11-14 08:00:10 +0000\n2026-11-14T08:00:20+0000",
		Values: "92 count/min\n88\n101,4\n999",
	}, 25, 240)
	if err != nil || len(points) != 3 || points[0].Value != 88 || points[2].Value != 101.4 {
		t.Fatalf("%v %v", points, err)
	}
	if _, err := ParseReadings(model.Readings{Times: "14 Nov 2026 at 08:00", Values: "92"}, 25, 240); err != ErrTime {
		t.Fatalf("local date gave %v", err)
	}
	if _, err := ParseReadings(model.Readings{Times: stamp("08:00:00"), Values: "92\n93"}, 25, 240); err != ErrCount {
		t.Fatalf("uneven lists gave %v", err)
	}
	if points, _ := ParseReadings(model.Readings{Times: stamp("08:00:00"), Values: "NaN"}, 25, 240); len(points) != 0 {
		t.Fatal("kept NaN")
	}
}

func TestWindowEndsAtTheLastSetNotTheFinishButton(t *testing.T) {
	s := model.Session{StartedAt: stamp("07:45:00"), CompletedAt: stamp("11:00:00"), Status: "complete",
		Queue: []model.SessionExercise{{LoggedAt: stamp("08:30:00")}}}
	if w := Window(s, time.Now()); w.To != at("08:30:00") {
		t.Fatalf("window %+v", w)
	}
	if w := Window(model.Session{CompletedAt: stamp("18:00:00")}, time.Now()); w.known() {
		t.Fatalf("a session with no start gave %+v", w)
	}
}

func TestPickWorkout(t *testing.T) {
	run := model.WatchWorkout{Start: at("07:10:00"), End: at("07:48:00"), Type: "Running"}
	lift := model.WatchWorkout{Start: at("07:46:00"), End: at("08:33:00"), Type: "TraditionalStrengthTraining"}
	window := Span{From: at("07:45:00"), To: at("08:30:00")}
	day := Day("2026-11-14", time.UTC)
	if w := PickWorkout([]model.WatchWorkout{run, lift}, window, day); w == nil || *w != lift {
		t.Fatalf("picked %+v", w)
	}
	if w := PickWorkout([]model.WatchWorkout{run}, window, day); w != nil {
		t.Fatalf("the run was picked: %+v", w)
	}
	if w := PickWorkout([]model.WatchWorkout{run, lift}, Span{}, day); w == nil || *w != lift {
		t.Fatalf("by date picked %+v", w)
	}
	if w := PickWorkout([]model.WatchWorkout{run}, Span{}, day); w != nil {
		t.Fatalf("by date picked a run: %+v", w)
	}
}

func TestMergeKeepsTheRangeAndRepeatsSafely(t *testing.T) {
	keep := Range(Span{From: 10000, To: 12000}, &model.WatchWorkout{Start: 9900, End: 90000})
	if keep.From != 9900 || keep.To != 12900 {
		t.Fatalf("a watch left running gave %+v", keep)
	}
	points := []Point{{At: 9000, Value: 60}, {At: 10000, Value: 99.6}, {At: 12900, Value: 110}, {At: 13000, Value: 70}}
	once := Merge(nil, points, keep)
	if len(once) != 2 || once[0][1] != 100 || len(Merge(once, points, keep)) != 2 {
		t.Fatalf("merged %v", once)
	}
}

func TestSleepCountsOverlapsOnce(t *testing.T) {
	morning := at("07:00:00")
	spans := []Span{{From: morning - 4*3600, To: morning - 3600}, {From: morning - 8*3600, To: morning - 3*3600}, {From: morning - 40*3600, To: morning - 30*3600}}
	if got := SleepBefore(spans, Day("2026-11-14", time.UTC), morning); got != 7*60 {
		t.Fatalf("slept %d minutes", got)
	}
	if got := SleepBefore(spans, Day("2026-11-14", time.UTC), at("20:00:00")); got != 7*60 {
		t.Fatalf("an evening session counted %d minutes", got)
	}
}

func TestDetailLinesUpExercisesAndSets(t *testing.T) {
	s := model.Session{StartedAt: stamp("08:00:00"), Queue: []model.SessionExercise{
		{ExerciseID: "row", LoggedAt: stamp("08:05:00"), ActualSets: []model.Set{{Reps: 10, At: stamp("08:01:00")}, {Reps: 10, At: stamp("08:04:00")}}},
		{ExerciseID: "curl", LoggedAt: stamp("08:10:00"), ActualSets: []model.Set{{Reps: 10}}},
		{ExerciseID: "old", ActualSets: []model.Set{{Reps: 10}}},
	}}
	log := model.HeartLog{Beats: []model.Beat{
		{at("08:00:30"), 110}, {at("08:01:05"), 130}, {at("08:02:30"), 95}, {at("08:04:10"), 140}, {at("08:04:50"), 120}, {at("08:08:00"), 125},
	}}
	d := Detail(s, log)
	if len(d.Exercises) != 2 {
		t.Fatalf("exercises %+v", d.Exercises)
	}
	byHand := model.SetHeart{Doubt: model.DoubtTimes}
	if row := d.Exercises[0]; row.Peak != 140 || len(row.Sets) != 2 || row.Sets[0] != byHand || row.Sets[1] != byHand {
		t.Fatalf("row %+v", row)
	}
	if curl := d.Exercises[1]; curl.Peak != 125 || curl.Sets != nil {
		t.Fatalf("curl %+v", curl)
	}
}

func TestFinishPressedHoursLater(t *testing.T) {
	lift := model.WatchWorkout{Start: at("07:46:00"), End: at("08:33:00"), Type: "TraditionalStrengthTraining"}
	day := Day("2026-11-14", time.UTC)
	old := model.Session{StartedAt: stamp("07:45:00"), CompletedAt: stamp("11:00:00"), Status: "complete"}
	window := Window(old, time.Now())
	if w := PickWorkout([]model.WatchWorkout{lift}, window, day); w == nil || Range(window, w).To > at("08:48:00") {
		t.Fatalf("no set times: window %+v picked %+v", window, w)
	}
	// Finish saves the sets that were left, so the save time is hours after the last set.
	old.Queue = []model.SessionExercise{{LoggedAt: stamp("11:00:00"), ActualSets: []model.Set{{Reps: 8, At: stamp("08:28:00")}}}}
	if w := Window(old, time.Now()); w.To != at("08:28:00") {
		t.Fatalf("window %+v", w)
	}
}
