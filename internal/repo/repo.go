package repo

import (
	"context"
	"errors"

	"health-dashboard/internal/model"
)

var ErrNotFound = errors.New("not found")

// ErrConflict means the programme or session changed since it was read.
var ErrConflict = errors.New("conflict")

// Repo stores the programme, sessions, and the id of the open session.
type Repo interface {
	LoadProgramme(ctx context.Context) (model.Programme, error)
	SaveProgramme(ctx context.Context, p model.Programme) error
	LoadSession(ctx context.Context, id string) (model.Session, error)
	SaveSession(ctx context.Context, s model.Session) error
	// DeleteSession also removes the heart rate stored for it.
	DeleteSession(ctx context.Context, id string) error
	ListSessions(ctx context.Context) ([]model.Session, error)
	LoadHeart(ctx context.Context, sessionID string) (model.HeartLog, error)
	SaveHeart(ctx context.Context, log model.HeartLog) error
	DeleteHeart(ctx context.Context, sessionID string) error
	LoadRuns(ctx context.Context) (model.RunLog, error)
	SaveRuns(ctx context.Context, log model.RunLog) error
	ActiveID(ctx context.Context) (string, error)
	SetActive(ctx context.Context, id string) error
}
