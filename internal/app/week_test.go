package app

import (
	"strings"
	"testing"
	"time"

	"health-dashboard/internal/model"
	"health-dashboard/internal/seeddata"
)

// muscles is what each workout of the starter plan trains.
var muscles = map[string][]string{
	"monday":      {"Quads", "Hamstrings", "Calves", "Back", "Chest", "Triceps", "Core"},
	"wednesday":   {"Chest", "Back", "Shoulders", "Triceps", "Biceps", "Core"},
	"friday-full": {"Quads", "Hamstrings", "Calves", "Back", "Chest", "Triceps", "Core"},
}

func did(day, date string) model.Session {
	s := model.Session{DayID: day, Date: date, Kind: "workout", Status: "complete"}
	for _, muscle := range muscles[day] {
		s.Queue = append(s.Queue, model.SessionExercise{Muscle: muscle, Status: "done"})
	}
	return s
}

func TestTheWeekFollowsWhatWasDone(t *testing.T) {
	plan, err := seeddata.Starter()
	if err != nil {
		t.Fatal(err)
	}
	monday, lastWeek := did("monday", "2026-12-21"), did("wednesday", "2026-12-16")
	for _, c := range []struct {
		name, date, focus, text, best string
		sessions                      []model.Session
	}{
		{"Wednesday early, on Tuesday", "2026-12-22", "wednesday", "want it early", "friday-upper", []model.Session{monday, lastWeek}},
		{"Wednesday missed, on Thursday", "2026-12-24", "wednesday", "missed Wednesday's upper body", "friday-upper", []model.Session{monday, lastWeek}},
		{"done early, on Wednesday", "2026-12-23", "friday", "Rest day", "friday-full", []model.Session{monday, did("wednesday", "2026-12-22")}},
		{"straight after Monday", "2026-12-21", "wednesday", "Done for today", "friday-upper", []model.Session{monday}},
		{"on the day", "2026-12-23", "wednesday", "Gym day. Upper body.", "friday-upper", []model.Session{monday}},
		{"Monday missed, on Tuesday", "2026-12-22", "monday", "missed Monday", "", nil},
		{"Monday missed, on Wednesday", "2026-12-23", "wednesday", "also missed Monday", "", nil},
		{"Monday's done on Wednesday", "2026-12-23", "wednesday", "Done for today. Wednesday's upper body is still to do", "friday-upper", []model.Session{did("monday", "2026-12-23")}},
		{"finished with nothing logged", "2026-12-25", "friday", "You also missed Wednesday", "", []model.Session{{DayID: "monday", Date: "2026-12-21", Kind: "workout", Status: "complete"}}},
		{"both done in good time", "2026-12-25", "friday", "Pick from how the week feels", "", []model.Session{monday, did("wednesday", "2026-12-23")}},
		{"upper body the day before Friday", "2026-12-25", "friday", "yesterday", "friday-full", []model.Session{monday, did("wednesday", "2026-12-24")}},
		{"no legs yet by Friday", "2026-12-25", "friday", "not trained this week", "friday-full", []model.Session{did("wednesday", "2026-12-23")}},
		{"Friday missed, on Saturday", "2026-12-26", "friday", "missed Friday", "", []model.Session{monday, did("wednesday", "2026-12-23")}},
		{"all done", "2026-12-26", "monday", "Every gym day", "friday-upper", []model.Session{monday, did("wednesday", "2026-12-23"), did("friday-full", "2026-12-25")}},
		{"a new week on Sunday", "2026-12-27", "monday", "Easy run or walk. No gym", "", []model.Session{monday}},
	} {
		now, _ := time.Parse(time.DateOnly, c.date)
		text, focus, days := planWeek(plan, c.sessions, now)
		if focus != c.focus || !strings.Contains(text, c.text) || len(days) != 3 || days[2].Best != c.best {
			t.Errorf("%s: %s, %q, %+v", c.name, focus, text, days)
		}
	}
}

func TestAnyWeekWorks(t *testing.T) {
	plan := model.Programme{
		Week: []model.WeekSlot{
			{Weekday: "saturday", Title: "Full body", DayIDs: []string{"full"}},
			{Weekday: "tuesday", Title: "Full body", DayIDs: []string{"full"}},
		},
		Days: []model.Day{{ID: "full", Title: "Full body"}},
	}
	thursday := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	text, focus, days := planWeek(plan, []model.Session{did("full", "2026-12-22")}, thursday)
	if focus != "saturday" || days[0].DoneOn != "2026-12-22" || days[1].DoneOn != "" || !strings.Contains(text, "Saturday's full body") {
		t.Errorf("the same workout twice a week: %s, %q, %+v", focus, text, days)
	}
	if _, _, days = planWeek(plan, []model.Session{did("full", "2026-12-26")}, thursday.AddDate(0, 0, 2)); days[1].DoneOn == "" || days[0].DoneOn != "" {
		t.Errorf("it counted for the wrong day: %+v", days)
	}
	if text, focus, days = planWeek(model.Programme{}, nil, thursday); text == "" || focus != "" || len(days) != 0 {
		t.Errorf("an empty plan: %q %q %v", text, focus, days)
	}
}

func TestAHardSaturdayCountsOnSunday(t *testing.T) {
	plan, err := seeddata.Starter()
	if err != nil {
		t.Fatal(err)
	}
	for i := range plan.Week {
		if plan.Week[i].Weekday == "sunday" {
			plan.Week[i] = model.WeekSlot{Weekday: "sunday", Title: "Your pick", DayIDs: []string{"friday-upper", "friday-full"}}
		}
	}
	sunday := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	text, _, _ := planWeek(plan, []model.Session{did("wednesday", "2026-12-26")}, sunday)
	if !strings.Contains(text, "Lighter full body suits you best, because it repeats less") {
		t.Error(text)
	}
}
