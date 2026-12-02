package sim

import (
	"fmt"
	"math"
	"sort"
)

// Classical fixed-step Runge-Kutta 4 (RK4) with exact stepping onto intervention boundaries and output times.
//
//	y_{n+1} = y_n + (h/6) (k1 + 2 k2 + 2 k3 + k4)
//
// Parameters are constant inside each segment, so f does not depend on t explicitly (autonomous system).

// Rk4Workspace holds scratch arrays reused by every step so the inner loop allocates nothing.
type Rk4Workspace struct {
	k1, k2, k3, k4, tmp State
}

// Rk4Step advances y in place by one RK4 step of size h.
func Rk4Step(f Rhs, y *State, h float64, ws *Rk4Workspace) {
	f(y, &ws.k1)
	for i := 0; i < StateSize; i++ {
		ws.tmp[i] = y[i] + 0.5*h*ws.k1[i]
	}
	f(&ws.tmp, &ws.k2)
	for i := 0; i < StateSize; i++ {
		ws.tmp[i] = y[i] + 0.5*h*ws.k2[i]
	}
	f(&ws.tmp, &ws.k3)
	for i := 0; i < StateSize; i++ {
		ws.tmp[i] = y[i] + h*ws.k3[i]
	}
	f(&ws.tmp, &ws.k4)
	for i := 0; i < StateSize; i++ {
		y[i] = y[i] + (h/6)*(ws.k1[i]+2*ws.k2[i]+2*ws.k3[i]+ws.k4[i])
	}
}

// Rk4Advance advances y in place over duration using steps equal RK4 steps (used directly by the convergence-order test).
func Rk4Advance(f Rhs, y *State, duration float64, steps int, ws *Rk4Workspace) {
	h := duration / float64(steps)
	for s := 0; s < steps; s++ {
		Rk4Step(f, y, h, ws)
	}
}

// DefaultMaxStep is the largest step we allow: 0.1 day, and at most 0.02/fastest-rate so that (rate * h) <= 0.02.
func DefaultMaxStep(fastestRatePerDay float64) float64 {
	if fastestRatePerDay > 0 {
		return math.Min(0.1, 0.02/fastestRatePerDay)
	}
	return 0.1
}

// UniformGrid returns output times 0, step, 2*step, ... always ending exactly at horizonDays.
func UniformGrid(horizonDays, stepDays float64) []float64 {
	n := int(math.Floor(horizonDays/stepDays + 1e-9))
	times := make([]float64, 0, n+2)
	for k := 0; k <= n; k++ {
		times = append(times, float64(k)*stepDays)
	}
	if horizonDays-times[len(times)-1] > 1e-9 {
		times = append(times, horizonDays)
	} else {
		times[len(times)-1] = horizonDays
	}
	return times
}

// DailyGrid is UniformGrid with a one-day step.
func DailyGrid(horizonDays float64) []float64 { return UniformGrid(horizonDays, 1) }

// IntegrateOptions describes one deterministic solve.
type IntegrateOptions struct {
	Model           ModelKind
	Rates           InternalParams
	Population      float64
	InitialInfected float64
	VaccineEfficacy float64
	Schedule        []ScheduleSegment
	HorizonDays     float64
	// OutputTimes are increasing times in [0, HorizonDays] starting at 0; nil means daily.
	OutputTimes []float64
	// MaxStep overrides the largest internal step in days; 0 means DefaultMaxStep.
	MaxStep float64
}

// IntegrationStats counts the work done.
type IntegrationStats struct {
	Steps         int
	ClampedValues int
}

const (
	knotTolerance = 1e-9
	// A compartment may dip below zero by this fraction of N from roundoff; it is then reset to 0. Anything lower is an error.
	negativeTolerance = 1e-9
)

// BuildKnots returns the time points the integrator must land on (all output times plus every segment boundary).
// Output times within 1e-9 of a boundary snap onto it; the snapped output times are returned too.
func BuildKnots(outputTimes []float64, schedule []ScheduleSegment, horizonDays float64) (knots, snapped []float64, err error) {
	boundaries := make([]float64, 0, len(schedule)+1)
	for _, s := range schedule {
		boundaries = append(boundaries, s.StartDay)
	}
	boundaries = append(boundaries, horizonDays)
	snapped = make([]float64, len(outputTimes))
	for i, t := range outputTimes {
		snapped[i] = t
		for _, b := range boundaries {
			if math.Abs(b-t) < knotTolerance {
				snapped[i] = b
				break
			}
		}
	}
	all := append(append([]float64{}, snapped...), boundaries...)
	sort.Float64s(all)
	knots = all[:1]
	for _, v := range all[1:] {
		if v != knots[len(knots)-1] {
			knots = append(knots, v)
		}
	}
	if knots[len(knots)-1] > horizonDays+knotTolerance {
		return nil, nil, newParamError("outputTimes", CodeBadInterval, "Output times exceed the horizon.")
	}
	return knots, snapped, nil
}

// Integrate solves the chosen model over [0, horizon], landing exactly on every intervention boundary and output time.
func Integrate(opts IntegrateOptions) (Trajectory, IntegrationStats, error) {
	var stats IntegrationStats
	outputTimes := opts.OutputTimes
	if outputTimes == nil {
		outputTimes = DailyGrid(opts.HorizonDays)
	}
	if len(outputTimes) == 0 || outputTimes[0] != 0 {
		return Trajectory{}, stats, newParamError("outputTimes", CodeBadInterval, "Output times must start at 0.")
	}
	for i := 1; i < len(outputTimes); i++ {
		if !(outputTimes[i] > outputTimes[i-1]) {
			return Trajectory{}, stats, newParamError("outputTimes", CodeBadInterval, "Output times must be strictly increasing.")
		}
	}
	maxVaccination := 0.0
	for _, s := range opts.Schedule {
		maxVaccination = math.Max(maxVaccination, s.VaccinationRatePerDay)
	}
	hMax := opts.MaxStep
	if hMax == 0 {
		vax := 0.0
		if opts.Model == SEIRV {
			vax = maxVaccination
		}
		hMax = DefaultMaxStep(FastestRate(opts.Rates, vax))
	}
	if !(hMax > 0) {
		return Trajectory{}, stats, newParamError("maxStep", CodeOutOfRange, "maxStep must be positive.")
	}
	knots, snapped, err := BuildKnots(outputTimes, opts.Schedule, opts.HorizonDays)
	if err != nil {
		return Trajectory{}, stats, err
	}
	outputSet := make(map[float64]struct{}, len(snapped))
	for _, t := range snapped {
		outputSet[t] = struct{}{}
	}
	rhsBySegment := make([]Rhs, len(opts.Schedule))
	for i, s := range opts.Schedule {
		rhsBySegment[i] = MakeRhs(opts.Model, opts.Rates, opts.Population, opts.VaccineEfficacy, s.ContactMultiplier, s.VaccinationRatePerDay)
	}
	y := InitialState(opts.Population, opts.InitialInfected)
	var ws Rk4Workspace
	m := len(outputTimes)
	out := Trajectory{
		Times: snapped,
		S:     make([]float64, m), E: make([]float64, m), I: make([]float64, m), R: make([]float64, m), V: make([]float64, m),
		CumInfections: make([]float64, m), CumOnsets: make([]float64, m), CumVaccinated: make([]float64, m),
	}
	row := 0
	record := func() {
		out.S[row], out.E[row], out.I[row], out.R[row], out.V[row] = y[idxS], y[idxE], y[idxI], y[idxR], y[idxV]
		out.CumInfections[row], out.CumOnsets[row], out.CumVaccinated[row] = y[idxCumInf], y[idxOnset], y[idxCumVax]
		row++
	}
	record() // t = 0
	tol := negativeTolerance * opts.Population
	for k := 0; k+1 < len(knots); k++ {
		ta, tb := knots[k], knots[k+1]
		si := SegmentIndexAt(opts.Schedule, 0.5*(ta+tb))
		if si < 0 {
			return Trajectory{}, stats, newParamError("schedule", CodeBadInterval, "Empty schedule.")
		}
		rhs := rhsBySegment[si]
		n := int(math.Max(1, math.Ceil((tb-ta)/hMax-1e-9))) // equal sub-steps no larger than hMax, ending exactly at tb
		h := (tb - ta) / float64(n)
		for s := 0; s < n; s++ {
			Rk4Step(rhs, &y, h, &ws)
			stats.Steps++
			for i := 0; i < StateSize; i++ {
				v := y[i]
				if math.IsNaN(v) || math.IsInf(v, 0) {
					return Trajectory{}, stats, &NumericalError{Message: fmt.Sprintf("Non-finite value in state %d at t=%v.", i, ta+float64(s+1)*h)}
				}
				if v < 0 {
					if v < -tol {
						return Trajectory{}, stats, &NumericalError{Message: fmt.Sprintf("State %d went negative (%v) at t=%v; parameters may be too stiff.", i, v, ta+float64(s+1)*h)}
					}
					y[i] = 0 // roundoff-level negative value: reset to zero
					stats.ClampedValues++
				}
			}
		}
		if _, ok := outputSet[tb]; ok {
			record()
		}
	}
	if row != m {
		return Trajectory{}, stats, &NumericalError{Message: "Internal error: output grid was not fully recorded."}
	}
	return out, stats, nil
}
