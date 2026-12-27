package debrief

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
)

func past(summary model.HeartSummary) []model.Session {
	var out []model.Session
	for day := 14; day > 10; day-- {
		h := summary
		out = append(out, model.Session{ID: fmt.Sprint(day), DayID: "monday", Date: fmt.Sprintf("2026-12-%d", day), Heart: &h})
	}
	return out
}

func explain(s model.Session, sessions []model.Session) ([]string, []model.Finding, bool) {
	d := Build(s, sessions, nil, time.Now())
	hard, _ := efforts(s)
	return hard, d.Findings, d.Explains
}

func TestExplainPutsWhatMattersFirst(t *testing.T) {
	usual := model.HeartSummary{SleepMin: 420, Average: 118, RestingBPM: 61, Kcal: 300, Minutes: 50, BodyKg: 80}
	today := model.HeartSummary{SleepMin: 300, Average: 119, RestingBPM: 67, Kcal: 400, Minutes: 51, BodyKg: 83}
	s := model.Session{ID: "today", DayID: "monday", Date: "2026-12-21", Heart: &today,
		Queue: []model.SessionExercise{{Name: "Leg press", Status: "done", Effort: progress.EffortHard}, {Name: "Low row", Status: "done", Effort: progress.EffortSolid}}}

	hard, findings, explains := explain(s, past(usual))
	if !explains || len(hard) != 1 || hard[0] != "Leg press" {
		t.Fatalf("hard %v", hard)
	}
	if len(findings) != 3 || findings[0].Text != "You slept 5 h, 2 h less than usual." || findings[0].Weight != "Matters most" {
		t.Fatalf("findings %+v", findings)
	}
	if last := findings[2]; last.Weight != "Minor" || !strings.Contains(last.Text, "kcal") {
		t.Fatalf("calories should come last: %+v", last)
	}

	s.Queue = append(s.Queue, model.SessionExercise{ExerciseID: pullUp, Status: "done"})
	if _, findings, _ = explain(s, past(usual)); len(findings) != 4 || findings[1].Text != "You weighed 83.0 kg, 3.0 kg more than usual." {
		t.Fatalf("with pull-ups %+v", findings)
	}
	if _, findings, _ = explain(s, past(usual)[:2]); len(findings) != 0 {
		t.Fatalf("two sessions are too few to know what is usual: %+v", findings)
	}
}

func TestCaloriesAloneExplainNothing(t *testing.T) {
	usual := model.HeartSummary{SleepMin: 420, Kcal: 300, Minutes: 50}
	today := model.HeartSummary{SleepMin: 430, Kcal: 900, Minutes: 90}
	if _, findings, _ := explain(model.Session{ID: "today", DayID: "monday", Date: "2026-12-21", Heart: &today}, past(usual)); len(findings) != 0 {
		t.Fatalf("findings %+v", findings)
	}
}

func TestGoodSignsAreNotReasonsForAHardSession(t *testing.T) {
	usual := model.HeartSummary{SleepMin: 420, RestingBPM: 61}
	s := model.Session{ID: "today", DayID: "monday", Date: "2026-12-21", Heart: &model.HeartSummary{SleepMin: 540, RestingBPM: 61},
		Queue: []model.SessionExercise{{Name: "Leg press", Status: "done", Effort: progress.EffortHard}}}
	if _, findings, explains := explain(s, past(usual)); explains || len(findings) != 1 {
		t.Fatalf("a long sleep was a reason: %v %+v", explains, findings)
	}
	s.Heart.RestingBPM = 69
	if _, findings, explains := explain(s, past(usual)); !explains || len(findings) != 1 || !strings.Contains(findings[0].Text, "resting") {
		t.Fatalf("%v %+v", explains, findings)
	}
}

func TestRecoveryIsComparedWithTheSameGymDay(t *testing.T) {
	s := model.Session{ID: "today", DayID: "wednesday", Date: "2026-12-21", Heart: &model.HeartSummary{Recovery: 40}}
	if _, findings, _ := explain(s, past(model.HeartSummary{Recovery: 22})); len(findings) != 0 {
		t.Fatalf("findings %+v", findings)
	}
}
