package sim

import (
	"math"
	"sort"
)

// Stochastic epidemic simulators (MODEL.md section 4):
//   - exact Gillespie (direct method) for small populations, with piecewise-constant rates handled by restarting at segment ends;
//   - chain-binomial (fixed small time step) for large populations: each step draws binomial numbers of transitions.
//
// Realization i of a run uses PRNG stream i, so results are reproducible and independent of how work is split across goroutines.

// GillespieMaxPopulation is the largest population that uses exact Gillespie (above it, cost would grow with N).
const GillespieMaxPopulation = 20000

// MajorOutbreakFraction: a realization is a "major outbreak" if secondary infections (beyond the initial ones) reach this fraction of N.
const MajorOutbreakFraction = 0.05

// StochasticMethod names a simulation algorithm.
type StochasticMethod string

// The simulation algorithms; MethodAuto picks one from the population size.
const (
	MethodAuto          StochasticMethod = "auto"
	MethodGillespie     StochasticMethod = "gillespie"
	MethodChainBinomial StochasticMethod = "chain_binomial"
)

// StochasticOptions describes one stochastic model (all realizations share it).
type StochasticOptions struct {
	Model           ModelKind
	Rates           InternalParams
	Population      int64 // integer N >= 1
	InitialInfected int64 // integer, 1 <= I0 <= N, placed in I
	VaccineEfficacy float64
	Schedule        []ScheduleSegment
	HorizonDays     float64
	Seed            uint32
	Method          StochasticMethod // "" means auto
	Dt              float64          // largest chain-binomial time step in days; 0 means 0.1
	OutputTimes     []float64        // increasing, starting at 0; nil means daily
}

// StochasticRun is one realization sampled on the output grid (counts are integers stored as float64).
type StochasticRun struct {
	Method        StochasticMethod
	Index         uint32
	Times         []float64
	S, E, I, R, V []float64
	CumInfections []float64
	// Extinct is true if nobody is exposed or infectious at the end of the horizon.
	Extinct bool
	// Major is true if secondary infections reached MajorOutbreakFraction * N.
	Major bool
}

// validate rejects options the simulators cannot handle.
func (o *StochasticOptions) validate() error {
	if o.Population < 1 {
		return newParamError("population", CodeNotInteger, "Stochastic runs need an integer population >= 1.")
	}
	if o.InitialInfected < 1 || o.InitialInfected > o.Population {
		return newParamError("initialInfected", CodeOutOfRange, "Stochastic runs need an integer number of initial infected between 1 and N.")
	}
	if !(o.HorizonDays > 0) || !finite(o.HorizonDays) {
		return newParamError("horizonDays", CodeOutOfRange, "horizonDays must be positive.")
	}
	return nil
}

// recorder receives the counts at each output time. Its slices may point straight into an ensemble's storage.
type recorder struct {
	times         []float64
	next          int
	S, E, I, R, V []float64
	C             []float64
}

// recordUpTo writes the current counts for every pending output time <= limit.
func (rec *recorder) recordUpTo(limit float64, s, e, i, r, v, c int64) {
	for rec.next < len(rec.times) && rec.times[rec.next] <= limit+1e-12 {
		k := rec.next
		rec.next++
		rec.S[k], rec.E[k], rec.I[k], rec.R[k], rec.V[k], rec.C[k] = float64(s), float64(e), float64(i), float64(r), float64(v), float64(c)
	}
}

// Simulator runs realizations of one stochastic model; it precomputes everything that does not change between realizations.
// It is safe to share between goroutines because Run only reads it.
type Simulator struct {
	o      StochasticOptions
	method StochasticMethod
	times  []float64
	knots  []float64 // chain-binomial landing points
}

// NewSimulator validates the options and prepares a simulator.
func NewSimulator(o StochasticOptions) (*Simulator, error) {
	if err := o.validate(); err != nil {
		return nil, err
	}
	method := o.Method
	if method != MethodGillespie && method != MethodChainBinomial {
		if o.Population <= GillespieMaxPopulation {
			method = MethodGillespie
		} else {
			method = MethodChainBinomial
		}
	}
	times := o.OutputTimes
	if times == nil {
		times = DailyGrid(o.HorizonDays)
	}
	s := &Simulator{o: o, method: method, times: times}
	if method == MethodChainBinomial {
		cuts := []float64{o.HorizonDays}
		for _, seg := range o.Schedule {
			cuts = append(cuts, seg.StartDay)
		}
		cuts = append(cuts, times...)
		sort.Float64s(cuts)
		for _, c := range cuts {
			if c > o.HorizonDays {
				break
			}
			if len(s.knots) == 0 || c != s.knots[len(s.knots)-1] {
				s.knots = append(s.knots, c)
			}
		}
	}
	return s, nil
}

// Method reports the algorithm in use.
func (s *Simulator) Method() StochasticMethod { return s.method }

// Times returns the output grid.
func (s *Simulator) Times() []float64 { return s.times }

// newRecorder allocates scratch space for one realization.
func (s *Simulator) newRecorder() *recorder {
	m := len(s.times)
	return &recorder{times: s.times, S: make([]float64, m), E: make([]float64, m), I: make([]float64, m), R: make([]float64, m), V: make([]float64, m), C: make([]float64, m)}
}

// gillespie is the exact simulation of one realization.
func (s *Simulator) gillespie(rng *Rng, rec *recorder) error {
	o := &s.o
	beta, gamma, sigma := o.Rates.BetaPerDay, o.Rates.GammaPerDay, o.Rates.SigmaOrZero()
	isSir := o.Model == SIR
	leak := 1 - o.VaccineEfficacy
	n := float64(o.Population)
	S, E, I, R, V, C := o.Population-o.InitialInfected, int64(0), o.InitialInfected, int64(0), int64(0), o.InitialInfected
	var events int64
	maxEvents := 200*o.Population + 10000
	for _, seg := range o.Schedule {
		nu := 0.0
		if o.Model == SEIRV {
			nu = seg.VaccinationRatePerDay
		}
		t := seg.StartDay
		for {
			lambda := seg.ContactMultiplier * beta * float64(I) / n // force of infection per susceptible
			rInfS := lambda * float64(S)
			rInfV := leak * lambda * float64(V)
			rVac := nu * float64(S)
			rProg := 0.0
			if !isSir {
				rProg = sigma * float64(E)
			}
			rRec := gamma * float64(I)
			total := rInfS + rInfV + rVac + rProg + rRec
			tNext := math.Inf(1)
			if total > 0 {
				tNext = t + rng.Exponential(total)
			}
			rec.recordUpTo(math.Min(tNext, seg.EndDay), S, E, I, R, V, C)
			if tNext >= seg.EndDay {
				break // memoryless: restart with the new rates at the segment boundary
			}
			events++
			if events > maxEvents {
				return &NumericalError{Message: "Gillespie event limit exceeded."}
			}
			t = tNext
			// Pick the event with probability proportional to its rate (cumulative thresholds).
			u := rng.NextFloat() * total
			switch {
			case u < rInfS:
				S--
				if isSir {
					I++
				} else {
					E++
				}
				C++
			case u < rInfS+rInfV:
				V--
				if isSir {
					I++
				} else {
					E++
				}
				C++
			case u < rInfS+rInfV+rVac:
				S--
				V++
			case u < rInfS+rInfV+rVac+rProg:
				E--
				I++
			default:
				I--
				R++
			}
		}
	}
	return nil
}

// chainBinomial is the simulation of one realization with a fixed small step (all transitions in a step use the start-of-step state).
func (s *Simulator) chainBinomial(rng *Rng, rec *recorder) {
	o := &s.o
	beta, gamma, sigma := o.Rates.BetaPerDay, o.Rates.GammaPerDay, o.Rates.SigmaOrZero()
	isSir := o.Model == SIR
	leak := 1 - o.VaccineEfficacy
	dtMax := o.Dt
	if dtMax == 0 {
		dtMax = 0.1
	}
	n := float64(o.Population)
	S, E, I, R, V, C := o.Population-o.InitialInfected, int64(0), o.InitialInfected, int64(0), int64(0), o.InitialInfected
	knots := s.knots
	rec.recordUpTo(0, S, E, I, R, V, C)
	for k := 0; k+1 < len(knots); k++ {
		ta, tb := knots[k], knots[k+1]
		if tb-ta < 1e-12 {
			continue
		}
		seg := o.Schedule[SegmentIndexAt(o.Schedule, 0.5*(ta+tb))]
		nu := 0.0
		if o.Model == SEIRV {
			nu = seg.VaccinationRatePerDay
		}
		steps := int(math.Max(1, math.Ceil((tb-ta)/dtMax-1e-9)))
		dt := (tb - ta) / float64(steps)
		pRec := 1 - math.Exp(-gamma*dt)
		pProg := 1 - math.Exp(-sigma*dt)
		for step := 0; step < steps; step++ {
			lambda := seg.ContactMultiplier * beta * float64(I) / n
			// Susceptibles leave by infection or vaccination (competing exponentials): leavers ~ Bin(S, 1 - exp(-(lambda+nu) dt)).
			hazardS := lambda + nu
			var leavers, infS, infV, prog, rec1 int64
			if hazardS > 0 {
				leavers = rng.Binomial(S, 1-math.Exp(-hazardS*dt))
			}
			if leavers > 0 && lambda > 0 {
				infS = rng.Binomial(leavers, lambda/hazardS)
			}
			vac := leavers - infS
			if V > 0 && lambda > 0 {
				infV = rng.Binomial(V, 1-math.Exp(-leak*lambda*dt))
			}
			if !isSir && E > 0 {
				prog = rng.Binomial(E, pProg)
			}
			if I > 0 {
				rec1 = rng.Binomial(I, pRec)
			}
			inf := infS + infV
			S -= leavers
			V += vac - infV
			if isSir {
				I += inf - rec1
			} else {
				E += inf - prog
				I += prog - rec1
			}
			R += rec1
			C += inf
		}
		rec.recordUpTo(tb, S, E, I, R, V, C)
	}
}

// run simulates realization index into rec and reports whether it was extinct and a major outbreak.
func (s *Simulator) run(index uint32, rec *recorder) (extinct, major bool, err error) {
	rec.next = 0
	rng := ForStream(s.o.Seed, index)
	if s.method == MethodGillespie {
		if err = s.gillespie(rng, rec); err != nil {
			return false, false, err
		}
	} else {
		s.chainBinomial(rng, rec)
	}
	m := len(s.times)
	if rec.next != m {
		return false, false, &NumericalError{Message: "Stochastic run did not cover the whole output grid."}
	}
	last := m - 1
	secondary := rec.C[last] - float64(s.o.InitialInfected)
	return rec.E[last]+rec.I[last] == 0, secondary >= MajorOutbreakFraction*float64(s.o.Population), nil
}

// Run simulates realization number index and returns it with its own storage.
func (s *Simulator) Run(index uint32) (StochasticRun, error) {
	rec := s.newRecorder()
	extinct, major, err := s.run(index, rec)
	if err != nil {
		return StochasticRun{}, err
	}
	return StochasticRun{
		Method: s.method, Index: index, Times: s.times, S: rec.S, E: rec.E, I: rec.I, R: rec.R, V: rec.V,
		CumInfections: rec.C, Extinct: extinct, Major: major,
	}, nil
}

// RunRealization runs realization number index of the configured stochastic model.
func RunRealization(o StochasticOptions, index uint32) (StochasticRun, error) {
	s, err := NewSimulator(o)
	if err != nil {
		return StochasticRun{}, err
	}
	return s.Run(index)
}

// RunEnsembleSequential runs realizations start .. start+count-1 one after another (tests and scripts; the app uses RunEnsemble).
func RunEnsembleSequential(o StochasticOptions, start uint32, count int) ([]StochasticRun, error) {
	s, err := NewSimulator(o)
	if err != nil {
		return nil, err
	}
	runs := make([]StochasticRun, 0, count)
	for k := 0; k < count; k++ {
		r, err := s.Run(start + uint32(k))
		if err != nil {
			return nil, err
		}
		runs = append(runs, r)
	}
	return runs, nil
}

// QuantileSorted is the linear-interpolated quantile of an ascending-sorted slice (q in [0,1]); NaN for an empty slice.
func QuantileSorted(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return math.NaN()
	}
	pos := q * float64(len(sorted)-1)
	lo, hi := math.Floor(pos), math.Ceil(pos)
	return sorted[int(lo)] + (pos-lo)*(sorted[int(hi)]-sorted[int(lo)])
}

// EnsembleBands holds per-time summaries of one compartment across realizations.
type EnsembleBands struct {
	Times  []float64
	Mean   []float64
	Median []float64
	Q025   []float64
	Q25    []float64
	Q75    []float64
	Q975   []float64
}

// BandsOfRuns computes the per-time mean, median, 50% band (q25-q75) and 95% band (q2.5-q97.5) of one compartment ("S", "E", "I", "R", "V" or "cumInfections").
func BandsOfRuns(runs []StochasticRun, compartment string) (EnsembleBands, error) {
	if len(runs) == 0 {
		return EnsembleBands{}, newParamError("runs", CodeOutOfRange, "Need at least one realization.")
	}
	m := len(runs[0].Times)
	b := EnsembleBands{Times: runs[0].Times, Mean: make([]float64, m), Median: make([]float64, m), Q025: make([]float64, m), Q25: make([]float64, m), Q75: make([]float64, m), Q975: make([]float64, m)}
	col := make([]float64, len(runs))
	for k := 0; k < m; k++ {
		sum := 0.0
		for j := range runs {
			var v float64
			switch compartment {
			case "S":
				v = runs[j].S[k]
			case "E":
				v = runs[j].E[k]
			case "I":
				v = runs[j].I[k]
			case "R":
				v = runs[j].R[k]
			case "V":
				v = runs[j].V[k]
			default:
				v = runs[j].CumInfections[k]
			}
			col[j] = v
			sum += v
		}
		sort.Float64s(col)
		b.Mean[k] = sum / float64(len(runs))
		b.Median[k] = QuantileSorted(col, 0.5)
		b.Q025[k] = QuantileSorted(col, 0.025)
		b.Q25[k] = QuantileSorted(col, 0.25)
		b.Q75[k] = QuantileSorted(col, 0.75)
		b.Q975[k] = QuantileSorted(col, 0.975)
	}
	return b, nil
}
