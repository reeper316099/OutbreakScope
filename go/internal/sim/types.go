package sim

// ModelKind selects the compartmental model.
type ModelKind string

// The available models.
const (
	SIR  ModelKind = "SIR"
	SEIR ModelKind = "SEIR"
	// SEIRV is SEIR with a leaky vaccine.
	SEIRV ModelKind = "SEIRV"
)

// UserParams is everything the user can set about the disease and the population (user-facing units).
type UserParams struct {
	Model           ModelKind `json:"model"`
	R0              float64   `json:"r0"`
	IncubationDays  float64   `json:"incubationDays"`
	InfectiousDays  float64   `json:"infectiousDays"`
	Population      float64   `json:"population"`
	InitialInfected float64   `json:"initialInfected"`
	VaccineEfficacy float64   `json:"vaccineEfficacy"`
	HorizonDays     float64   `json:"horizonDays"`
}

// InternalParams are per-day rates derived from UserParams (the only conversion lives in params.go).
type InternalParams struct {
	BetaPerDay  float64 `json:"betaPerDay"`
	SigmaPerDay float64 `json:"sigmaPerDay"` // meaningful only when HasSigma
	HasSigma    bool    `json:"hasSigma"`    // false for SIR
	GammaPerDay float64 `json:"gammaPerDay"`
}

// SigmaOrZero returns sigma, or 0 for SIR.
func (p InternalParams) SigmaOrZero() float64 {
	if !p.HasSigma {
		return 0
	}
	return p.SigmaPerDay
}

// InterventionType is the kind of timed change.
type InterventionType string

// The intervention kinds.
const (
	ContactReduction InterventionType = "contact_reduction"
	Vaccination      InterventionType = "vaccination"
)

// Intervention is a timed change, active on the half-open interval [StartDay, EndDay).
type Intervention struct {
	Type     InterventionType `json:"type"`
	StartDay float64          `json:"startDay"`
	EndDay   float64          `json:"endDay"`
	// Strength is the fraction of contacts removed (contact reduction) or of susceptibles vaccinated per day (vaccination).
	Strength float64 `json:"strength"`
}

// ScheduleSegment is a stretch of time over which all rates are constant.
type ScheduleSegment struct {
	StartDay              float64 `json:"startDay"`
	EndDay                float64 `json:"endDay"`
	ContactMultiplier     float64 `json:"contactMultiplier"`
	VaccinationRatePerDay float64 `json:"vaccinationRatePerDay"`
}

// Trajectory is a deterministic solution sampled on an output grid; all slices have the same length.
type Trajectory struct {
	Times         []float64 `json:"times"`
	S             []float64 `json:"S"`
	E             []float64 `json:"E"`
	I             []float64 `json:"I"`
	R             []float64 `json:"R"`
	V             []float64 `json:"V"`
	CumInfections []float64 `json:"cumInfections"`
	CumOnsets     []float64 `json:"cumOnsets"`
	CumVaccinated []float64 `json:"cumVaccinated"`
}

// Scenario is a complete, saveable description of one simulation setup.
type Scenario struct {
	Params        UserParams     `json:"params"`
	Interventions []Intervention `json:"interventions"`
	Seed          uint32         `json:"seed"`
	EnsembleSize  int            `json:"ensembleSize"`
}
