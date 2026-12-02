package sim

import (
	"math"
	"path/filepath"
	"testing"
)

type fixtureCase struct {
	ID             string  `json:"id"`
	Model          string  `json:"model"`
	R0             float64 `json:"R0"`
	IncubationDays float64 `json:"incubation_days"`
	InfectiousDays float64 `json:"infectious_days"`
	N              float64 `json:"N"`
	I0             float64 `json:"I0"`
	Days           float64 `json:"days"`
	Efficacy       float64 `json:"vaccine_efficacy"`
	Interventions  []struct {
		Type     string  `json:"type"`
		Start    float64 `json:"start"`
		End      float64 `json:"end"`
		Strength float64 `json:"strength"`
	} `json:"interventions"`
}

type fixture struct {
	Case fixtureCase `json:"case"`
	T    []float64   `json:"t"`
	Y    [][]float64 `json:"y"`
}

var fixtureIDs = []string{
	"sir_slow_R1p5", "sir_fast_R6", "seir_near_critical_R1p05", "seir_exactly_R1", "seir_subcritical_R0p8",
	"seir_measles_like_R15", "seir_contact_reduction_day30", "seirv_vaccination_window_45_90", "seirv_combined",
}

// SciPy reference match (DOP853, rtol 1e-10, atol 1e-12). Tolerance: absolute error <= 1e-7 of N on every compartment at every daily output time.
func TestSciPyReferenceMatch(t *testing.T) {
	for _, id := range fixtureIDs {
		var f fixture
		readJSON(t, filepath.Join(fixturesDir, "reference", id+".json"), &f)
		c := f.Case
		model := SEIR
		vaccinated := false
		var ivs []Intervention
		for _, iv := range c.Interventions {
			ivs = append(ivs, Intervention{Type: InterventionType(iv.Type), StartDay: iv.Start, EndDay: iv.End, Strength: iv.Strength})
			if iv.Type == "vaccination" {
				vaccinated = true
			}
		}
		if c.Model == "SIR" {
			model = SIR
		} else if vaccinated {
			model = SEIRV
		}
		inc := c.IncubationDays
		if inc == 0 {
			inc = 1
		}
		p := UserParams{Model: model, R0: c.R0, IncubationDays: inc, InfectiousDays: c.InfectiousDays, Population: c.N, InitialInfected: c.I0, VaccineEfficacy: c.Efficacy, HorizonDays: c.Days}
		traj := run(t, p, ivs)
		if len(traj.Times) != len(f.T) {
			t.Fatalf("%s: %d output times, want %d", id, len(traj.Times), len(f.T))
		}
		worst := 0.0
		for i := range f.T {
			near(t, id+" time", traj.Times[i], f.T[i], 1e-12)
			mine := []float64{traj.S[i], traj.E[i], traj.I[i], traj.R[i], traj.V[i]}
			for k := 0; k < 5; k++ {
				worst = math.Max(worst, math.Abs(mine[k]-f.Y[i][k]))
			}
		}
		if worst/p.Population >= 1e-7 {
			t.Errorf("%s: max |error| / N = %g, want < 1e-7", id, worst/p.Population)
		}
		t.Logf("%s: max |error| / N = %.3g", id, worst/p.Population)
	}
}

func orders(errs []float64) []float64 {
	var o []float64
	for i := 0; i+1 < len(errs); i++ {
		o = append(o, math.Log2(errs[i]/errs[i+1]))
	}
	return o
}

func TestRK4ConvergenceOrder(t *testing.T) {
	// y' = -y: halving h cuts the error by about 16 (order 4).
	f := func(y, out *State) { out[0] = -y[0] }
	var ws Rk4Workspace
	var errs []float64
	for _, n := range []int{16, 32, 64, 128} {
		var y State
		y[0] = 1
		Rk4Advance(f, &y, 2, n, &ws)
		errs = append(errs, math.Abs(y[0]-math.Exp(-2)))
	}
	for _, o := range orders(errs) {
		if o < 3.8 || o > 4.2 {
			t.Errorf("linear problem order %.3f outside [3.8, 4.2]", o)
		}
	}
	// Nonlinear SIR system against a very fine RK4 solution (h/64).
	p := UserParams{Model: SIR, R0: 3, InfectiousDays: 5, Population: 1000, InitialInfected: 10, HorizonDays: 100}
	rates, _ := UserToInternal(p)
	rhs := MakeRhs(SIR, rates, 1000, 0, 1, 0)
	solve := func(n int) float64 {
		var y State
		y[idxS], y[idxI] = 990, 10
		Rk4Advance(rhs, &y, 20, n, &ws)
		return y[idxI]
	}
	ref := solve(40 * 64)
	errs = nil
	for _, n := range []int{20, 40, 80} {
		errs = append(errs, math.Abs(solve(n)-ref))
	}
	for _, o := range orders(errs) {
		if o < 3.7 || o > 4.4 {
			t.Errorf("SIR order %.3f outside [3.7, 4.4]", o)
		}
	}
}

func TestDefaultMaxStep(t *testing.T) {
	near(t, "step for rate 0.2", DefaultMaxStep(0.2), 0.1, 1e-12)
	near(t, "step for rate 2", DefaultMaxStep(2), 0.01, 1e-15)
	near(t, "step for rate 0", DefaultMaxStep(0), 0.1, 0)
}

func TestConservationAndNonNegativity(t *testing.T) {
	regimes := []struct {
		name string
		p    UserParams
		iv   []Intervention
	}{
		{"SEIR plain", testParams(), nil},
		{"SIR fast", func() UserParams { p := testParams(); p.Model = SIR; p.R0 = 6; p.InfectiousDays = 3; return p }(), nil},
		{"SEIR contact reduction", testParams(), []Intervention{{Type: ContactReduction, StartDay: 20, EndDay: 100, Strength: 0.5}}},
		{"SEIRV perfect vaccine, huge rate", func() UserParams { p := testParams(); p.Model = SEIRV; p.VaccineEfficacy = 1; return p }(),
			[]Intervention{{Type: Vaccination, StartDay: 5, EndDay: 60, Strength: 1}}},
	}
	for _, r := range regimes {
		traj, stats, err := Integrate(options(t, r.p, r.iv))
		if err != nil {
			t.Fatalf("%s: %v", r.name, err)
		}
		worst, minValue := 0.0, math.Inf(1)
		for i := range traj.Times {
			sum := traj.S[i] + traj.E[i] + traj.I[i] + traj.R[i] + traj.V[i]
			worst = math.Max(worst, math.Abs(sum-r.p.Population))
			minValue = math.Min(minValue, math.Min(math.Min(traj.S[i], traj.E[i]), math.Min(math.Min(traj.I[i], traj.R[i]), traj.V[i])))
		}
		if worst > 1e-9*r.p.Population {
			t.Errorf("%s: population drift %g", r.name, worst)
		}
		if minValue < 0 {
			t.Errorf("%s: negative value %g", r.name, minValue)
		}
		if stats.ClampedValues >= 50 {
			t.Errorf("%s: %d clamped values", r.name, stats.ClampedValues)
		}
	}
}

func TestFinalSizeMatchesAnalyticRoot(t *testing.T) {
	for _, r0 := range []float64{1.5, 2, 3, 5} {
		p := UserParams{Model: SIR, R0: r0, InfectiousDays: 5, Population: 1e8, InitialInfected: 1, HorizonDays: 1500}
		traj := run(t, p, nil)
		z, _ := FinalSizeFraction(r0)
		near(t, "SIR attack rate", AttackRate(&traj, p.Population), z, 1e-6)
	}
	p := testParams()
	p.Population, p.InitialInfected, p.HorizonDays = 1e8, 1, 1500
	traj := run(t, p, nil)
	z, _ := FinalSizeFraction(2.5)
	near(t, "SEIR attack rate", AttackRate(&traj, p.Population), z, 1e-6)
}

func TestEarlyGrowthRateMatchesEigenvalue(t *testing.T) {
	for _, r0 := range []float64{1.5, 3, 6} {
		p := UserParams{Model: SEIR, R0: r0, IncubationDays: 3, InfectiousDays: 5, Population: 1e10, InitialInfected: 1, HorizonDays: 60}
		traj := run(t, p, nil)
		rates, _ := UserToInternal(p)
		r := EarlyGrowthRate(SEIR, rates)
		slope, err := LogSlope(traj.Times, traj.I, 25, 35)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(slope-r)/r > 1e-4 {
			t.Errorf("R0 %g: slope %.8f vs eigenvalue %.8f", r0, slope, r)
		}
	}
	p := UserParams{Model: SIR, R0: 3, InfectiousDays: 5, Population: 1e10, InitialInfected: 1, HorizonDays: 40}
	traj := run(t, p, nil)
	slope, _ := LogSlope(traj.Times, traj.I, 0, 15)
	near(t, "SIR slope", slope, 0.4, 1e-6)
}

// d(E+I)/dt = gamma I (R_eff - 1), so it is E+I (not I alone, in SEIR) that peaks exactly where R_eff = 1.
func TestHerdImmunityAtPeakOfPrevalence(t *testing.T) {
	for _, model := range []ModelKind{SIR, SEIR} {
		for _, r0 := range []float64{1.8, 3, 5} {
			p := testParams()
			p.Model, p.R0, p.HorizonDays = model, r0, 400
			o := options(t, p, nil)
			o.OutputTimes = UniformGrid(400, 0.01)
			traj, _, err := Integrate(o)
			if err != nil {
				t.Fatal(err)
			}
			reff := EffectiveR(&traj, r0, p.Population, 0, BuildSchedule(nil, 400))
			k, best := 0, -1.0
			for i := range traj.I {
				if v := traj.I[i] + traj.E[i]; v > best {
					k, best = i, v
				}
			}
			near(t, "S/N at peak", traj.S[k]/p.Population, 1/r0, 1e-3)
			near(t, "R_eff at peak", reff[k], 1, 3e-3)
			if reff[max(0, k-400)] <= 1 || reff[min(len(reff)-1, k+400)] >= 1 {
				t.Errorf("%v R0 %g: R_eff should be above 1 before the peak and below after", model, r0)
			}
		}
	}
}

func TestVaccinationAndContactReductionEffects(t *testing.T) {
	iv := []Intervention{{Type: Vaccination, StartDay: 10, EndDay: 80, Strength: 0.02}}
	lo, hi := testParams(), testParams()
	lo.Model, lo.VaccineEfficacy, lo.R0 = SEIRV, 0.2, 3
	hi.Model, hi.VaccineEfficacy, hi.R0 = SEIRV, 0.95, 3
	tl, th := run(t, lo, iv), run(t, hi, iv)
	n := len(th.Times) - 1
	for i := range th.Times {
		if th.V[i] > th.CumVaccinated[i]+1e-6 {
			t.Fatalf("vaccinated count %g exceeds cumulative vaccinations %g", th.V[i], th.CumVaccinated[i])
		}
	}
	if th.CumInfections[n] >= tl.CumInfections[n] {
		t.Error("higher efficacy must give a smaller epidemic")
	}
	p := testParams()
	p.R0 = 3
	base := PeakInfectious(ptr(run(t, p, nil)))
	cut := PeakInfectious(ptr(run(t, p, []Intervention{{Type: ContactReduction, StartDay: 20, EndDay: 300, Strength: 0.4}})))
	if !(cut.Value < base.Value && cut.Day > base.Day) {
		t.Error("a contact reduction before the peak must lower and delay it")
	}
}

func ptr[T any](v T) *T { return &v }

func TestBoundariesAndOutputGrids(t *testing.T) {
	contact := []Intervention{{Type: ContactReduction, StartDay: 30, EndDay: 200, Strength: 0.4}}
	sched := BuildSchedule(contact, 100)
	knots, _, err := BuildKnots([]float64{0, 7, 14, 21, 28, 35, 100}, sched, 100)
	if err != nil {
		t.Fatal(err)
	}
	idx := func(v float64) int {
		for i, k := range knots {
			if k == v {
				return i
			}
		}
		return -1
	}
	if idx(30) < 0 || idx(100) < 0 || idx(28)+1 != idx(30) {
		t.Errorf("knots must include every boundary exactly: %v", knots)
	}
	_, snapped, _ := BuildKnots([]float64{0, 30.0000000001, 100}, sched, 100)
	if snapped[1] != 30 {
		t.Errorf("output time within 1e-9 of a boundary must snap, got %v", snapped[1])
	}
	// Results do not depend on the output grid.
	p := testParams()
	p.HorizonDays = 100
	base := run(t, p, contact)
	for _, grid := range [][]float64{UniformGrid(100, 5), UniformGrid(100, 0.25), {0, 3.3, 29.9, 30, 61.7, 100}} {
		o := options(t, p, contact)
		o.OutputTimes = grid
		traj, _, err := Integrate(o)
		if err != nil {
			t.Fatal(err)
		}
		for i, tm := range traj.Times {
			if tm == math.Trunc(tm) {
				j := int(tm)
				near(t, "I on a shared day", traj.I[i], base.I[j], 1e-7*p.Population)
			}
		}
	}
}

func TestIntegrateRejectsBadGridsAndStiffSteps(t *testing.T) {
	p := testParams()
	for _, grid := range [][]float64{{1, 2, 3}, {0, 5, 3}, {0, 50, 400}} {
		o := options(t, p, nil)
		o.OutputTimes = grid
		if _, _, err := Integrate(o); err == nil {
			t.Errorf("grid %v must be rejected", grid)
		} else if _, ok := err.(*ParamError); !ok {
			t.Errorf("grid %v: want *ParamError, got %T", grid, err)
		}
	}
	fast := testParams()
	fast.R0, fast.IncubationDays, fast.InfectiousDays, fast.InitialInfected = 5, 0.1, 0.5, 1
	o := options(t, fast, nil)
	o.MaxStep = 5 // far too large for these rates
	if _, _, err := Integrate(o); err == nil {
		t.Error("a far-too-large step must raise an error, not return garbage")
	} else if _, ok := err.(*NumericalError); !ok {
		t.Errorf("want *NumericalError, got %T: %v", err, err)
	}
}

func TestSpecialRegimes(t *testing.T) {
	p := testParams()
	p.R0 = 0.8
	traj := run(t, p, nil)
	for i := 1; i < len(traj.I); i++ {
		if traj.I[i] > traj.I[i-1]+1e-9 && i > 20 {
			t.Fatalf("R0 < 1 must die out monotonically (day %d)", i)
		}
	}
	if AttackRate(&traj, p.Population) > 0.001 {
		t.Error("final size for R0 < 1 must be tiny")
	}
	for _, r0 := range []float64{1, 1.0001} {
		p.R0 = r0
		traj = run(t, p, nil)
		if AttackRate(&traj, p.Population) > 0.05 {
			t.Errorf("R0 = %g should stay small", r0)
		}
	}
	for _, bad := range []UserParams{func() UserParams { q := testParams(); q.Population = 0; return q }(), func() UserParams { q := testParams(); q.InitialInfected = 0; return q }()} {
		if _, err := UserToInternal(bad); err == nil {
			t.Error("zero population or zero initial infected must be rejected before the solver")
		}
	}
}
