package model

// Beat is one heart rate reading: Unix seconds, then beats a minute.
type Beat [2]int64

// HeartLog is what Apple Health recorded around one session. It is stored apart from the session because it is large.
type HeartLog struct {
	SessionID  string        `json:"sessionId"`
	Workout    *WatchWorkout `json:"workout,omitempty"`
	Beats      []Beat        `json:"beats"`
	Generation int           `json:"generation,omitempty"`
}

// WatchWorkout is a workout recorded on the watch, in Unix seconds.
type WatchWorkout struct {
	Start int64   `json:"start"`
	End   int64   `json:"end"`
	Type  string  `json:"type"`
	Kcal  float64 `json:"kcal,omitempty"`
}

// HeartSummary is the short version kept on the session.
type HeartSummary struct {
	Readings   int     `json:"readings"`
	Average    int     `json:"average,omitempty"`
	Peak       int     `json:"peak,omitempty"`
	Minutes    int     `json:"minutes,omitempty"`
	Kcal       int     `json:"kcal,omitempty"`
	RestingBPM int     `json:"restingBpm,omitempty"`
	SleepMin   int     `json:"sleepMin,omitempty"`
	BodyKg     float64 `json:"bodyKg,omitempty"`
	// Recovery is the usual drop from a set's peak during the rest after it.
	Recovery int    `json:"recovery,omitempty"`
	SyncedAt string `json:"syncedAt"`
}

// HeartDetail lines the readings up with what was logged.
type HeartDetail struct {
	Start     int64           `json:"start"`
	Beats     []Beat          `json:"beats"`
	Exercises []ExerciseHeart `json:"exercises"`
}

type ExerciseHeart struct {
	ExerciseID string     `json:"exerciseId"`
	From       int64      `json:"from"`
	To         int64      `json:"to"`
	Average    int        `json:"average"`
	Peak       int        `json:"peak"`
	Sets       []SetHeart `json:"sets,omitempty"`
}

// Why a set is missing a figure.
const (
	// DoubtTimes means the set was timed by hand, or changed so much that its times no longer fit.
	DoubtTimes = "times"
	// DoubtReadings means the watch lost the pulse for too long.
	DoubtReadings = "readings"
	// DoubtRest means the next set came too soon, or may have.
	DoubtRest = "rest"
)

// SetHeart is what the heart rate did around one set. A zero or missing figure is not known.
type SetHeart struct {
	// Start and End are Unix seconds.
	Start int64 `json:"start,omitempty"`
	End   int64 `json:"end,omitempty"`
	// Peak is the highest reading from halfway through the set until shortly after it.
	Peak int `json:"peak"`
	// Low is the lowest reading in the rest after it, up to three minutes.
	Low int `json:"low"`
	// Drop is how far below the peak it was 60 seconds after the set. It can be negative.
	Drop  *int   `json:"drop,omitempty"`
	Doubt string `json:"doubt,omitempty"`
}

// HeartStatus is what the Apple Health page needs.
type HeartStatus struct {
	Key      string         `json:"key"`
	Sessions []HeartSession `json:"sessions"`
}

// HeartSession is when a session took place. From and To are zero when only the date is known.
type HeartSession struct {
	ID    string        `json:"id"`
	Title string        `json:"title"`
	Date  string        `json:"date"`
	From  int64         `json:"from,omitempty"`
	To    int64         `json:"to,omitempty"`
	Heart *HeartSummary `json:"heart,omitempty"`
}

// HeartSync is sent by the phone. Readings are two lists of lines, because that is what a Shortcut can make.
type HeartSync struct {
	// SessionID limits the data to one session. Without it, every session is tried.
	SessionID string `json:"sessionId"`
	// Report is everything from the Shortcut as one block of text under headings.
	Report   string          `json:"report"`
	Energy   Readings        `json:"energy"`
	Heart    Readings        `json:"heart"`
	Resting  Readings        `json:"resting"`
	Weight   Readings        `json:"weight"`
	Sleep    []Span          `json:"sleep"`
	Workouts []SyncedWorkout `json:"workouts"`
	// Distance only comes in a report.
	Distance Distance `json:"-"`
}

type Readings struct {
	Times  string `json:"times"`
	Values string `json:"values"`
	// Units is optional, because some values carry their own.
	Units string `json:"units"`
}

type Span struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type SyncedWorkout struct {
	Span
	Type string  `json:"type"`
	Kcal float64 `json:"kcal"`
}

type HeartSynced struct {
	Message string `json:"message"`
	Matched int    `json:"matched"`
}
