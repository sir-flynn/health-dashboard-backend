package model

// Debrief reads one finished workout: how it felt, what may explain that, and where it is heading.
type Debrief struct {
	Headline string `json:"headline"`
	Text     string `json:"text"`
	// Explains means the findings are reasons the session was hard, not just differences.
	Explains bool      `json:"explains"`
	Findings []Finding `json:"findings"`
	Progress []string  `json:"progress"`
	// Waiting means the watch readings have not arrived yet.
	Waiting bool `json:"waiting"`
}

// Finding is one thing that was different from usual, and how much it is likely to matter.
type Finding struct {
	Text    string `json:"text"`
	Meaning string `json:"meaning"`
	Weight  string `json:"weight"`
}
