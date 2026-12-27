// Package debrief says what a finished workout means, from how it felt and what was measured.
package debrief

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"health-dashboard/internal/heart"
	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
)

const (
	// arrives is how long to expect watch readings for after a session starts.
	arrives = 24 * time.Hour
	workout = "workout"
)

type mood int

const (
	solid mood = iota
	hard
	easy
)

// Build writes the debrief. It never changes a weight: that only comes from reps and effort.
func Build(s model.Session, sessions []model.Session, runs []model.Run, now time.Time) model.Debrief {
	out := model.Debrief{Findings: []model.Finding{}, Progress: []string{}}
	hardLifts, easyLifts := efforts(s)
	lifts := count(s)
	if lifts == 0 {
		return out
	}
	felt := feel(s, len(hardLifts), len(easyLifts), lifts)
	found := differences(s, sessions, runs)
	struggled := len(hardLifts) > 0 || s.RoughDay
	out.Explains = struggled && slices.ContainsFunc(found, isHarder)
	for _, d := range shown(found, out.Explains) {
		out.Findings = append(out.Findings, d.finding)
	}
	_, down := moves(s, sessions)
	out.Headline = headline(felt, s.RoughDay, out.Explains, slices.ContainsFunc(found, isHarder), len(hardLifts), len(down))
	out.Text = strings.Join(read(s, sessions, found, hardLifts, easyLifts, lifts), " ")
	out.Progress = append(changes(s, sessions), trend(s, sessions)...)
	started, err := heart.ParseTime(s.StartedAt)
	out.Waiting = s.Kind == workout && s.Heart == nil && !s.HeartOff && err == nil && now.Sub(time.Unix(started, 0)) < arrives
	return out
}

// isHarder leaves out minor signs, because one of those alone says little.
func isHarder(d difference) bool { return d.harder && d.score >= mayMatter }

// shown drops good signs from the reasons for a struggle, and drops minor measures with nothing to support.
func shown(found []difference, explains bool) []difference {
	if explains {
		found = slices.DeleteFunc(slices.Clone(found), func(d difference) bool { return !d.harder && !d.supporting })
	}
	if !slices.ContainsFunc(found, func(d difference) bool { return !d.supporting }) {
		return nil
	}
	return found
}

func count(s model.Session) int {
	n := 0
	for _, ex := range s.Queue {
		if ex.Status == done {
			n++
		}
	}
	return n
}

func efforts(s model.Session) (hardLifts, easyLifts []string) {
	for _, ex := range s.Queue {
		switch {
		case ex.Status != done:
		case ex.Effort == progress.EffortHard:
			hardLifts = append(hardLifts, ex.Name)
		case ex.Effort == progress.EffortEasy:
			easyLifts = append(easyLifts, ex.Name)
		}
	}
	return hardLifts, easyLifts
}

func feel(s model.Session, hardCount, easyCount, lifts int) mood {
	switch {
	case s.RoughDay || hardCount*3 >= lifts:
		return hard
	case hardCount == 0 && easyCount*2 >= lifts:
		return easy
	}
	return solid
}

func headline(felt mood, rough, explains, against bool, hardCount, downCount int) string {
	switch {
	case felt == hard && explains:
		return "A hard one, and there is a likely reason."
	case rough:
		return "A rough day, and you still got it done."
	case felt == hard:
		return "A hard one."
	case felt == easy && against:
		return "It felt easy, even with signs against you."
	case felt == easy:
		return "You had more in you."
	case hardCount == 1:
		return "A solid session, with one hard lift."
	case hardCount > 1:
		return fmt.Sprintf("A solid session, with %d hard lifts.", hardCount)
	case against && downCount == 0:
		return "You held steady with signs against you."
	}
	return "A solid session."
}

// read is the short paragraph: what was hard or easy, and how you probably felt going in.
func read(s model.Session, sessions []model.Session, found []difference, hardLifts, easyLifts []string, lifts int) []string {
	var out []string
	if len(hardLifts) > 0 {
		out = append(out, "Hard today: "+names(hardLifts)+".")
	}
	if len(easyLifts) > 0 {
		out = append(out, fmt.Sprintf("%d of %d lifts had reps to spare.", len(easyLifts), lifts))
	}
	has := func(name string, harder bool) bool {
		return slices.ContainsFunc(found, func(d difference) bool { return d.name == name && d.harder == harder && d.score >= mayMatter })
	}
	struggled := len(hardLifts) > 0 || s.RoughDay
	switch {
	case has(sleep, true) && has(resting, true):
		out = append(out, "Short sleep and a raised resting heart rate together suggest you were run down going in.")
	case has(sleep, true):
		out = append(out, "You were probably a little tired going in.")
	case has(resting, true):
		out = append(out, "You may have been a little run down going in.")
	case struggled && has(sleep, false):
		out = append(out, "You slept well, so tiredness is unlikely to be the reason.")
	case len(hardLifts) > 0 && len(found) == 0 && measured(s, sessions):
		out = append(out, "Nothing in your health data stands out, so the weights themselves are the likeliest reason.")
	}
	return out
}

// measured says whether there is enough health data for silence to mean something.
func measured(s model.Session, sessions []model.Session) bool {
	if s.Heart == nil || s.Heart.SleepMin == 0 {
		return false
	}
	n := 0
	for _, other := range sessions {
		if other.Date < s.Date && other.Heart != nil && other.Heart.SleepMin > 0 {
			n++
		}
	}
	return n >= enough
}

func names(list []string) string {
	if len(list) < 2 {
		return strings.Join(list, "")
	}
	return strings.Join(list[:len(list)-1], ", ") + " and " + list[len(list)-1]
}
