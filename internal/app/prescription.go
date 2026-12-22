package app

import (
	"health-dashboard/internal/heart"
	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
)

type doneExercise struct {
	session  model.Session
	exercise model.SessionExercise
}

// lastDone expects sessions newest first and returns the latest finished log of each exercise.
func lastDone(sessions []model.Session) map[string]doneExercise {
	last := map[string]doneExercise{}
	for _, s := range sessions {
		if s.Status == "in_progress" {
			continue
		}
		for _, ex := range s.Queue {
			if ex.Status != "done" {
				continue
			}
			if _, ok := last[ex.ExerciseID]; !ok {
				last[ex.ExerciseID] = doneExercise{session: s, exercise: ex}
			}
		}
	}
	return last
}

func newSessionExercise(prog model.Programme, ex model.Exercise, slot model.Slot, last map[string]doneExercise) model.SessionExercise {
	out := model.SessionExercise{
		ExerciseID:       ex.ID,
		Name:             ex.Name,
		Muscle:           ex.Muscle,
		LoadMode:         ex.LoadMode,
		ProgressMode:     ex.ProgressMode,
		Cue:              ex.Cue,
		Note:             ex.Note,
		Increment:        ex.Increment,
		RestSec:          ex.RestSec,
		RestMin:          ex.RestMin,
		RestMax:          ex.RestMax,
		Sets:             setsNow(ex, slot),
		PlanSets:         ex.PlanSets,
		MinSets:          ex.MinSets,
		RepMin:           ex.RepMin,
		RepMax:           ex.RepMax,
		RepCap:           ex.RepCap,
		DurationSec:      ex.DurationSec,
		DurationCap:      ex.DurationCap,
		BaselineWeight:   fitted(ex),
		BaselineSets:     ex.Sets,
		BaselineRepMin:   ex.RepMin,
		BaselineRepMax:   ex.RepMax,
		BaselineDuration: ex.DurationSec,
		BaselineRest:     ex.RestSec,
		BaselineStage:    ex.Stage,
		Warmups:          slot.Warmups,
		Finding:          ex.Finding,
		Raised:           ex.Raised,
		Own:              ex.Own,
		Swaps:            swapsFor(prog, ex),
		TargetReps:       ex.RepMin,
		Status:           "pending",
		Equipment:        ex.Equipment,
	}
	if prev, ok := last[ex.ID]; ok {
		out.LastSummary = lastSummary(ex, prev.exercise)
		out.TargetReps = targetReps(ex, prev.exercise)
	}
	return out
}

// lastSummary says so when the old log counted the plates on both sides together.
func lastSummary(ex model.Exercise, prev model.SessionExercise) string {
	out := summarise(prev)
	if prev.LoadMode == progress.LoadKG && ex.LoadMode == progress.LoadPerSide {
		out += " (both sides together)"
	}
	return out
}

// targetReps is one more than the weakest set last time, when the load is no heavier now.
func targetReps(ex model.Exercise, prev model.SessionExercise) int {
	if prev.LoadMode != ex.LoadMode || len(prev.ActualSets) == 0 {
		return ex.RepMin
	}
	heaviest, reps := 0.0, 0
	for _, s := range prev.ActualSets {
		if s.WeightKg > heaviest+0.05 {
			heaviest, reps = s.WeightKg, s.Reps
		} else if s.WeightKg > heaviest-0.05 && (reps == 0 || s.Reps < reps) {
			reps = s.Reps
		}
	}
	if heaviest+0.05 < ex.WeightKg {
		return ex.RepMin
	}
	return max(ex.RepMin, min(reps+1, ex.RepMax))
}

func decide(ex model.SessionExercise, body model.SaveBody, rough bool) progress.Result {
	stages := make([]int, len(ex.Stages))
	for i, stage := range ex.Stages {
		stages[i] = stage.StartSec
	}
	fewer := 0
	if ex.Raised {
		fewer = ex.BaselineSets - ex.Sets
	}
	return progress.Decide(progress.Input{
		Fewer:            fewer,
		LoadMode:         ex.LoadMode,
		ProgressMode:     ex.ProgressMode,
		PrescribedWeight: ex.BaselineWeight,
		Increment:        ex.Increment,
		Sets:             ex.BaselineSets,
		PlanSets:         ex.PlanSets,
		MinSets:          ex.MinSets,
		RepMin:           ex.BaselineRepMin,
		RepMax:           ex.BaselineRepMax,
		RepCap:           ex.RepCap,
		DurationSec:      ex.BaselineDuration,
		DurationCap:      ex.DurationCap,
		Effort:           body.Effort,
		RoughDay:         rough,
		Performed:        timed(ex, body.Sets),
		Finding:          ex.Finding,
		Unit:             ex.Unit,
		Weights:          ex.Weights,
		BarKg:            ex.BarKg,
		RestSec:          ex.BaselineRest,
		RestMin:          ex.RestMin,
		RestMax:          ex.RestMax,
		Stage:            ex.BaselineStage,
		StageSecs:        stages,
	})
}

func performed(sets []model.Set) []progress.Set {
	out := make([]progress.Set, len(sets))
	for i, s := range sets {
		out[i] = progress.Set{WeightKg: s.WeightKg, Reps: s.Reps, Seconds: s.Seconds, RIR: s.RIR}
	}
	return out
}

// timed adds the rest taken before each set, where the pacer makes it exact.
func timed(ex model.SessionExercise, sets []model.Set) []progress.Set {
	out := performed(sets)
	for i := 1; i < len(sets); i++ {
		if sets[i-1].StartedAt != "" && sets[i].StartedAt != "" {
			out[i].Rested = heart.Rested(ex, sets[i-1], sets[i])
		}
	}
	return out
}

// apply moves the programme. A session opened under an older plan leaves it
// alone, because that plan may have counted the weight or the sets differently.
// It reports whether the programme took the change.
func apply(prog *model.Programme, sess model.Session, ex model.SessionExercise, d progress.Result) bool {
	pe := prog.Exercise(ex.ExerciseID)
	if pe == nil || sess.PlanVersion != prog.Version {
		return false
	}
	pe.WeightKg = loadable(*pe, d.WeightKg) // The plates may have changed since the session began.
	pe.Finding = false
	pe.Sets = d.Sets + raisedSince(*pe, ex)
	pe.RepMin = d.RepMin
	pe.RepMax = d.RepMax
	if d.RestSec > 0 {
		pe.RestSec = d.RestSec
	}
	if pe.ProgressMode == progress.ModeSeconds {
		setStage(pe, d.Stage)
		pe.DurationSec = d.DurationSec
	}
	return true
}

// raisedSince is how many sets the lift gained in the app while the session was open.
func raisedSince(pe model.Exercise, ex model.SessionExercise) int {
	before := ex.PlanSets
	if before == 0 {
		before = ex.BaselineSets
	}
	return max(0, pe.PlanSets-before)
}

// restore puts back what the session started with.
func restore(prog *model.Programme, sess model.Session, ex model.SessionExercise) {
	took := apply(prog, sess, ex, progress.Result{
		WeightKg:    ex.BaselineWeight,
		Sets:        ex.BaselineSets,
		RepMin:      ex.BaselineRepMin,
		RepMax:      ex.BaselineRepMax,
		DurationSec: ex.BaselineDuration,
		RestSec:     ex.BaselineRest,
		Stage:       ex.BaselineStage,
	})
	if took {
		prog.Exercise(ex.ExerciseID).Finding = ex.Finding
	}
}

// setStage moves a timed hold to one of its versions, which has its own name and cue.
func setStage(ex *model.Exercise, stage int) {
	if stage < 0 || stage >= len(ex.Stages) {
		return
	}
	ex.Stage = stage
	ex.Name = ex.Stages[stage].Name
	ex.Cue = ex.Stages[stage].Cue
}
