package seeddata

import (
	"encoding/json"
	"strings"
	"testing"

	"health-dashboard/internal/model"
)

func TestParseChecksTheWeek(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*model.Programme)
		ok     bool
	}{
		"as it is":           {func(*model.Programme) {}, true},
		"capital letters":    {func(p *model.Programme) { p.Week[1].Weekday = "Monday" }, true},
		"only the gym days":  {func(p *model.Programme) { p.Week = []model.WeekSlot{p.Week[1], p.Week[3], p.Week[5]} }, false},
		"two for one day":    {func(p *model.Programme) { p.Week = append(p.Week, model.WeekSlot{Weekday: "saturday"}) }, false},
		"not a day":          {func(p *model.Programme) { p.Week[0].Weekday = "someday" }, false},
		"a setup of its own": {func(p *model.Programme) { p.Setup = &model.Setup{} }, true},
	} {
		plan, err := Starter()
		if err != nil {
			t.Fatal(err)
		}
		c.change(&plan)
		file, _ := json.Marshal(plan)
		got, err := Parse(file)
		if (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
		if c.ok && (got.Week[1].Weekday != "monday" || got.Setup != nil) {
			t.Errorf("%s: %+v", name, got.Week[1])
		}
	}
}

func TestParseCatchesMisspeltIDs(t *testing.T) {
	for _, change := range [][2]string{{`"exerciseId": "plank"`, `"exerciseId": "plnk"`}, {`"friday-full"]`, `"friday-ful"]`}} {
		file := strings.Replace(string(starter), change[0], change[1], 1)
		if file == string(starter) {
			t.Fatalf("%q is not in the starter plan", change[0])
		}
		if _, err := Parse([]byte(file)); err == nil {
			t.Errorf("%q was accepted", change[1])
		}
	}
}

func TestParseCatchesRepeats(t *testing.T) {
	for name, repeat := range map[string]func(*model.Programme){
		"lift":            func(p *model.Programme) { p.Exercises = append(p.Exercises, p.Exercises[0]) },
		"workout":         func(p *model.Programme) { p.Days = append(p.Days, p.Days[0]) },
		"lift in workout": func(p *model.Programme) { p.Days[0].Slots = append(p.Days[0].Slots, p.Days[0].Slots[0]) },
	} {
		plan, err := Starter()
		if err != nil {
			t.Fatal(err)
		}
		repeat(&plan)
		file, _ := json.Marshal(plan)
		if _, err := Parse(file); err == nil {
			t.Errorf("a repeated %s was accepted", name)
		}
	}
}
