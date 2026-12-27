package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"health-dashboard/internal/model"
	"health-dashboard/internal/repo"
	"health-dashboard/internal/run"
)

// runReport is a run as the Shortcut sends it, beside the heart rate that always comes with it.
func runReport(from time.Time, seconds int) string {
	var starts, ends, values, units strings.Builder
	for at := 0; at < seconds; at += 10 {
		fmt.Fprintln(&starts, from.Add(time.Duration(at)*time.Second).Format(time.RFC3339))
		fmt.Fprintln(&ends, from.Add(time.Duration(at+10)*time.Second).Format(time.RFC3339))
		fmt.Fprintln(&values, "0.03")
		fmt.Fprintln(&units, "km")
	}
	return "HEART DATES " + from.Format(time.RFC3339) + "\nHEART VALUES 150\nDISTANCE STARTS " + starts.String() +
		"DISTANCE ENDS " + ends.String() + "DISTANCE VALUES " + values.String() + "DISTANCE UNITS " + units.String()
}

func TestRunsFromTheShortcut(t *testing.T) {
	ctx, mem := context.Background(), repo.NewMemory()
	if err := Seed(ctx, mem); err != nil {
		t.Fatal(err)
	}
	a := New(mem, time.UTC)
	sunday := time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC)
	a.now = func() time.Time { return sunday.Add(2 * time.Hour) }

	before, err := a.Overview(ctx)
	if err != nil || before.Run != nil || !strings.Contains(before.Suggestion, "Easy run") {
		t.Fatalf("before: %+v %q %v", before.Run, before.Suggestion, err)
	}
	report := runReport(sunday, 1700)
	if said, err := a.SyncReport(ctx, report); err != nil || !strings.Contains(said, "Runs saved: 1.") {
		t.Fatalf("first: %q %v", said, err)
	}
	if said, err := a.SyncReport(ctx, report); err != nil || strings.Contains(said, "Runs saved") {
		t.Fatalf("again: %q %v", said, err)
	}
	after, err := a.Overview(ctx)
	if err != nil || after.Run == nil || after.Run.Date != "2026-11-15" || after.Run.Text != "5.1 km in 28:20." {
		t.Fatalf("after: %+v %v", after.Run, err)
	}
	if after.Suggestion != "Run done. No gym today." || after.Programme.Week[0].Title != "Easy run or walk" {
		t.Fatalf("suggestion: %q, plan: %q", after.Suggestion, after.Programme.Week[0].Title)
	}

	runs, err := a.Runs(ctx)
	if err != nil || len(runs) != 1 {
		t.Fatalf("list: %+v %v", runs, err)
	}
	if err := a.RemoveRun(ctx, runs[0].Start); err != nil {
		t.Fatal(err)
	}
	if err := a.RemoveRun(ctx, runs[0].Start); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("removed twice: %v", err)
	}
	if _, err := a.SyncReport(ctx, report); err != nil {
		t.Fatal(err)
	}
	if runs, _ = a.Runs(ctx); len(runs) != 0 {
		t.Fatalf("a removed run came back: %+v", runs)
	}
}

func TestRunsFromTheExport(t *testing.T) {
	ctx, mem := context.Background(), repo.NewMemory()
	if err := Seed(ctx, mem); err != nil {
		t.Fatal(err)
	}
	a := New(mem, time.UTC)
	exported := []model.ExportedRun{
		{Span: model.Span{Start: "2026-11-15T09:00:00Z", End: "2026-11-15T09:30:00Z"}, Metres: 5000, Seconds: 1740},
		{Span: model.Span{Start: "2999-11-15T09:00:00Z", End: "2999-11-15T09:30:00Z"}, Metres: 5000, Seconds: 1740},
	}
	if n, err := a.SaveRuns(ctx, exported); err != nil || n != 1 {
		t.Fatalf("saved %d: %v", n, err)
	}
	if n, err := a.SaveRuns(ctx, exported); err != nil || n != 0 {
		t.Fatalf("saved again %d: %v", n, err)
	}
	var input *InputError
	if _, err := a.SaveRuns(ctx, []model.ExportedRun{{}}); !errors.As(err, &input) {
		t.Fatalf("no dates: %v", err)
	}
}

func TestTheShortcutCannotPushOutRuns(t *testing.T) {
	ctx, mem := context.Background(), repo.NewMemory()
	if err := Seed(ctx, mem); err != nil {
		t.Fatal(err)
	}
	a := New(mem, time.UTC)
	day := time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC)
	a.now = func() time.Time { return day }
	if n, err := a.SaveRuns(ctx, []model.ExportedRun{{Span: model.Span{Start: "2026-10-04T09:00:00Z", End: "2026-10-04T09:30:00Z"}, Metres: 5000, Seconds: 1740}}); n != 1 || err != nil {
		t.Fatalf("export: %d %v", n, err)
	}
	if n, err := a.syncRuns(ctx, manyRuns(day.AddDate(0, 0, -20), 1)); n != 0 || err != nil {
		t.Fatalf("an old run was taken: %d %v", n, err)
	}
	if n, err := a.syncRuns(ctx, manyRuns(day.AddDate(0, 0, -5), maxSynced+1)); n != 0 || err != nil {
		t.Fatalf("too many at once: %d %v", n, err)
	}
	if n, err := a.syncRuns(ctx, manyRuns(day.AddDate(0, 0, -5), maxSynced)); n != maxSynced || err != nil {
		t.Fatalf("as many as allowed: %d %v", n, err)
	}
	if n, err := a.syncRuns(ctx, manyRuns(day.AddDate(0, 0, -2), 1)); n != 0 || err != nil {
		t.Fatalf("one more in a second report: %d %v", n, err)
	}
	if runs, err := a.Runs(ctx); err != nil || len(runs) != maxSynced+1 || runs[maxSynced].Date != "2026-10-04" {
		t.Fatalf("runs left: %d %v", len(runs), err)
	}
}

// manyRuns makes runs of 1.8 km, one an hour.
func manyRuns(from time.Time, count int) []run.Step {
	var steps []run.Step
	for i := range count {
		at := from.Add(time.Duration(i) * time.Hour).Unix()
		steps = append(steps, run.Step{From: at, To: at + 600, Metres: 1800})
	}
	return steps
}
