package app

import (
	"context"

	"health-dashboard/internal/debrief"
	"health-dashboard/internal/model"
)

// Debrief reads one session against the ones before it.
func (a *App) Debrief(ctx context.Context, id string) (model.Debrief, error) {
	sess, err := a.repo.LoadSession(ctx, id)
	if err != nil {
		return model.Debrief{}, err
	}
	sessions, err := a.repo.ListSessions(ctx)
	if err != nil {
		return model.Debrief{}, err
	}
	runs, err := a.runs(ctx)
	if err != nil {
		return model.Debrief{}, err
	}
	return debrief.Build(sess, sessions, runs, a.Now()), nil
}
