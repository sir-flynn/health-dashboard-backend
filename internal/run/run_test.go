package run

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"health-dashboard/internal/model"
)

// move adds steps of five seconds at one speed.
func move(steps []Step, from int64, seconds int, speed float64) ([]Step, int64) {
	for range seconds / 5 {
		steps = append(steps, Step{From: from, To: from + 5, Metres: speed * 5})
		from += 5
	}
	return steps, from
}

func TestFindSeparatesARunFromWalking(t *testing.T) {
	steps, at := move(nil, 1000, 600, 1.4) // Walk there.
	started := at
	steps, at = move(steps, at, 900, 3)
	at += 60 // A road crossing.
	steps, at = move(steps, at, 800, 3)
	ended := at
	steps, at = move(steps, at, 600, 1.4)  // Walk home.
	steps, _ = move(steps, at+3600, 60, 4) // Run for the bus.
	runs := Find(steps)
	if len(runs) != 1 {
		t.Fatalf("runs: %+v", runs)
	}
	r := runs[0]
	if math.Abs(float64(r.Start-started)) > 30 || math.Abs(float64(r.End-ended)) > 30 || math.Abs(r.Metres-5100) > 100 {
		t.Fatalf("run: %+v, want %d to %d", r, started, ended)
	}
	if got := Find(nil); len(got) != 0 {
		t.Fatalf("nothing: %+v", got)
	}
}

func TestFindCountsTwoSourcesOnce(t *testing.T) {
	watch, _ := move(nil, 0, 1700, 3)
	var both []Step
	for _, s := range watch {
		both = append(both, s, Step{From: s.From + 2, To: s.To + 2, Metres: s.Metres})
	}
	if runs := Find(both); len(runs) != 1 || math.Abs(runs[0].Metres-5100) > 10 {
		t.Fatalf("runs: %+v", runs)
	}
}

func TestFindWithLongReadingsBesideShortOnes(t *testing.T) {
	for _, c := range []struct{ running, walking int64 }{{3, 180}, {3, 600}, {5, 300}, {600, 300}, {600, 600}, {60, 5}} {
		var steps []Step
		at := int64(0)
		add := func(seconds, step int64, speed float64) {
			for end := at + seconds; at < end; {
				next := min(at+step, end)
				steps = append(steps, Step{From: at, To: next, Metres: speed * float64(next-at)})
				at = next
			}
		}
		add(1200, c.walking, 1.3)
		add(1700, c.running, 2.94)
		add(1200, c.walking, 1.3)
		runs := Find(steps)
		if len(runs) != 1 || math.Abs(runs[0].Metres-4998) > 60 || math.Abs(float64(runs[0].Seconds)-1700) > 40 {
			t.Errorf("%+v: %+v", c, runs)
		}
	}
}

func TestFindLeavesOutStops(t *testing.T) {
	steps, at := move(nil, 0, 850, 3)
	steps, _ = move(steps, at+100, 850, 3)
	if runs := Find(steps); len(runs) != 1 || runs[0].Seconds != 1700 || runs[0].End != 1800 {
		t.Fatalf("runs: %+v", runs)
	}
}

func TestFindRefusesNonsense(t *testing.T) {
	if runs := Find([]Step{{From: 0, To: 40_000_000, Metres: 80_000_000}}); len(runs) != 0 {
		t.Fatalf("one endless reading: %+v", runs)
	}
	steps, _ := move(nil, 0, longest+3600, 2.5)
	if runs := Find(steps); len(runs) != 0 {
		t.Fatalf("a run longer than half a day: %+v", runs)
	}
}

func TestParse(t *testing.T) {
	d := model.Distance{Starts: "2026-11-15T09:00:00Z", Ends: "2026-11-15T09:00:10Z", Values: "0,02", Units: "mi"}
	steps, err := Parse(d)
	if err != nil || len(steps) != 1 || math.Abs(steps[0].Metres-32.19) > 0.01 {
		t.Fatalf("steps: %+v %v", steps, err)
	}
	d.Values, d.Units = "0.02 km", ""
	if steps, err = Parse(d); err != nil || steps[0].Metres != 20 {
		t.Fatalf("unit beside the value: %+v %v", steps, err)
	}
	d.Values = "0.02"
	if _, err = Parse(d); err == nil {
		t.Fatal("a value without a unit was taken")
	}
	d.Ends = ""
	if _, err = Parse(d); err == nil {
		t.Fatal("a missing end was taken")
	}
	if steps, err = Parse(model.Distance{}); err != nil || len(steps) != 0 {
		t.Fatalf("empty: %+v %v", steps, err)
	}
}

func TestMergeKeepsTheBestVersion(t *testing.T) {
	part := model.Run{Start: 0, End: 900, Metres: 2700, Seconds: 900}
	whole := model.Run{Start: 0, End: 1700, Metres: 5100, Seconds: 1700}
	exact := model.Run{Start: 0, End: 1710, Metres: 5000, Seconds: 1690, Exact: true}
	runs, n := Merge(nil, []model.Run{part})
	for _, step := range []struct {
		add  model.Run
		n    int
		want model.Run
	}{{whole, 1, whole}, {part, 0, whole}, {whole, 0, whole}, {exact, 1, exact}, {whole, 0, exact}, {exact, 0, exact}} {
		if runs, n = Merge(runs, []model.Run{step.add}); n != step.n || len(runs) != 1 || runs[0] != step.want {
			t.Fatalf("adding %+v: %d %+v", step.add, n, runs)
		}
	}
	runs[0] = model.Run{Start: 0, End: 1710, Off: true}
	if runs, n = Merge(runs, []model.Run{exact}); n != 0 || len(Kept(runs)) != 0 {
		t.Fatalf("a removed run came back: %+v", runs)
	}
}

func TestExactRefusesNonsense(t *testing.T) {
	for _, c := range []struct {
		metres, seconds float64
		ok              bool
	}{{5000, 1700, true}, {0, 1700, false}, {5000, 0, false}, {5000, 9000, false}, {50000, 1700, false}, {math.NaN(), 1700, false}} {
		if _, ok := Exact(1000, 2700, c.metres, c.seconds); ok != c.ok {
			t.Errorf("%+v: %v", c, ok)
		}
	}
}

func TestLatest(t *testing.T) {
	runs := func(seconds ...int64) []model.Run {
		var out []model.Run
		for i, s := range seconds {
			out = append(out, model.Run{Start: int64(i) * 604800, Metres: 5000, Seconds: s})
		}
		return out
	}
	for _, c := range []struct {
		name string
		runs []model.Run
		unit string
		want string
	}{
		{"first", runs(1711), "kg", "5.0 km in 28:31."},
		{"faster", runs(1800, 1700), "kg", "5.0 km in 28:20. Your best yet. 1:40 faster than the time before."},
		{"slower", runs(1700, 1800), "lb", "3.1 miles in 30:00. Best 28:20. 1:40 slower than the time before."},
		{"improving", runs(1800, 1790, 1810, 1750, 1700, 1720), "kg", "5.0 km in 28:40. Best 28:20. Getting faster."},
		{"steady", runs(1700, 1705, 1700, 1702, 1701, 1703), "kg", "5.0 km in 28:23. Best 28:20. Holding steady."},
		{"other distance", append([]model.Run{{Metres: 10000, Seconds: 3700}}, runs(1711)...), "kg", "5.0 km in 28:31."},
		{"shorter but slower", []model.Run{{Metres: 5000, Seconds: 1680}, {Metres: 4800, Seconds: 1640}}, "kg", "4.8 km in 27:20. Best 26:53. 0:27 slower than the time before."},
		{"same pace, longer", []model.Run{{Metres: 4900, Seconds: 1666}, {Metres: 5100, Seconds: 1734}}, "kg", "5.1 km in 28:54. Your best yet. About the same as the time before."},
		{"over an hour", []model.Run{{Metres: 12000, Seconds: 3905}}, "kg", "12.0 km in 1:05:05."},
	} {
		if got := Latest(c.runs, c.unit); got != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

func TestParseReadsWhatTheShortcutSends(t *testing.T) {
	steps, _ := move(nil, time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC).Unix(), 1700, 3)
	var starts, ends, values []string
	for _, s := range steps {
		starts = append(starts, time.Unix(s.From, 0).UTC().Format(time.RFC3339))
		ends = append(ends, time.Unix(s.To, 0).UTC().Format(time.RFC3339))
		values = append(values, fmt.Sprintf("%.4f", s.Metres/1000))
	}
	got, err := Parse(model.Distance{Starts: strings.Join(starts, "\n"), Ends: strings.Join(ends, "\n"), Values: strings.Join(values, "\n"),
		Units: strings.Repeat("km\n", len(steps))})
	if runs := Find(got); err != nil || len(runs) != 1 || Words(runs[0], "kg") != "5.1 km in 28:20" {
		t.Fatalf("%v %+v", err, runs)
	}
}
