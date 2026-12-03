package sim

import (
	"context"
	"math"
	"slices"
	"testing"
)

// sopts builds stochastic options from user-facing parameters.
func sopts(t testing.TB, p UserParams, seed uint32, method StochasticMethod, iv []Intervention) StochasticOptions {
	t.Helper()
	rates, err := UserToInternal(p)
	if err != nil {
		t.Fatal(err)
	}
	return StochasticOptions{
		Model: p.Model, Rates: rates, Population: int64(p.Population), InitialInfected: int64(p.InitialInfected),
		VaccineEfficacy: p.VaccineEfficacy, Schedule: BuildSchedule(iv, p.HorizonDays), HorizonDays: p.HorizonDays,
		Seed: seed, Method: method,
	}
}

func mustRun(t testing.TB, o StochasticOptions, index uint32) StochasticRun {
	t.Helper()
	r, err := RunRealization(o, index)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func sameRun(a, b StochasticRun) bool {
	return slices.Equal(a.S, b.S) && slices.Equal(a.E, b.E) && slices.Equal(a.I, b.I) && slices.Equal(a.R, b.R) && slices.Equal(a.V, b.V) && slices.Equal(a.CumInfections, b.CumInfections)
}

func withP(over func(*UserParams)) UserParams {
	p := testParams()
	over(&p)
	return p
}

var methods = []StochasticMethod{MethodGillespie, MethodChainBinomial}

func TestStochasticReproducibility(t *testing.T) {
	for _, method := range methods {
		p := withP(func(p *UserParams) { p.Population, p.InitialInfected, p.HorizonDays = 5000, 5, 120 })
		a, b, c := mustRun(t, sopts(t, p, 42, method, nil), 0), mustRun(t, sopts(t, p, 42, method, nil), 0), mustRun(t, sopts(t, p, 43, method, nil), 0)
		if !sameRun(a, b) {
			t.Errorf("%s: same seed must give identical results", method)
		}
		if sameRun(a, c) {
			t.Errorf("%s: different seed must give different results", method)
		}
		if sameRun(a, mustRun(t, sopts(t, p, 42, method, nil), 1)) {
			t.Errorf("%s: another stream must differ", method)
		}
		// Results do not depend on how realizations are split.
		o := sopts(t, p, 7, method, nil)
		all, _ := RunEnsembleSequential(o, 0, 6)
		first, _ := RunEnsembleSequential(o, 0, 2)
		rest, _ := RunEnsembleSequential(o, 2, 4)
		for i, r := range append(first, rest...) {
			if !sameRun(r, all[i]) {
				t.Errorf("%s: realization %d depends on the split", method, i)
			}
		}
	}
}

func TestStochasticInvariants(t *testing.T) {
	cases := []struct {
		name   string
		p      UserParams
		iv     []Intervention
		method StochasticMethod
	}{
		{"SIR", withP(func(p *UserParams) {
			p.Model, p.Population, p.InitialInfected, p.R0, p.InfectiousDays, p.HorizonDays = SIR, 3000, 3, 2.5, 6, 150
		}), nil, MethodGillespie},
		{"SEIR + contact reduction", withP(func(p *UserParams) { p.Population, p.InitialInfected, p.HorizonDays = 3000, 3, 150 }),
			[]Intervention{{Type: ContactReduction, StartDay: 30, EndDay: 90, Strength: 0.5}}, MethodGillespie},
		{"SEIRV", withP(func(p *UserParams) {
			p.Model, p.VaccineEfficacy, p.Population, p.InitialInfected, p.R0, p.HorizonDays = SEIRV, 0.7, 3000, 3, 3, 150
		}),
			[]Intervention{{Type: Vaccination, StartDay: 10, EndDay: 80, Strength: 0.03}}, MethodGillespie},
		{"SIR large N", withP(func(p *UserParams) {
			p.Model, p.Population, p.InitialInfected, p.R0, p.InfectiousDays, p.HorizonDays = SIR, 2e6, 20, 2.5, 6, 150
		}), nil, MethodChainBinomial},
		{"SEIRV large N", withP(func(p *UserParams) {
			p.Model, p.VaccineEfficacy, p.Population, p.InitialInfected, p.R0, p.HorizonDays = SEIRV, 0.7, 2e6, 20, 3, 150
		}),
			[]Intervention{{Type: Vaccination, StartDay: 10, EndDay: 80, Strength: 0.03}}, MethodChainBinomial},
		{"SEIR small N via chain-binomial", withP(func(p *UserParams) { p.Population, p.InitialInfected, p.HorizonDays = 200, 2, 100 }), nil, MethodChainBinomial},
	}
	for _, c := range cases {
		runs, err := RunEnsembleSequential(sopts(t, c.p, 99, c.method, c.iv), 0, 5)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range runs {
			for i := range r.Times {
				parts := []float64{r.S[i], r.E[i], r.I[i], r.R[i], r.V[i]}
				sum := 0.0
				for _, x := range parts {
					if x < 0 || x != math.Trunc(x) {
						t.Fatalf("%s: non-integer or negative count %v", c.name, parts)
					}
					sum += x
				}
				if sum != c.p.Population {
					t.Fatalf("%s: population not conserved: %v", c.name, sum)
				}
				if i > 0 && r.CumInfections[i] < r.CumInfections[i-1] {
					t.Fatalf("%s: cumulative infections decreased", c.name)
				}
				if c.p.Model == SIR && r.E[i] != 0 {
					t.Fatalf("%s: SIR has no E", c.name)
				}
				if c.p.Model != SEIRV && r.V[i] != 0 {
					t.Fatalf("%s: V without vaccination", c.name)
				}
			}
		}
	}
}

func TestStochasticMethodChoiceAndValidation(t *testing.T) {
	small := sopts(t, withP(func(p *UserParams) { p.Population, p.HorizonDays = 1000, 10 }), 1, MethodAuto, nil)
	big := sopts(t, withP(func(p *UserParams) { p.Population, p.HorizonDays = 100000, 10 }), 1, MethodAuto, nil)
	if mustRun(t, small, 0).Method != MethodGillespie || mustRun(t, big, 0).Method != MethodChainBinomial {
		t.Error("auto picks Gillespie for small N and chain-binomial for large N")
	}
	bad := sopts(t, testParams(), 1, MethodGillespie, nil)
	for _, edit := range []func(*StochasticOptions){
		func(o *StochasticOptions) { o.Population = 0 },
		func(o *StochasticOptions) { o.InitialInfected = 0 },
		func(o *StochasticOptions) { o.InitialInfected = o.Population + 1 },
		func(o *StochasticOptions) { o.HorizonDays = 0 },
	} {
		o := bad
		edit(&o)
		if _, err := RunRealization(o, 0); err == nil {
			t.Error("invalid options must be rejected")
		} else if _, ok := err.(*ParamError); !ok {
			t.Errorf("want *ParamError, got %T", err)
		}
	}
	// R0 < 1 outbreaks die out and are never "major".
	p := withP(func(p *UserParams) { p.R0, p.Population, p.InitialInfected, p.HorizonDays = 0.5, 10000, 3, 200 })
	for _, method := range methods {
		runs, _ := RunEnsembleSequential(sopts(t, p, 5, method, nil), 0, 40)
		for _, r := range runs {
			if r.Major || !r.Extinct {
				t.Fatalf("%s: R0 < 1 must die out without a major outbreak", method)
			}
		}
	}
}

// Tolerances (stated): mean final size within 1.5% of deterministic; mean I at three days within 6% of the deterministic peak.
func TestStochasticAgreesWithDeterministic(t *testing.T) {
	for _, c := range []struct {
		method    StochasticMethod
		n, i0, nr int
	}{{MethodGillespie, 20000, 200, 150}, {MethodChainBinomial, 500000, 5000, 120}} {
		p := withP(func(p *UserParams) {
			p.R0, p.Population, p.InitialInfected, p.IncubationDays, p.InfectiousDays, p.HorizonDays = 2.2, float64(c.n), float64(c.i0), 4, 6, 160
		})
		det := run(t, p, nil)
		o := sopts(t, p, 2025, c.method, nil)
		runs, err := RunEnsembleSequential(o, 0, c.nr)
		if err != nil {
			t.Fatal(err)
		}
		stoch, _ := BandsOfRuns(runs, "I")
		peak := slices.Max(det.I)
		for _, day := range []int{20, 35, 50} {
			if math.Abs(stoch.Mean[day]-det.I[day]) >= 0.06*peak {
				t.Errorf("%s: mean I on day %d is %.0f vs deterministic %.0f", c.method, day, stoch.Mean[day], det.I[day])
			}
		}
		cum, _ := BandsOfRuns(runs, "cumInfections")
		detFinal := det.CumInfections[len(det.Times)-1]
		got := cum.Mean[len(cum.Mean)-1]
		if math.Abs(got-detFinal)/detFinal >= 0.015 {
			t.Errorf("%s: mean final size %.0f vs deterministic %.0f", c.method, got, detFinal)
		}
		z, _ := FinalSizeFraction(2.2)
		if math.Abs(got/float64(c.n)-z) >= 0.02 {
			t.Errorf("%s: final size fraction far from the analytic value", c.method)
		}
	}
}

// "Major" = secondary infections >= 5% of N. 1500 realizations -> standard error <= 0.013; tolerance 0.05 (about 4 SE).
func TestMajorOutbreakProbabilityMatchesBranchingTheory(t *testing.T) {
	const r0 = 2.0
	cases := []struct {
		method StochasticMethod
		model  ModelKind
		n      float64
		k      float64
	}{{MethodGillespie, SIR, 20000, 1}, {MethodGillespie, SIR, 20000, 2}, {MethodGillespie, SEIR, 20000, 1}, {MethodChainBinomial, SIR, 200000, 1}}
	for _, c := range cases {
		p := withP(func(p *UserParams) {
			p.Model, p.R0, p.InfectiousDays, p.IncubationDays, p.Population, p.InitialInfected, p.HorizonDays = c.model, r0, 5, 4, c.n, c.k, 250
		})
		o := sopts(t, p, 777, c.method, nil)
		o.Dt = 0.05
		res, err := RunEnsembleWith(context.Background(), o, 1500, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		fizzled := 0
		for _, m := range res.Data.Major {
			if m == 0 {
				fizzled++
			}
		}
		got := float64(fizzled) / 1500
		want := 1 - TheoreticalMajorProbability(r0, int(c.k))
		if math.Abs(got-want) >= 0.05 {
			t.Errorf("%s %s k=%g: fizzled %.3f, expected %.3f", c.method, c.model, c.k, got, want)
		}
		m := len(res.Data.Times)
		for r := 0; r < 1500; r++ {
			if res.Data.Major[r] == 0 && res.Data.CumInfections[r*m+m-1]-c.k >= MajorOutbreakFraction*c.n {
				t.Fatalf("a fizzled run reached the major threshold")
			}
		}
	}
}

func TestParallelEnsembleEqualsSequentialForAnyWorkerCount(t *testing.T) {
	p := withP(func(p *UserParams) { p.Population, p.InitialInfected, p.HorizonDays = 5000, 5, 120 })
	for _, method := range methods {
		o := sopts(t, p, 9, method, nil)
		seq, _ := RunEnsembleSequential(o, 0, 40)
		for _, workers := range []int{1, 3, 8} {
			res, err := RunEnsembleWith(context.Background(), o, 40, workers, nil)
			if err != nil {
				t.Fatal(err)
			}
			m := len(res.Data.Times)
			for r, run := range seq {
				if !slices.Equal(run.I, res.Data.I[r*m:(r+1)*m]) || !slices.Equal(run.CumInfections, res.Data.CumInfections[r*m:(r+1)*m]) {
					t.Fatalf("%s with %d workers: realization %d differs from the sequential run", method, workers, r)
				}
				if (run.Major && res.Data.Major[r] != 1) || (!run.Major && res.Data.Major[r] != 0) {
					t.Fatalf("major flag differs for realization %d", r)
				}
			}
		}
	}
}

func TestEnsembleCancelAndProgress(t *testing.T) {
	s := Scenario{Params: withP(func(p *UserParams) { p.Population, p.InitialInfected, p.HorizonDays = 1e6, 20, 365 }), Seed: 1, EnsembleSize: 5000}
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	_, err := RunEnsemble(ctx, s, 2, func(done, total int) {
		calls++
		if calls == 2 {
			cancel()
		}
	})
	if err != context.Canceled {
		t.Errorf("cancelled run must return context.Canceled, got %v", err)
	}
	s.EnsembleSize = 30
	last := 0
	res, err := RunEnsemble(context.Background(), s, 0, func(done, total int) { last = done })
	if err != nil || last != 30 || res.Data.Count != 30 || res.Method != MethodChainBinomial {
		t.Errorf("progress must end at the total: err=%v last=%d method=%s", err, last, res.Method)
	}
	s.EnsembleSize = 0
	if _, err := RunEnsemble(context.Background(), s, 0, nil); err == nil {
		t.Error("an empty ensemble must be rejected")
	}
}

func TestQuantileAndBands(t *testing.T) {
	a := []float64{1, 2, 3, 4, 5}
	if QuantileSorted(a, 0) != 1 || QuantileSorted(a, 0.5) != 3 || QuantileSorted(a, 1) != 5 {
		t.Error("quantile endpoints")
	}
	near(t, "q0.125", QuantileSorted(a, 0.125), 1.5, 1e-15)
	if !math.IsNaN(QuantileSorted(nil, 0.5)) {
		t.Error("empty quantile is NaN")
	}
	p := withP(func(p *UserParams) { p.Population, p.InitialInfected, p.HorizonDays = 2000, 5, 60 })
	runs, _ := RunEnsembleSequential(sopts(t, p, 3, MethodGillespie, nil), 0, 30)
	b, err := BandsOfRuns(runs, "I")
	if err != nil {
		t.Fatal(err)
	}
	for i := range b.Times {
		if !(b.Q025[i] <= b.Q25[i] && b.Q25[i] <= b.Median[i] && b.Median[i] <= b.Q75[i] && b.Q75[i] <= b.Q975[i]) {
			t.Fatalf("bands out of order at %d", i)
		}
	}
	if _, err := BandsOfRuns(nil, "I"); err == nil {
		t.Error("empty input must be rejected")
	}
}

func sampleEnsemble() EnsembleData {
	d := EmptyEnsemble([]float64{0, 1, 2}, 4)
	copy(d.I, []float64{1, 5, 2, 1, 9, 3, 1, 1, 0, 1, 7, 1})
	copy(d.CumInfections, []float64{1, 6, 8, 1, 10, 13, 1, 2, 2, 1, 8, 9})
	copy(d.Major, []uint8{1, 1, 0, 1})
	copy(d.Extinct, []uint8{0, 0, 1, 0})
	return d
}

func TestEnsembleHelpers(t *testing.T) {
	b, _ := BandsOf(sampleEnsemble(), "I")
	if !slices.Equal(b.Mean, []float64{1, 5.5, 1.5}) || !slices.Equal(b.Median, []float64{1, 6, 1.5}) {
		t.Errorf("mean %v median %v", b.Mean, b.Median)
	}
	near(t, "q025", b.Q025[1], 1+0.075*4, 1e-12)
	near(t, "q975", b.Q975[1], 7+0.925*2, 1e-12)
	s, _ := SummarizeEnsemble(sampleEnsemble(), 100)
	if s.FractionMajor != 0.75 || s.FractionFizzled != 0.25 || s.PeakInfectious.Median != 7 || s.PeakDay.Median != 1 {
		t.Errorf("summary %+v", s)
	}
	near(t, "major final size", s.FinalSizeFraction.Median, 0.09, 1e-12)
	near(t, "all final size", s.FinalSizeFractionAll.Median, (8+9)/2.0/100, 1e-12)
	d := sampleEnsemble()
	for i := range d.Major {
		d.Major[i] = 0
	}
	if s2, _ := SummarizeEnsemble(d, 100); s2.PeakInfectious != nil {
		t.Error("no peak statistics when no run is major")
	}
	for _, c := range []struct {
		r0   float64
		k    int
		want float64
	}{{2, 1, 0.5}, {2, 3, 0.875}, {1, 5, 0}, {0.5, 5, 0}} {
		if TheoreticalMajorProbability(c.r0, c.k) != c.want {
			t.Errorf("theory for R0=%g k=%d", c.r0, c.k)
		}
	}
	if _, err := BandsOf(EmptyEnsemble([]float64{0, 1}, 0), "I"); err == nil {
		t.Error("empty ensemble must be rejected")
	}
}
