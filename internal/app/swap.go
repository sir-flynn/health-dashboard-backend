package app

import (
	"context"

	"health-dashboard/internal/model"
	"health-dashboard/internal/repo"
)

// swapsFor lists every version of a lift, including the one given.
func swapsFor(prog model.Programme, ex model.Exercise) []model.SwapOption {
	if ex.SwapGroup == "" {
		return nil
	}
	var out []model.SwapOption
	for _, other := range prog.Exercises {
		if other.SwapGroup == ex.SwapGroup {
			out = append(out, model.SwapOption{ID: other.ID, Label: other.SwapLabel})
		}
	}
	return out
}

// SwapExercise puts another version of the same lift in this one's place for today.
// Each version keeps its own weight, because the numbers do not carry over between machines.
func (a *App) SwapExercise(ctx context.Context, sessionID, exerciseID, toID string) (model.Session, error) {
	return a.retry(func() (model.Session, error) {
		sess, ex, err := a.openExercise(ctx, sessionID, exerciseID)
		if err != nil {
			return model.Session{}, err
		}
		if ex.Status == "done" {
			return model.Session{}, &InputError{Msg: "That exercise is already logged."}
		}
		if indexOf(sess.Queue, toID) >= 0 {
			return model.Session{}, &InputError{Msg: "That one is already in this session."}
		}
		prog, err := a.repo.LoadProgramme(ctx)
		if err != nil {
			return model.Session{}, err
		}
		from, to := prog.Exercise(exerciseID), prog.Exercise(toID)
		if from == nil || to == nil {
			return model.Session{}, repo.ErrNotFound
		}
		if from.SwapGroup == "" || from.SwapGroup != to.SwapGroup {
			return model.Session{}, &InputError{Msg: "Those two lifts do not swap."}
		}
		sessions, err := a.repo.ListSessions(ctx)
		if err != nil {
			return model.Session{}, err
		}
		slot := model.Slot{ExerciseID: toID, Sets: ex.Sets}
		if len(ex.Warmups) > 0 {
			slot.Warmups = warmupsFor(*to)
		}
		status, sets := ex.Status, ex.Sets
		*ex = newSessionExercise(prog, *to, slot, lastDone(sessions))
		ex.Status = status
		if to.Raised {
			ex.Sets = sets // What a rough day took off is already gone from it.
		}
		if err := a.repo.SaveSession(ctx, sess); err != nil {
			return model.Session{}, err
		}
		return sess, nil
	})
}
