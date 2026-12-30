package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"health-dashboard/internal/heart"
	"health-dashboard/internal/model"
	"health-dashboard/internal/repo"
	"health-dashboard/internal/run"
)

const legacyKind = "legacy"

// hasHeart leaves out old logs, whose dates were made up, and short sessions at home, so they cannot take a gym workout's readings.
func hasHeart(s model.Session) bool { return s.Kind != legacyKind && s.Kind != kindHome }

type synced struct {
	beats, resting, weight, energy []heart.Point
	sleep                          []heart.Span
	workouts                       []model.WatchWorkout
	steps                          []run.Step
}

// HeartSessions lists when each session took place, so the phone only sends what can be matched.
func (a *App) HeartSessions(ctx context.Context) ([]model.HeartSession, error) {
	sessions, err := a.repo.ListSessions(ctx)
	if err != nil {
		return nil, err
	}
	out := []model.HeartSession{}
	for _, s := range sessions {
		if !hasHeart(s) {
			continue
		}
		window := heart.Range(heart.Window(s, a.Now()), nil)
		out = append(out, model.HeartSession{ID: s.ID, Title: s.Title, Date: s.Date, From: window.From, To: window.To, Heart: s.Heart})
	}
	return out, nil
}

// HeartDetail returns the readings for one session, lined up with its exercises.
func (a *App) HeartDetail(ctx context.Context, id string) (model.HeartDetail, error) {
	sess, err := a.repo.LoadSession(ctx, id)
	if err != nil {
		return model.HeartDetail{}, err
	}
	log, err := a.repo.LoadHeart(ctx, id)
	if err != nil {
		return model.HeartDetail{}, err
	}
	return heart.Detail(sess, log), nil
}

// SyncHeart pairs readings from Apple Health with sessions. Anything that matches no session is not stored.
func (a *App) SyncHeart(ctx context.Context, body model.HeartSync) (model.HeartSynced, error) {
	data, err := parseSync(body)
	if err != nil {
		return model.HeartSynced{}, err
	}
	return a.saveHealth(ctx, body.SessionID, data)
}

// SyncReport saves what the Shortcut sends, and says how much arrived, because an empty report looks like success.
func (a *App) SyncReport(ctx context.Context, report string) (string, error) {
	data, err := parseSync(model.HeartSync{Report: report})
	if err != nil {
		return "", err
	}
	if len(data.beats) == 0 {
		return "", &InputError{Msg: "No heart rate readings arrived. Check that both lines in your Text action have a bubble, and that the report field has the Text bubble in it."}
	}
	out, err := a.saveHealth(ctx, "", data)
	if err != nil {
		return "", err
	}
	message := fmt.Sprintf("%d heart rate readings arrived. %s", len(data.beats), out.Message)
	saved, err := a.syncRuns(ctx, data.steps)
	if saved > 0 {
		message += fmt.Sprintf(" Runs saved: %d.", saved)
	}
	return message, err
}

func (a *App) saveHealth(ctx context.Context, id string, data synced) (model.HeartSynced, error) {
	sessions, err := a.heartTargets(ctx, id)
	if err != nil {
		return model.HeartSynced{}, err
	}
	matched := 0
	for _, s := range sessions {
		if !hasHeart(s) || s.HeartOff && id == "" {
			continue
		}
		changed, err := a.pair(ctx, s, data)
		if err != nil {
			return model.HeartSynced{}, err
		}
		if changed {
			matched++
		}
	}
	message := "Nothing new for your gym sessions."
	if matched > 0 {
		message = fmt.Sprintf("Health data saved. Workouts updated: %d.", matched)
	}
	return model.HeartSynced{Message: message, Matched: matched}, nil
}

func (a *App) heartTargets(ctx context.Context, id string) ([]model.Session, error) {
	if id == "" {
		return a.repo.ListSessions(ctx)
	}
	s, err := a.repo.LoadSession(ctx, id)
	return []model.Session{s}, err
}

// ForgetHeart deletes what Apple Health added to a session. Only importing the export again brings it back.
func (a *App) ForgetHeart(ctx context.Context, id string) (model.Session, error) {
	if err := a.repo.DeleteHeart(ctx, id); err != nil {
		return model.Session{}, err
	}
	return a.retry(func() (model.Session, error) {
		sess, err := a.repo.LoadSession(ctx, id)
		if err != nil {
			return model.Session{}, err
		}
		sess.Heart, sess.HeartOff = nil, true
		return sess, a.repo.SaveSession(ctx, sess)
	})
}

// pair saves what belongs to one session, and says whether anything changed.
func (a *App) pair(ctx context.Context, s model.Session, data synced) (bool, error) {
	window, day := heart.Window(s, a.Now()), heart.Day(s.Date, a.zone)
	log, err := a.saveBeats(ctx, s.ID, data, window, day)
	if err != nil || len(log.Beats) == 0 && log.Workout == nil {
		return false, err
	}
	start := window.From
	if start == 0 && log.Workout != nil {
		start = log.Workout.Start
	}
	changed := false
	_, err = a.retry(func() (model.Session, error) {
		// Loaded again, because a set may have been saved since the list was read.
		sess, err := a.repo.LoadSession(ctx, s.ID)
		if err != nil {
			return model.Session{}, err
		}
		next := model.HeartSummary{}
		if sess.Heart != nil {
			next = *sess.Heart
		}
		heart.Summarise(&next, sess, log, window)
		// An open session has no real end yet, and a rough one may include the trip home.
		if sess.Status != "in_progress" && !(window.Rough && log.Workout == nil) && (log.Workout == nil || log.Workout.Kcal == 0) {
			next.Kcal = max(next.Kcal, int(heart.Total(data.energy, heart.Range(window, log.Workout))+0.5))
		}
		keep(&next.RestingBPM, int(heart.OnDay(data.resting, day)+0.5))
		keep(&next.BodyKg, heart.Latest(data.weight, start))
		// A later sync may only reach back to part of the night.
		next.SleepMin = max(next.SleepMin, heart.SleepBefore(data.sleep, day, start))
		changed = sess.Heart == nil || next != *sess.Heart
		if !changed {
			return sess, nil
		}
		next.SyncedAt = a.Now().UTC().Format(time.RFC3339)
		sess.Heart, sess.HeartOff = &next, false
		return sess, a.repo.SaveSession(ctx, sess)
	})
	if errors.Is(err, repo.ErrNotFound) {
		// The session was discarded in the meantime, so its readings go too.
		return false, a.repo.DeleteHeart(ctx, s.ID)
	}
	return changed, err
}

func (a *App) saveBeats(ctx context.Context, id string, data synced, window, day heart.Span) (model.HeartLog, error) {
	var log model.HeartLog
	err := a.retryErr(func() error {
		stored, err := a.repo.LoadHeart(ctx, id)
		if err != nil && !errors.Is(err, repo.ErrNotFound) {
			return err
		}
		log = stored
		log.SessionID = id
		found := heart.PickWorkout(data.workouts, window, day)
		if found != nil && (stored.Workout == nil || *found != *stored.Workout) {
			log.Workout = found
		}
		log.Beats = heart.Merge(stored.Beats, data.beats, heart.Range(window, log.Workout))
		if slices.Equal(log.Beats, stored.Beats) && log.Workout == stored.Workout {
			return nil
		}
		return a.repo.SaveHeart(ctx, log)
	})
	return log, err
}

// keep replaces a value only when there is a new one.
func keep[T int | float64](current *T, value T) {
	if value > 0 {
		*current = value
	}
}

func parseSync(body model.HeartSync) (synced, error) {
	out, err := readSync(body)
	if err != nil {
		return out, &InputError{Msg: "Apple Health data not read: " + err.Error() + "."}
	}
	return out, nil
}

func readSync(body model.HeartSync) (synced, error) {
	var out synced
	if body.Report != "" {
		if err := heart.ReadReport(&body); err != nil {
			return out, fmt.Errorf("sleep: %w", err)
		}
		steps, err := run.Parse(body.Distance)
		if err != nil {
			return out, fmt.Errorf("distance: %w", err)
		}
		out.steps = steps
	}
	for _, kind := range []struct {
		name      string
		from      model.Readings
		low, high float64
		to        *[]heart.Point
	}{
		{"heart rate", body.Heart, 25, 240, &out.beats},
		{"resting heart rate", body.Resting, 25, 150, &out.resting},
		{"weight", body.Weight, 30, 300, &out.weight},
		{"active energy", body.Energy, 0, 2000, &out.energy},
	} {
		points, err := heart.ParseReadings(kind.from, kind.low, kind.high)
		if err != nil {
			return out, fmt.Errorf("%s: %w", kind.name, err)
		}
		*kind.to = points
	}
	for _, s := range body.Sleep {
		span, err := parseSpan(s)
		if err != nil {
			return out, fmt.Errorf("sleep: %w", err)
		}
		out.sleep = append(out.sleep, span)
	}
	for _, w := range body.Workouts {
		span, err := parseSpan(w.Span)
		if err != nil {
			return out, err
		}
		if span.To <= span.From || len(w.Type) > 80 || w.Kcal < 0 || w.Kcal > 10000 {
			continue
		}
		out.workouts = append(out.workouts, model.WatchWorkout{Start: span.From, End: span.To, Type: w.Type, Kcal: w.Kcal})
	}
	return out, nil
}

func parseSpan(s model.Span) (heart.Span, error) {
	from, err := heart.ParseTime(s.Start)
	if err != nil {
		return heart.Span{}, err
	}
	to, err := heart.ParseTime(s.End)
	return heart.Span{From: from, To: to}, err
}
