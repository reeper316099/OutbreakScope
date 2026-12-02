package sim

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// GrowthWindow is the first and last day R_eff > 1.
type GrowthWindow struct {
	StartDay float64 `json:"startDay"`
	EndDay   float64 `json:"endDay"`
}

// KeyNumbers are the headline results of a scenario.
type KeyNumbers struct {
	// PeakInfectious is the peak count in the I compartment, and PeakDay the day it occurs.
	PeakInfectious float64 `json:"peakInfectious"`
	PeakDay        float64 `json:"peakDay"`
	// AttackRate is the fraction of the population ever infected by the end of the window.
	AttackRate float64 `json:"attackRate"`
	// StillOngoing is true if infections are still active (I + E above 0.1% of the peak) at the end, so the attack rate is not final yet.
	StillOngoing          bool    `json:"stillOngoing"`
	HerdImmunityThreshold float64 `json:"herdImmunityThreshold"`
	// GrowthRate is the early growth rate per day (valid with no interventions, S ~ N).
	GrowthRate       float64  `json:"growthRate"`
	DoublingTimeDays *float64 `json:"doublingTimeDays"`
	HalvingTimeDays  *float64 `json:"halvingTimeDays"`
	R0               float64  `json:"r0"`
	// ReffStart and ReffEnd are R_eff at day 0 and at the end of the window.
	ReffStart float64 `json:"reffStart"`
	ReffEnd   float64 `json:"reffEnd"`
	// TotalVaccinated is the total doses given to susceptibles (SEIR+V only).
	TotalVaccinated float64       `json:"totalVaccinated"`
	GrowthWindow    *GrowthWindow `json:"growthWindow"`
	// AnalyticFinalSize is the final size of a plain outbreak with the same R0 (no interventions or vaccination).
	AnalyticFinalSize float64 `json:"analyticFinalSize"`
}

// ScenarioResult is a solved scenario.
type ScenarioResult struct {
	Scenario   Scenario   `json:"scenario"`
	Trajectory Trajectory `json:"trajectory"`
	// Incidence is new infections per day between consecutive output times (length = times - 1).
	Incidence []float64  `json:"incidence"`
	Reff      []float64  `json:"reff"`
	Numbers   KeyNumbers `json:"numbers"`
}

// Outcome is either a result or the validation issues that prevented it.
type Outcome struct {
	Result *ScenarioResult `json:"result"`
	Issues []*ParamError   `json:"issues"`
}

// ValidateScenario collects every validation problem for a scenario (empty = fine).
func ValidateScenario(s Scenario) []*ParamError {
	issues := ValidateUserParams(s.Params)
	return append(issues, ValidateInterventions(s.Interventions, s.Params.Model, s.Params.HorizonDays)...)
}

// RunScenario validates and solves the scenario deterministically on a daily grid. Bad input is reported in
// Outcome.Issues; the error is non-nil only if the integration itself failed.
func RunScenario(s Scenario) (Outcome, error) {
	if issues := ValidateScenario(s); len(issues) > 0 {
		return Outcome{Issues: issues}, nil
	}
	p := s.Params
	rates, err := UserToInternal(p)
	if err != nil {
		return Outcome{}, err
	}
	schedule := BuildSchedule(s.Interventions, p.HorizonDays)
	traj, _, err := Integrate(IntegrateOptions{
		Model: p.Model, Rates: rates, Population: p.Population, InitialInfected: p.InitialInfected,
		VaccineEfficacy: p.VaccineEfficacy, Schedule: schedule, HorizonDays: p.HorizonDays,
		OutputTimes: DailyGrid(p.HorizonDays),
	})
	if err != nil {
		return Outcome{}, err
	}
	efficacy := 0.0
	if p.Model == SEIRV {
		efficacy = p.VaccineEfficacy
	}
	reff := EffectiveR(&traj, p.R0, p.Population, efficacy, schedule)
	peak := PeakInfectious(&traj)
	last := len(traj.Times) - 1
	growth := EarlyGrowthRate(p.Model, rates)
	first, lastAbove := -1, -1
	for i, r := range reff {
		if r > 1 {
			if first < 0 {
				first = i
			}
			lastAbove = i
		}
	}
	active := traj.I[last] + traj.E[last]
	herd, err := HerdImmunityThreshold(p.R0)
	if err != nil {
		return Outcome{}, err
	}
	final, err := FinalSizeFraction(p.R0)
	if err != nil {
		return Outcome{}, err
	}
	numbers := KeyNumbers{
		PeakInfectious:        peak.Value,
		PeakDay:               peak.Day,
		AttackRate:            traj.CumInfections[last] / p.Population,
		StillOngoing:          active > 0.001*peak.Value,
		HerdImmunityThreshold: herd,
		GrowthRate:            growth,
		R0:                    p.R0,
		ReffStart:             reff[0],
		ReffEnd:               reff[last],
		TotalVaccinated:       traj.CumVaccinated[last],
		AnalyticFinalSize:     final,
	}
	if d, ok := DoublingTime(growth); ok {
		numbers.DoublingTimeDays = &d
	}
	if d, ok := HalvingTime(growth); ok {
		numbers.HalvingTimeDays = &d
	}
	if first >= 0 {
		numbers.GrowthWindow = &GrowthWindow{StartDay: traj.Times[first], EndDay: traj.Times[lastAbove]}
	}
	return Outcome{Result: &ScenarioResult{
		Scenario: s, Trajectory: traj, Incidence: IncidencePerDay(&traj), Reff: reff, Numbers: numbers,
	}}, nil
}

// toFixed formats x with the given number of decimals.
func toFixed(x float64, decimals int) string {
	return strconv.FormatFloat(x, 'f', decimals, 64)
}

// DescribeDifference is a plain-English comparison of a scenario's peak against a baseline, e.g. "peak reduced by 42%, delayed by 11 days".
func DescribeDifference(base, other KeyNumbers) string {
	var parts []string
	if base.PeakInfectious > 0 {
		change := (other.PeakInfectious - base.PeakInfectious) / base.PeakInfectious * 100
		if math.Abs(change) < 0.5 {
			parts = append(parts, "peak size about the same")
		} else {
			word := "increased"
			if change < 0 {
				word = "reduced"
			}
			parts = append(parts, fmt.Sprintf("peak %s by %s%%", word, toFixed(math.Abs(change), 0)))
		}
	}
	shift := other.PeakDay - base.PeakDay
	if math.Abs(shift) < 0.5 {
		parts = append(parts, "peak day about the same")
	} else {
		word := "earlier"
		if shift > 0 {
			word = "delayed"
		}
		parts = append(parts, fmt.Sprintf("%s by %s days", word, toFixed(math.Abs(shift), 0)))
	}
	sizeChange := (other.AttackRate - base.AttackRate) * 100
	if math.Abs(sizeChange) >= 0.5 {
		word := "up"
		if sizeChange < 0 {
			word = "down"
		}
		parts = append(parts, fmt.Sprintf("total infected %s %s percentage points", word, toFixed(math.Abs(sizeChange), 1)))
	}
	return strings.Join(parts, ", ")
}
