package sim

// State vector layout (always 8 numbers so every model shares one integrator):
//
//	0 S, 1 E, 2 I, 3 R, 4 V, 5 cumulative infections, 6 cumulative onsets (entries to I), 7 cumulative vaccinations.
const (
	StateSize = 8
	idxS      = 0
	idxE      = 1
	idxI      = 2
	idxR      = 3
	idxV      = 4
	idxCumInf = 5
	idxOnset  = 6
	idxCumVax = 7
)

// State is the 8-number state vector.
type State [StateSize]float64

// Rhs writes dy/dt into out for state y (no allocation, so it is safe in hot loops).
type Rhs func(y, out *State)

// ModelInfo is the display metadata of one model.
type ModelInfo struct {
	Label        string
	Compartments []string
	Description  string
}

// ModelInfos describes each model for the UI.
var ModelInfos = map[ModelKind]ModelInfo{
	SIR: {
		Label:        "SIR",
		Compartments: []string{"S", "I", "R"},
		Description:  "People are susceptible, infectious, or recovered. Infection makes someone infectious immediately.",
	},
	SEIR: {
		Label:        "SEIR",
		Compartments: []string{"S", "E", "I", "R"},
		Description:  "Adds an exposed stage: infected people are not infectious until the incubation period ends.",
	},
	SEIRV: {
		Label:        "SEIR + vaccination",
		Compartments: []string{"S", "E", "I", "R", "V"},
		Description:  "SEIR plus a leaky vaccine: vaccinated people can still be infected, but less easily.",
	},
}

// MakeRhs builds the right-hand side for one constant-parameter segment (contact multiplier c, vaccination rate nu).
func MakeRhs(model ModelKind, rates InternalParams, population, vaccineEfficacy, contactMultiplier, vaccinationRate float64) Rhs {
	beta, gamma := rates.BetaPerDay, rates.GammaPerDay
	sigma := rates.SigmaOrZero()
	leak := 1 - vaccineEfficacy // vaccinated people keep this fraction of the susceptibility
	nu := 0.0
	if model == SEIRV {
		nu = vaccinationRate
	}
	c := contactMultiplier
	isSIR := model == SIR
	return func(y, out *State) {
		S, E, I, V := y[idxS], y[idxE], y[idxI], y[idxV]
		lambda := c * beta * I / population // force of infection per susceptible
		infS := lambda * S
		infV := leak * lambda * V
		infections := infS + infV
		vaccinations := nu * S
		out[idxS] = -infS - vaccinations
		out[idxV] = vaccinations - infV
		if isSIR {
			out[idxE] = 0
			out[idxI] = infections - gamma*I // infection goes straight to I
			out[idxOnset] = infections
		} else {
			out[idxE] = infections - sigma*E
			out[idxI] = sigma*E - gamma*I
			out[idxOnset] = sigma * E
		}
		out[idxR] = gamma * I
		out[idxCumInf] = infections
		out[idxCumVax] = vaccinations
	}
}

// InitialState is everyone susceptible except I0 infectious people; cumulative infections start at I0.
func InitialState(population, initialInfected float64) State {
	var y State
	y[idxS] = population - initialInfected
	y[idxI] = initialInfected
	y[idxCumInf] = initialInfected
	y[idxOnset] = initialInfected
	return y
}
