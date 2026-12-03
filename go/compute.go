package main

import (
	"context"
	"math"
	"strconv"
	"sync"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/reeper316099/outbreakscope/internal/sim"
)

// Compute is what the page calls for the heavy work: stochastic ensembles and fits run in Go on goroutines instead of web workers.
// Replies use the same shapes the TypeScript user interface already expects. Every request is validated here.
type Compute struct {
	app  *App
	mu   sync.Mutex
	jobs map[int]context.CancelFunc
}

// optionalFloat is a number that may be infinite or undefined, which JSON cannot carry; those are sent as null.
type optionalFloat float64

// MarshalJSON writes null for NaN and infinities.
func (f optionalFloat) MarshalJSON() ([]byte, error) {
	v := float64(f)
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return []byte("null"), nil
	}
	return strconv.AppendFloat(nil, v, 'g', -1, 64), nil
}

// EnsembleReply is the outcome of an ensemble run.
type EnsembleReply struct {
	Status        string    `json:"status"` // done, cancelled or error
	Message       string    `json:"message"`
	Method        string    `json:"method"`
	Times         []float64 `json:"times"`
	I             []float64 `json:"I"`
	CumInfections []float64 `json:"cumInfections"`
	Major         []int     `json:"major"`
	Extinct       []int     `json:"extinct"`
}

// OptimRun is one Nelder-Mead result.
type OptimRun struct {
	X           []float64     `json:"x"`
	Value       optionalFloat `json:"value"`
	Iterations  int           `json:"iterations"`
	Evaluations int           `json:"evaluations"`
	Converged   bool          `json:"converged"`
}

// Optim is the multi-start optimiser report.
type Optim struct {
	Best           OptimRun   `json:"best"`
	All            []OptimRun `json:"all"`
	Agreeing       int        `json:"agreeing"`
	AgreeTolerance float64    `json:"agreeTolerance"`
	Reliable       bool       `json:"reliable"`
}

// Chain is one Metropolis chain.
type Chain struct {
	Dim                  int           `json:"dim"`
	Samples              []float64     `json:"samples"`
	LogPosterior         []float64     `json:"logPosterior"`
	AcceptRateBurnIn     optionalFloat `json:"acceptRateBurnIn"`
	AcceptRatePost       optionalFloat `json:"acceptRatePost"`
	AdaptationIterations []int         `json:"adaptationIterations"`
}

// FitReply is the outcome of a fit: the optimiser report and the chains (the page computes diagnostics from them as before).
type FitReply struct {
	Status  string  `json:"status"`
	Message string  `json:"message"`
	Optim   *Optim  `json:"optim"`
	Chains  []Chain `json:"chains"`
}

// begin registers a cancellable job.
func (c *Compute) begin(id int) (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	c.mu.Lock()
	if c.jobs == nil {
		c.jobs = map[int]context.CancelFunc{}
	}
	c.jobs[id] = cancel
	c.mu.Unlock()
	return ctx, func() {
		cancel()
		c.mu.Lock()
		delete(c.jobs, id)
		c.mu.Unlock()
	}
}

// Cancel stops a running job.
func (c *Compute) Cancel(id int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cancel, ok := c.jobs[id]; ok {
		cancel()
	}
}

// progress tells the page how far a job is.
func (c *Compute) progress(id int, fraction float64) {
	if c.app.ctx != nil {
		wailsruntime.EventsEmit(c.app.ctx, "job:progress", id, fraction)
	}
}

// RunEnsemble runs the scenario's stochastic realizations on all CPU cores.
func (c *Compute) RunEnsemble(id int, scenario sim.Scenario) EnsembleReply {
	fail := func(msg string) EnsembleReply { return EnsembleReply{Status: "error", Message: msg} }
	if issues := sim.ValidateScenario(scenario); len(issues) > 0 {
		return fail(issues[0].Message)
	}
	if scenario.EnsembleSize < 1 || scenario.EnsembleSize > 1000 {
		return fail("The number of runs must be between 1 and 1000.")
	}
	ctx, done := c.begin(id)
	defer done()
	res, err := sim.RunEnsemble(ctx, scenario, 0, func(n, total int) { c.progress(id, float64(n)/float64(total)) })
	if ctx.Err() != nil {
		return EnsembleReply{Status: "cancelled"}
	}
	if err != nil {
		return fail(err.Error())
	}
	d := res.Data
	reply := EnsembleReply{Status: "done", Method: string(res.Method), Times: d.Times, I: d.I, CumInfections: d.CumInfections, Major: make([]int, d.Count), Extinct: make([]int, d.Count)}
	for i := 0; i < d.Count; i++ {
		reply.Major[i], reply.Extinct[i] = int(d.Major[i]), int(d.Extinct[i])
	}
	return reply
}

// fitLimitsOK bounds what one request may ask for.
func fitLimitsOK(config sim.FitConfig, series sim.ObservedSeries, o sim.FitRunOptions) bool {
	n := len(series.Counts)
	return (config.Model == sim.SIR || config.Model == sim.SEIR) && (config.Likelihood == sim.Poisson || config.Likelihood == sim.NegBin) &&
		config.Population >= 1 && config.Population <= 1e10 && config.ReportingDelayDays >= 0 && config.ReportingDelayDays <= 14 &&
		n >= 1 && n <= 5000 && len(series.EndDays) == n && (series.IntervalDays == 1 || series.IntervalDays == 7) && series.EndDays[n-1] <= 40000 &&
		o.Restarts >= 1 && o.Restarts <= 20 && o.Chains >= 1 && o.Chains <= 8 && o.BurnIn >= 0 && o.BurnIn <= 20000 &&
		o.Iterations >= 1 && o.Iterations <= 50000 && o.Thin >= 1 && o.Thin <= o.Iterations
}

// optimRun converts one optimiser result.
func optimRun(r sim.NelderMeadResult) OptimRun {
	return OptimRun{X: r.X, Value: optionalFloat(r.Value), Iterations: r.Iterations, Evaluations: r.Evaluations, Converged: r.Converged}
}

// RunFit finds the best fit and samples the posterior with the chains on goroutines.
func (c *Compute) RunFit(id int, config sim.FitConfig, series sim.ObservedSeries, options sim.FitRunOptions) (reply FitReply) {
	if !fitLimitsOK(config, series, options) {
		return FitReply{Status: "error", Message: "The fit request is outside the supported limits."}
	}
	ctx, done := c.begin(id)
	defer done()
	defer func() { // a bad prior (for example a negative Beta parameter) must not take the app down
		if r := recover(); r != nil {
			reply = FitReply{Status: "error", Message: "The fit could not run with these settings."}
		}
	}()
	res, err := sim.RunFit(ctx, config, series, options, func(f float64, _ string) { c.progress(id, f) })
	if ctx.Err() != nil {
		return FitReply{Status: "cancelled"}
	}
	if err != nil {
		return FitReply{Status: "error", Message: err.Error()}
	}
	o := &Optim{Best: optimRun(res.Optim.Best), Agreeing: res.Optim.Agreeing, AgreeTolerance: res.Optim.AgreeTolerance, Reliable: res.Optim.Reliable}
	for _, r := range res.Optim.All {
		o.All = append(o.All, optimRun(r))
	}
	reply = FitReply{Status: "done", Optim: o}
	for _, ch := range res.Chains {
		adapt := ch.AdaptationIterations
		if adapt == nil {
			adapt = []int{}
		}
		reply.Chains = append(reply.Chains, Chain{Dim: ch.Dim, Samples: ch.Samples, LogPosterior: ch.LogPosterior,
			AcceptRateBurnIn: optionalFloat(ch.AcceptRateBurnIn), AcceptRatePost: optionalFloat(ch.AcceptRatePost), AdaptationIterations: adapt})
	}
	return reply
}
