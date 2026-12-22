package heart

import (
	"testing"

	"health-dashboard/internal/model"
)

func TestReadReport(t *testing.T) {
	body := model.HeartSync{Report: `HEART DATES
2026-11-14T08:00:00Z
2026-11-14T08:00:05Z
HEART VALUES
92 count/min
95 count/min
RESTING DATES

RESTING VALUES

WEIGHT DATES
2026-11-14T06:00:00Z
WEIGHT VALUES
12.6
WEIGHT UNITS
st
SLEEP STARTS
2026-11-13T23:00:00Z
2026-11-14T01:00:00Z
2026-11-14T01:10:00Z
SLEEP ENDS
2026-11-14T01:00:00Z
2026-11-14T01:10:00Z
2026-11-14T06:00:00Z
SLEEP VALUES
Core
Awake
REM`}
	if err := ReadReport(&body); err != nil {
		t.Fatal(err)
	}
	beats, err := ParseReadings(body.Heart, 25, 240)
	if err != nil || len(beats) != 2 || beats[1].Value != 95 {
		t.Fatalf("beats %v %v", beats, err)
	}
	if weight, _ := ParseReadings(body.Weight, 30, 300); len(weight) != 1 || weight[0].Value < 80 || weight[0].Value > 80.1 {
		t.Fatalf("weight %v", weight)
	}
	if resting, err := ParseReadings(body.Resting, 25, 150); err != nil || len(resting) != 0 {
		t.Fatalf("resting %v %v", resting, err)
	}
	if len(body.Sleep) != 2 || body.Sleep[1].Start != "2026-11-14T01:10:00Z" {
		t.Fatalf("sleep %+v", body.Sleep)
	}
	if err := ReadReport(&model.HeartSync{Report: "SLEEP STARTS\n2026-11-13T23:00:00Z\nSLEEP VALUES\nCore"}); err != ErrCount {
		t.Fatalf("missing ends gave %v", err)
	}
	for stage, want := range map[string]bool{"Asleep": true, "Deep": true, "In Bed": false, "Awake": false, "0": false, "2": false, "5": true} {
		if isAsleep(stage) != want {
			t.Errorf("%s", stage)
		}
	}
}

func TestReadReportDoesNotMindWhereTheVariablesLand(t *testing.T) {
	body := model.HeartSync{Report: "HEART DATES 2026-11-14T08:00:00Z\n2026-11-14T08:00:05Z\nHEART VALUES 92 count/min\n95 count/minRESTING DATES 2026-11-14T09:00:00ZRESTING VALUES 61"}
	if err := ReadReport(&body); err != nil {
		t.Fatal(err)
	}
	beats, err := ParseReadings(body.Heart, 25, 240)
	if err != nil || len(beats) != 2 || beats[1].Value != 95 {
		t.Fatalf("beats %v %v", beats, err)
	}
	if resting, err := ParseReadings(body.Resting, 25, 150); err != nil || len(resting) != 1 || resting[0].Value != 61 {
		t.Fatalf("resting %v %v", resting, err)
	}
}
