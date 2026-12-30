package model

// Programme is the current plan. Session history does not live here.
type Programme struct {
	// Version is the shape of the seeded plan. A higher seed version is merged in on deploy.
	Version   int        `json:"version,omitempty"`
	Goal      string     `json:"goal"`
	Updated   string     `json:"updated"`
	Week      []WeekSlot `json:"week"`
	Exercises []Exercise `json:"exercises"`
	Days      []Day      `json:"days"`
	// Setup is what someone chose for themselves. Without it, the plan is as it came.
	Setup *Setup `json:"setup,omitempty"`
	// OwnWeek means the workouts of the week were chosen in the app, so a new plan leaves them alone.
	OwnWeek bool `json:"ownWeek,omitempty"`
	// Removed lists workouts taken out in the app, so a new plan does not bring them back.
	Removed    []string `json:"removed,omitempty"`
	Generation int      `json:"generation,omitempty"`
}

const (
	UnitKG = "kg"
	UnitLB = "lb"
)

// UnitOr gives kg for a log from before there was a choice.
func UnitOr(unit string) string {
	if unit == "" {
		return UnitKG
	}
	return unit
}

// Setup is the unit, the gym days in lower case, and the plate sizes the gym has, heaviest first.
// The unit covers every weight in the log, including fields named after kg.
type Setup struct {
	Unit    string    `json:"unit,omitempty"`
	GymDays []string  `json:"gymDays"`
	Plates  []float64 `json:"plates"`
}

type WeekSlot struct {
	Weekday string `json:"weekday"`
	Title   string `json:"title"`
	Detail  string `json:"detail"`
	Kind    string `json:"kind"`
	// DayIDs are the workouts for a gym day. With more than one, there is a choice.
	DayIDs []string `json:"dayIds,omitempty"`
	// Off is what the day was before a workout was put on it in the app.
	Off *DayOff `json:"off,omitempty"`
	// Changed is the date the workouts of this weekday were last changed in the app.
	Changed string `json:"changed,omitempty"`
}

// DayOff is a day without a workout, such as rest or a run.
type DayOff struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Kind   string `json:"kind"`
}

// Workout is what someone can choose about a workout. Weekdays are in lower case.
type Workout struct {
	Title    string   `json:"title"`
	Weekdays []string `json:"weekdays"`
	Slots    []Slot   `json:"slots"`
}

type Exercise struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Muscle       string  `json:"muscle"`
	LoadMode     string  `json:"loadMode"`
	ProgressMode string  `json:"progressMode"`
	WeightKg     float64 `json:"weightKg"`
	Sets         int     `json:"sets"`
	MinSets      int     `json:"minSets"`
	RepMin       int     `json:"repMin"`
	RepMax       int     `json:"repMax"`
	RepCap       int     `json:"repCap,omitempty"`
	DurationSec  int     `json:"durationSec,omitempty"`
	DurationCap  int     `json:"durationCap,omitempty"`
	Increment    float64 `json:"increment"`
	// PlanIncrement is the step the plan asks for, kept when the plates need a bigger one.
	PlanIncrement float64 `json:"planIncrement,omitempty"`
	RestSec       int     `json:"restSec"`
	Cue           string  `json:"cue"`
	Note          string  `json:"note,omitempty"`

	// PlanSets is what Sets returns to after a rough day dropped one.
	PlanSets int `json:"planSets,omitempty"`
	// Raised means a workout edited in the app needed more sets than the plan had.
	// The workouts then have different counts, and a rough day takes one off each.
	Raised  bool `json:"raised,omitempty"`
	RestMin int  `json:"restMin,omitempty"`
	RestMax int  `json:"restMax,omitempty"`
	// WarmGroup is the muscle area. The first lift for each area in a session gets WarmSets lighter sets.
	WarmGroup string `json:"warmGroup,omitempty"`
	WarmSets  int    `json:"warmSets,omitempty"`
	// SwapGroup joins exercises that can stand in for each other.
	SwapGroup string `json:"swapGroup,omitempty"`
	SwapLabel string `json:"swapLabel,omitempty"`
	Stage     int    `json:"stage,omitempty"`
	// Own means someone added the lift in the app.
	Own bool `json:"own,omitempty"`
	// Finding means nobody has found the right weight yet, so the first workout looks for it.
	Finding bool `json:"finding,omitempty"`
	// OwnWeights means the pins came from someone's own machine, so a new plan leaves them alone.
	OwnWeights bool `json:"ownWeights,omitempty"`
	// Kilos is the load as the plan had it, when the log is in pounds.
	Kilos *Load `json:"kilos,omitempty"`
	Equipment
}

// Load is what changes when a plan moves to another unit.
type Load struct {
	WeightKg   float64   `json:"weightKg"`
	Increment  float64   `json:"increment"`
	BarKg      float64   `json:"barKg,omitempty"`
	Weights    []float64 `json:"weights,omitempty"`
	OwnWeights bool      `json:"ownWeights,omitempty"`
}

// Equipment is what the phone needs to show the lift. It is copied into each session.
type Equipment struct {
	// Unit is kg when empty.
	Unit string `json:"unit,omitempty"`
	// Weights are the pins on the stack. Empty means any multiple of the increment.
	Weights []float64 `json:"weights,omitempty"`
	BarKg   float64   `json:"barKg,omitempty"`
	// Plates are the sizes to load each side with. Empty means all the usual ones.
	Plates    []float64 `json:"plates,omitempty"`
	Tempo     *Tempo    `json:"tempo,omitempty"`
	Technique []string  `json:"technique,omitempty"`
	Why       string    `json:"why,omitempty"`
	Stages    []Stage   `json:"stages,omitempty"`
}

// Tempo is the pace of one rep in seconds. First is the half the rep starts with.
type Tempo struct {
	First string  `json:"first"`
	Lift  float64 `json:"lift"`
	Top   float64 `json:"top"`
	Lower float64 `json:"lower"`
	Rest  float64 `json:"rest"`
	// These are what the pacer says instead of its usual words. A TopWord means there is something to do at the top.
	LiftWord  string `json:"liftWord,omitempty"`
	TopWord   string `json:"topWord,omitempty"`
	LowerWord string `json:"lowerWord,omitempty"`
}

// Stage is one step on the way to a harder version of a timed hold.
type Stage struct {
	Name     string `json:"name"`
	Cue      string `json:"cue"`
	StartSec int    `json:"startSec"`
}

// SwapOption is an exercise that can take this one's place today.
type SwapOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type Warmup struct {
	WeightKg float64 `json:"weightKg"`
	Reps     int     `json:"reps"`
	Note     string  `json:"note,omitempty"`
	// At and StartedAt are kept the same way as for a working set.
	At        string `json:"at,omitempty"`
	StartedAt string `json:"startedAt,omitempty"`
}

type Slot struct {
	ExerciseID string   `json:"exerciseId"`
	Sets       int      `json:"sets,omitempty"`
	Warmups    []Warmup `json:"warmups,omitempty"`
}

type Day struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Detail  string `json:"detail"`
	Minutes string `json:"minutes"`
	Slots   []Slot `json:"slots"`
	// Home means it is done at home, on any day. It is not part of the gym week.
	Home bool `json:"home,omitempty"`
	// Own means it was made or changed in the app, so a new plan leaves them alone.
	Own bool `json:"own,omitempty"`
}

// NewLift is a lift someone adds themselves. Weight is per side for a bar or plates, and Seconds is for a hold.
type NewLift struct {
	Name    string  `json:"name"`
	Muscle  string  `json:"muscle"`
	Kind    string  `json:"kind"`
	Weight  float64 `json:"weight"`
	RepMin  int     `json:"repMin"`
	RepMax  int     `json:"repMax"`
	Seconds int     `json:"seconds"`
}

type Set struct {
	WeightKg float64 `json:"weightKg,omitempty"`
	Reps     int     `json:"reps,omitempty"`
	Seconds  int     `json:"seconds,omitempty"`
	// RIR is reps left in reserve, 0 to 4, where 4 means four or more.
	// On a timed hold each step is five seconds.
	RIR *int `json:"rir,omitempty"`
	BPM int  `json:"bpm,omitempty"`
	// At is when a paced set ended. By hand, it is when the set was rated,
	// up to a minute or so later.
	At string `json:"at,omitempty"`
	// StartedAt is when the pacer began the first rep. Only the pacer sets it, so it also shows that At is the true end.
	StartedAt string `json:"startedAt,omitempty"`
}

type SessionExercise struct {
	ExerciseID       string   `json:"exerciseId"`
	Name             string   `json:"name"`
	Muscle           string   `json:"muscle"`
	LoadMode         string   `json:"loadMode"`
	ProgressMode     string   `json:"progressMode"`
	Cue              string   `json:"cue,omitempty"`
	Note             string   `json:"note,omitempty"`
	Increment        float64  `json:"increment"`
	RestSec          int      `json:"restSec,omitempty"`
	Sets             int      `json:"sets"`
	MinSets          int      `json:"minSets"`
	RepMin           int      `json:"repMin"`
	RepMax           int      `json:"repMax"`
	RepCap           int      `json:"repCap,omitempty"`
	DurationSec      int      `json:"durationSec,omitempty"`
	DurationCap      int      `json:"durationCap,omitempty"`
	BaselineWeight   float64  `json:"baselineWeight"`
	BaselineSets     int      `json:"baselineSets"`
	BaselineRepMin   int      `json:"baselineRepMin"`
	BaselineRepMax   int      `json:"baselineRepMax"`
	BaselineDuration int      `json:"baselineDuration,omitempty"`
	Warmups          []Warmup `json:"warmups,omitempty"`
	Finding          bool     `json:"finding,omitempty"`
	Raised           bool     `json:"raised,omitempty"`
	// Own is a lift someone added, so its stack is not known.
	Own bool `json:"own,omitempty"`
	// Warm remembers that the lift has warm-ups, for a stack that leaves no room for them.
	Warm          bool     `json:"warm,omitempty"`
	Status        string   `json:"status"`
	Effort        string   `json:"effort,omitempty"`
	ActualWarmups []Warmup `json:"actualWarmups,omitempty"`
	ActualSets    []Set    `json:"actualSets,omitempty"`
	Adjustment    string   `json:"adjustment,omitempty"`

	PlanSets      int          `json:"planSets,omitempty"`
	RestMin       int          `json:"restMin,omitempty"`
	RestMax       int          `json:"restMax,omitempty"`
	BaselineRest  int          `json:"baselineRest,omitempty"`
	BaselineStage int          `json:"baselineStage,omitempty"`
	Swaps         []SwapOption `json:"swaps,omitempty"`
	LastSummary   string       `json:"lastSummary,omitempty"`
	TargetReps    int          `json:"targetReps,omitempty"`
	Feedback      string       `json:"feedback,omitempty"`
	// LoggedAt is when the exercise was first saved.
	LoggedAt string `json:"loggedAt,omitempty"`
	Equipment
}

type Session struct {
	ID          string            `json:"id"`
	DayID       string            `json:"dayId"`
	Title       string            `json:"title"`
	Detail      string            `json:"detail,omitempty"`
	Date        string            `json:"date"`
	DateLabel   string            `json:"dateLabel,omitempty"`
	Kind        string            `json:"kind"`
	Status      string            `json:"status"`
	RoughDay    bool              `json:"roughDay"`
	Notes       string            `json:"notes,omitempty"`
	Queue       []SessionExercise `json:"queue"`
	StartedAt   string            `json:"startedAt,omitempty"`
	CompletedAt string            `json:"completedAt,omitempty"`
	// Unit is kg when empty.
	Unit        string        `json:"unit,omitempty"`
	PlanVersion int           `json:"planVersion,omitempty"`
	Heart       *HeartSummary `json:"heart,omitempty"`
	// HeartOff means the health data was deleted on purpose, so the Shortcut must not bring it back.
	HeartOff   bool `json:"heartOff,omitempty"`
	Generation int  `json:"generation,omitempty"`
}

type LastLog struct {
	Date      string `json:"date"`
	DateLabel string `json:"dateLabel,omitempty"`
	Summary   string `json:"summary"`
	Effort    string `json:"effort,omitempty"`
}

// GymDay is one gym day of the week, and whether it is done, missed, today or next.
type GymDay struct {
	// ID is the weekday it is planned for.
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	DayIDs []string `json:"dayIds"`
	// Best is the workout that suits this week, when there is a choice and one is clearly better.
	Best   string `json:"best,omitempty"`
	State  string `json:"state"`
	DoneOn string `json:"doneOn,omitempty"`
}

type Overview struct {
	Today      string    `json:"today"`
	Weekday    string    `json:"weekday"`
	Suggestion string    `json:"suggestion"`
	Focus      string    `json:"focus"`
	Gym        []GymDay  `json:"gym"`
	Programme  Programme `json:"programme"`
	// NeedsSetup is true for a new log.
	NeedsSetup    bool               `json:"needsSetup,omitempty"`
	ActiveSession *Session           `json:"activeSession,omitempty"`
	Recent        []Session          `json:"recent"`
	Last          map[string]LastLog `json:"last"`
	// Run is the last run, if there is one.
	Run *RunLine `json:"run,omitempty"`
}

type SaveBody struct {
	// Effort is only read when the sets carry no reps in reserve.
	Effort   string   `json:"effort"`
	Warmups  []Warmup `json:"warmups"`
	Sets     []Set    `json:"sets"`
	Feedback string   `json:"feedback"`
}

func (p Programme) Exercise(id string) *Exercise {
	for i := range p.Exercises {
		if p.Exercises[i].ID == id {
			return &p.Exercises[i]
		}
	}
	return nil
}

func (p Programme) Day(id string) *Day {
	for i := range p.Days {
		if p.Days[i].ID == id {
			return &p.Days[i]
		}
	}
	return nil
}
