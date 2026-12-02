package sim

import (
	_ "embed"
	"encoding/json"
)

// Illustrative disease presets. Every number has a citation; derived numbers say how they were derived.
// These are illustrative values from the literature, NOT predictions about any current outbreak.
// Full provenance (links, licences, caveats) is in DATA-SOURCES.md. The data lives in presets.json, which was
// exported unchanged from the JavaScript version so both apps show the same sourced values.

//go:embed presets.json
var presetsJSON []byte

// PresetValue is one preset number with its range and provenance.
type PresetValue struct {
	Value float64 `json:"value"`
	Low   float64 `json:"low"`
	High  float64 `json:"high"`
	// Kind is "reported" (copied from the source), "derived" (computed from sourced numbers; see How) or "assumed" (hypothetical teaching value).
	Kind string `json:"kind"`
	How  string `json:"how"`
}

// PresetSource is a citation.
type PresetSource struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Preset is a named, sourced set of disease parameters.
type Preset struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Model          ModelKind      `json:"model"`
	R0             PresetValue    `json:"r0"`
	IncubationDays *PresetValue   `json:"incubationDays"`
	InfectiousDays PresetValue    `json:"infectiousDays"`
	RangeBasis     string         `json:"rangeBasis"`
	Sources        []PresetSource `json:"sources"`
	Caveat         string         `json:"caveat"`
}

// Presets returns the bundled presets.
func Presets() []Preset {
	var out []Preset
	if err := json.Unmarshal(presetsJSON, &out); err != nil {
		panic("sim: embedded presets.json is invalid: " + err.Error()) // a build-time bug, caught by the tests
	}
	return out
}
