package app

import (
	"context"
	"maps"
	"testing"
	"time"

	"health-dashboard/internal/model"
	"health-dashboard/internal/repo"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	mem := repo.NewMemory()
	if err := Seed(context.Background(), mem); err != nil {
		t.Fatal(err)
	}
	for _, s := range history() {
		if err := mem.SaveSession(context.Background(), s); err != nil {
			t.Fatal(err)
		}
	}
	a := New(mem, time.UTC)
	// Wednesday 18 Nov 2026, 08:00 London is 08:00 GMT.
	a.now = func() time.Time { return time.Date(2026, 11, 18, 8, 0, 0, 0, time.UTC) }
	return a
}

// history is two finished workouts with no set times, as an imported log would have.
func history() []model.Session {
	past := func(id, date string, lifts ...model.SessionExercise) model.Session {
		return model.Session{ID: id, DayID: "monday", Date: date, Status: "complete", CompletedAt: date + "T18:00:00Z", Queue: lifts}
	}
	lift := func(id string, kg float64) model.SessionExercise {
		return model.SessionExercise{ExerciseID: id, Name: id, LoadMode: "kg", ProgressMode: "load", Status: "done", Effort: "solid",
			ActualSets: []model.Set{{WeightKg: kg, Reps: 8}, {WeightKg: kg, Reps: 8}}}
	}
	return []model.Session{
		past("past-monday", "2026-11-09", lift("leg-press", 39)),
		past("past-friday", "2026-11-06", lift("curl", 15)),
	}
}

func TestSeedOverview(t *testing.T) {
	a := newTestApp(t)
	ov, err := a.Overview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if ov.Focus != "wednesday" || ov.Weekday != "wednesday" {
		t.Fatalf("focus %s weekday %s", ov.Focus, ov.Weekday)
	}
	lp := ov.Programme.Exercise("leg-press")
	if lp == nil || lp.WeightKg != 39 {
		t.Fatalf("leg press %+v", lp)
	}
	last := ov.Last["leg-press"]
	if last.Date != "2026-11-09" || last.Summary == "" {
		t.Fatalf("last log %+v", last)
	}
	if ov.Last["curl"].Date != "2026-11-06" {
		t.Fatalf("curl last %+v", ov.Last["curl"])
	}
}

func TestMondayStartsWithWarmup(t *testing.T) {
	a := newTestApp(t)
	sess, err := a.CreateSession(context.Background(), "monday")
	if err != nil {
		t.Fatal(err)
	}
	if len(sess.Queue) != 9 {
		t.Fatalf("queue %d", len(sess.Queue))
	}
	first := sess.Queue[0]
	if first.ExerciseID != "leg-press" || len(first.Warmups) != 2 {
		t.Fatalf("first %+v", first)
	}
	if first.Warmups[0].WeightKg != 18 || first.Warmups[1].WeightKg != 32 {
		t.Fatalf("warmups %+v", first.Warmups)
	}
	warm := map[string]int{}
	for _, ex := range sess.Queue {
		warm[ex.ExerciseID] = len(ex.Warmups)
	}
	// A new muscle area gets lighter sets. A second lift for the same area does not.
	want := map[string]int{"leg-press": 2, "rdl": 1, "leg-curl": 0, "calf-press": 1, "low-row": 2, "smith-bench": 1, "triceps": 0, "leg-raise": 0, "plank": 0}
	if !maps.Equal(warm, want) {
		t.Fatalf("warmups %v", warm)
	}
}

func TestFridayFullReducesLegsAndKeepsWarmup(t *testing.T) {
	a := newTestApp(t)
	sess, err := a.CreateSession(context.Background(), "friday-full")
	if err != nil {
		t.Fatal(err)
	}
	if sess.Queue[0].Sets != 3 || len(sess.Queue[0].Warmups) != 2 {
		t.Fatalf("leg press %+v", sess.Queue[0])
	}
	if sess.Queue[0].BaselineSets != 4 {
		t.Fatalf("baseline sets %d", sess.Queue[0].BaselineSets)
	}
	body := model.SaveBody{Effort: "solid", Sets: []model.Set{{WeightKg: 39, Reps: 8}, {WeightKg: 39, Reps: 8}}}
	if _, err := a.SaveExercise(context.Background(), sess.ID, "leg-press", body); err != nil {
		t.Fatal(err)
	}
	prog, err := a.repo.LoadProgramme(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if prog.Exercise("leg-press").Sets != 4 || prog.Exercise("leg-press").WeightKg != 39 {
		t.Fatalf("catalogue changed %+v", prog.Exercise("leg-press"))
	}
}

func TestProgressionDoesNotCompoundOnEdit(t *testing.T) {
	a := newTestApp(t)
	sess, err := a.CreateSession(context.Background(), "monday")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	first := model.SaveBody{Effort: "solid", Sets: []model.Set{{WeightKg: 39, Reps: 10}, {WeightKg: 39, Reps: 10}, {WeightKg: 39, Reps: 10}}}
	sess, err = a.SaveExercise(ctx, sess.ID, "leg-press", first)
	if err != nil {
		t.Fatal(err)
	}
	prog, _ := a.repo.LoadProgramme(ctx)
	if prog.Exercise("leg-press").WeightKg != 45 {
		t.Fatalf("after first %v", prog.Exercise("leg-press").WeightKg)
	}
	if sess.Queue[0].Adjustment == "" {
		t.Fatal("missing adjustment")
	}
	second := model.SaveBody{Effort: "hard", Sets: []model.Set{{WeightKg: 39, Reps: 5}, {WeightKg: 39, Reps: 5}, {WeightKg: 39, Reps: 5}}}
	if _, err := a.SaveExercise(ctx, sess.ID, "leg-press", second); err != nil {
		t.Fatal(err)
	}
	prog, _ = a.repo.LoadProgramme(ctx)
	if prog.Exercise("leg-press").WeightKg != 32 {
		t.Fatalf("edit compounded or missed, weight %v", prog.Exercise("leg-press").WeightKg)
	}
}

func TestSkipComesBackAfterTheNextExercise(t *testing.T) {
	a := newTestApp(t)
	sess, err := a.CreateSession(context.Background(), "monday")
	if err != nil {
		t.Fatal(err)
	}
	sess, err = a.SkipExercise(context.Background(), sess.ID, "leg-press")
	if err != nil {
		t.Fatal(err)
	}
	if sess.Queue[0].ExerciseID != "rdl" {
		t.Fatalf("current %s", sess.Queue[0].ExerciseID)
	}
	last := sess.Queue[len(sess.Queue)-1]
	if last.ExerciseID != "leg-press" || last.Status != "deferred" {
		t.Fatalf("deferred %+v", last)
	}
}

func TestSecondDayConflicts(t *testing.T) {
	a := newTestApp(t)
	if _, err := a.CreateSession(context.Background(), "monday"); err != nil {
		t.Fatal(err)
	}
	_, err := a.CreateSession(context.Background(), "wednesday")
	var active *ActiveError
	if !asActive(err, &active) {
		t.Fatalf("err %v", err)
	}
}

func TestAbandonRestoresWeight(t *testing.T) {
	a := newTestApp(t)
	ctx := context.Background()
	sess, err := a.CreateSession(ctx, "monday")
	if err != nil {
		t.Fatal(err)
	}
	body := model.SaveBody{Effort: "easy", Sets: []model.Set{{WeightKg: 39, Reps: 8}, {WeightKg: 39, Reps: 8}, {WeightKg: 39, Reps: 8}}}
	if _, err := a.SaveExercise(ctx, sess.ID, "leg-press", body); err != nil {
		t.Fatal(err)
	}
	if err := a.Abandon(ctx, sess.ID); err != nil {
		t.Fatal(err)
	}
	prog, _ := a.repo.LoadProgramme(ctx)
	if prog.Exercise("leg-press").WeightKg != 39 {
		t.Fatalf("weight %v", prog.Exercise("leg-press").WeightKg)
	}
	if _, err := a.GetSession(ctx, sess.ID); err != repo.ErrNotFound {
		t.Fatalf("session still there %v", err)
	}
}

func TestRoughDayHoldsWeight(t *testing.T) {
	a := newTestApp(t)
	ctx := context.Background()
	sess, err := a.CreateSession(ctx, "monday")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetRoughDay(ctx, sess.ID, true); err != nil {
		t.Fatal(err)
	}
	body := model.SaveBody{Effort: "easy", Sets: []model.Set{{WeightKg: 39, Reps: 10}, {WeightKg: 39, Reps: 10}, {WeightKg: 39, Reps: 10}}}
	if _, err := a.SaveExercise(ctx, sess.ID, "leg-press", body); err != nil {
		t.Fatal(err)
	}
	prog, _ := a.repo.LoadProgramme(ctx)
	if prog.Exercise("leg-press").WeightKg != 39 {
		t.Fatalf("weight %v", prog.Exercise("leg-press").WeightKg)
	}
}

func TestSeedDoesNotClobber(t *testing.T) {
	a := newTestApp(t)
	ctx := context.Background()
	prog, _ := a.repo.LoadProgramme(ctx)
	prog.Exercise("leg-press").WeightKg = 80
	if err := a.repo.SaveProgramme(ctx, prog); err != nil {
		t.Fatal(err)
	}
	if err := Seed(ctx, a.repo); err != nil {
		t.Fatal(err)
	}
	prog, _ = a.repo.LoadProgramme(ctx)
	if prog.Exercise("leg-press").WeightKg != 80 {
		t.Fatalf("clobbered %v", prog.Exercise("leg-press").WeightKg)
	}
}

func TestAnOwnPlanIsNeverReplacedByTheStarter(t *testing.T) {
	ctx := context.Background()
	mem := repo.NewMemory()
	own := model.Programme{Version: 4, Goal: "mine", Exercises: []model.Exercise{{ID: "leg-press", WeightKg: 80}}}
	if _, err := SavePlan(ctx, mem, own, false); err != nil {
		t.Fatal(err)
	}
	if err := Seed(ctx, mem); err != nil {
		t.Fatal(err)
	}
	if got, _ := mem.LoadProgramme(ctx); got.Goal != "mine" || len(got.Exercises) != 1 {
		t.Fatalf("%+v", got)
	}
}

func asActive(err error, target **ActiveError) bool {
	if err == nil {
		return false
	}
	ae, ok := err.(*ActiveError)
	if !ok {
		return false
	}
	*target = ae
	return true
}
