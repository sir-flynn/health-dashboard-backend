package app

import (
	"testing"

	"health-dashboard/internal/model"
)

func TestOnlyPacedSetsTeachTheRest(t *testing.T) {
	ex := model.SessionExercise{}
	sets := []model.Set{
		{Reps: 10, StartedAt: "2026-12-23T06:59:10Z", At: "2026-12-23T07:00:00Z"},
		{Reps: 10, StartedAt: "2026-12-23T07:01:30Z", At: "2026-12-23T07:02:20Z"},
		{Reps: 10, At: "2026-12-23T07:04:40Z"},
	}
	if got := timed(ex, sets); got[1].Rested != 90 || got[2].Rested != 0 {
		t.Fatalf("rested %d then %d", got[1].Rested, got[2].Rested)
	}
}
