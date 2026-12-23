package app

import (
	"context"
	"strings"
	"unicode/utf8"

	"health-dashboard/internal/heart"
	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
)

const (
	maxNoteChars = 2000
	maxSets      = 12
)

// SetNotes saves the note for a whole workout. It works after the session is finished too.
func (a *App) SetNotes(ctx context.Context, sessionID, notes string) (model.Session, error) {
	notes, err := cleanNote(notes)
	if err != nil {
		return model.Session{}, err
	}
	return a.retry(func() (model.Session, error) {
		sess, err := a.repo.LoadSession(ctx, sessionID)
		if err != nil {
			return model.Session{}, err
		}
		sess.Notes = notes
		if err := a.repo.SaveSession(ctx, sess); err != nil {
			return model.Session{}, err
		}
		return sess, nil
	})
}

func cleanNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > maxNoteChars {
		return "", &InputError{Msg: "Keep the note under 2,000 characters."}
	}
	return note, nil
}

// cleanTimes drops a time that cannot be right, because the log matters more than when it happened.
func cleanTimes(startedAt, at string) (string, string) {
	end, err := heart.ParseTime(at)
	if err != nil {
		return "", ""
	}
	if start, err := heart.ParseTime(startedAt); err != nil || start >= end {
		return "", at
	}
	return startedAt, at
}

// checkSave validates a log and works out its effort from the reps in reserve.
func checkSave(body model.SaveBody, loadMode, unit string) (model.SaveBody, error) {
	most := gymUnits[model.UnitOr(unit)].most
	if len(body.Sets) == 0 {
		return body, &InputError{Msg: "Enter the working sets."}
	}
	if len(body.Sets) > maxSets || len(body.Warmups) > maxSets {
		return body, &InputError{Msg: "That is more sets than the log accepts."}
	}
	for i, s := range body.Sets {
		body.Sets[i].StartedAt, body.Sets[i].At = cleanTimes(s.StartedAt, s.At)
		if s.Reps < 0 || s.Reps > 50 || s.Seconds < 0 || s.Seconds > 600 || s.WeightKg < 0 || s.WeightKg > most ||
			s.BPM < 0 || s.BPM > 240 || (s.RIR != nil && (*s.RIR < 0 || *s.RIR > progress.MaxRIR)) {
			return body, &InputError{Msg: "A set is outside the range the log accepts."}
		}
	}
	for i, w := range body.Warmups {
		body.Warmups[i].StartedAt, body.Warmups[i].At = cleanTimes(w.StartedAt, w.At)
		if _, err := cleanNote(w.Note); err != nil {
			return body, err
		}
		if w.Reps < 0 || w.Reps > 50 || w.WeightKg < 0 || w.WeightKg > most {
			return body, &InputError{Msg: "A warm-up set is outside the range the log accepts."}
		}
	}
	if effort, ok := progress.EffortFrom(performed(body.Sets), loadMode); ok {
		body.Effort = effort
	}
	switch body.Effort {
	case progress.EffortEasy, progress.EffortSolid, progress.EffortHard:
	default:
		return body, &InputError{Msg: "Say how many reps were left on every set."}
	}
	note, err := cleanNote(body.Feedback)
	body.Feedback = note
	return body, err
}
