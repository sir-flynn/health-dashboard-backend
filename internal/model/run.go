package model

// Run is one run that Apple Health recorded. Times are Unix seconds.
type Run struct {
	Start  int64   `json:"start"`
	End    int64   `json:"end"`
	Metres float64 `json:"metres,omitempty"`
	// Seconds is how long it took without any pauses or stops.
	Seconds int64 `json:"seconds,omitempty"`
	// Exact means it came from the workout itself, not worked out from the distance readings.
	Exact bool `json:"exact,omitempty"`
	// Off means it was removed, so sending the same readings does not bring it back.
	Off bool `json:"off,omitempty"`
}

// RunLog is every run, oldest first.
type RunLog struct {
	Runs       []Run `json:"runs"`
	Generation int   `json:"generation,omitempty"`
}

// RunLine is one run in words.
type RunLine struct {
	Start int64  `json:"start"`
	Date  string `json:"date"`
	Text  string `json:"text"`
}

// ExportedRun is a run from the Health export.
type ExportedRun struct {
	Span
	Metres  float64 `json:"metres"`
	Seconds float64 `json:"seconds"`
}

// Distance is the walking and running distance the Shortcut sends, as lists of lines.
type Distance struct {
	Starts, Ends, Values, Units string
}
