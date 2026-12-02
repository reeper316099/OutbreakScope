package sim

import (
	"fmt"
	"math"
	"strconv"
)

// MaxRatePerDay is the fastest allowed rate (per day). RK4 stays accurate with step <= 0.1/rate; beyond this we refuse (too stiff).
const MaxRatePerDay = 20.0

// Limits for user-supplied values.
var (
	limitR0         = [2]float64{0, 50}
	limitDays       = [2]float64{0.05, 365}
	limitPopulation = [2]float64{1, 1e10}
	limitHorizon    = [2]float64{1, 3650}
)

// jsNum formats a number the way the web UI shows it (no exponent for ordinary sizes).
func jsNum(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// finite reports whether v is a usable number.
func finite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// checkRange adds an issue if value is not a finite number inside [min, max].
func checkRange(field string, value, min, max float64, issues *[]*ParamError) {
	if !finite(value) {
		*issues = append(*issues, newParamError(field, CodeNotANumber, field+" must be a finite number."))
	} else if value < min || value > max {
		*issues = append(*issues, newParamError(field, CodeOutOfRange,
			fmt.Sprintf("%s must be between %s and %s (got %s).", field, jsNum(min), jsNum(max), jsNum(value))))
	}
}

// ValidateUserParams returns every problem with the parameters (empty = valid). It never panics; the UI uses it for inline messages.
func ValidateUserParams(p UserParams) []*ParamError {
	var issues []*ParamError
	checkRange("r0", p.R0, limitR0[0], limitR0[1], &issues)
	checkRange("infectiousDays", p.InfectiousDays, limitDays[0], limitDays[1], &issues)
	if p.Model != SIR {
		checkRange("incubationDays", p.IncubationDays, limitDays[0], limitDays[1], &issues)
	}
	checkRange("population", p.Population, limitPopulation[0], limitPopulation[1], &issues)
	checkRange("horizonDays", p.HorizonDays, limitHorizon[0], limitHorizon[1], &issues)
	checkRange("vaccineEfficacy", p.VaccineEfficacy, 0, 1, &issues)
	// Zero initial infected is rejected on purpose: with nobody infectious nothing can happen, so it is almost surely a mistake.
	switch {
	case !finite(p.InitialInfected):
		issues = append(issues, newParamError("initialInfected", CodeNotANumber, "initialInfected must be a finite number."))
	case p.InitialInfected <= 0:
		issues = append(issues, newParamError("initialInfected", CodeOutOfRange,
			"initialInfected must be greater than 0: an outbreak needs at least one infectious person."))
	case finite(p.Population) && p.InitialInfected > p.Population:
		issues = append(issues, newParamError("initialInfected", CodeOutOfRange, "initialInfected cannot exceed the population."))
	}
	if len(issues) == 0 {
		rates := toInternal(p)
		fastest := math.Max(rates.BetaPerDay, math.Max(rates.GammaPerDay, rates.SigmaOrZero()))
		if fastest > MaxRatePerDay {
			issues = append(issues, newParamError("r0", CodeTooStiff,
				fmt.Sprintf("This combination implies a rate of %.1f per day (limit %s); shorten R0 or lengthen the periods.", fastest, jsNum(MaxRatePerDay))))
		}
	}
	return issues
}

// toInternal converts already-valid user parameters to internal rates: gamma = 1/T_inf, sigma = 1/T_inc, beta = R0*gamma.
func toInternal(p UserParams) InternalParams {
	gamma := 1 / p.InfectiousDays
	out := InternalParams{GammaPerDay: gamma, BetaPerDay: p.R0 * gamma} // beta = R0 * gamma (MODEL.md section 1)
	if p.Model != SIR {
		out.HasSigma = true
		out.SigmaPerDay = 1 / p.IncubationDays
	}
	return out
}

// UserToInternal validates then converts user-facing parameters to internal per-day rates; the error is the first *ParamError.
func UserToInternal(p UserParams) (InternalParams, error) {
	if issues := ValidateUserParams(p); len(issues) > 0 {
		return InternalParams{}, issues[0]
	}
	return toInternal(p), nil
}

// InternalToUser is the inverse conversion: internal rates back to R0 and day counts (incubation is 0 with ok=false for SIR).
func InternalToUser(rates InternalParams) (r0, incubationDays, infectiousDays float64, hasIncubation bool) {
	r0 = rates.BetaPerDay / rates.GammaPerDay
	infectiousDays = 1 / rates.GammaPerDay
	if rates.HasSigma {
		return r0, 1 / rates.SigmaPerDay, infectiousDays, true
	}
	return r0, 0, infectiousDays, false
}

// FastestRate is the largest rate in the system (per day), including the vaccination rate; it sets the integrator step size.
func FastestRate(rates InternalParams, maxVaccinationRate float64) float64 {
	return math.Max(math.Max(rates.BetaPerDay, rates.GammaPerDay), math.Max(rates.SigmaOrZero(), maxVaccinationRate))
}
