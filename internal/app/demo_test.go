package app

import (
	"context"
	"testing"
	"time"

	"health-dashboard/internal/repo"
)

func TestDemoLooksLikeRealTraining(t *testing.T) {
	ctx := context.Background()
	mem := repo.NewMemory()
	if err := Seed(ctx, mem); err != nil {
		t.Fatal(err)
	}
	before, _ := mem.LoadProgramme(ctx)
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	if err := FillDemo(ctx, mem, time.UTC, now); err != nil {
		t.Fatal(err)
	}
	after, _ := mem.LoadProgramme(ctx)
	if got, start := after.Exercise("leg-press").WeightKg, before.Exercise("leg-press").WeightKg; got <= start {
		t.Errorf("leg press went from %v to %v", start, got)
	}
	sessions, _ := mem.ListSessions(ctx)
	if len(sessions) != 3*demoWeeks {
		t.Fatalf("%d sessions", len(sessions))
	}
	a := New(mem, time.UTC)
	for _, s := range sessions {
		if s.Status != "complete" || s.Heart == nil || s.Heart.Peak < 110 || s.Heart.Peak > 150 || s.Date >= "2026-11-18" {
			t.Fatalf("%s %s %+v", s.ID, s.Status, s.Heart)
		}
		detail, err := a.HeartDetail(ctx, s.ID)
		if err != nil || len(detail.Exercises) == 0 || detail.Exercises[0].Sets[0].Peak == 0 {
			t.Fatalf("%s has no heart rate for its first set, %v", s.ID, err)
		}
	}
	if id, _ := mem.ActiveID(ctx); id != "" {
		t.Errorf("%s is still open", id)
	}
}
