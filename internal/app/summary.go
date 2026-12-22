package app

import (
	"fmt"
	"strings"

	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
)

func summarise(ex model.SessionExercise) string {
	if len(ex.ActualSets) == 0 {
		if ex.Note != "" {
			return ex.Note
		}
		return "Logged"
	}
	parts := make([]string, 0, len(ex.ActualSets))
	meaningful := false
	unit := model.UnitOr(ex.Unit)
	for _, s := range ex.ActualSets {
		switch ex.LoadMode {
		case progress.LoadSeconds:
			if s.Seconds > 0 {
				meaningful = true
			}
			parts = append(parts, fmt.Sprintf("%ds", s.Seconds))
		case progress.LoadBodyweight:
			if s.Reps > 0 {
				meaningful = true
			}
			parts = append(parts, fmt.Sprintf("%d", s.Reps))
		case progress.LoadPerSide:
			if s.Reps > 0 {
				meaningful = true
			}
			parts = append(parts, fmt.Sprintf("%s %s each side × %d", trim(s.WeightKg), unit, s.Reps))
		default:
			if s.Reps > 0 {
				meaningful = true
			}
			parts = append(parts, fmt.Sprintf("%s %s × %d", trim(s.WeightKg), unit, s.Reps))
		}
	}
	if !meaningful && ex.Note != "" {
		return ex.Note
	}
	return strings.Join(parts, ", ")
}

func trim(w float64) string {
	s := fmt.Sprintf("%.2f", w)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s
}
