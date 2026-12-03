package sim

import (
	"context"
	"sync"
)

// Assembles the optimiser and the chains into one fit result. The app runs the chains on goroutines (RunFit);
// tests and scripts can run the same stages one after another (FitSeries).

// FitRunOptions controls a fit run.
type FitRunOptions struct {
	Seed     uint32 `json:"seed"`
	Restarts int    `json:"restarts"`
	Chains   int    `json:"chains"`
	BurnIn   int    `json:"burnIn"`
	// Iterations is the number of post-burn-in iterations per chain.
	Iterations int `json:"iterations"`
	Thin       int `json:"thin"`
}

// DefaultRun is the default run: 6 optimiser starts and 4 chains.
func DefaultRun() FitRunOptions {
	return FitRunOptions{Seed: 12345, Restarts: 6, Chains: 4, BurnIn: 2000, Iterations: 4000, Thin: 4}
}

// RunLengths are the three lengths offered by the UI.
var RunLengths = map[string]FitRunOptions{
	"quick":    {BurnIn: 150, Iterations: 300, Thin: 1},
	"standard": {BurnIn: 3000, Iterations: 6000, Thin: 6},
	"long":     {BurnIn: 6000, Iterations: 15000, Thin: 15},
}

// WithLength returns the default run with burn-in, iterations and thinning of the named length ("quick", "standard" or "long").
func (o FitRunOptions) WithLength(name string) FitRunOptions {
	l := RunLengths[name]
	o.BurnIn, o.Iterations, o.Thin = l.BurnIn, l.Iterations, l.Thin
	return o
}

// FitResult is a finished fit.
type FitResult struct {
	Defs   []ParamDef `json:"defs"`
	Config FitConfig  `json:"config"`
	// Map is the posterior mode in unbounded coordinates.
	Map         []float64          `json:"map"`
	Optim       MultiStartResult   `json:"optim"`
	Chains      []ChainResult      `json:"chains"`
	Diagnostics []ParamDiagnostics `json:"diagnostics"`
	Verdict     Verdict            `json:"verdict"`
	AcceptRates []float64          `json:"acceptRates"`
	// Draws are the pooled posterior draws (unbounded coordinates).
	Draws [][]float64 `json:"draws"`
	// Summaries are natural-scale summaries per parameter (median and central 95% interval; mean/sd on the natural scale).
	Summaries []ParamSummary           `json:"summaries"`
	Warnings  []IdentifiabilityWarning `json:"warnings"`
}

// OptimizeFit is stage 1: the posterior mode by multi-start Nelder-Mead on the negative log posterior.
func OptimizeFit(e *FitEvaluator, o FitRunOptions, onProgress func(done, total int)) (MultiStartResult, error) {
	starts := StartingPoints(e, o.Restarts, o.Seed)
	return MultiStart(
		func(u []float64) float64 { return -e.LogPosterior(u) },
		starts,
		NelderMeadOptions{MaxIterations: 1500, InitialStep: []float64{0.3}, XTolerance: 1e-6, FTolerance: 1e-8},
		onProgress,
	)
}

// SampleChain is stage 2 (one chain): Metropolis started over-dispersed around the mode, with a proposal shaped by the curvature there.
func SampleChain(e *FitEvaluator, mode []float64, chainIndex int, o FitRunOptions, onProgress func(done, total int)) (ChainResult, error) {
	negLogPost := func(u []float64) float64 { return -e.LogPosterior(u) }
	cov := CovarianceAtMode(negLogPost, mode, 0)
	sd := make([]float64, len(e.Defs))
	for i := range sd {
		sd[i] = 0.05
	}
	return RunChain(ChainOptions{
		LogPosterior: e.LogPosterior, Start: ChainStart(e, mode, chainIndex, o.Seed, cov),
		Iterations: o.Iterations, BurnIn: o.BurnIn, InitialSd: sd, Thin: o.Thin,
		Seed: o.Seed, ChainIndex: uint32(chainIndex), OnProgress: onProgress,
	})
}

// AssembleFit is stage 3: diagnostics, natural-scale summaries and identifiability warnings from finished chains.
func AssembleFit(e *FitEvaluator, optim MultiStartResult, chains []ChainResult) FitResult {
	defs := e.Defs
	cols := make([][][]float64, len(defs))
	diagnostics := make([]ParamDiagnostics, len(defs))
	for j, d := range defs {
		for _, c := range chains {
			cols[j] = append(cols[j], c.Column(j))
		}
		diagnostics[j] = ParamDiagnostics{Name: d.Label, Rhat: SplitRhat(cols[j]), Ess: EffectiveSampleSize(cols[j])}
	}
	acceptRates := make([]float64, len(chains))
	for i, c := range chains {
		acceptRates[i] = c.AcceptRatePost
	}
	var draws [][]float64
	for _, c := range chains {
		for r := 0; r < len(c.LogPosterior); r++ {
			draws = append(draws, append([]float64(nil), c.Samples[r*c.Dim:(r+1)*c.Dim]...))
		}
	}
	summaries := make([]ParamSummary, len(defs))
	for j, d := range defs {
		natural := make([][]float64, len(cols[j]))
		for k, col := range cols[j] {
			natural[k] = make([]float64, len(col))
			for i, u := range col {
				natural[k][i] = ToNaturalValue(d, u)
			}
		}
		summaries[j] = Summarize(natural)
	}
	return FitResult{
		Defs: defs, Config: e.Config, Map: optim.Best.X, Optim: optim, Chains: chains, Diagnostics: diagnostics,
		Verdict: ConvergenceVerdict(diagnostics, acceptRates), AcceptRates: acceptRates, Draws: draws,
		Summaries: summaries, Warnings: IdentifiabilityWarnings(defs, draws),
	}
}

// FitSeries runs the whole fit sequentially (tests and scripts).
func FitSeries(c FitConfig, s ObservedSeries, o FitRunOptions) (FitResult, error) {
	e := NewFitEvaluator(c, s)
	optim, err := OptimizeFit(e, o, nil)
	if err != nil {
		return FitResult{}, err
	}
	chains := make([]ChainResult, o.Chains)
	for i := range chains {
		if chains[i], err = SampleChain(e, optim.Best.X, i, o, nil); err != nil {
			return FitResult{}, err
		}
	}
	return AssembleFit(e, optim, chains), nil
}

// RunFit runs the whole fit with the chains on separate goroutines. The result equals FitSeries exactly.
// onProgress receives the overall fraction (0 to 1) and a stage description; calls never overlap. Cancel the context to stop early.
func RunFit(ctx context.Context, c FitConfig, s ObservedSeries, o FitRunOptions, onProgress func(fraction float64, stage string)) (FitResult, error) {
	e := NewFitEvaluator(c, s)
	report := func(f float64, stage string) {
		if onProgress != nil {
			onProgress(f, stage)
		}
	}
	const optimShare = 0.1 // the optimiser is a small part of the work
	report(0, "Finding the best-fitting values")
	optim, err := OptimizeFit(e, o, func(done, total int) {
		report(optimShare*float64(done)/float64(total), "Finding the best-fitting values")
	})
	if err != nil {
		return FitResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return FitResult{}, err
	}
	chains := make([]ChainResult, o.Chains)
	errs := make([]error, o.Chains)
	progress := make([]float64, o.Chains)
	var mu sync.Mutex
	var wg sync.WaitGroup
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	for i := 0; i < o.Chains; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			chains[i], errs[i] = sampleChainCancellable(cctx, e, optim.Best.X, i, o, func(done, total int) {
				mu.Lock()
				progress[i] = float64(done) / float64(total)
				sum := 0.0
				for _, p := range progress {
					sum += p
				}
				// Reported under the lock, so callbacks never run at the same time and the fraction never goes backwards.
				report(optimShare+(1-optimShare)*sum/float64(o.Chains), "Sampling the posterior")
				mu.Unlock()
			})
			if errs[i] != nil {
				cancel()
			}
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return FitResult{}, ctxErr
			}
			return FitResult{}, err
		}
	}
	report(1, "Checking convergence")
	return AssembleFit(e, optim, chains), nil
}

// stopped is the panic value a chain uses to unwind when its context is cancelled (recovered in sampleChainCancellable).
type stopped struct{ err error }

func (s stopped) Error() string { return s.err.Error() }

// sampleChainCancellable is SampleChain that stops early when ctx is cancelled (checked at every progress report, about every 200 iterations).
func sampleChainCancellable(ctx context.Context, e *FitEvaluator, mode []float64, chainIndex int, o FitRunOptions, onProgress func(done, total int)) (res ChainResult, err error) {
	defer func() {
		if r := recover(); r != nil {
			if s, ok := r.(stopped); ok {
				err = s.err
				return
			}
			panic(r)
		}
	}()
	return SampleChain(e, mode, chainIndex, o, func(done, total int) {
		if cerr := ctx.Err(); cerr != nil {
			panic(stopped{cerr})
		}
		onProgress(done, total)
	})
}

// ModeParams is the natural parameters at the posterior mode.
func (r FitResult) ModeParams() NaturalParams {
	return NaturalFromU(r.Config, r.Defs, r.Map)
}
