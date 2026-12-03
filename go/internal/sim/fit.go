package sim

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Fitting model: parameter space (transformed so every parameter stays in its valid range), priors, the
// likelihood of an observed series, synthetic-data generation, posterior predictive bands, goodness of fit
// and identifiability warnings.
//
// Observation model (MODEL.md section 7): expected reported cases in an interval = rho x onsets in that interval,
// shifted back in time by a fixed reporting delay. Reported cases are NOT infections.

// ObservedSeries is a column of case counts ready for fitting. Model day 0 is the START of the first observation interval.
type ObservedSeries struct {
	Label string `json:"label"`
	// Counts are the observed counts (non-negative integers), one per observation.
	Counts []float64 `json:"counts"`
	// EndDays is the model day at the END of each observation interval (increasing).
	EndDays []float64 `json:"endDays"`
	// IntervalDays is the length of one observation interval in days (1 = daily, 7 = weekly).
	IntervalDays int `json:"intervalDays"`
	// Dates holds the calendar date (YYYY-MM-DD) of each observation, or is nil when the file used row order.
	Dates []string `json:"dates"`
}

// FitParamName names a parameter that can be fitted.
type FitParamName string

// The fittable parameters.
const (
	ParamR0         FitParamName = "r0"
	ParamI0         FitParamName = "i0"
	ParamRho        FitParamName = "rho"
	ParamDispersion FitParamName = "dispersion"
	ParamIncubation FitParamName = "incubation"
	ParamInfectious FitParamName = "infectious"
)

// LogNormalPrior is a lognormal prior: ln x is normal with mean ln(Median) and standard deviation SigmaLog.
type LogNormalPrior struct {
	Median   float64 `json:"median"`
	SigmaLog float64 `json:"sigmaLog"`
}

// BetaPrior is a Beta(a, b) prior.
type BetaPrior struct {
	A float64 `json:"a"`
	B float64 `json:"b"`
}

// FitPriors holds one prior per parameter.
type FitPriors struct {
	R0         LogNormalPrior `json:"r0"`
	I0         LogNormalPrior `json:"i0"`
	Rho        BetaPrior      `json:"rho"`
	Dispersion LogNormalPrior `json:"dispersion"`
	Incubation LogNormalPrior `json:"incubation"`
	Infectious LogNormalPrior `json:"infectious"`
}

// DefaultPriors are the starting priors shown in the UI.
func DefaultPriors() FitPriors {
	return FitPriors{
		R0: LogNormalPrior{2, 0.6}, I0: LogNormalPrior{10, 1.5}, Rho: BetaPrior{1, 1},
		Dispersion: LogNormalPrior{10, 1}, Incubation: LogNormalPrior{3, 0.3}, Infectious: LogNormalPrior{5, 0.3},
	}
}

// NaturalParams is the full parameter set on the natural scale.
type NaturalParams struct {
	R0             float64 `json:"r0"`
	I0             float64 `json:"i0"`
	Rho            float64 `json:"rho"`
	Dispersion     float64 `json:"dispersion"`
	IncubationDays float64 `json:"incubationDays"`
	InfectiousDays float64 `json:"infectiousDays"`
}

// FitConfig says what is fitted and how.
type FitConfig struct {
	Model      ModelKind `json:"model"` // SIR or SEIR
	Population float64   `json:"population"`
	// Values holds the parameters that are NOT fitted, and starting values for the ones that are.
	Values NaturalParams `json:"values"`
	// Fitted are the parameters estimated from data; r0 is always included.
	Fitted     []FitParamName `json:"fitted"`
	Likelihood LikelihoodKind `json:"likelihood"`
	// ReportingDelayDays is a fixed reporting delay in whole days (0-14).
	ReportingDelayDays float64   `json:"reportingDelayDays"`
	Priors             FitPriors `json:"priors"`
}

// ParamDef describes one fitted parameter.
type ParamDef struct {
	Name      FitParamName `json:"name"`
	Label     string       `json:"label"`
	Transform string       `json:"transform"` // "log" or "logit"
	LogNormal LogNormalPrior
	Beta      BetaPrior
	// Lower and Upper are the natural-scale bounds (used for boundary warnings).
	Lower float64 `json:"lower"`
	Upper float64 `json:"upper"`
}

var paramLabels = map[FitParamName]string{
	ParamR0:         "R0",
	ParamI0:         "Initially infectious (I0)",
	ParamRho:        "Reporting fraction (rho)",
	ParamDispersion: "Dispersion (k)",
	ParamIncubation: "Incubation period (days)",
	ParamInfectious: "Infectious period (days)",
}

// ParamSpace lists the fitted parameters in a fixed order, with their transforms and priors.
func ParamSpace(c FitConfig) []ParamDef {
	var defs []ParamDef
	for _, name := range []FitParamName{ParamR0, ParamI0, ParamRho, ParamDispersion, ParamIncubation, ParamInfectious} {
		fitted := name == ParamR0
		for _, f := range c.Fitted {
			fitted = fitted || f == name
		}
		if !fitted {
			continue
		}
		if name == ParamDispersion && c.Likelihood != NegBin {
			continue
		}
		if name == ParamIncubation && c.Model != SEIR {
			continue
		}
		d := ParamDef{Name: name, Label: paramLabels[name], Transform: "log", Lower: 0, Upper: 365}
		switch name {
		case ParamR0:
			d.LogNormal, d.Upper = c.Priors.R0, 50
		case ParamI0:
			d.LogNormal, d.Upper = c.Priors.I0, c.Population
		case ParamRho:
			d.Transform, d.Beta, d.Upper = "logit", c.Priors.Rho, 1
		case ParamDispersion:
			d.LogNormal = c.Priors.Dispersion
		case ParamIncubation:
			d.LogNormal = c.Priors.Incubation
		default:
			d.LogNormal = c.Priors.Infectious
		}
		defs = append(defs, d)
	}
	return defs
}

// ToNaturalValue maps an unbounded value u to the parameter's natural scale.
func ToNaturalValue(d ParamDef, u float64) float64 {
	if d.Transform == "log" {
		return math.Exp(u)
	}
	return InvLogit(u)
}

// ToUnbounded maps a natural value to the unbounded scale.
func ToUnbounded(d ParamDef, x float64) float64 {
	if d.Transform == "log" {
		return math.Log(x)
	}
	return Logit(x)
}

// NaturalFromU is the full natural parameter set for a vector u of the fitted parameters (others come from config.Values).
func NaturalFromU(c FitConfig, defs []ParamDef, u []float64) NaturalParams {
	v := c.Values
	for i, d := range defs {
		x := ToNaturalValue(d, u[i])
		switch d.Name {
		case ParamR0:
			v.R0 = x
		case ParamI0:
			v.I0 = x
		case ParamRho:
			v.Rho = x
		case ParamDispersion:
			v.Dispersion = x
		case ParamIncubation:
			v.IncubationDays = x
		default:
			v.InfectiousDays = x
		}
	}
	return v
}

// LogPriorU is the log prior density of a parameter in its UNBOUNDED coordinate u (includes the change-of-variables Jacobian).
func LogPriorU(d ParamDef, u float64) float64 {
	if d.Transform == "log" {
		p := d.LogNormal
		z := (u - math.Log(p.Median)) / p.SigmaLog
		return -0.5*z*z - math.Log(p.SigmaLog) - 0.5*math.Log(2*math.Pi)
	}
	p := d.Beta
	rho := InvLogit(u)
	// Beta density times |d rho / du| = rho (1 - rho):  rho^a (1 - rho)^b / B(a, b)
	return p.A*math.Log(rho) + p.B*math.Log(1-rho) - LogBeta(p.A, p.B)
}

// PriorSdU is the standard deviation of the prior in the unbounded coordinate (for the "did the data teach us anything?" check).
func PriorSdU(d ParamDef) float64 {
	if d.Transform == "log" {
		return d.LogNormal.SigmaLog
	}
	return math.Sqrt(Trigamma(d.Beta.A) + Trigamma(d.Beta.B)) // variance of logit(Beta(a, b))
}

// SamplePriorU draws a prior sample of u.
func SamplePriorU(d ParamDef, rng *Rng) float64 {
	if d.Transform == "log" {
		return math.Log(d.LogNormal.Median) + d.LogNormal.SigmaLog*rng.Normal()
	}
	ga := rng.Gamma(d.Beta.A)
	gb := rng.Gamma(d.Beta.B)
	return Logit(math.Min(1-1e-9, math.Max(1e-9, ga/(ga+gb))))
}

// DayInterval is a stretch of model days.
type DayInterval struct {
	StartDay float64 `json:"startDay"`
	EndDay   float64 `json:"endDay"`
}

// ExpectedCounts is the expected reported cases for arbitrary intervals: mu = rho * (onsets in the interval, delayed by the reporting delay).
// It returns nil if the parameters are invalid or too stiff (the caller treats that as probability zero).
func ExpectedCounts(c FitConfig, p NaturalParams, intervals []DayInterval) []float64 {
	n := c.Population
	gamma := 1 / p.InfectiousDays
	rates := InternalParams{GammaPerDay: gamma, BetaPerDay: p.R0 * gamma}
	if c.Model == SEIR {
		rates.HasSigma = true
		rates.SigmaPerDay = 1 / p.IncubationDays
	}
	for _, v := range []float64{p.R0, p.I0, p.Rho, p.InfectiousDays, p.IncubationDays} {
		if !finite(v) {
			return nil
		}
	}
	ok := p.R0 > 0 && p.R0 <= 50 && p.I0 >= 1e-3 && p.I0 <= n && p.Rho > 0 && p.Rho <= 1 &&
		p.InfectiousDays >= 0.05 && p.InfectiousDays <= 365 && p.IncubationDays >= 0.05 && p.IncubationDays <= 365 &&
		math.Max(math.Max(rates.BetaPerDay, gamma), rates.SigmaOrZero()) <= MaxRatePerDay
	if !ok {
		return nil
	}
	d := c.ReportingDelayDays
	edgeSet := map[float64]struct{}{0: {}}
	for _, iv := range intervals {
		edgeSet[math.Max(0, iv.StartDay-d)] = struct{}{}
		edgeSet[math.Max(0, iv.EndDay-d)] = struct{}{}
	}
	edges := make([]float64, 0, len(edgeSet))
	for e := range edgeSet {
		edges = append(edges, e)
	}
	sort.Float64s(edges)
	horizon := edges[len(edges)-1]
	out := make([]float64, len(intervals))
	if horizon <= 0 {
		return out
	}
	traj, _, err := Integrate(IntegrateOptions{
		Model: c.Model, Rates: rates, Population: n, InitialInfected: p.I0, VaccineEfficacy: 0,
		Schedule:    []ScheduleSegment{{StartDay: 0, EndDay: horizon, ContactMultiplier: 1, VaccinationRatePerDay: 0}},
		HorizonDays: horizon, OutputTimes: edges,
	})
	if err != nil {
		if _, isNumerical := err.(*NumericalError); isNumerical {
			return nil
		}
		panic(err) // a ParamError here would be a bug in this function, not bad user input
	}
	index := make(map[float64]int, len(edges))
	for i, e := range edges {
		index[e] = i
	}
	for k, iv := range intervals {
		a := traj.CumOnsets[index[math.Max(0, iv.StartDay-d)]] // edges were built from these exact values
		b := traj.CumOnsets[index[math.Max(0, iv.EndDay-d)]]
		out[k] = p.Rho * math.Max(0, b-a)
	}
	return out
}

// SeriesIntervals are the intervals covered by each observation of a series.
func SeriesIntervals(s ObservedSeries) []DayInterval {
	out := make([]DayInterval, len(s.EndDays))
	for i, e := range s.EndDays {
		out[i] = DayInterval{StartDay: e - float64(s.IntervalDays), EndDay: e}
	}
	return out
}

// FitEvaluator evaluates the log posterior for a configuration and an observed series. It is read-only, so chains can share it across goroutines.
type FitEvaluator struct {
	Defs      []ParamDef
	Config    FitConfig
	Series    ObservedSeries
	intervals []DayInterval
}

// NewFitEvaluator builds the log-posterior for a configuration and an observed series.
func NewFitEvaluator(c FitConfig, s ObservedSeries) *FitEvaluator {
	return &FitEvaluator{Defs: ParamSpace(c), Config: c, Series: s, intervals: SeriesIntervals(s)}
}

// Natural is the natural parameter set for u.
func (e *FitEvaluator) Natural(u []float64) NaturalParams { return NaturalFromU(e.Config, e.Defs, u) }

// LogPrior is the log prior density at u.
func (e *FitEvaluator) LogPrior(u []float64) float64 {
	acc := 0.0
	for i, d := range e.Defs {
		acc += LogPriorU(d, u[i])
	}
	return acc
}

// LogLik is the log-likelihood of the series at u (-Inf if the parameters are invalid).
func (e *FitEvaluator) LogLik(u []float64) float64 {
	p := e.Natural(u)
	mu := ExpectedCounts(e.Config, p, e.intervals)
	if mu == nil {
		return math.Inf(-1)
	}
	return LogLikelihood(e.Config.Likelihood, e.Series.Counts, mu, p.Dispersion)
}

// LogPosterior is the log posterior at u (-Inf outside the valid region).
func (e *FitEvaluator) LogPosterior(u []float64) float64 {
	for _, x := range u {
		if !finite(x) || math.Abs(x) > 40 {
			return math.Inf(-1)
		}
	}
	lp := e.LogPrior(u)
	if !finite(lp) {
		return math.Inf(-1)
	}
	ll := e.LogLik(u)
	if !finite(ll) {
		return math.Inf(-1)
	}
	return lp + ll
}

// configuredValue is the configured natural value of a fitted parameter.
func (e *FitEvaluator) configuredValue(d ParamDef) float64 {
	v := e.Config.Values
	switch d.Name {
	case ParamR0:
		return v.R0
	case ParamI0:
		return v.I0
	case ParamRho:
		return v.Rho
	case ParamDispersion:
		return v.Dispersion
	case ParamIncubation:
		return v.IncubationDays
	default:
		return v.InfectiousDays
	}
}

// StartingPoints are the optimiser's starting points: the configured values first, then random draws from the prior.
func StartingPoints(e *FitEvaluator, count int, seed uint32) [][]float64 {
	rng := ForStream(seed, 7_000_000)
	base := make([]float64, len(e.Defs))
	for i, d := range e.Defs {
		base[i] = ToUnbounded(d, e.configuredValue(d))
	}
	starts := [][]float64{base}
	guard := 0
	for len(starts) < count && guard < count*50 {
		guard++
		u := make([]float64, len(e.Defs))
		for i, d := range e.Defs {
			u[i] = SamplePriorU(d, rng)
		}
		if finite(e.LogPosterior(u)) {
			starts = append(starts, u)
		}
	}
	return starts
}

// ChainStart is an over-dispersed starting point for MCMC chain c: the mode for chain 0; for the others, the mode plus a draw from a normal
// with 2x the approximate posterior spread (covariance from the curvature at the mode), shrunk until the point is valid.
func ChainStart(e *FitEvaluator, mode []float64, chainIndex int, seed uint32, cov [][]float64) []float64 {
	if chainIndex == 0 {
		return append([]float64(nil), mode...)
	}
	rng := ForStream(seed, 8_000_000+uint32(chainIndex))
	d := len(mode)
	var l [][]float64
	if cov != nil {
		l = Cholesky(cov)
	}
	for attempt := 0; attempt < 60; attempt++ {
		shrink := 2 * math.Pow(0.85, float64(attempt))
		z := make([]float64, d)
		for i := range z {
			z[i] = rng.Normal()
		}
		u := make([]float64, d)
		for i, m := range mode {
			if l == nil {
				u[i] = m + shrink*0.25*math.Min(1, PriorSdU(e.Defs[i]))*z[i]
				continue
			}
			step := 0.0
			for k := 0; k <= i; k++ {
				step += l[i][k] * z[k]
			}
			u[i] = m + shrink*step
		}
		if finite(e.LogPosterior(u)) {
			return u
		}
	}
	return append([]float64(nil), mode...)
}

// SyntheticSpec says how to generate synthetic data.
type SyntheticSpec struct {
	Config       FitConfig
	Truth        NaturalParams
	IntervalDays int
	Observations int
	Seed         uint32
	Label        string
}

// GenerateSynthetic simulates reported counts from the model with Poisson (or negative-binomial) noise drawn from the seeded PRNG.
func GenerateSynthetic(s SyntheticSpec) (ObservedSeries, error) {
	endDays := make([]float64, s.Observations)
	intervals := make([]DayInterval, s.Observations)
	for i := range endDays {
		endDays[i] = float64((i + 1) * s.IntervalDays)
		intervals[i] = DayInterval{StartDay: endDays[i] - float64(s.IntervalDays), EndDay: endDays[i]}
	}
	mu := ExpectedCounts(s.Config, s.Truth, intervals)
	if mu == nil {
		return ObservedSeries{}, &NumericalError{Message: "The true parameters are not valid for simulation."}
	}
	rng := ForStream(s.Seed, 9_000_000)
	counts := make([]float64, len(mu))
	for i, m := range mu {
		if s.Config.Likelihood == NegBin {
			counts[i] = float64(rng.NegativeBinomial(m, s.Truth.Dispersion))
		} else {
			counts[i] = float64(rng.Poisson(m))
		}
	}
	label := s.Label
	if label == "" {
		label = "Synthetic data"
	}
	return ObservedSeries{Label: label, Counts: counts, EndDays: endDays, IntervalDays: s.IntervalDays}, nil
}

// Band holds the 95%, 50% and median curves.
type Band struct {
	Q025   []float64 `json:"q025"`
	Q25    []float64 `json:"q25"`
	Median []float64 `json:"median"`
	Q75    []float64 `json:"q75"`
	Q975   []float64 `json:"q975"`
}

// Predictive holds posterior predictive bands.
type Predictive struct {
	// Expected bands the expected counts (uncertainty in parameters only).
	Expected Band `json:"expected"`
	// Observed bands new observed counts (parameters plus observation noise).
	Observed  Band          `json:"observed"`
	Intervals []DayInterval `json:"intervals"`
	Draws     int           `json:"draws"`
}

// bandOf computes a band from per-draw values (draws x intervals).
func bandOf(values [][]float64, k int) Band {
	var out Band
	col := make([]float64, len(values))
	for j := 0; j < k; j++ {
		for i := range values {
			col[i] = values[i][j]
		}
		sort.Float64s(col)
		out.Q025 = append(out.Q025, QuantileSorted(col, 0.025))
		out.Q25 = append(out.Q25, QuantileSorted(col, 0.25))
		out.Median = append(out.Median, QuantileSorted(col, 0.5))
		out.Q75 = append(out.Q75, QuantileSorted(col, 0.75))
		out.Q975 = append(out.Q975, QuantileSorted(col, 0.975))
	}
	return out
}

// PosteriorPredictive computes bands over the given intervals using (up to) maxDraws evenly spaced posterior draws.
func PosteriorPredictive(e *FitEvaluator, draws [][]float64, intervals []DayInterval, seed uint32, maxDraws int) Predictive {
	if maxDraws == 0 {
		maxDraws = 400
	}
	step := len(draws) / maxDraws
	if step < 1 {
		step = 1
	}
	rng := ForStream(seed, 9_500_000)
	var expected, observed [][]float64
	for i := 0; i < len(draws); i += step {
		p := e.Natural(draws[i])
		mu := ExpectedCounts(e.Config, p, intervals)
		if mu == nil {
			continue
		}
		expected = append(expected, mu)
		obs := make([]float64, len(mu))
		for k, m := range mu {
			if e.Config.Likelihood == NegBin {
				obs[k] = float64(rng.NegativeBinomial(m, p.Dispersion))
			} else {
				obs[k] = float64(rng.Poisson(m))
			}
		}
		observed = append(observed, obs)
	}
	return Predictive{Expected: bandOf(expected, len(intervals)), Observed: bandOf(observed, len(intervals)), Intervals: intervals, Draws: len(expected)}
}

// GoodnessOfFit is a simple summary of observed counts against the posterior-median expected curve and predictive bands.
type GoodnessOfFit struct {
	Rmse float64 `json:"rmse"`
	Mae  float64 `json:"mae"`
	// R2 is 1 - SSE/SST: the share of variation in the counts explained (can be negative).
	R2 float64 `json:"r2"`
	// Coverage50 and Coverage95 are the shares of observations inside the 50% and 95% predictive bands (a well-calibrated model gives about 50% and 95%).
	Coverage50 float64 `json:"coverage50"`
	Coverage95 float64 `json:"coverage95"`
	// Residuals are the standardised residuals (y - mu) / sd under the fitted likelihood.
	Residuals []float64 `json:"residuals"`
	// PearsonPerObservation is the Pearson chi-square divided by the number of observations (about 1 for a good Poisson fit).
	PearsonPerObservation float64 `json:"pearsonPerObservation"`
}

// ComputeGoodnessOfFit summarises the fit of the series.
func ComputeGoodnessOfFit(s ObservedSeries, pred Predictive, kind LikelihoodKind, dispersion float64) GoodnessOfFit {
	y := s.Counts
	n := len(y)
	mu := pred.Expected.Median[:n]
	var sse, sae, chi, mean, sst float64
	for _, v := range y {
		mean += v / float64(n)
	}
	residuals := make([]float64, 0, n)
	in50, in95 := 0, 0
	for i := 0; i < n; i++ {
		yi, mi := y[i], mu[i]
		sse += (yi - mi) * (yi - mi)
		sae += math.Abs(yi - mi)
		sst += (yi - mean) * (yi - mean)
		v := math.Max(CountVariance(kind, mi, dispersion), 1e-9)
		residuals = append(residuals, (yi-mi)/math.Sqrt(v))
		chi += (yi - mi) * (yi - mi) / v
		if yi >= pred.Observed.Q25[i] && yi <= pred.Observed.Q75[i] {
			in50++
		}
		if yi >= pred.Observed.Q025[i] && yi <= pred.Observed.Q975[i] {
			in95++
		}
	}
	r2 := math.NaN()
	if sst > 0 {
		r2 = 1 - sse/sst
	}
	fn := float64(n)
	return GoodnessOfFit{
		Rmse: math.Sqrt(sse / fn), Mae: sae / fn, R2: r2, Coverage50: float64(in50) / fn, Coverage95: float64(in95) / fn,
		Residuals: residuals, PearsonPerObservation: chi / fn,
	}
}

// IdentifiabilityWarning is a plain-language warning about a parameter the data cannot pin down.
type IdentifiabilityWarning struct {
	Kind    string         `json:"kind"` // "correlation", "prior-dominated", "boundary" or "wide"
	Params  []FitParamName `json:"params"`
	Message string         `json:"message"`
}

// Thresholds for the identifiability warnings.
const (
	CorrelationWarn = 0.8
	PriorRatioWarn  = 0.8
)

// toPrecision formats x with the given number of significant digits like JavaScript's toPrecision (trailing zeros kept, exponent without padding).
func toPrecision(x float64, digits int) string {
	s := strconv.FormatFloat(x, 'e', digits-1, 64)
	exp, _ := strconv.Atoi(s[strings.IndexByte(s, 'e')+1:])
	if exp < -6 || exp >= digits {
		mant := s[:strings.IndexByte(s, 'e')]
		sign := "+"
		if exp < 0 {
			sign = "-"
		}
		return fmt.Sprintf("%se%s%d", mant, sign, int(math.Abs(float64(exp))))
	}
	return strconv.FormatFloat(x, 'f', max(0, digits-1-exp), 64)
}

// IdentifiabilityWarnings gives plain-language warnings about parameters the data cannot pin down (uses posterior draws in the unbounded coordinates).
func IdentifiabilityWarnings(defs []ParamDef, draws [][]float64) []IdentifiabilityWarning {
	out := []IdentifiabilityWarning{}
	cols := make([][]float64, len(defs))
	for j := range defs {
		cols[j] = make([]float64, len(draws))
		for i, d := range draws {
			cols[j][i] = d[j]
		}
	}
	for a := 0; a < len(defs); a++ {
		for b := a + 1; b < len(defs); b++ {
			r := Correlation(cols[a], cols[b])
			if math.Abs(r) >= CorrelationWarn {
				da, db := defs[a], defs[b]
				extra := ""
				if (da.Name == ParamR0 && db.Name == ParamRho) || (da.Name == ParamRho && db.Name == ParamR0) {
					extra = " (a faster-growing outbreak with fewer cases reported looks like a slower one with more reported)"
				}
				out = append(out, IdentifiabilityWarning{
					Kind: "correlation", Params: []FitParamName{da.Name, db.Name},
					Message: fmt.Sprintf("%s and %s are strongly linked in the posterior (correlation %.2f): many different combinations explain the data about equally well, so each one on its own is poorly determined%s. Fixing one of them from outside knowledge makes the other meaningful.", da.Label, db.Label, r, extra),
				})
			}
		}
	}
	for j, d := range defs {
		col := cols[j]
		mean := 0.0
		for _, v := range col {
			mean += v
		}
		mean /= float64(len(col))
		ss := 0.0
		for _, v := range col {
			ss += (v - mean) * (v - mean)
		}
		sd := math.Sqrt(ss / float64(len(col)-1))
		ratio := sd / PriorSdU(d)
		dominated := false
		if ratio >= PriorRatioWarn {
			dominated = true
			out = append(out, IdentifiabilityWarning{
				Kind: "prior-dominated", Params: []FitParamName{d.Name},
				Message: fmt.Sprintf("%s: the posterior is almost as wide as the prior (%.0f%% of its spread), so the data taught us little about it; the result mostly reflects the prior you chose.", d.Label, ratio*100),
			})
		}
		natural := make([]float64, len(col))
		for i, u := range col {
			natural[i] = ToNaturalValue(d, u)
		}
		sort.Float64s(natural)
		lo, hi := QuantileSorted(natural, 0.025), QuantileSorted(natural, 0.975)
		if d.Name == ParamRho && QuantileSorted(natural, 0.5) > 0.9 {
			out = append(out, IdentifiabilityWarning{
				Kind: "boundary", Params: []FitParamName{ParamRho},
				Message: "The reporting fraction piles up near 100% (the upper limit): the model wants more reported cases than it can produce, so it may be missing something (for example a larger outbreak, other dynamics, or a population that is too small).",
			})
		}
		if d.Name == ParamR0 && hi > 45 {
			out = append(out, IdentifiabilityWarning{
				Kind: "boundary", Params: []FitParamName{ParamR0},
				Message: "R0 is hitting its upper limit (50); the data are not consistent with this model at plausible values.",
			})
		}
		if d.Transform == "log" && lo > 0 && hi/lo > 10 && !dominated {
			out = append(out, IdentifiabilityWarning{
				Kind: "wide", Params: []FitParamName{d.Name},
				Message: fmt.Sprintf("%s: the 95%% range spans more than a factor of 10 (%s to %s), so it is very poorly determined.", d.Label, toPrecision(lo, 2), toPrecision(hi, 2)),
			})
		}
	}
	return out
}

// SuggestOptions are the optional inputs of SuggestConfig; zero values mean the defaults.
type SuggestOptions struct {
	Model          ModelKind
	Population     float64
	IncubationDays float64
	InfectiousDays float64
}

// SuggestConfig is a sensible starting configuration for a data series (all values are editable in the UI; none are claims about the disease).
func SuggestConfig(s ObservedSeries, o SuggestOptions) FitConfig {
	n := o.Population
	if n == 0 {
		n = 1_000_000
	}
	model := o.Model
	if model == "" {
		model = SEIR
	}
	inc, inf := o.IncubationDays, o.InfectiousDays
	if inc == 0 {
		inc = 3
	}
	if inf == 0 {
		inf = 5
	}
	total := 0.0
	for _, c := range s.Counts {
		total += c
	}
	rho0 := math.Min(0.9, math.Max(1e-4, total/(0.4*n))) // so that an outbreak infecting ~40% of N would produce about the observed total
	firstPositive := 1.0
	for _, c := range s.Counts {
		if c != 0 {
			firstPositive = c
			break
		}
	}
	i0 := math.Min(n/10, math.Max(1, firstPositive/(rho0*float64(s.IntervalDays))))
	priors := DefaultPriors()
	priors.I0 = LogNormalPrior{Median: i0, SigmaLog: 2}
	return FitConfig{
		Model: model, Population: n,
		Values:     NaturalParams{R0: 1.8, I0: i0, Rho: rho0, Dispersion: 10, IncubationDays: inc, InfectiousDays: inf},
		Fitted:     []FitParamName{ParamR0, ParamI0, ParamRho},
		Likelihood: Poisson, ReportingDelayDays: 0, Priors: priors,
	}
}

// MisfitWarnings gives plain-language warnings when the fitted model clearly does not match the data (so its intervals should not be trusted).
func MisfitWarnings(g GoodnessOfFit, kind LikelihoodKind) []string {
	out := []string{}
	if g.Coverage95 < 0.8 {
		out = append(out, fmt.Sprintf("Only %.0f%% of the observations fall inside the model's own 95%% band (it should be about 95%%). The model shape or noise assumption does not match the data, so the intervals on this page are too narrow: they describe uncertainty only if the model were right.", g.Coverage95*100))
	}
	if g.PearsonPerObservation > 2 {
		extra := ""
		if kind == Poisson {
			extra = " Try the negative-binomial likelihood, which allows extra scatter."
		}
		out = append(out, fmt.Sprintf("The data scatter about %.1f times more than the model allows (chi-square per observation; about 1 is expected).%s", g.PearsonPerObservation, extra))
	}
	if finite(g.R2) && g.R2 < 0.5 {
		out = append(out, fmt.Sprintf("The fitted curve explains only %.0f%% of the variation in the counts.", g.R2*100))
	}
	return out
}
