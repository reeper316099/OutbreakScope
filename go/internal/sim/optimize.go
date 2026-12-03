package sim

import (
	"math"
	"sort"
)

// Nelder-Mead simplex optimiser (derivative-free) with multi-start restarts and a convergence report.
// Bounds are handled by the caller through variable transformations (log for positive values, logit for (0,1)).

// NelderMeadOptions tunes the optimiser; zero values mean the defaults.
type NelderMeadOptions struct {
	MaxIterations int     // default 200 * dimension
	XTolerance    float64 // stop when the simplex is smaller than this in every coordinate... (default 1e-8)
	FTolerance    float64 // ...and the function values differ by less than this (default 1e-10)
	// InitialStep is the size of the initial simplex edges: empty means 0.1, one value is used for every coordinate, otherwise one per coordinate.
	InitialStep []float64
}

// NelderMeadResult is the outcome of one optimisation run.
type NelderMeadResult struct {
	X           []float64
	Value       float64
	Iterations  int
	Evaluations int
	Converged   bool
}

// vertex is one simplex point.
type vertex struct {
	x []float64
	v float64
}

// cleanValue treats NaN as +Infinity so a bad evaluation is simply the worst point.
func cleanValue(v float64) float64 {
	if math.IsNaN(v) {
		return math.Inf(1)
	}
	return v
}

// NelderMead minimises f starting from x0 (standard coefficients: reflect 1, expand 2, contract 1/2, shrink 1/2).
func NelderMead(f func(x []float64) float64, x0 []float64, opts NelderMeadOptions) NelderMeadResult {
	n := len(x0)
	maxIter := opts.MaxIterations
	if maxIter == 0 {
		maxIter = 200 * n
	}
	xTol, fTol := opts.XTolerance, opts.FTolerance
	if xTol == 0 {
		xTol = 1e-8
	}
	if fTol == 0 {
		fTol = 1e-10
	}
	evaluations := 0
	ev := func(x []float64) float64 {
		evaluations++
		return cleanValue(f(x))
	}
	first := append([]float64(nil), x0...)
	simplex := []vertex{{x: first, v: ev(first)}}
	for i := 0; i < n; i++ {
		step := 0.1
		switch {
		case len(opts.InitialStep) == 1:
			step = opts.InitialStep[0]
		case len(opts.InitialStep) > 1 && i < len(opts.InitialStep):
			step = opts.InitialStep[i]
		}
		x := append([]float64(nil), x0...)
		if step == 0 {
			step = 0.1
		}
		x[i] += step
		simplex = append(simplex, vertex{x: x, v: ev(x)})
	}
	less := func(i, j int) bool { return simplex[i].v < simplex[j].v }
	iterations := 0
	converged := false
	for iterations < maxIter {
		sort.SliceStable(simplex, less)
		best, worst, secondWorst := simplex[0], simplex[n], simplex[n-1]
		spreadX := 0.0
		for i := 1; i <= n; i++ {
			for j := 0; j < n; j++ {
				spreadX = math.Max(spreadX, math.Abs(simplex[i].x[j]-best.x[j]))
			}
		}
		spreadF := math.Abs(worst.v - best.v)
		if spreadX < xTol && (spreadF < fTol || math.IsInf(spreadF, 0) || math.IsNaN(spreadF)) {
			converged = true
			break
		}
		iterations++
		centroid := make([]float64, n)
		for i := 0; i < n; i++ {
			for j := 0; j < n; j++ {
				centroid[j] += simplex[i].x[j] / float64(n)
			}
		}
		along := func(t float64) []float64 {
			out := make([]float64, n)
			for j, c := range centroid {
				out[j] = c + t*(c-worst.x[j])
			}
			return out
		}
		xr := along(1)
		fr := ev(xr)
		switch {
		case fr < best.v:
			xe := along(2)
			fe := ev(xe)
			if fe < fr {
				simplex[n] = vertex{xe, fe}
			} else {
				simplex[n] = vertex{xr, fr}
			}
		case fr < secondWorst.v:
			simplex[n] = vertex{xr, fr}
		default:
			outside := fr < worst.v
			t := -0.5
			limit := worst.v
			if outside {
				t, limit = 0.5, fr
			}
			xc := along(t)
			fc := ev(xc)
			if fc < limit {
				simplex[n] = vertex{xc, fc}
			} else {
				for i := 1; i <= n; i++ {
					x := make([]float64, n)
					for j, xj := range simplex[i].x {
						x[j] = best.x[j] + 0.5*(xj-best.x[j])
					}
					simplex[i] = vertex{x, ev(x)}
				}
			}
		}
	}
	sort.SliceStable(simplex, less)
	return NelderMeadResult{X: simplex[0].x, Value: simplex[0].v, Iterations: iterations, Evaluations: evaluations, Converged: converged}
}

// MultiStartResult is the outcome of several Nelder-Mead runs.
type MultiStartResult struct {
	Best NelderMeadResult
	All  []NelderMeadResult
	// Agreeing is how many starts ended within AgreeTolerance of the best value (more = more trustworthy optimum).
	Agreeing       int
	AgreeTolerance float64
	// Reliable is true if the best run converged and at least two starts agree on the optimum.
	Reliable bool
}

// MultiStart runs Nelder-Mead from several starting points, then once more from the best point, and reports how well the runs agree.
// onProgress (optional) receives (done, total).
func MultiStart(f func(x []float64) float64, starts [][]float64, opts NelderMeadOptions, onProgress func(done, total int)) (MultiStartResult, error) {
	const agreeTolerance = 0.05
	if len(starts) == 0 {
		return MultiStartResult{}, newParamError("starts", CodeOutOfRange, "multiStart needs at least one starting point")
	}
	all := make([]NelderMeadResult, 0, len(starts))
	for i, s := range starts {
		all = append(all, NelderMead(f, s, opts))
		if onProgress != nil {
			onProgress(i+1, len(starts)+1)
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Value < all[j].Value })
	first := all[0]
	polishOpts := opts
	polishOpts.InitialStep = []float64{0.02}
	polished := NelderMead(f, first.X, polishOpts)
	if onProgress != nil {
		onProgress(len(starts)+1, len(starts)+1)
	}
	best := first
	if polished.Value <= first.Value {
		best = polished
	}
	agreeing := 0
	for _, r := range all {
		if !math.IsInf(r.Value, 0) && !math.IsNaN(r.Value) && math.Abs(r.Value-best.Value) <= agreeTolerance {
			agreeing++
		}
	}
	return MultiStartResult{Best: best, All: all, Agreeing: agreeing, AgreeTolerance: agreeTolerance, Reliable: best.Converged && agreeing >= 2}, nil
}
