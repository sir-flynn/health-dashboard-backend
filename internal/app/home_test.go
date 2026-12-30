package app

import (
	"slices"
	"testing"
	"time"

	"health-dashboard/internal/model"
)

func TestHomeWorkoutStaysOutOfTheGymWeek(t *testing.T) {
	ctx, r, a, open := newLog(t)
	if err := a.Abandon(ctx, open.ID); err != nil {
		t.Fatal(err)
	}
	before, err := a.Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := a.CreateSession(ctx, "home-neck")
	if err != nil {
		t.Fatal(err)
	}
	if sess.Kind != kindHome || len(sess.Queue) != 6 {
		t.Fatalf("kind %q with %d lifts", sess.Kind, len(sess.Queue))
	}
	rir := 2
	sets := []model.Set{{Reps: 15, RIR: &rir}, {Reps: 15, RIR: &rir}}
	if _, err := a.SaveExercise(ctx, sess.ID, "neck-curl", model.SaveBody{Sets: sets}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Complete(ctx, sess.ID); err != nil {
		t.Fatal(err)
	}
	after, err := a.Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after.Suggestion != before.Suggestion || slices.ContainsFunc(after.Gym, func(d model.GymDay) bool { return d.DoneOn != "" }) {
		t.Errorf("the gym week changed: %q, %+v", after.Suggestion, after.Gym)
	}
	if curl := after.Programme.Exercise("neck-curl"); curl.RepMin != 11 || curl.RepMax != 16 {
		t.Errorf("reps did not go up: %d to %d", curl.RepMin, curl.RepMax)
	}
	if done, err := r.LoadSession(ctx, sess.ID); err != nil || hasHeart(done) {
		t.Errorf("it would be matched with the watch, %v", err)
	}
	listed, err := a.HeartSessions(ctx)
	if err != nil || slices.ContainsFunc(listed, func(s model.HeartSession) bool { return s.ID == sess.ID }) {
		t.Errorf("it is listed for the watch, %v", err)
	}
}

func TestHomeWorkoutHasNoWeekday(t *testing.T) {
	ctx, r, a, _ := newLog(t)
	from := stored(t, r, "home-neck")
	for i := range from.Slots {
		from.Slots[i].Sets = 2
	}
	to := from
	to.Weekdays = []string{"tuesday"}
	if _, err := a.SaveDay(ctx, "home-neck", from, to); err == nil {
		t.Error("it was put in the gym week")
	}
	to.Weekdays, to.Title = nil, "Neck"
	prog, err := a.SaveDay(ctx, "home-neck", from, to)
	if err != nil {
		t.Fatal(err)
	}
	if day := prog.Day("home-neck"); day.Title != "Neck" || !day.Home || day.Detail == "" {
		t.Errorf("%+v", day)
	}
}

func TestNewPlanBringsTheHomeWorkout(t *testing.T) {
	ctx, r, _, _ := newLog(t)
	plan, err := r.LoadProgramme(ctx)
	if err != nil {
		t.Fatal(err)
	}
	current := plan
	current.Days = slices.DeleteFunc(slices.Clone(plan.Days), func(d model.Day) bool { return d.Home })
	current.Updated = time.Now().Format(time.DateOnly)
	if day := upgrade(current, plan).Day("home-neck"); day == nil || !day.Home {
		t.Errorf("home workout %+v", day)
	}
}
