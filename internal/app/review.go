package app

import (
	"fmt"
	"strings"
	"time"

	"health-dashboard/internal/debrief"
	"health-dashboard/internal/model"
)

// Review writes one session as plain text, with reps in reserve, pulse and notes.
func Review(s model.Session, sessions []model.Session, runs []model.Run) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  %s (%s)\n", s.Date, s.Title, s.Status)
	if s.RoughDay {
		b.WriteString("  Rough day\n")
	}
	if s.Notes != "" {
		fmt.Fprintf(&b, "  Note: %s\n", s.Notes)
	}
	if h := s.Heart; h != nil {
		fmt.Fprintf(&b, "  Heart rate: average %d, peak %d, %d readings; %d min, %d kcal; resting %d, slept %d min, weighed %s\n",
			h.Average, h.Peak, h.Readings, h.Minutes, h.Kcal, h.RestingBPM, h.SleepMin, debrief.BodyWeight(h.BodyKg, s.Unit))
	}
	d := debrief.Build(s, sessions, runs, time.Now())
	fmt.Fprintf(&b, "  Debrief: %s %s\n", d.Headline, d.Text)
	for _, f := range d.Findings {
		fmt.Fprintf(&b, "    %s: %s %s\n", f.Weight, f.Text, f.Meaning)
	}
	for _, line := range d.Progress {
		fmt.Fprintf(&b, "    %s\n", line)
	}
	for _, ex := range s.Queue {
		if ex.Status != "done" {
			fmt.Fprintf(&b, "  %s: not logged\n", ex.Name)
			continue
		}
		fmt.Fprintf(&b, "  %s: %s%s\n", ex.Name, summarise(ex), ratings(ex.ActualSets))
		if ex.Feedback != "" {
			fmt.Fprintf(&b, "    Note: %s\n", ex.Feedback)
		}
	}
	return b.String()
}

func ratings(sets []model.Set) string {
	var left, pulse []string
	for _, s := range sets {
		if s.RIR != nil {
			left = append(left, fmt.Sprint(*s.RIR))
		}
		if s.BPM > 0 {
			pulse = append(pulse, fmt.Sprint(s.BPM))
		}
	}
	out := ""
	if len(left) > 0 {
		out += "; left in reserve " + strings.Join(left, ", ")
	}
	if len(pulse) > 0 {
		out += "; bpm " + strings.Join(pulse, ", ")
	}
	return out
}
