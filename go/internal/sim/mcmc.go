package sim

import "math"

// Random-walk Metropolis sampler with an adaptive proposal covariance that is learned during burn-in only.
// After burn-in the proposal is frozen, so the post-burn-in chain is a valid Markov chain targeting the posterior.

// ChainOptions configures one Metropolis chain.
type ChainOptions struct {
	// LogPosterior is the log of the (unnormalised) posterior density; it may return -Inf or NaN for invalid points (they are rejected).
	LogPosterior func(u []float64) float64
	Start        []float64
	Iterations   int // post-burn-in iterations to run
	BurnIn       int
	// InitialSd is the initial proposal standard deviation for each coordinate.
	InitialSd     []float64
	Thin          int // keep every Thin-th post-burn-in draw (default 1)
	AdaptInterval int // adapt every this many burn-in iterations (default 100)
	Seed          uint32
	ChainIndex    uint32
	OnProgress    func(done, total int)
}

// ChainResult is one finished chain.
type ChainResult struct {
	Dim int
	// Samples are the kept draws, row-major: draw r, coordinate j -> Samples[r*Dim+j].
	Samples          []float64
	LogPosterior     []float64
	AcceptRateBurnIn float64
	AcceptRatePost   float64
	// AdaptationIterations are the (0-based) burn-in iterations at which the proposal was adapted; all are < BurnIn.
	AdaptationIterations []int
}

// Cholesky returns the lower-triangular Cholesky factor of a symmetric positive-definite matrix, or nil if it is not positive definite.
func Cholesky(a [][]float64) [][]float64 {
	n := len(a)
	l := make([][]float64, n)
	for i := range l {
		l[i] = make([]float64, n)
	}
	for i := 0; i < n; i++ {
		for j := 0; j <= i; j++ {
			sum := a[i][j]
			for k := 0; k < j; k++ {
				sum -= l[i][k] * l[j][k]
			}
			if i == j {
				if !(sum > 1e-300) {
					return nil
				}
				l[i][j] = math.Sqrt(sum)
			} else {
				l[i][j] = sum / l[j][j]
			}
		}
	}
	return l
}

// RunChain runs one Metropolis chain; chain ChainIndex uses its own PRNG stream so chains are independent and reproducible.
func RunChain(opts ChainOptions) (ChainResult, error) {
	d := len(opts.Start)
	if len(opts.InitialSd) != d {
		return ChainResult{}, newParamError("initialSd", CodeOutOfRange, "initialSd needs one value per parameter.")
	}
	rng := ForStream(opts.Seed, 100_000+opts.ChainIndex)
	thin := opts.Thin
	if thin == 0 {
		thin = 1
	}
	adaptInterval := opts.AdaptInterval
	if adaptInterval == 0 {
		adaptInterval = 100
	}
	total := opts.BurnIn + opts.Iterations
	nKeep := opts.Iterations / thin
	samples := make([]float64, nKeep*d)
	lp := make([]float64, nKeep)
	x := append([]float64(nil), opts.Start...)
	fx := opts.LogPosterior(x)
	if math.IsNaN(fx) || math.IsInf(fx, 0) {
		return ChainResult{}, newParamError("start", CodeOutOfRange, "The chain starting point has zero posterior probability.")
	}
	chol := make([][]float64, d)
	for i := range chol {
		chol[i] = make([]float64, d)
		chol[i][i] = opts.InitialSd[i]
	}
	// Running mean / covariance of the burn-in history (Welford, multivariate).
	count := 0
	mean := make([]float64, d)
	m2 := make([][]float64, d)
	for i := range m2 {
		m2[i] = make([]float64, d)
	}
	scale := 1.0
	windowAccepts, windowCount, acceptBurn, acceptPost, kept := 0, 0, 0, 0, 0
	var adaptation []int
	z := make([]float64, d)
	prop := make([]float64, d)
	delta := make([]float64, d)
	for it := 0; it < total; it++ {
		inBurn := it < opts.BurnIn
		for j := 0; j < d; j++ {
			z[j] = rng.Normal()
		}
		for i := 0; i < d; i++ {
			step := 0.0
			for k := 0; k <= i; k++ {
				step += chol[i][k] * z[k]
			}
			prop[i] = x[i] + scale*step
		}
		fp := opts.LogPosterior(prop)
		accept := !math.IsNaN(fp) && !math.IsInf(fp, 0) && math.Log(1-rng.NextFloat()) < fp-fx
		if accept {
			copy(x, prop)
			fx = fp
		}
		if inBurn {
			if accept {
				acceptBurn++
				windowAccepts++
			}
			windowCount++
			count++
			for j := 0; j < d; j++ {
				delta[j] = x[j] - mean[j]
			}
			for j := 0; j < d; j++ {
				mean[j] += delta[j] / float64(count)
			}
			for i := 0; i < d; i++ {
				for j := 0; j < d; j++ {
					m2[i][j] += delta[i] * (x[j] - mean[j])
				}
			}
			if (it+1)%adaptInterval == 0 && count >= 2*d+20 {
				rate := float64(windowAccepts) / float64(windowCount)
				switch {
				case rate < 0.15:
					scale *= 0.7 // steer the acceptance rate towards ~0.234
				case rate > 0.35:
					scale *= 1.4
				}
				factor := (2.38 * 2.38) / float64(d)
				cov := make([][]float64, d)
				for i := range cov {
					cov[i] = make([]float64, d)
					for j := range cov[i] {
						cov[i][j] = factor * m2[i][j] / float64(count-1)
						if i == j {
							cov[i][j] += 1e-10
						}
					}
				}
				if l := Cholesky(cov); l != nil {
					chol = l
					adaptation = append(adaptation, it)
				}
				windowAccepts, windowCount = 0, 0
			}
		} else {
			if accept {
				acceptPost++
			}
			post := it - opts.BurnIn
			if (post+1)%thin == 0 && kept < nKeep {
				copy(samples[kept*d:], x)
				lp[kept] = fx
				kept++
			}
		}
		if opts.OnProgress != nil && (it+1)%200 == 0 {
			opts.OnProgress(it+1, total)
		}
	}
	if opts.OnProgress != nil {
		opts.OnProgress(total, total)
	}
	res := ChainResult{Dim: d, Samples: samples, LogPosterior: lp, AdaptationIterations: adaptation, AcceptRateBurnIn: math.NaN(), AcceptRatePost: math.NaN()}
	if opts.BurnIn > 0 {
		res.AcceptRateBurnIn = float64(acceptBurn) / float64(opts.BurnIn)
	}
	if opts.Iterations > 0 {
		res.AcceptRatePost = float64(acceptPost) / float64(opts.Iterations)
	}
	return res, nil
}

// Column extracts coordinate j of every kept draw.
func (r ChainResult) Column(j int) []float64 {
	n := len(r.LogPosterior)
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		out[i] = r.Samples[i*r.Dim+j]
	}
	return out
}

// InvertSpd returns the inverse of a symmetric positive-definite matrix via Cholesky, or nil if the matrix is not positive definite.
func InvertSpd(a [][]float64) [][]float64 {
	n := len(a)
	l := Cholesky(a)
	if l == nil {
		return nil
	}
	inv := make([][]float64, n)
	for i := range inv {
		inv[i] = make([]float64, n)
	}
	for c := 0; c < n; c++ {
		y := make([]float64, n)
		for i := 0; i < n; i++ {
			sum := 0.0
			if i == c {
				sum = 1
			}
			for k := 0; k < i; k++ {
				sum -= l[i][k] * y[k]
			}
			y[i] = sum / l[i][i]
		}
		x := make([]float64, n)
		for i := n - 1; i >= 0; i-- {
			sum := y[i]
			for k := i + 1; k < n; k++ {
				sum -= l[k][i] * x[k]
			}
			x[i] = sum / l[i][i]
		}
		for i := 0; i < n; i++ {
			inv[i][c] = x[i]
		}
	}
	return inv
}

// CovarianceAtMode approximates the posterior covariance at a mode as the inverse of the finite-difference Hessian of f = -log posterior.
// A growing ridge is added to the diagonal until the Hessian is positive definite (flat directions get large variance).
func CovarianceAtMode(f func(x []float64) float64, x []float64, h float64) [][]float64 {
	if h == 0 {
		h = 1e-3
	}
	d := len(x)
	f0 := f(x)
	at := func(di, dj int, a, b float64) float64 {
		y := append([]float64(nil), x...)
		y[di] += a
		y[dj] += b
		return f(y)
	}
	H := make([][]float64, d)
	for i := range H {
		H[i] = make([]float64, d)
	}
	for i := 0; i < d; i++ {
		H[i][i] = (at(i, i, h, 0) - 2*f0 + at(i, i, -h, 0)) / (h * h)
		for j := i + 1; j < d; j++ {
			v := (at(i, j, h, h) - at(i, j, h, -h) - at(i, j, -h, h) + at(i, j, -h, -h)) / (4 * h * h)
			H[i][j] = v
			H[j][i] = v
		}
	}
	for ridge := 1e-6; ridge < 1e6; ridge *= 10 {
		reg := make([][]float64, d)
		for i := range reg {
			reg[i] = append([]float64(nil), H[i]...)
			reg[i][i] += ridge
		}
		if inv := InvertSpd(reg); inv != nil {
			ok := true
			for i := range inv {
				if !(inv[i][i] > 0) {
					ok = false
				}
			}
			if ok {
				return inv
			}
		}
	}
	id := make([][]float64, d)
	for i := range id {
		id[i] = make([]float64, d)
		id[i][i] = 1
	}
	return id
}
