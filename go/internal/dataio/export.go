package dataio

import (
	"fmt"
	"math"
	"strings"

	"github.com/reeper316099/outbreakscope/internal/sim"
)

// CSV text builders for exports. Every file starts with comment rows recording model, parameters, seed and app version.

// CsvHeader is the comment header describing exactly how the numbers were produced.
func CsvHeader(s sim.Scenario, appVersion string, extra ...string) []string {
	p := s.Params
	ivs := "none"
	if len(s.Interventions) > 0 {
		parts := make([]string, len(s.Interventions))
		for i, iv := range s.Interventions {
			parts[i] = fmt.Sprintf("%s[%s-%s):%s", iv.Type, jsString(iv.StartDay), jsString(iv.EndDay), jsString(iv.Strength))
		}
		ivs = strings.Join(parts, ";")
	}
	lines := []string{
		fmt.Sprintf("# OutbreakScope %s export (teaching model, not a forecast)", appVersion),
		fmt.Sprintf("# model=%s R0=%s incubation_days=%s infectious_days=%s population=%s initial_infected=%s vaccine_efficacy=%s horizon_days=%s",
			p.Model, jsString(p.R0), jsString(p.IncubationDays), jsString(p.InfectiousDays), jsString(p.Population), jsString(p.InitialInfected), jsString(p.VaccineEfficacy), jsString(p.HorizonDays)),
		"# interventions=" + ivs,
		fmt.Sprintf("# seed=%d ensemble_size=%d", s.Seed, s.EnsembleSize),
	}
	for _, e := range extra {
		lines = append(lines, "# "+e)
	}
	return lines
}

// joinNums formats values with num and joins them with commas.
func joinNums(xs ...float64) string {
	parts := make([]string, len(xs))
	for i, x := range xs {
		parts[i] = num(x)
	}
	return strings.Join(parts, ",")
}

// DeterministicCsv is the deterministic time series: compartments, daily new infections, cumulative infections and R_eff per day.
func DeterministicCsv(r sim.ScenarioResult, appVersion string) string {
	t := r.Trajectory
	rows := append(CsvHeader(r.Scenario, appVersion), "day,S,E,I,R,V,new_infections_per_day,cumulative_infections,R_eff")
	for i := range t.Times {
		inc := math.NaN() // no interval after the last point
		if i < len(r.Incidence) {
			inc = r.Incidence[i]
		}
		rows = append(rows, joinNums(t.Times[i], t.S[i], t.E[i], t.I[i], t.R[i], t.V[i], inc, t.CumInfections[i], r.Reff[i]))
	}
	return strings.Join(rows, "\n") + "\n"
}

// EnsembleCsv is the stochastic ensemble summary series (infectious people): mean, median, 50% and 95% bands per day.
func EnsembleCsv(s sim.Scenario, times []float64, b sim.Bands, appVersion, method string) string {
	rows := append(CsvHeader(s, appVersion, "stochastic_method="+method), "day,I_mean,I_median,I_q025,I_q25,I_q75,I_q975")
	for i := range times {
		rows = append(rows, joinNums(times[i], b.Mean[i], b.Median[i], b.Q025[i], b.Q25[i], b.Q75[i], b.Q975[i]))
	}
	return strings.Join(rows, "\n") + "\n"
}

// FitCsvRow is one observation interval of a fit export.
type FitCsvRow struct {
	Day      float64  `json:"day"`
	Date     string   `json:"date"`
	Observed *float64 `json:"observed"`
	ExpMed   float64  `json:"expMedian"`
	ExpLow   float64  `json:"expLow"`
	ExpHigh  float64  `json:"expHigh"`
	PredLow  float64  `json:"predLow"`
	PredHigh float64  `json:"predHigh"`
}

// FitCsvParam is one posterior summary line of a fit export.
type FitCsvParam struct {
	Name   string  `json:"name"`
	Median float64 `json:"median"`
	Low    float64 `json:"low"`
	High   float64 `json:"high"`
	Rhat   float64 `json:"rhat"`
	Ess    float64 `json:"ess"`
}

// FitCsvInput is everything a fit export records.
type FitCsvInput struct {
	Label       string        `json:"label"`
	ModelLine   string        `json:"modelLine"`
	FixedFitted []string      `json:"fixedFitted"`
	Converged   bool          `json:"converged"`
	Seed        uint32        `json:"seed"`
	Rows        []FitCsvRow   `json:"rows"`
	Parameters  []FitCsvParam `json:"parameters"`
}

// FitCsv writes fit results as CSV: comment header (data label, model, fixed vs fitted, convergence verdict, seed, app version), then one row per interval.
func FitCsv(in FitCsvInput, appVersion string) string {
	verdict := "NOT CONVERGED - do not interpret"
	if in.Converged {
		verdict = "converged"
	}
	rows := []string{
		fmt.Sprintf("# OutbreakScope %s fit export (teaching model, not a forecast; reported cases are not infections)", appVersion),
		"# data=" + in.Label,
		"# " + in.ModelLine,
	}
	for _, l := range in.FixedFitted {
		rows = append(rows, "# "+l)
	}
	rows = append(rows, fmt.Sprintf("# diagnostics_verdict=%s seed=%d", verdict, in.Seed))
	for _, p := range in.Parameters {
		rows = append(rows, fmt.Sprintf("# posterior %s: median=%s 95%%_interval=[%s, %s] rhat=%s ess=%s", p.Name, num(p.Median), num(p.Low), num(p.High), num(p.Rhat), num(p.Ess)))
	}
	rows = append(rows, "model_day,date,observed,expected_median,expected_q025,expected_q975,predicted_q025,predicted_q975")
	for _, r := range in.Rows {
		observed := ""
		if r.Observed != nil {
			observed = num(*r.Observed)
		}
		rows = append(rows, strings.Join([]string{num(r.Day), r.Date, observed, num(r.ExpMed), num(r.ExpLow), num(r.ExpHigh), num(r.PredLow), num(r.PredHigh)}, ","))
	}
	return strings.Join(rows, "\n") + "\n"
}
