package dataio

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/reeper316099/outbreakscope/internal/sim"
)

// Save/load scenarios as JSON. Everything read from disk is checked structurally first, then with the usual scenario validation.

// ScenarioFormatVersion is the scenario file format this app reads and writes.
const ScenarioFormatVersion = 1

// scenarioFile is the on-disk layout.
type scenarioFile struct {
	App           string       `json:"app"`
	FormatVersion int          `json:"formatVersion"`
	AppVersion    string       `json:"appVersion"`
	SavedAt       string       `json:"savedAt"`
	Scenario      sim.Scenario `json:"scenario"`
}

// SerializeScenario writes a scenario (with app version and format version) as pretty JSON text.
func SerializeScenario(s sim.Scenario, appVersion string, now time.Time) string {
	if s.Interventions == nil {
		s.Interventions = []sim.Intervention{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(scenarioFile{
		App: "OutbreakScope", FormatVersion: ScenarioFormatVersion, AppVersion: appVersion,
		SavedAt: now.UTC().Format("2006-01-02T15:04:05.000Z"), Scenario: s,
	})
	return strings.TrimRight(buf.String(), "\n")
}

// LoadScenarioResult is a scenario or a friendly message about why the file cannot be used.
type LoadScenarioResult struct {
	OK         bool          `json:"ok"`
	Scenario   *sim.Scenario `json:"scenario"`
	AppVersion string        `json:"appVersion"`
	Message    string        `json:"message"`
}

// shapeError describes the first structural problem in a scenario file.
type shapeError struct{ path, message string }

func (e shapeError) String() string {
	if e.path == "" {
		return "file: " + e.message
	}
	return e.path + ": " + e.message
}

// object reads m[key] as an object.
func object(m map[string]any, key, path string) (map[string]any, *shapeError) {
	v, ok := m[key].(map[string]any)
	if !ok {
		return nil, &shapeError{path + key, "expected object"}
	}
	return v, nil
}

// number reads m[key] as a number; integer and range checks are applied when requested (hi < lo means no range).
func number(m map[string]any, key, path string, integer bool, lo, hi float64) *shapeError {
	v, ok := m[key].(float64)
	if !ok {
		return &shapeError{path + key, "expected number"}
	}
	if integer && v != math.Trunc(v) {
		return &shapeError{path + key, "expected int"}
	}
	if hi >= lo && (v < lo || v > hi) {
		return &shapeError{path + key, fmt.Sprintf("must be between %s and %s", jsString(lo), jsString(hi))}
	}
	return nil
}

// checkShape verifies the structure and types of a scenario file; it returns the first problem.
func checkShape(raw any) *shapeError {
	top, ok := raw.(map[string]any)
	if !ok {
		return &shapeError{"", "expected object"}
	}
	if top["app"] != "OutbreakScope" {
		return &shapeError{"app", `expected "OutbreakScope"`}
	}
	if e := number(top, "formatVersion", "", true, 1, 0); e != nil {
		return e
	}
	if _, ok := top["appVersion"].(string); !ok {
		return &shapeError{"appVersion", "expected string"}
	}
	if _, ok := top["savedAt"].(string); !ok {
		return &shapeError{"savedAt", "expected string"}
	}
	sc, e := object(top, "scenario", "")
	if e != nil {
		return e
	}
	params, e := object(sc, "params", "scenario.")
	if e != nil {
		return e
	}
	if m, _ := params["model"].(string); m != "SIR" && m != "SEIR" && m != "SEIRV" {
		return &shapeError{"scenario.params.model", "expected one of SIR|SEIR|SEIRV"}
	}
	for _, k := range []string{"r0", "incubationDays", "infectiousDays", "population", "initialInfected", "vaccineEfficacy", "horizonDays"} {
		if e := number(params, k, "scenario.params.", false, 1, 0); e != nil {
			return e
		}
	}
	list, ok := sc["interventions"].([]any)
	if !ok {
		return &shapeError{"scenario.interventions", "expected array"}
	}
	if len(list) > 50 {
		return &shapeError{"scenario.interventions", "too many items (at most 50)"}
	}
	for i, item := range list {
		path := fmt.Sprintf("scenario.interventions.%d.", i)
		iv, ok := item.(map[string]any)
		if !ok {
			return &shapeError{strings.TrimSuffix(path, "."), "expected object"}
		}
		if t, _ := iv["type"].(string); t != "contact_reduction" && t != "vaccination" {
			return &shapeError{path + "type", "expected one of contact_reduction|vaccination"}
		}
		for _, k := range []string{"startDay", "endDay", "strength"} {
			if e := number(iv, k, path, false, 1, 0); e != nil {
				return e
			}
		}
	}
	if e := number(sc, "seed", "scenario.", true, 0, 4294967295); e != nil {
		return e
	}
	return number(sc, "ensembleSize", "scenario.", true, 1, 1000)
}

// ParseScenarioFile parses scenario-file text; it returns a friendly message for corrupted, wrong-type, newer-version or invalid files.
func ParseScenarioFile(text string) LoadScenarioResult {
	fail := func(msg string) LoadScenarioResult { return LoadScenarioResult{Message: msg} }
	var raw any
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return fail("This file is not valid JSON, so it cannot be an OutbreakScope scenario (it may be corrupted).")
	}
	if top, ok := raw.(map[string]any); ok { // only read to give a better message
		if v, ok := top["formatVersion"].(float64); ok && v > ScenarioFormatVersion {
			return fail(fmt.Sprintf("This scenario was saved by a newer version of OutbreakScope (file format %s; this app reads format %d). Please update the app.", jsString(v), ScenarioFormatVersion))
		}
	}
	if e := checkShape(raw); e != nil {
		return fail(fmt.Sprintf("This does not look like an OutbreakScope scenario file (%s).", e))
	}
	var file scenarioFile
	if err := json.Unmarshal([]byte(text), &file); err != nil {
		return fail(fmt.Sprintf("This does not look like an OutbreakScope scenario file (%s).", err))
	}
	if file.FormatVersion != ScenarioFormatVersion {
		return fail(fmt.Sprintf("Unsupported scenario file format %d.", file.FormatVersion))
	}
	if file.Scenario.Interventions == nil {
		file.Scenario.Interventions = []sim.Intervention{}
	}
	if issues := sim.ValidateScenario(file.Scenario); len(issues) > 0 {
		msgs := make([]string, len(issues))
		for i, is := range issues {
			msgs[i] = is.Message
		}
		return fail("The scenario file has invalid values: " + strings.Join(msgs, " "))
	}
	return LoadScenarioResult{OK: true, Scenario: &file.Scenario, AppVersion: file.AppVersion}
}
