package app

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"health-dashboard/internal/model"
	"health-dashboard/internal/progress"
	"health-dashboard/internal/repo"
)

const (
	demoWeeks  = 5
	demoHour   = 7
	readEvery  = 5 * time.Second
	demoRepSec = 5.0
)

// demo makes up workouts by going through them the way a person would, so the plan moves as it does in real use.
type demo struct {
	app    *App
	clock  time.Time
	random *rand.Rand
	pulse  float64
	times  []string
	beats  []string
}

// FillDemo gives an empty store some weeks of invented training, up to yesterday.
func FillDemo(ctx context.Context, r repo.Repo, zone *time.Location, now time.Time) error {
	d := &demo{app: New(r, zone), random: rand.New(rand.NewPCG(7, 7))}
	d.app.now = func() time.Time { return d.clock }
	plan, err := r.LoadProgramme(ctx)
	if err != nil {
		return err
	}
	today := now.In(zone)
	for back := demoWeeks * 7; back > 0; back-- {
		date := today.AddDate(0, 0, -back)
		at := slices.IndexFunc(plan.Week, func(slot model.WeekSlot) bool {
			return len(slot.DayIDs) > 0 && strings.EqualFold(slot.Weekday, date.Weekday().String())
		})
		if at < 0 {
			if date.Weekday() == time.Sunday {
				if err := d.run(ctx, date, back); err != nil {
					return err
				}
			}
			continue
		}
		options := plan.Week[at].DayIDs
		d.clock = time.Date(date.Year(), date.Month(), date.Day(), demoHour, d.random.IntN(30), 0, 0, zone)
		if err := d.workout(ctx, options[back/7%len(options)]); err != nil {
			return err
		}
	}
	return nil
}

// run adds a 5 km run that gets a little faster every week.
func (d *demo) run(ctx context.Context, date time.Time, back int) error {
	start := time.Date(date.Year(), date.Month(), date.Day(), demoHour+2, 0, 0, 0, date.Location())
	d.clock = start.Add(time.Duration(1700+back*4) * time.Second)
	_, err := d.app.SaveRuns(ctx, []model.ExportedRun{{
		Span:   model.Span{Start: start.UTC().Format(time.RFC3339), End: d.clock.UTC().Format(time.RFC3339)},
		Metres: 5000, Seconds: d.clock.Sub(start).Seconds(),
	}})
	return err
}

func (d *demo) workout(ctx context.Context, dayID string) error {
	started := d.clock
	d.pulse, d.times, d.beats = 88, nil, nil
	session, err := d.app.CreateSession(ctx, dayID)
	if err != nil {
		return err
	}
	for _, ex := range session.Queue {
		d.rest(2 * time.Minute) // Walking over, setting up and warming up.
		if _, err := d.app.SaveExercise(ctx, session.ID, ex.ExerciseID, model.SaveBody{Sets: d.sets(ex)}); err != nil {
			return err
		}
	}
	d.rest(3 * time.Minute)
	if _, err := d.app.Complete(ctx, session.ID); err != nil {
		return err
	}
	span := func(from, to time.Time) model.Span {
		return model.Span{Start: from.UTC().Format(time.RFC3339), End: to.UTC().Format(time.RFC3339)}
	}
	_, err = d.app.SyncHeart(ctx, model.HeartSync{
		SessionID: session.ID,
		Heart:     model.Readings{Times: strings.Join(d.times, "\n"), Values: strings.Join(d.beats, "\n")},
		Resting:   model.Readings{Times: started.UTC().Format(time.RFC3339), Values: fmt.Sprint(57 + d.random.IntN(5))},
		Sleep:     []model.Span{span(started.Add(-time.Duration(420+d.random.IntN(90))*time.Minute), started.Add(-45*time.Minute))},
		Workouts:  []model.SyncedWorkout{{Span: span(started, d.clock), Type: "TraditionalStrengthTraining", Kcal: float64(240 + d.random.IntN(80))}},
	})
	return err
}

// sets does every set of a lift, with a rep less in hand each time. Now and then the last one goes to the limit.
func (d *demo) sets(ex model.SessionExercise) []model.Set {
	out := make([]model.Set, ex.Sets)
	spare, hard := 2+d.random.IntN(2), d.random.IntN(8) == 0
	for i := range out {
		left := max(1, spare-i)
		if hard && i == len(out)-1 {
			left = 0
		}
		set := model.Set{RIR: &left, WeightKg: ex.BaselineWeight, Reps: ex.TargetReps}
		length := float64(ex.TargetReps) * demoRepSec
		if t := ex.Tempo; t != nil {
			length = float64(ex.TargetReps) * (t.Lift + t.Top + t.Lower + t.Rest)
		}
		if ex.ProgressMode == progress.ModeSeconds {
			set.Reps, set.Seconds, length = 0, ex.DurationSec, float64(ex.DurationSec)
		}
		set.StartedAt = d.clock.UTC().Format(time.RFC3339)
		d.pass(time.Duration(length*float64(time.Second)), 132)
		set.At = d.clock.UTC().Format(time.RFC3339)
		out[i] = set
		if i < len(out)-1 {
			d.rest(time.Duration(ex.RestSec+d.random.IntN(20)) * time.Second)
		}
	}
	return out
}

func (d *demo) rest(length time.Duration) { d.pass(length, 94) }

// pass moves the clock on while the heart rate drifts towards a target.
func (d *demo) pass(length time.Duration, target float64) {
	for end := d.clock.Add(length); d.clock.Before(end); {
		step := min(readEvery, end.Sub(d.clock))
		d.clock = d.clock.Add(step)
		d.pulse += (target-d.pulse)*0.09 + d.random.NormFloat64()
		d.times = append(d.times, d.clock.UTC().Format(time.RFC3339))
		d.beats = append(d.beats, fmt.Sprint(math.Round(d.pulse)))
	}
}
