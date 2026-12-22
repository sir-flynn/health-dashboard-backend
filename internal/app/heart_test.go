package app

import (
	"context"
	"testing"
	"time"

	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
)

func TestSyncHeartMatchesSessionsAndKeepsTheRestOut(t *testing.T) {
	ctx := context.Background()
	a := newTestApp(t) // 08:00 on 18 November
	sess, err := a.CreateSession(ctx, "wednesday")
	if err != nil {
		t.Fatal(err)
	}
	body := model.HeartSync{
		Heart:   model.Readings{Times: "2026-11-18T07:00:00Z\n2026-11-18T07:50:00Z\n2026-11-18T08:00:00Z\n2026-11-06T17:30:00Z", Values: "61\n90\n100\n120"},
		Resting: model.Readings{Times: "2026-11-18T20:00:00Z", Values: "54"},
		Workouts: []model.SyncedWorkout{
			{Span: model.Span{Start: "2026-11-18T07:48:00Z", End: "2026-11-18T08:40:00Z"}, Type: "TraditionalStrengthTraining", Kcal: 300},
			{Span: model.Span{Start: "2026-11-06T17:00:00Z", End: "2026-11-06T18:10:00Z"}, Type: "TraditionalStrengthTraining"},
		},
	}
	// A session that has only just started is a moment long, so give it a set.
	rir := 2
	first := sess.Queue[0]
	a.now = func() time.Time { return time.Date(2026, 11, 18, 8, 40, 0, 0, time.UTC) }
	if _, err := a.SaveExercise(ctx, sess.ID, first.ExerciseID, model.SaveBody{Sets: []model.Set{{WeightKg: 40, Reps: 8, RIR: &rir, At: "nonsense"}}}); err != nil {
		t.Fatal(err)
	}
	got, err := a.SyncHeart(ctx, body)
	if err != nil || got.Matched != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	saved, _ := a.GetSession(ctx, sess.ID)
	if h := saved.Heart; h == nil || h.Readings != 2 || h.Peak != 100 || h.Minutes != 40 || h.Kcal != 300 || h.RestingBPM != 54 {
		t.Fatalf("heart %+v", saved.Heart)
	}
	if saved.Queue[0].LoggedAt == "" || saved.Queue[0].ActualSets[0].At != "" {
		t.Fatalf("times %+v", saved.Queue[0])
	}
	again, err := a.SyncHeart(ctx, body)
	if err != nil || again.Matched != 0 {
		t.Fatalf("sending it twice gave %+v %v", again, err)
	}
	if detail, err := a.HeartDetail(ctx, sess.ID); err != nil || len(detail.Beats) != 2 {
		t.Fatalf("detail %+v %v", detail, err)
	}
	if _, err := a.SyncHeart(ctx, model.HeartSync{Heart: model.Readings{Times: "yesterday", Values: "90"}}); err == nil {
		t.Fatal("a bad date was accepted")
	}
}

func TestOneSessionsImportLeavesTheOthersAlone(t *testing.T) {
	ctx := context.Background()
	a := newTestApp(t)
	body := model.HeartSync{
		SessionID: "past-friday",
		Heart:     model.Readings{Times: "2026-11-06T17:30:00Z\n2026-11-09T17:30:00Z", Values: "120\n121"},
		Workouts: []model.SyncedWorkout{
			{Span: model.Span{Start: "2026-11-06T17:00:00Z", End: "2026-11-06T18:10:00Z"}, Type: "TraditionalStrengthTraining"},
			{Span: model.Span{Start: "2026-11-09T17:00:00Z", End: "2026-11-09T18:10:00Z"}, Type: "TraditionalStrengthTraining"},
		},
	}
	if got, err := a.SyncHeart(ctx, body); err != nil || got.Matched != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	if other, _ := a.GetSession(ctx, "past-monday"); other.Heart != nil {
		t.Fatalf("the other session got %+v", other.Heart)
	}
	body.Heart.Values = "140\n121"
	if got, _ := a.SyncHeart(ctx, body); got.Matched != 1 {
		t.Fatal("a corrected reading was missed")
	}
	if detail, _ := a.HeartDetail(ctx, "past-friday"); detail.Beats[0][1] != 140 {
		t.Fatalf("stored %v", detail.Beats)
	}
	if s, err := a.ForgetHeart(ctx, "past-friday"); err != nil || s.Heart != nil {
		t.Fatalf("%+v %v", s.Heart, err)
	}
	if _, err := a.HeartDetail(ctx, "past-friday"); err == nil {
		t.Fatal("the readings are still there")
	}
	everything := body
	everything.SessionID = ""
	if _, err := a.SyncHeart(ctx, everything); err != nil {
		t.Fatal(err)
	}
	if s, _ := a.GetSession(ctx, "past-friday"); s.Heart != nil {
		t.Fatal("the Shortcut brought deleted data back")
	}
	if got, _ := a.SyncHeart(ctx, body); got.Matched != 1 {
		t.Fatal("importing it again did not bring it back")
	}
}

func TestSleepSurvivesAPartialNight(t *testing.T) {
	ctx := context.Background()
	a := newTestApp(t)
	body := model.HeartSync{SessionID: "past-friday",
		Heart:    model.Readings{Times: "2026-11-06T17:30:00Z", Values: "120"},
		Workouts: []model.SyncedWorkout{{Span: model.Span{Start: "2026-11-06T17:00:00Z", End: "2026-11-06T18:10:00Z"}, Type: "TraditionalStrengthTraining"}},
		Sleep:    []model.Span{{Start: "2026-11-05T23:00:00Z", End: "2026-11-06T06:00:00Z"}}}
	for range 2 {
		if _, err := a.SyncHeart(ctx, body); err != nil {
			t.Fatal(err)
		}
		if s, _ := a.GetSession(ctx, body.SessionID); s.Heart.SleepMin != 420 || s.Heart.Minutes != 70 {
			t.Fatalf("%+v", s.Heart)
		}
		body.Sleep[0].Start = "2026-11-06T03:00:00Z"
	}
}

func TestSetStartsAreKeptOnlyWhenTheyMakeSense(t *testing.T) {
	rir := 2
	for name, c := range map[string]struct{ start, end, want string }{
		"good":          {"2026-11-18T08:00:00.500Z", "2026-11-18T08:00:45Z", "2026-11-18T08:00:00.500Z"},
		"after the end": {"2026-11-18T08:01:00Z", "2026-11-18T08:00:45Z", ""},
		"no end":        {"2026-11-18T08:00:00Z", "", ""},
		"not a time":    {"soon", "2026-11-18T08:00:45Z", ""},
	} {
		body, err := checkSave(model.SaveBody{Sets: []model.Set{{Reps: 9, RIR: &rir, StartedAt: c.start, At: c.end}}}, progress.LoadKG, "")
		if err != nil || body.Sets[0].StartedAt != c.want {
			t.Errorf("%s: %+v %v", name, body.Sets, err)
		}
	}
}
