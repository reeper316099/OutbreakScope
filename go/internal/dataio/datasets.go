package dataio

import (
	"embed"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"

	"github.com/reeper316099/outbreakscope/internal/sim"
)

// Bundled sample datasets: manifest parsing and validation, and conversion of an entry plus its CSV text into a fit-ready series.
// The files are compiled into the program (no file reads or network access at runtime). bundled/ is a copy of the repository's
// datasets/ folder; a test checks the two stay identical.

//go:embed bundled/*
var bundledFS embed.FS

// PopulationHint is a sourced population figure shown only as a starting value.
type PopulationHint struct {
	Value       float64 `json:"value"`
	Description string  `json:"description"`
	URL         string  `json:"url"`
}

// DatasetSource says where real data came from.
type DatasetSource struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	Retrieved string `json:"retrieved"`
	Query     string `json:"query"`
}

// DatasetLicense records the terms of the data.
type DatasetLicense struct {
	Name     string `json:"name"`
	TermsURL string `json:"termsUrl"`
	Note     string `json:"note"`
}

// SyntheticSpec records exactly how synthetic data was generated.
type SyntheticSpec struct {
	Seed           int64   `json:"seed"`
	Model          string  `json:"model"`
	Population     float64 `json:"population"`
	R0             float64 `json:"r0"`
	I0             float64 `json:"i0"`
	Rho            float64 `json:"rho"`
	IncubationDays float64 `json:"incubationDays"`
	InfectiousDays float64 `json:"infectiousDays"`
	Observations   int     `json:"observations"`
	IntervalDays   int     `json:"intervalDays"`
}

// DatasetEntry is one dataset in the manifest.
type DatasetEntry struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	File        string `json:"file"`
	Kind        string `json:"kind"` // "real" or "synthetic"
	Resolution  string `json:"resolution"`
	DateColumn  string `json:"dateColumn"`
	CountColumn string `json:"countColumn"`
	// Measures says what the counts measure (never "infections").
	Measures       string          `json:"measures"`
	PopulationHint *PopulationHint `json:"populationHint"`
	Source         *DatasetSource  `json:"source"`
	License        *DatasetLicense `json:"license"`
	Citation       string          `json:"citation"`
	Transformation string          `json:"transformation"`
	Caveats        []string        `json:"caveats"`
	Synthetic      *SyntheticSpec  `json:"synthetic"`
}

type manifestFile struct {
	Version  int            `json:"version"`
	Datasets []DatasetEntry `json:"datasets"`
}

// ManifestResult is the entries or a friendly error.
type ManifestResult struct {
	OK       bool           `json:"ok"`
	Datasets []DatasetEntry `json:"datasets"`
	Message  string         `json:"message"`
}

var (
	idRe   = regexp.MustCompile(`^[a-z0-9-]+$`)
	fileRe = regexp.MustCompile(`^[A-Za-z0-9._-]+\.csv$`)
)

// validURL reports whether s is an absolute URL with a scheme and host.
func validURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme != "" && u.Host != ""
}

// validate checks one entry; it returns the first problem.
func (e DatasetEntry) validate() string {
	switch {
	case !idRe.MatchString(e.ID):
		return "id must be lower-case letters, digits and dashes"
	case !fileRe.MatchString(e.File):
		return "file must be a plain .csv file name"
	case e.Kind != "real" && e.Kind != "synthetic":
		return "kind must be real or synthetic"
	case e.Resolution != "daily" && e.Resolution != "weekly":
		return "resolution must be daily or weekly"
	case e.PopulationHint != nil && (!(e.PopulationHint.Value > 0) || !validURL(e.PopulationHint.URL)):
		return "populationHint needs a positive value and a valid URL"
	case e.Source != nil && !validURL(e.Source.URL):
		return "source.url must be a valid URL"
	case e.License != nil && !validURL(e.License.TermsURL):
		return "license.termsUrl must be a valid URL"
	case e.Synthetic != nil && e.Synthetic.Model != "SIR" && e.Synthetic.Model != "SEIR":
		return "synthetic.model must be SIR or SEIR"
	case e.Synthetic != nil && e.Synthetic.IntervalDays != 1 && e.Synthetic.IntervalDays != 7:
		return "synthetic.intervalDays must be 1 or 7"
	}
	return ""
}

// ParseManifest parses and validates the manifest text.
func ParseManifest(text string) ManifestResult {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return ManifestResult{Message: "The dataset manifest is not valid JSON."}
	}
	var m manifestFile
	if err := json.Unmarshal([]byte(text), &m); err != nil {
		return ManifestResult{Message: "The dataset manifest is invalid: " + err.Error()}
	}
	if m.Version != 1 {
		return ManifestResult{Message: "The dataset manifest is invalid: version must be 1"}
	}
	var probe struct {
		Datasets []map[string]json.RawMessage `json:"datasets"`
	}
	_ = json.Unmarshal([]byte(text), &probe)
	required := []string{"id", "title", "file", "kind", "resolution", "dateColumn", "countColumn", "measures", "populationHint", "source", "license", "citation", "transformation", "caveats", "synthetic"}
	for i, d := range probe.Datasets {
		for _, k := range required {
			if _, ok := d[k]; !ok {
				return ManifestResult{Message: fmt.Sprintf("The dataset manifest is invalid: datasets.%d.%s: required", i, k)}
			}
		}
	}
	for i, d := range m.Datasets {
		if msg := d.validate(); msg != "" {
			return ManifestResult{Message: fmt.Sprintf("The dataset manifest is invalid: datasets.%d: %s", i, msg)}
		}
	}
	if m.Datasets == nil {
		m.Datasets = []DatasetEntry{}
	}
	return ManifestResult{OK: true, Datasets: m.Datasets}
}

// Manifest returns the validated manifest of the bundled datasets.
func Manifest() ManifestResult {
	text, err := bundledFS.ReadFile("bundled/manifest.json")
	if err != nil {
		return ManifestResult{Message: "The dataset manifest is missing."}
	}
	return ParseManifest(string(text))
}

// BundledCsv returns the CSV text of a bundled file by file name.
func BundledCsv(file string) (string, bool) {
	if !fileRe.MatchString(file) {
		return "", false
	}
	b, err := bundledFS.ReadFile("bundled/" + file)
	return string(b), err == nil
}

// LoadDataset reads a bundled dataset's CSV using the columns named in its manifest entry.
func LoadDataset(e DatasetEntry, csvText string) BuildResult {
	table := ParseCsvText(csvText)
	dateColumn, countColumn := -1, -1
	for i, h := range table.Header {
		if h == e.DateColumn && dateColumn < 0 {
			dateColumn = i
		}
		if h == e.CountColumn && countColumn < 0 {
			countColumn = i
		}
	}
	if dateColumn < 0 || countColumn < 0 {
		return BuildResult{Problems: []ImportProblem{{Severity: SeverityError, Message: fmt.Sprintf("The bundled file %s does not have the columns named in the manifest.", e.File)}}}
	}
	interval := 7
	if e.Resolution == "daily" {
		interval = 1
	}
	return BuildSeries(table, ColumnMapping{DateColumn: &dateColumn, CountColumn: countColumn, Interval: interval}, e.Title)
}

// SyntheticFitConfig is the fit configuration that generates (and re-fits) a synthetic dataset.
func SyntheticFitConfig(s SyntheticSpec) (sim.FitConfig, sim.NaturalParams) {
	model := sim.SEIR
	if s.Model == "SIR" {
		model = sim.SIR
	}
	truth := sim.NaturalParams{R0: s.R0, I0: s.I0, Rho: s.Rho, Dispersion: 20, IncubationDays: s.IncubationDays, InfectiousDays: s.InfectiousDays}
	return sim.FitConfig{
		Model: model, Population: s.Population, Values: truth,
		Fitted: []sim.FitParamName{sim.ParamR0, sim.ParamI0, sim.ParamRho}, Likelihood: sim.Poisson, Priors: sim.DefaultPriors(),
	}, truth
}
