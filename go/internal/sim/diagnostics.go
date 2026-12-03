package sim

import (
	"fmt"
	"math"
	"sort"
)

// MCMC diagnostics: split R-hat, effective sample size, summaries and a convergence verdict with stated thresholds.
// R-hat is a check that independent runs agree with each other; near 1.00 means they do.
// ESS is how many independent draws the (correlated) chain is worth.

// Thresholds for calling a fit converged.
const (
	RhatMax = 1.05
	EssMin  = 200
)

// AcceptRange is the healthy range of the post-burn-in acceptance rate.
var AcceptRange = [2]float64{0.1, 0.6}

// splitChains splits each chain in half (dropping a middle draw if the length is odd), so drifting chains look like disagreeing chains.
func splitChains(chains [][]float64) [][]float64 {
	var out [][]float64
	for _, c := range chains {
		half := len(c) / 2
		out = append(out, c[:half], c[len(c)-half:])
	}
	return out
}

// meanVar is the mean and unbiased variance of x.
func meanVar(x []float64) (mean, variance float64) {
	n := float64(len(x))
	s := 0.0
	for _, v := range x {
		s += v
	}
	mean = s / n
	ss := 0.0
	for _, v := range x {
		d := v - mean
		ss += d * d
	}
	if n > 1 {
		variance = ss / (n - 1)
	}
	return mean, variance
}

// chainStats returns W, the pooled variance estimate and the per-part means for split chains.
func chainStats(parts [][]float64) (w, varPlus float64, means []float64) {
	m, n := float64(len(parts)), float64(len(parts[0]))
	vars := make([]float64, len(parts))
	means = make([]float64, len(parts))
	for i, p := range parts {
		means[i], vars[i] = meanVar(p)
	}
	grand := 0.0
	for i := range parts {
		w += vars[i]
		grand += means[i]
	}
	w /= m
	grand /= m
	b := 0.0
	for _, mu := range means {
		b += (mu - grand) * (mu - grand)
	}
	b *= n / (m - 1)
	return w, (n-1)/n*w + b/n, means
}

// SplitRhat is the split R-hat (Gelman-Rubin on half-chains): sqrt(var+ / W); values near 1 mean the chains agree. NaN if it cannot be computed.
func SplitRhat(chains [][]float64) float64 {
	parts := splitChains(chains)
	if len(parts) < 2 || len(parts[0]) < 2 {
		return math.NaN()
	}
	w, varPlus, means := chainStats(parts)
	if w == 0 {
		grand := 0.0
		for _, mu := range means {
			grand += mu
		}
		grand /= float64(len(means))
		b := 0.0
		for _, mu := range means {
			b += (mu - grand) * (mu - grand)
		}
		if b == 0 {
			return 1
		}
		return math.Inf(1)
	}
	return math.Sqrt(varPlus / w)
}

// EffectiveSampleSize is the effective sample size over all chains (Geyer's initial monotone positive-pair estimator on split chains, as in Stan).
func EffectiveSampleSize(chains [][]float64) float64 {
	parts := splitChains(chains)
	m := len(parts)
	if m < 2 || len(parts[0]) < 4 {
		return math.NaN()
	}
	n := len(parts[0])
	w, varPlus, means := chainStats(parts)
	if varPlus == 0 {
		return float64(m * n)
	}
	maxLag := n - 1
	if maxLag > 1000 {
		maxLag = 1000
	}
	rho := make([]float64, maxLag+1)
	for t := 0; t <= maxLag; t++ {
		meanAcov := 0.0
		for j, c := range parts {
			mu := means[j]
			s := 0.0
			for i := 0; i+t < n; i++ {
				s += (c[i] - mu) * (c[i+t] - mu)
			}
			meanAcov += s / float64(n)
		}
		meanAcov /= float64(m)
		rho[t] = 1 - (w-meanAcov)/varPlus
	}
	// Sum autocorrelation in pairs while the pair sum stays positive (and monotone non-increasing).
	tau := -1.0
	prevPair := math.Inf(1)
	for k := 0; 2*k+1 <= maxLag; k++ {
		pair := rho[2*k] + rho[2*k+1]
		if pair <= 0 {
			break
		}
		pair = math.Min(pair, prevPair)
		prevPair = pair
		tau += 2 * pair
	}
	total := float64(m * n)
	return total / math.Max(tau, 1/math.Log10(total)) // floor on tau keeps ESS from exceeding ~N log10 N (antithetic chains)
}

// ParamSummary summarises pooled posterior draws.
type ParamSummary struct {
	Mean   float64 `json:"mean"`
	Sd     float64 `json:"sd"`
	Q025   float64 `json:"q025"`
	Q25    float64 `json:"q25"`
	Median float64 `json:"median"`
	Q75    float64 `json:"q75"`
	Q975   float64 `json:"q975"`
}

// Summarize pools the chains and summarises the draws.
func Summarize(chains [][]float64) ParamSummary {
	var all []float64
	for _, c := range chains {
		all = append(all, c...)
	}
	sort.Float64s(all)
	mean, variance := meanVar(all)
	return ParamSummary{
		Mean: mean, Sd: math.Sqrt(variance),
		Q025: QuantileSorted(all, 0.025), Q25: QuantileSorted(all, 0.25), Median: QuantileSorted(all, 0.5),
		Q75: QuantileSorted(all, 0.75), Q975: QuantileSorted(all, 0.975),
	}
}

// ParamDiagnostics is R-hat and ESS for one parameter.
type ParamDiagnostics struct {
	Name string  `json:"name"`
	Rhat float64 `json:"rhat"`
	Ess  float64 `json:"ess"`
}

// Verdict is the convergence verdict with plain-language reasons and warnings.
type Verdict struct {
	Converged bool     `json:"converged"`
	Reasons   []string `json:"reasons"`
	Warnings  []string `json:"warnings"`
}

// ConvergenceVerdict applies the stated thresholds (R-hat < 1.05 and ESS >= 200 for every parameter) and explains any failure in plain words.
func ConvergenceVerdict(params []ParamDiagnostics, acceptRates []float64) Verdict {
	reasons := []string{}
	warnings := []string{}
	for _, p := range params {
		if !(p.Rhat < RhatMax) {
			shown := "undefined"
			if !math.IsNaN(p.Rhat) && !math.IsInf(p.Rhat, 0) {
				shown = fmt.Sprintf("%.3f", p.Rhat)
			}
			reasons = append(reasons, fmt.Sprintf("%s: R-hat is %s (needs to be below %g); the chains disagree with each other.", p.Name, shown, RhatMax))
		}
		if !(p.Ess >= EssMin) {
			shown := "undefined"
			if !math.IsNaN(p.Ess) && !math.IsInf(p.Ess, 0) {
				shown = fmt.Sprintf("%.0f", math.Round(p.Ess))
			}
			reasons = append(reasons, fmt.Sprintf("%s: effective sample size is %s (needs at least %d); too few independent draws.", p.Name, shown, EssMin))
		}
	}
	for _, a := range acceptRates {
		if !(a >= AcceptRange[0] && a <= AcceptRange[1]) {
			warnings = append(warnings, fmt.Sprintf("A chain accepted %.0f%% of proposals (healthy range %g–%g%%); the sampler may be moving inefficiently.", a*100, AcceptRange[0]*100, AcceptRange[1]*100))
			break
		}
	}
	return Verdict{Converged: len(reasons) == 0, Reasons: reasons, Warnings: warnings}
}

// Correlation is the Pearson correlation of two equal-length slices.
func Correlation(a, b []float64) float64 {
	ma, va := meanVar(a)
	mb, vb := meanVar(b)
	s := 0.0
	for i := range a {
		s += (a[i] - ma) * (b[i] - mb)
	}
	return s / (float64(len(a)-1) * math.Sqrt(va*vb))
}
