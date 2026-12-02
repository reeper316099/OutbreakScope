package sim

import (
	"fmt"
	"math"
	"sort"
)

// Piecewise-constant intervention schedule. Overlap rules:
//   - contact reductions combine multiplicatively: c(t) = product of (1 - strength_i) over active events;
//   - vaccination campaigns add: nu(t) = sum of active rates.
//
// An event is active on the half-open interval [StartDay, EndDay).

// ValidateInterventions returns every problem with an intervention list for the given model (empty = valid).
func ValidateInterventions(list []Intervention, model ModelKind, horizonDays float64) []*ParamError {
	var issues []*ParamError
	for i, iv := range list {
		field := fmt.Sprintf("interventions[%d]", i)
		if !finite(iv.StartDay) || !finite(iv.EndDay) || !finite(iv.Strength) {
			issues = append(issues, newParamError(field, CodeNotANumber, "Start day, end day and strength must be finite numbers."))
			continue
		}
		if iv.StartDay < 0 {
			issues = append(issues, newParamError(field, CodeBadInterval, "Start day cannot be negative."))
		}
		if iv.EndDay <= iv.StartDay {
			issues = append(issues, newParamError(field, CodeBadInterval, "End day must be after start day."))
		}
		if iv.StartDay >= horizonDays {
			issues = append(issues, newParamError(field, CodeBadInterval, "Event starts after the simulation ends."))
		}
		if iv.Strength < 0 || iv.Strength > 1 {
			issues = append(issues, newParamError(field, CodeOutOfRange, "Strength must be between 0 and 1."))
		}
		if iv.Type == Vaccination && model != SEIRV {
			issues = append(issues, newParamError(field, CodeUnsupportedForModel, "Vaccination needs the SEIR + vaccination model."))
		}
	}
	// The summed vaccination rate must also respect the stiffness limit.
	if len(issues) == 0 {
		for _, s := range BuildSchedule(list, horizonDays) {
			if s.VaccinationRatePerDay > MaxRatePerDay {
				issues = append(issues, newParamError("interventions", CodeTooStiff,
					"Overlapping vaccination campaigns add up to too high a daily rate."))
				break
			}
		}
	}
	return issues
}

// BuildSchedule splits [0, horizon] at every event start/end and returns segments with constant c and nu.
func BuildSchedule(list []Intervention, horizonDays float64) []ScheduleSegment {
	points := []float64{0, horizonDays}
	for _, iv := range list {
		if iv.StartDay > 0 && iv.StartDay < horizonDays {
			points = append(points, iv.StartDay)
		}
		if iv.EndDay > 0 && iv.EndDay < horizonDays {
			points = append(points, iv.EndDay)
		}
	}
	sort.Float64s(points)
	unique := points[:1]
	for _, p := range points[1:] {
		if p != unique[len(unique)-1] {
			unique = append(unique, p)
		}
	}
	segments := make([]ScheduleSegment, 0, len(unique)-1)
	for k := 0; k+1 < len(unique); k++ {
		a, b := unique[k], unique[k+1]
		contact, vax := 1.0, 0.0
		for _, iv := range list {
			if iv.StartDay <= a && a < iv.EndDay {
				if iv.Type == ContactReduction {
					contact *= 1 - iv.Strength
				} else {
					vax += iv.Strength
				}
			}
		}
		segments = append(segments, ScheduleSegment{StartDay: a, EndDay: b, ContactMultiplier: contact, VaccinationRatePerDay: vax})
	}
	return segments
}

// SegmentIndexAt returns the index of the segment active at time t (right-continuous; t = horizon maps to the last segment), or -1 for an empty schedule.
func SegmentIndexAt(segments []ScheduleSegment, t float64) int {
	for i, s := range segments {
		if t >= s.StartDay && t < s.EndDay {
			return i
		}
	}
	return len(segments) - 1
}

// ContactMultiplierAt is the contact multiplier in force at time t.
func ContactMultiplierAt(segments []ScheduleSegment, t float64) float64 {
	i := SegmentIndexAt(segments, t)
	if i < 0 {
		return math.NaN()
	}
	return segments[i].ContactMultiplier
}
