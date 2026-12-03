package sim

import "math"

// Observation model and log-likelihoods for fitting reported case counts.
//
// Observation model (MODEL.md section 7): the expected number of reported cases in an observation interval is
//
//	mu_k = rho * (number of onsets in the interval), shifted back in time by a fixed reporting delay.
//
// "Onsets" are the flow into the infectious class I: sigma*E for SEIR (E -> I), and new infections for SIR.
// rho in (0, 1] is the reporting fraction. Reported cases are NOT true infections: rho absorbs under-reporting.

// LikelihoodKind selects the noise model for counts.
type LikelihoodKind string

// The available noise models.
const (
	Poisson LikelihoodKind = "poisson"
	NegBin  LikelihoodKind = "negbin"
)

// PoissonLogPmf is log P(Y = y) for Y ~ Poisson(mu): y ln(mu) - mu - ln(y!).
func PoissonLogPmf(y, mu float64) float64 {
	if mu <= 0 {
		if y == 0 {
			return 0
		}
		return math.Inf(-1)
	}
	return y*math.Log(mu) - mu - LogGamma(y+1)
}

// NegbinLogPmf is log P(Y = y) for Y ~ NegativeBinomial with mean mu and dispersion k (variance mu + mu^2/k; k -> infinity is Poisson).
func NegbinLogPmf(y, mu, k float64) float64 {
	if mu <= 0 {
		if y == 0 {
			return 0
		}
		return math.Inf(-1)
	}
	return LogGamma(y+k) - LogGamma(k) - LogGamma(y+1) + k*math.Log(k/(k+mu)) + y*math.Log(mu/(k+mu))
}

// LogLikelihood is the total log-likelihood of observed counts given expected counts (and dispersion k for negbin).
func LogLikelihood(kind LikelihoodKind, counts, expected []float64, dispersion float64) float64 {
	total := 0.0
	for i, y := range counts {
		mu := math.Max(expected[i], 1e-10) // tiny floor keeps ln(mu) finite when the model predicts ~0
		if kind == Poisson {
			total += PoissonLogPmf(y, mu)
		} else {
			total += NegbinLogPmf(y, mu, dispersion)
		}
	}
	return total
}

// CountVariance is the variance of a count with the given mean under the chosen likelihood (used for standardised residuals).
func CountVariance(kind LikelihoodKind, mu, dispersion float64) float64 {
	if kind == Poisson {
		return mu
	}
	return mu + mu*mu/dispersion
}
