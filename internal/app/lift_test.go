package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"health-dashboard/internal/model"
	"health-dashboard/internal/repo"
)

func TestRenamingAndRemovingAnOwnLift(t *testing.T) {
	ctx, mem, a, s := newLog(t)
	var input *InputError
	if _, err := a.AddLift(ctx, model.NewLift{Name: "Bench tset", Muscle: "Chest", Kind: "bar", RepMin: 6, RepMax: 10}); err != nil {
		t.Fatal(err)
	}
	const id = "own-bench-tset"
	prog, err := a.RenameLift(ctx, id, " Paused  bench ")
	if err != nil || prog.Exercise(id).Name != "Paused bench" {
		t.Fatalf("%v", err)
	}
	if _, err := a.RenameLift(ctx, id, "plank"); !errors.As(err, &input) {
		t.Errorf("a taken name gave %v", err)
	}
	if _, err := a.RenameLift(ctx, "plank", "Mine"); !errors.As(err, &input) {
		t.Errorf("renaming a lift of the plan gave %v", err)
	}
	if _, err := a.RemoveLift(ctx, "plank"); !errors.As(err, &input) {
		t.Errorf("removing a lift of the plan gave %v", err)
	}
	before := daySlots(t, mem, "monday")
	if _, err := saveSlots(t, a, mem, "monday", before, append(before, model.Slot{ExerciseID: id, Sets: 3})); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RemoveLift(ctx, id); !errors.As(err, &input) {
		t.Errorf("removing one that is in a workout gave %v", err)
	}
	if err := a.Abandon(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	if s, err = a.CreateSession(ctx, "monday"); err != nil {
		t.Fatal(err)
	}
	if _, err := saveSlots(t, a, mem, "monday", daySlots(t, mem, "monday"), before); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RemoveLift(ctx, id); !errors.As(err, &input) {
		t.Errorf("removing one from an open session gave %v", err)
	}
	if err := a.Abandon(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	for range 2 { // The second is the same one sent again.
		if prog, err = a.RemoveLift(ctx, id); err != nil || prog.Exercise(id) != nil {
			t.Errorf("it is still there, %v", err)
		}
	}
}

// weekAfterSetup sets up a new log on one day, and gives its week on another.
func weekAfterSetup(t *testing.T, setUp, now time.Time) []model.GymDay {
	t.Helper()
	ctx, mem := context.Background(), repo.NewMemory()
	if err := Seed(ctx, mem); err != nil {
		t.Fatal(err)
	}
	a := New(mem, time.UTC)
	a.now = func() time.Time { return setUp }
	prog, err := a.SaveSetup(ctx, model.Setup{GymDays: []string{"monday", "wednesday", "friday"}, Plates: plates}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _, days := planWeek(prog, nil, now)
	return days
}

func TestANewLogHasMissedNothing(t *testing.T) {
	saturday := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	if days := weekAfterSetup(t, saturday, saturday); days[0].State != gymPassed {
		t.Errorf("monday is %q", days[0].State)
	}
	if days := weekAfterSetup(t, saturday, saturday.AddDate(0, 0, 7)); days[0].State != gymMissed {
		t.Errorf("a week later monday is %q", days[0].State)
	}
}

func TestTheFirstWeekStillMissesWhatCameAfterSetup(t *testing.T) {
	tuesday := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	days := weekAfterSetup(t, tuesday, tuesday.AddDate(0, 0, 2))
	if days[0].State != gymPassed || days[1].State != gymMissed {
		t.Errorf("monday is %q and wednesday %q", days[0].State, days[1].State)
	}
}
