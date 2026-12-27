package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"health-dashboard/internal/model"
	"health-dashboard/internal/repo"
	"health-dashboard/internal/run"
)

// maxRuns is about ten years of running twice a week.
const maxRuns = 1000

// A Shortcut sends the last 4 days. Its key must not be able to push out older runs, so it only reaches back
// a little further, and there is a limit to how many runs that time can hold.
const (
	syncReach = 7 * 24 * time.Hour
	maxSynced = 20
)

// Runs lists the runs, newest first.
func (a *App) Runs(ctx context.Context) ([]model.RunLine, error) {
	prog, err := a.repo.LoadProgramme(ctx)
	if err != nil {
		return nil, err
	}
	runs, err := a.runs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]model.RunLine, 0, len(runs))
	for _, r := range slices.Backward(runs) {
		out = append(out, a.runLine(r, run.Words(r, unitOf(prog))))
	}
	return out, nil
}

// SaveRuns adds runs from the Health export, and says how many are new.
func (a *App) SaveRuns(ctx context.Context, exported []model.ExportedRun) (int, error) {
	if len(exported) > maxRuns {
		exported = exported[len(exported)-maxRuns:]
	}
	var found []model.Run
	for _, e := range exported {
		span, err := parseSpan(e.Span)
		if err != nil {
			return 0, &InputError{Msg: "Runs not read: " + err.Error() + "."}
		}
		if r, ok := run.Exact(span.From, span.To, e.Metres, e.Seconds); ok {
			found = append(found, r)
		}
	}
	return a.storeRuns(ctx, found, noLimit)
}

// RemoveRun takes one run out for good.
func (a *App) RemoveRun(ctx context.Context, start int64) error {
	return a.retryErr(func() error {
		log, err := a.repo.LoadRuns(ctx)
		if err != nil {
			return err
		}
		at := slices.IndexFunc(log.Runs, func(r model.Run) bool { return r.Start == start && !r.Off })
		if at < 0 {
			return repo.ErrNotFound
		}
		log.Runs[at] = model.Run{Start: start, End: log.Runs[at].End, Off: true}
		return a.repo.SaveRuns(ctx, log)
	})
}

func (a *App) storeRuns(ctx context.Context, found []model.Run, allowed func([]model.Run) bool) (int, error) {
	tomorrow := a.Now().AddDate(0, 0, 1).Unix()
	found = slices.DeleteFunc(found, func(r model.Run) bool { return r.End > tomorrow })
	if len(found) == 0 {
		return 0, nil
	}
	saved := 0
	err := a.retryErr(func() error {
		log, err := a.repo.LoadRuns(ctx)
		if err != nil && !errors.Is(err, repo.ErrNotFound) {
			return err
		}
		if log.Runs, saved = run.Merge(log.Runs, found); saved == 0 || !allowed(log.Runs) {
			saved = 0
			return nil
		}
		log.Runs = log.Runs[max(0, len(log.Runs)-maxRuns):]
		return a.repo.SaveRuns(ctx, log)
	})
	return saved, err
}

// runs gives every run that was not removed, oldest first.
func (a *App) runs(ctx context.Context) ([]model.Run, error) {
	log, err := a.repo.LoadRuns(ctx)
	if err != nil && !errors.Is(err, repo.ErrNotFound) {
		return nil, err
	}
	return run.Kept(log.Runs), nil
}

func (a *App) runLine(r model.Run, text string) model.RunLine {
	return model.RunLine{Start: r.Start, Date: time.Unix(r.Start, 0).In(a.zone).Format(time.DateOnly), Text: text}
}

// latestRun is the line on the home page. It is nil until there is a run.
func (a *App) latestRun(runs []model.Run, unit string) *model.RunLine {
	if len(runs) == 0 {
		return nil
	}
	line := a.runLine(runs[len(runs)-1], run.Latest(runs, unit))
	return &line
}

// markRun changes the name of today's run once it is done, so the home page does not ask for it again.
func markRun(week []model.WeekSlot, weekday string) []model.WeekSlot {
	week = slices.Clone(week)
	for i, slot := range week {
		if slot.Kind == kindRun && strings.EqualFold(slot.Weekday, weekday) {
			week[i].Title = "Run done"
		}
	}
	return week
}

// syncRuns finds the runs in what the Shortcut sent.
func (a *App) syncRuns(ctx context.Context, steps []run.Step) (int, error) {
	since := a.Now().Add(-syncReach).Unix()
	old := func(r model.Run) bool { return r.Start < since }
	found := slices.DeleteFunc(run.Find(steps), old)
	if len(found) > maxSynced {
		return 0, nil
	}
	return a.storeRuns(ctx, found, func(all []model.Run) bool {
		return len(slices.DeleteFunc(slices.Clone(all), old)) <= maxSynced
	})
}

func noLimit([]model.Run) bool { return true }
