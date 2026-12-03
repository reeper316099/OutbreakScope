package dataio

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/reeper316099/outbreakscope/internal/sim"
)

// fixtures is the repository's shared test data (the same CSV files the JavaScript tests use).
var fixtures = filepath.Join("..", "..", "..", "tests", "fixtures", "csv")

func fx(t testing.TB, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixtures, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func messages(p []ImportProblem) string {
	parts := make([]string, len(p))
	for i, x := range p {
		parts[i] = x.Message
	}
	return strings.Join(parts, " | ")
}

func has(t testing.TB, haystack, needle string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Errorf("expected %q in %q", needle, haystack)
	}
}

func floats(xs ...float64) []float64 { return xs }

func mustSeries(t testing.TB, r BuildResult) sim.ObservedSeries {
	t.Helper()
	if !r.OK || r.Series == nil {
		t.Fatalf("import should succeed: %s", messages(r.Problems))
	}
	return *r.Series
}

func TestGoodFiles(t *testing.T) {
	r := ImportCsvText(fx(t, "good-weekly.csv"), "w")
	s := mustSeries(t, r.BuildResult)
	if s.IntervalDays != 7 || !reflect.DeepEqual(s.Counts, floats(3, 5, 9, 16, 30, 41, 38, 25, 15, 8)) || !reflect.DeepEqual(s.EndDays, floats(7, 14, 21, 28, 35, 42, 49, 56, 63, 70)) || s.Dates[0] != "2024-01-07" {
		t.Errorf("weekly file: %+v", s)
	}
	has(t, messages(r.Problems), "weekly")
	d := mustSeries(t, ImportCsvText(fx(t, "good-daily.csv"), "d").BuildResult)
	if d.IntervalDays != 1 || len(d.Counts) != 20 {
		t.Errorf("daily file: %+v", d)
	}
	b := ImportCsvText(fx(t, "bom-semicolon.csv"), "b")
	bs := mustSeries(t, b.BuildResult)
	has(t, messages(b.Problems), "byte-order mark")
	has(t, messages(b.Problems), `delimiter ";"`)
	if !reflect.DeepEqual(bs.Counts, floats(3, 5, 9, 16, 30, 41)) {
		t.Errorf("BOM + semicolon + CRLF: %v", bs.Counts)
	}
	q := ImportCsvText(fx(t, "quoted.csv"), "q")
	qs := mustSeries(t, q.BuildResult)
	if !reflect.DeepEqual(q.Table.Header, []string{"Week ending", "Cases, confirmed"}) || !reflect.DeepEqual(qs.Counts, floats(1234, 2000, 3100, 2500, 1900)) {
		t.Errorf("quoted file: %v %v", q.Table.Header, qs.Counts)
	}
	m := SuggestMapping(ParseCsvText(fx(t, "good-daily.csv")))
	if m.DateColumn == nil || *m.DateColumn != 0 || m.CountColumn != 1 || m.Interval != 0 {
		t.Errorf("suggested mapping: %+v", m)
	}
	idx := mustSeries(t, ImportCsvText(fx(t, "day-index.csv"), "i").BuildResult)
	if idx.IntervalDays != 1 || !reflect.DeepEqual(idx.EndDays, floats(1, 2, 3, 4, 5, 6)) {
		t.Errorf("day-index file: %+v", idx)
	}
	rowOrder := BuildSeries(ParseCsvText("cases\n1\n2\n4\n8\n16\n"), ColumnMapping{CountColumn: 0, Interval: 7}, "x")
	if !reflect.DeepEqual(mustSeries(t, rowOrder).EndDays, floats(7, 14, 21, 28, 35)) {
		t.Error("row order with weekly interval")
	}
}

func TestProblemsAreReportedNeverSilent(t *testing.T) {
	r := ImportCsvText(fx(t, "bad-negative.csv"), "x")
	if r.OK {
		t.Error("negative count must block the import")
	}
	found := false
	for _, p := range r.Problems {
		if p.Severity == SeverityError && p.Line != nil && *p.Line == 3 {
			found = true
		}
	}
	if !found {
		t.Error("the negative count must name line 3")
	}
	has(t, messages(r.Problems), "negative")
	r = ImportCsvText(fx(t, "bad-nonnumeric.csv"), "x")
	has(t, messages(r.Problems), `"many" is not a number`)
	r = ImportCsvText(fx(t, "bad-duplicate-dates.csv"), "x")
	if r.OK {
		t.Error("duplicates block")
	}
	has(t, messages(r.Problems), "Duplicate date: lines 3 and 4")
	r = ImportCsvText(fx(t, "bad-dates.csv"), "x")
	has(t, messages(r.Problems), "last tuesday")
	has(t, messages(r.Problems), "2024-02-30")
	r = ImportCsvText(fx(t, "missing-values.csv"), "x")
	s := mustSeries(t, r.BuildResult)
	has(t, messages(r.Problems), "missing; this row is skipped (it is NOT treated as zero)")
	if !reflect.DeepEqual(s.Counts, floats(3, 9, 16, 30, 41, 38)) || !reflect.DeepEqual(s.EndDays, floats(7, 21, 28, 35, 42, 49)) {
		t.Errorf("missing values keep the gap: %v %v", s.Counts, s.EndDays)
	}
	r = ImportCsvText(fx(t, "unsorted.csv"), "x")
	s = mustSeries(t, r.BuildResult)
	has(t, messages(r.Problems), "sorted by date")
	if !reflect.DeepEqual(s.Counts, floats(3, 5, 9, 16, 30, 41, 38, 25)) {
		t.Errorf("unsorted: %v", s.Counts)
	}
	r = ImportCsvText(fx(t, "ragged.csv"), "x")
	has(t, messages(r.Problems), "Row has 3 cells but the header has 2")
	line3 := false
	for _, p := range r.Problems {
		line3 = line3 || (p.Line != nil && *p.Line == 3)
	}
	if !line3 {
		t.Error("ragged rows are skipped with a line number")
	}
	r = ImportCsvText(fx(t, "gaps-weekly.csv"), "x")
	s = mustSeries(t, r.BuildResult)
	has(t, messages(r.Problems), "missing observations")
	if len(s.Counts) != 6 {
		t.Errorf("gaps: %d rows", len(s.Counts))
	}
	has(t, messages(ImportCsvText(fx(t, "empty.csv"), "x").Problems), "empty")
	short := ImportCsvText(fx(t, "too-short.csv"), "x")
	if short.OK {
		t.Error("too short must fail")
	}
	has(t, messages(short.Problems), "at least 5")
	has(t, messages(ImportCsvText(fx(t, "decimals-allzero.csv"), "x").Problems), "Every count is zero")
	has(t, messages(ImportCsvText(fx(t, "ambiguous-gap.csv"), "x").Problems), "cannot tell if the data is daily or weekly")
	zero := 0
	forced := BuildSeries(ParseCsvText("date,cases\n2024-01-07,1.4\n2024-01-14,2.6\n2024-01-21,5\n2024-01-28,9\n2024-02-04,12\n"), ColumnMapping{DateColumn: &zero, CountColumn: 1, Interval: 7}, "x")
	if !reflect.DeepEqual(mustSeries(t, forced).Counts, floats(1, 3, 5, 9, 12)) {
		t.Error("rounding")
	}
	has(t, messages(forced.Problems), "rounded to 1")
	overlap := BuildSeries(ParseCsvText(fx(t, "good-daily.csv")), ColumnMapping{DateColumn: &zero, CountColumn: 1, Interval: 7}, "x")
	if overlap.OK {
		t.Error("overlapping intervals must be rejected")
	}
	has(t, messages(overlap.Problems), "overlap")
}

func TestDatesAndTrimming(t *testing.T) {
	d, ok := ParseDateToDay("2024-03-01")
	if !ok || DayToIso(d) != "2024-03-01" {
		t.Error("ISO date")
	}
	for _, s := range []string{"2024/03/01", "3/1/2024", "2024-03-01T00:00:00.000"} {
		if got, ok := ParseDateToDay(s); !ok || got != d {
			t.Errorf("%s should parse to the same day", s)
		}
	}
	for _, s := range []string{"2023-02-29", "banana", "2024-13-01", ""} {
		if _, ok := ParseDateToDay(s); ok {
			t.Errorf("%q must be rejected", s)
		}
	}
	w := mustSeries(t, ImportCsvText(fx(t, "good-weekly.csv"), "w").BuildResult)
	tr := TrimSeries(w, 2, 5)
	if !reflect.DeepEqual(tr.Counts, floats(9, 16, 30, 41)) || !reflect.DeepEqual(tr.EndDays, floats(7, 14, 21, 28)) || tr.Dates[0] != "2024-01-21" {
		t.Errorf("trimSeries: %+v", tr)
	}
}

func TestNumberFormattingMatchesJavaScript(t *testing.T) {
	cases := map[float64]string{0: "0", 1: "1", 1.5: "1.5", 1e21: "1e+21", 1e-7: "1e-7", 0.000001: "0.000001", 123456789012: "123456789012", -2.5: "-2.5", 1e6: "1000000"}
	for x, want := range cases {
		if got := jsString(x); got != want {
			t.Errorf("jsString(%g) = %q, want %q", x, got, want)
		}
	}
	if num(1.0/3) != "0.333333333333" || num(math.NaN()) != "" || num(math.Inf(1)) != "" || num(131315.89907069944) != "131315.899071" {
		t.Errorf("num: %q %q", num(1.0/3), num(131315.89907069944))
	}
}

func testScenario() sim.Scenario {
	return sim.Scenario{
		Params:        sim.UserParams{Model: sim.SEIR, R0: 2.5, IncubationDays: 5, InfectiousDays: 7, Population: 1e6, InitialInfected: 10, HorizonDays: 30},
		Interventions: []sim.Intervention{{Type: sim.ContactReduction, StartDay: 10, EndDay: 20, Strength: 0.4}},
		Seed:          12345, EnsembleSize: 50,
	}
}

func TestScenarioFiles(t *testing.T) {
	sc := testScenario()
	text := SerializeScenario(sc, "0.1.0", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	back := ParseScenarioFile(text)
	if !back.OK || !reflect.DeepEqual(*back.Scenario, sc) || back.AppVersion != "0.1.0" {
		t.Fatalf("round trip: %+v", back)
	}
	has(t, text, `"savedAt": "2026-01-02T03:04:05.000Z"`)
	has(t, text, `"formatVersion": 1`)
	msg := func(s string) string {
		r := ParseScenarioFile(s)
		if r.OK {
			return "OK"
		}
		return r.Message
	}
	has(t, msg("{not json"), "not valid JSON")
	has(t, msg("[1,2,3]"), "does not look like")
	has(t, msg(`{"app":"Other"}`), "does not look like")
	withVersion := func(v string) string { return strings.Replace(text, `"formatVersion": 1`, `"formatVersion": `+v, 1) }
	has(t, msg(withVersion("2")), "newer version")
	has(t, msg(withVersion("0")), "Unsupported")
	has(t, msg(strings.Replace(text, `"r0": 2.5`, `"r0": -3`, 1)), "invalid values")
	has(t, msg(strings.Replace(text, `"seed": 12345`, `"seed": -1`, 1)), "does not look like")
	has(t, msg(strings.Replace(text, `"seed": 12345`, `"seed": "x"`, 1)), "scenario.seed: expected number")
	// An empty intervention list is written as [], not null.
	none := sc
	none.Interventions = nil
	has(t, SerializeScenario(none, "0.1.0", time.Now()), `"interventions": []`)
}

func TestExports(t *testing.T) {
	sc := testScenario()
	out, err := sim.RunScenario(sc)
	if err != nil || out.Result == nil {
		t.Fatal("valid scenario expected")
	}
	csv := DeterministicCsv(*out.Result, "0.1.0")
	lines := strings.Split(strings.TrimSpace(csv), "\n")
	has(t, lines[0], "OutbreakScope 0.1.0")
	has(t, strings.Join(CsvHeader(sc, "0.1.0"), "\n"), "seed=12345")
	var headerComments []string
	header := -1
	for i, l := range lines {
		if strings.HasPrefix(l, "#") {
			headerComments = append(headerComments, l)
		}
		if strings.HasPrefix(l, "day,") {
			header = i
		}
	}
	has(t, strings.Join(headerComments, "\n"), "model=SEIR")
	has(t, strings.Join(headerComments, "\n"), "interventions=contact_reduction[10-20):0.4")
	if len(lines[header+1:]) != 31 || strings.Split(lines[header+1], ",")[0] != "0" || len(strings.Split(lines[len(lines)-1], ",")) != 9 {
		t.Errorf("one data row per day: %d rows", len(lines[header+1:]))
	}
	if !strings.HasSuffix(lines[len(lines)-1], ",") && strings.Split(lines[len(lines)-1], ",")[6] != "" {
		t.Error("the last day has no incidence value (an empty cell)")
	}
	times := []float64{0, 1, 2}
	b := sim.Bands{Mean: floats(1, 2, 3), Median: floats(1, 2, 3), Q025: floats(0, 1, 2), Q25: floats(0.5, 1.5, 2.5), Q75: floats(1.5, 2.5, 3.5), Q975: floats(2, 3, 4)}
	ens := strings.Split(strings.TrimSpace(EnsembleCsv(sc, times, b, "0.1.0", "chain_binomial")), "\n")
	has(t, strings.Join(ens, "\n"), "stochastic_method=chain_binomial")
	if ens[len(ens)-1] != "2,3,3,2,2.5,3.5,4" {
		t.Errorf("ensemble row: %q", ens[len(ens)-1])
	}
	obs := 12.0
	fit := FitCsv(FitCsvInput{
		Label: "demo", ModelLine: "model=SEIR", FixedFitted: []string{"FITTED R0"}, Converged: false, Seed: 7,
		Rows:       []FitCsvRow{{Day: 7, Date: "2024-01-07", Observed: &obs, ExpMed: 10.5, ExpLow: 8, ExpHigh: 13, PredLow: 5, PredHigh: 18}, {Day: 14, Date: "2024-01-14"}},
		Parameters: []FitCsvParam{{Name: "R0", Median: 2.4, Low: 2.1, High: 2.8, Rhat: 1.003, Ess: 1500}},
	}, "0.1.0")
	has(t, fit, "# diagnostics_verdict=NOT CONVERGED - do not interpret seed=7")
	has(t, fit, "# posterior R0: median=2.4 95%_interval=[2.1, 2.8] rhat=1.003 ess=1500")
	has(t, fit, "7,2024-01-07,12,10.5,8,13,5,18")
	has(t, fit, "14,2024-01-14,,0,0,0,0,0")
}

func TestBundledDatasets(t *testing.T) {
	m := Manifest()
	if !m.OK {
		t.Fatal(m.Message)
	}
	expectedRows := map[string]int{"ut-flu-hosp-2024-25": 39, "ut-flu-hosp-2022-23": 26, "synthetic-seir-weekly": 26}
	for _, d := range m.Datasets {
		if d.Kind == "real" {
			if d.Source == nil || d.License == nil || d.License.Name == "" || !strings.HasPrefix(d.License.TermsURL, "https://") || len(d.Caveats) <= 1 || !strings.Contains(d.Measures, "NOT infections") {
				t.Errorf("%s: a real dataset needs a source, licence, caveats and the NOT infections note", d.ID)
			}
		} else if d.Synthetic == nil {
			t.Errorf("%s: synthetic data must say how it was generated", d.ID)
		}
		if len(d.Citation) <= 20 || len(d.Transformation) <= 20 {
			t.Errorf("%s: citation and transformation notes are required", d.ID)
		}
		text, ok := BundledCsv(d.File)
		if !ok {
			t.Fatalf("%s: file missing", d.File)
		}
		r := LoadDataset(d, text)
		s := mustSeries(t, r)
		if len(s.Counts) != expectedRows[d.ID] || s.IntervalDays != 7 {
			t.Errorf("%s: %d rows", d.ID, len(s.Counts))
		}
		for _, p := range r.Problems {
			if p.Severity != SeverityInfo {
				t.Errorf("%s: unexpected problem %+v", d.ID, p)
			}
		}
		if n := len(strings.Split(strings.TrimSpace(text), "\n")) - 1; n != expectedRows[d.ID] {
			t.Errorf("%s: %d data lines but %d parsed rows", d.ID, n, expectedRows[d.ID])
		}
	}
	real, _ := BundledCsv("ut-flu-hosp-2024-25.csv")
	has(t, real, "2025-01-04,388")
	if strings.Split(real, "\n")[1] != "2024-10-05,0" {
		t.Error("first data row")
	}
	if _, ok := BundledCsv("../manifest.json"); ok {
		t.Error("path tricks must be refused")
	}
	if ParseManifest("{").OK || ParseManifest(`{"version":1,"datasets":[{"id":"x"}]}`).OK {
		t.Error("a manifest with a missing field or bad JSON gives a friendly error")
	}
}

// The synthetic CSV must be exactly what its manifest parameters and seed generate: this checks the Go random number generator and the
// observation model against data that was produced by the JavaScript version.
func TestSyntheticCsvIsReproducedExactly(t *testing.T) {
	m := Manifest()
	for _, d := range m.Datasets {
		if d.Kind != "synthetic" {
			continue
		}
		cfg, truth := SyntheticFitConfig(*d.Synthetic)
		series, err := sim.GenerateSynthetic(sim.SyntheticSpec{Config: cfg, Truth: truth, IntervalDays: d.Synthetic.IntervalDays, Observations: d.Synthetic.Observations, Seed: uint32(d.Synthetic.Seed)})
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		b.WriteString("day,reported_cases\n")
		for i, c := range series.Counts {
			b.WriteString(jsString(float64((i+1)*7)) + "," + jsString(c) + "\n")
		}
		file, _ := BundledCsv(d.File)
		if b.String() != file {
			t.Errorf("%s: generated data differs from the bundled file:\n%s\nvs\n%s", d.ID, b.String(), file)
		}
	}
}

// bundled/ must stay identical to the repository's datasets/ folder while both programs exist.
func TestBundledCopyMatchesRepositoryDatasets(t *testing.T) {
	src := filepath.Join("..", "..", "..", "datasets")
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Skip("repository datasets folder not found")
	}
	for _, e := range entries {
		a, _ := os.ReadFile(filepath.Join(src, e.Name()))
		b, err := os.ReadFile(filepath.Join("bundled", e.Name()))
		if err != nil || string(a) != string(b) {
			t.Errorf("bundled/%s differs from datasets/%s", e.Name(), e.Name())
		}
	}
}
