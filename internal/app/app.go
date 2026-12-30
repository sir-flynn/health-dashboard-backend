package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
	"health-dashboard/internal/repo"
)

// ActiveError means a different session is still open.
type ActiveError struct {
	ID string
}

func (e *ActiveError) Error() string { return "a session is already open" }

const oldPlanSummary = "Logged. The plan changed after this session started, so its weights stay as they are."

// InputError is a request the user can fix.
type InputError struct {
	Msg string
}

func (e *InputError) Error() string { return e.Msg }

type App struct {
	repo repo.Repo
	now  func() time.Time
	// zone decides which day it is.
	zone *time.Location
}

func New(r repo.Repo, zone *time.Location) *App {
	return &App{repo: r, now: time.Now, zone: zone}
}

// today is the date where the person is.
func (a *App) today() string {
	return a.Now().In(a.zone).Format(time.DateOnly)
}

func (a *App) Now() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

func (a *App) Overview(ctx context.Context) (model.Overview, error) {
	prog, err := a.repo.LoadProgramme(ctx)
	if err != nil {
		return model.Overview{}, err
	}
	sessions, err := a.repo.ListSessions(ctx)
	if err != nil {
		return model.Overview{}, err
	}
	local := a.Now().In(a.zone)
	weekday := strings.ToLower(local.Weekday().String())
	runs, err := a.runs(ctx)
	if err != nil {
		return model.Overview{}, err
	}
	lastRun := a.latestRun(runs, unitOf(prog))
	planned := prog
	if lastRun != nil && lastRun.Date == a.today() {
		planned.Week = markRun(prog.Week, weekday)
	}
	text, focus, gym := planWeek(planned, sessions, local)

	var active *model.Session
	if id, err := a.repo.ActiveID(ctx); err != nil {
		return model.Overview{}, err
	} else if id != "" {
		s, err := a.repo.LoadSession(ctx, id)
		if err == nil && s.Status == "in_progress" {
			active = &s
		}
	}

	recent := sessions
	if len(recent) > 12 {
		recent = recent[:12]
	}
	last := map[string]model.LastLog{}
	for id, done := range lastDone(sessions) {
		summary := summarise(done.exercise)
		if ex := prog.Exercise(id); ex != nil {
			summary = lastSummary(*ex, done.exercise)
		}
		last[id] = model.LastLog{
			Date:      done.session.Date,
			DateLabel: done.session.DateLabel,
			Summary:   summary,
			Effort:    done.exercise.Effort,
		}
	}
	for i := range prog.Days {
		prog.Days[i].Slots = planWarmups(prog, prog.Days[i].Slots)
	}
	for i := range prog.Exercises {
		prog.Exercises[i].WeightKg = fitted(prog.Exercises[i])
	}
	return model.Overview{
		Today:         local.Format("2006-01-02"),
		Weekday:       weekday,
		Suggestion:    text,
		Focus:         focus,
		Gym:           gym,
		Programme:     prog,
		NeedsSetup:    prog.Setup == nil && len(sessions) == 0 && active == nil,
		ActiveSession: active,
		Recent:        recent,
		Last:          last,
		Run:           lastRun,
	}, nil
}

func (a *App) CreateSession(ctx context.Context, dayID string) (model.Session, error) {
	prog, err := a.repo.LoadProgramme(ctx)
	if err != nil {
		return model.Session{}, err
	}
	day := prog.Day(dayID)
	if day == nil {
		return model.Session{}, &InputError{Msg: "Unknown gym day."}
	}
	if id, err := a.repo.ActiveID(ctx); err != nil {
		return model.Session{}, err
	} else if id != "" {
		existing, err := a.repo.LoadSession(ctx, id)
		if err == nil && existing.Status == "in_progress" {
			if existing.DayID == dayID {
				return existing, nil
			}
			return model.Session{}, &ActiveError{ID: existing.ID}
		}
	}

	local := a.Now().In(a.zone)
	suffix, err := randHex(4)
	if err != nil {
		return model.Session{}, err
	}
	sess := model.Session{
		ID:          dayID + "-" + local.Format("20060102") + "-" + suffix,
		DayID:       day.ID,
		Title:       day.Title,
		Detail:      day.Detail,
		Date:        local.Format("2006-01-02"),
		Kind:        sessionKind(*day),
		Status:      "in_progress",
		StartedAt:   a.Now().UTC().Format(time.RFC3339),
		PlanVersion: prog.Version,
		Unit:        sessionUnit(prog),
	}
	sessions, err := a.repo.ListSessions(ctx)
	if err != nil {
		return model.Session{}, err
	}
	last := lastDone(sessions)
	for _, slot := range planWarmups(prog, day.Slots) {
		ex := prog.Exercise(slot.ExerciseID)
		if ex == nil {
			return model.Session{}, fmt.Errorf("programme is missing %s", slot.ExerciseID)
		}
		sess.Queue = append(sess.Queue, newSessionExercise(prog, *ex, slot, last))
	}
	if err := a.repo.SaveSession(ctx, sess); err != nil {
		return model.Session{}, err
	}
	if err := a.repo.SetActive(ctx, sess.ID); err != nil {
		return model.Session{}, err
	}
	return sess, nil
}

func (a *App) GetSession(ctx context.Context, id string) (model.Session, error) {
	return a.repo.LoadSession(ctx, id)
}

func (a *App) SaveExercise(ctx context.Context, sessionID, exerciseID string, body model.SaveBody) (model.Session, error) {
	return a.retry(func() (model.Session, error) {
		sess, ex, err := a.openExercise(ctx, sessionID, exerciseID)
		if err != nil {
			return model.Session{}, err
		}
		body, err := checkSave(body, ex.LoadMode, ex.Unit)
		if err != nil {
			return model.Session{}, err
		}
		if effort, ok := progress.EffortAtLast(performed(body.Sets), ex.LoadMode); ok && ex.Finding {
			body.Effort = effort
		}
		prog, err := a.repo.LoadProgramme(ctx)
		if err != nil {
			return model.Session{}, err
		}
		decision := decide(*ex, body, sess.RoughDay)
		ex.Status = "done"
		ex.Effort = body.Effort
		ex.ActualSets = body.Sets
		ex.ActualWarmups = body.Warmups
		ex.Adjustment = decision.Summary
		ex.Feedback = body.Feedback
		if ex.LoggedAt == "" {
			ex.LoggedAt = a.Now().UTC().Format(time.RFC3339)
		}
		if !apply(&prog, sess, *ex, decision) {
			ex.Adjustment = oldPlanSummary
		}
		prog.Updated = a.today()
		if err := a.repo.SaveSession(ctx, sess); err != nil {
			return model.Session{}, err
		}
		if err := a.repo.SaveProgramme(ctx, prog); err != nil {
			return model.Session{}, err
		}
		return sess, nil
	})
}

func (a *App) SkipExercise(ctx context.Context, sessionID, exerciseID string) (model.Session, error) {
	return a.retry(func() (model.Session, error) {
		sess, _, err := a.openExercise(ctx, sessionID, exerciseID)
		if err != nil {
			return model.Session{}, err
		}
		idx := indexOf(sess.Queue, exerciseID)
		if sess.Queue[idx].Status == "done" {
			return model.Session{}, &InputError{Msg: "That exercise is already logged."}
		}
		remaining := 0
		for _, e := range sess.Queue {
			if e.Status != "done" {
				remaining++
			}
		}
		if remaining <= 1 {
			return sess, nil
		}
		moved := sess.Queue[idx]
		moved.Status = "deferred"
		next := make([]model.SessionExercise, 0, len(sess.Queue))
		for i, e := range sess.Queue {
			if i == idx {
				continue
			}
			next = append(next, e)
		}
		sess.Queue = append(next, moved)
		if err := a.repo.SaveSession(ctx, sess); err != nil {
			return model.Session{}, err
		}
		return sess, nil
	})
}

func (a *App) SetRoughDay(ctx context.Context, sessionID string, rough bool) (model.Session, error) {
	return a.retry(func() (model.Session, error) {
		sess, err := a.repo.LoadSession(ctx, sessionID)
		if err != nil {
			return model.Session{}, err
		}
		if sess.Status != "in_progress" {
			return model.Session{}, &InputError{Msg: "This session is already finished."}
		}
		sess.RoughDay = rough
		prog, err := a.repo.LoadProgramme(ctx)
		if err != nil {
			return model.Session{}, err
		}
		for i := range sess.Queue {
			ex := &sess.Queue[i]
			if ex.Status != "done" {
				continue
			}
			body := model.SaveBody{Effort: ex.Effort, Sets: ex.ActualSets, Warmups: ex.ActualWarmups}
			decision := decide(*ex, body, rough)
			ex.Adjustment = decision.Summary
			if !apply(&prog, sess, *ex, decision) {
				ex.Adjustment = oldPlanSummary
			}
		}
		prog.Updated = a.today()
		if err := a.repo.SaveSession(ctx, sess); err != nil {
			return model.Session{}, err
		}
		if err := a.repo.SaveProgramme(ctx, prog); err != nil {
			return model.Session{}, err
		}
		return sess, nil
	})
}

func (a *App) Complete(ctx context.Context, sessionID string) (model.Session, error) {
	sess, err := a.retry(func() (model.Session, error) {
		sess, err := a.repo.LoadSession(ctx, sessionID)
		if err != nil {
			return model.Session{}, err
		}
		if sess.Status == "in_progress" {
			sess.Status = "complete"
			sess.CompletedAt = a.Now().UTC().Format(time.RFC3339)
			if err := a.repo.SaveSession(ctx, sess); err != nil {
				return model.Session{}, err
			}
		}
		return sess, nil
	})
	if err != nil {
		return model.Session{}, err
	}
	if id, _ := a.repo.ActiveID(ctx); id == sessionID {
		if err := a.repo.SetActive(ctx, ""); err != nil {
			return model.Session{}, err
		}
	}
	return sess, nil
}

func (a *App) Abandon(ctx context.Context, sessionID string) error {
	err := a.retryErr(func() error {
		sess, err := a.repo.LoadSession(ctx, sessionID)
		if err != nil {
			return err
		}
		if sess.Status != "in_progress" {
			return &InputError{Msg: "Only an open session can be discarded."}
		}
		prog, err := a.repo.LoadProgramme(ctx)
		if err != nil {
			return err
		}
		for _, ex := range sess.Queue {
			if ex.Status != "done" {
				continue
			}
			restore(&prog, sess, ex)
		}
		if err := a.repo.SaveProgramme(ctx, prog); err != nil {
			return err
		}
		return a.repo.DeleteSession(ctx, sessionID)
	})
	if err != nil {
		return err
	}
	if id, _ := a.repo.ActiveID(ctx); id == sessionID {
		return a.repo.SetActive(ctx, "")
	}
	return nil
}

func (a *App) retry(fn func() (model.Session, error)) (model.Session, error) {
	var err error
	var sess model.Session
	for range 3 {
		sess, err = fn()
		if !errors.Is(err, repo.ErrConflict) {
			return sess, err
		}
	}
	return model.Session{}, err
}

func (a *App) retryErr(fn func() error) error {
	var err error
	for range 3 {
		err = fn()
		if !errors.Is(err, repo.ErrConflict) {
			return err
		}
	}
	return err
}

func (a *App) openExercise(ctx context.Context, sessionID, exerciseID string) (model.Session, *model.SessionExercise, error) {
	sess, err := a.repo.LoadSession(ctx, sessionID)
	if err != nil {
		return model.Session{}, nil, err
	}
	if sess.Status != "in_progress" {
		return model.Session{}, nil, &InputError{Msg: "This session is already finished."}
	}
	idx := indexOf(sess.Queue, exerciseID)
	if idx < 0 {
		return model.Session{}, nil, repo.ErrNotFound
	}
	return sess, &sess.Queue[idx], nil
}

func indexOf(q []model.SessionExercise, id string) int {
	for i := range q {
		if q[i].ExerciseID == id {
			return i
		}
	}
	return -1
}

func randHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
