package sim

import "math"

// Key numbers derived from a solution or from the parameters alone (MODEL.md section 3).

// HerdImmunityThreshold is 1 - 1/R0: the immune fraction at which R_eff drops below 1 (0 when R0 <= 1).
func HerdImmunityThreshold(r0 float64) (float64, error) {
	if !finite(r0) || r0 < 0 {
		return 0, newParamError("r0", CodeOutOfRange, "R0 must be a finite non-negative number.")
	}
	if r0 <= 1 {
		return 0, nil
	}
	return 1 - 1/r0, nil
}

// FinalSizeFraction is the fraction ever infected: the positive root of z = 1 - exp(-R0 z), or 0 if R0 <= 1 (Newton from z = 1).
func FinalSizeFraction(r0 float64) (float64, error) {
	if !finite(r0) || r0 < 0 {
		return 0, newParamError("r0", CodeOutOfRange, "R0 must be a finite non-negative number.")
	}
	if r0 <= 1 {
		return 0, nil
	}
	z := 1.0
	for i := 0; i < 500; i++ {
		e := math.Exp(-r0 * z)
		g := 1 - e - z // g(z) = 1 - exp(-R0 z) - z
		dg := r0*e - 1 // g'(z)
		next := z - g/dg
		if math.Abs(next-z) < 1e-15 {
			return next, nil
		}
		z = next
	}
	return z, nil
}

// EarlyGrowthRate is the early exponential growth rate r (per day): SEIR positive eigenvalue, SIR beta - gamma.
func EarlyGrowthRate(model ModelKind, rates InternalParams) float64 {
	b, g := rates.BetaPerDay, rates.GammaPerDay
	if model == SIR || !rates.HasSigma {
		return b - g
	}
	s := rates.SigmaPerDay
	return (-(s + g) + math.Sqrt((s-g)*(s-g)+4*s*b)) / 2
}

// DoublingTime is ln(2)/r in days for r > 0; ok is false when the epidemic is not growing.
func DoublingTime(growthRate float64) (days float64, ok bool) {
	if growthRate > 0 {
		return math.Ln2 / growthRate, true
	}
	return 0, false
}

// HalvingTime is ln(2)/|r| in days for r < 0; ok is false otherwise.
func HalvingTime(growthRate float64) (days float64, ok bool) {
	if growthRate < 0 {
		return math.Ln2 / -growthRate, true
	}
	return 0, false
}

// Peak is the maximum of a curve and where it occurs.
type Peak struct {
	Day   float64
	Value float64
}

// PeakOf refines the grid maximum of a sampled curve with a parabola through the three points around it.
func PeakOf(times, values []float64) Peak {
	k := 0
	for i := 1; i < len(values); i++ {
		if values[i] > values[k] {
			k = i
		}
	}
	v1 := values[k]
	if k == 0 || k == len(values)-1 {
		return Peak{Day: times[k], Value: v1}
	}
	t0, t1, t2 := times[k-1], times[k], times[k+1]
	v0, v2 := values[k-1], values[k+1]
	// Vertex of the parabola through (t0,v0),(t1,v1),(t2,v2) (non-uniform spacing allowed).
	d1 := (v1 - v0) / (t1 - t0)
	d2 := (v2 - v1) / (t2 - t1)
	curvature := (d2 - d1) / (t2 - t0) // second divided difference
	if !(curvature < 0) {
		return Peak{Day: t1, Value: v1}
	}
	day := 0.5*(t0+t1) - d1/(2*curvature)
	value := v1 + d1*(day-t1) + curvature*(day-t1)*(day-t0)
	return Peak{Day: day, Value: math.Max(value, v1)}
}

// PeakInfectious is the peak of the I compartment and the day it occurs.
func PeakInfectious(t *Trajectory) Peak { return PeakOf(t.Times, t.I) }

// EffectiveR is R_eff = R0 * c(t) * (S + (1-e) V) / N at every output time.
func EffectiveR(t *Trajectory, r0, population, vaccineEfficacy float64, schedule []ScheduleSegment) []float64 {
	out := make([]float64, len(t.Times))
	for i := range out {
		c := ContactMultiplierAt(schedule, t.Times[i])
		susceptible := t.S[i] + (1-vaccineEfficacy)*t.V[i]
		out[i] = r0 * c * susceptible / population
	}
	return out
}

// IncidencePerDay is new infections per day between consecutive output times (length n - 1).
func IncidencePerDay(t *Trajectory) []float64 {
	n := len(t.Times) - 1
	if n < 0 {
		n = 0
	}
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		out[i] = (t.CumInfections[i+1] - t.CumInfections[i]) / (t.Times[i+1] - t.Times[i])
	}
	return out
}

// AttackRate is the fraction of the population ever infected by the end of the run.
func AttackRate(t *Trajectory, population float64) float64 {
	return t.CumInfections[len(t.CumInfections)-1] / population
}

// LogSlope is the least-squares slope of ln(values) against times over [tMin, tMax]; it needs at least two positive points.
func LogSlope(times, values []float64, tMin, tMax float64) (float64, error) {
	var n, sx, sy, sxx, sxy float64
	for i := range times {
		t, v := times[i], values[i]
		if t < tMin || t > tMax || !(v > 0) {
			continue
		}
		y := math.Log(v)
		n++
		sx += t
		sy += y
		sxx += t * t
		sxy += t * y
	}
	if n < 2 {
		return 0, newParamError("window", CodeOutOfRange, "Need at least two positive points to fit a growth rate.")
	}
	return (n*sxy - sx*sy) / (n*sxx - sx*sx), nil
}
