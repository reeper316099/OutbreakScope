package sim

import (
	"context"
	"math"
	"strings"
	"testing"
)

func TestLikelihoodsAgainstHandComputedValues(t *testing.T) {
	near(t, "Poisson y=3 mu=2", PoissonLogPmf(3, 2), 3*math.Log(2)-2-math.Log(6), 1e-13)
	near(t, "Poisson y=0", PoissonLogPmf(0, 1.5), -1.5, 1e-14)
	if PoissonLogPmf(0, 0) != 0 || !math.IsInf(PoissonLogPmf(2, 0), -1) {
		t.Error("Poisson with mu = 0")
	}
	s := 0.0
	for y := 0; y < 80; y++ {
		s += math.Exp(PoissonLogPmf(float64(y), 7.3))
	}
	near(t, "Poisson pmf sums to 1", s, 1, 1e-12)
	near(t, "negbin k=1 is geometric", NegbinLogPmf(2, 1, 1), math.Log(1.0/8), 1e-13)
	near(t, "negbin y=0", NegbinLogPmf(0, 3, 2), 2*math.Log(2.0/5), 1e-13)
	var sum, m, v float64
	for y := 0; y < 2000; y++ {
		p := math.Exp(NegbinLogPmf(float64(y), 6, 2.5))
		sum += p
		m += float64(y) * p
		v += float64(y*y) * p
	}
	near(t, "negbin sums to 1", sum, 1, 1e-10)
	near(t, "negbin mean", m, 6, 1e-8)
	near(t, "negbin variance", v-m*m, 6+36/2.5, 1e-6)
	near(t, "negbin approaches Poisson", NegbinLogPmf(4, 3, 1e8), PoissonLogPmf(4, 3), 1e-6)
	near(t, "total adds terms", LogLikelihood(Poisson, []float64{3, 0}, []float64{2, 1.5}, math.Inf(1)), PoissonLogPmf(3, 2)+PoissonLogPmf(0, 1.5), 1e-14)
	if !finite(LogLikelihood(Poisson, []float64{0, 0}, []float64{0, 0}, math.Inf(1))) {
		t.Error("tiny expectations must be floored")
	}
	if CountVariance(Poisson, 5, 0) != 5 || CountVariance(NegBin, 5, 2) != 5+12.5 {
		t.Error("count variance")
	}
}

func TestNelderMead(t *testing.T) {
	quad := func(x []float64) float64 { return (x[0]-3)*(x[0]-3) + 2*(x[1]+2)*(x[1]+2) + 5 }
	r := NelderMead(quad, []float64{0, 0}, NelderMeadOptions{})
	near(t, "x0", r.X[0], 3, 1e-5)
	near(t, "x1", r.X[1], -2, 1e-5)
	near(t, "value", r.Value, 5, 1e-9)
	if !r.Converged {
		t.Error("quadratic must converge")
	}
	rosen := func(x []float64) float64 { return 100*math.Pow(x[1]-x[0]*x[0], 2) + math.Pow(1-x[0], 2) }
	ms, err := MultiStart(rosen, [][]float64{{-1.2, 1}}, NelderMeadOptions{MaxIterations: 2000}, nil)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "Rosenbrock x", ms.Best.X[0], 1, 1e-4)
	near(t, "Rosenbrock y", ms.Best.X[1], 1, 1e-4)
	if ms.Best.Value > 1e-8 {
		t.Errorf("Rosenbrock value %g", ms.Best.Value)
	}
	himmel := func(x []float64) float64 { return math.Pow(x[0]*x[0]+x[1]-11, 2) + math.Pow(x[0]+x[1]*x[1]-7, 2) }
	hm, _ := MultiStart(himmel, [][]float64{{0, 0}, {-4, 4}, {-4, -4}, {4, -4}, {2, 2}}, NelderMeadOptions{MaxIterations: 1000}, nil)
	if hm.Best.Value > 1e-8 || hm.Agreeing != 5 || !hm.Reliable {
		t.Errorf("Himmelblau: %+v", hm)
	}
	bad := func(x []float64) float64 {
		switch {
		case x[0] < -5:
			return math.NaN()
		case x[0] > 5:
			return math.Inf(1)
		}
		return (x[0] - 1) * (x[0] - 1)
	}
	near(t, "NaN and Inf are bad points", NelderMead(bad, []float64{4}, NelderMeadOptions{}).X[0], 1, 1e-4)
	if NelderMead(rosen, []float64{-1.2, 1}, NelderMeadOptions{MaxIterations: 10}).Converged {
		t.Error("a tiny iteration budget must report non-convergence")
	}
	if _, err := MultiStart(rosen, nil, NelderMeadOptions{}, nil); err == nil {
		t.Error("multiStart needs a starting point")
	}
}

func stdNormal(u []float64) float64 { return -0.5 * u[0] * u[0] }

func TestMetropolisOnKnownDistributions(t *testing.T) {
	var cols [][]float64
	for i := 0; i < 4; i++ {
		c, err := RunChain(ChainOptions{LogPosterior: stdNormal, Start: []float64{float64(i)*3 - 4.5}, Iterations: 20000, BurnIn: 2000, InitialSd: []float64{1}, Seed: 7, ChainIndex: uint32(i)})
		if err != nil {
			t.Fatal(err)
		}
		cols = append(cols, c.Column(0))
	}
	s := Summarize(cols)
	ess := EffectiveSampleSize(cols)
	if math.Abs(s.Mean) >= 4/math.Sqrt(ess) || math.Abs(s.Sd*s.Sd-1) >= 0.08 || SplitRhat(cols) >= 1.02 || ess <= 2000 {
		t.Errorf("standard normal: mean %.4f var %.4f rhat %.4f ess %.0f", s.Mean, s.Sd*s.Sd, SplitRhat(cols), ess)
	}
	const sd1, sd2, r = 1.0, 3.0, 0.9
	logp := func(u []float64) float64 {
		a, b := u[0]/sd1, u[1]/sd2
		return -0.5 * (a*a - 2*r*a*b + b*b) / (1 - r*r)
	}
	var xs, ys [][]float64
	for i := 0; i < 4; i++ {
		c, err := RunChain(ChainOptions{LogPosterior: logp, Start: []float64{float64(i) - 1.5, (float64(i) - 1.5) * 3}, Iterations: 30000, BurnIn: 5000, InitialSd: []float64{0.5, 1.5}, Seed: 11, ChainIndex: uint32(i)})
		if err != nil {
			t.Fatal(err)
		}
		xs, ys = append(xs, c.Column(0)), append(ys, c.Column(1))
	}
	sx, sy := Summarize(xs), Summarize(ys)
	var allX, allY []float64
	for i := range xs {
		allX, allY = append(allX, xs[i]...), append(allY, ys[i]...)
	}
	rho := Correlation(allX, allY)
	if math.Abs(sx.Mean) >= 0.12 || math.Abs(sy.Mean) >= 0.36 || math.Abs(sx.Sd-1) >= 0.1 || math.Abs(sy.Sd-3) >= 0.3 || math.Abs(rho-0.9) >= 0.03 || SplitRhat(xs) >= 1.05 {
		t.Errorf("bivariate: means %.3f %.3f sds %.3f %.3f rho %.3f", sx.Mean, sy.Mean, sx.Sd, sy.Sd, rho)
	}
}

func TestChainAdaptsOnlyDuringBurnInAndIsReproducible(t *testing.T) {
	opts := ChainOptions{LogPosterior: stdNormal, Start: []float64{0}, Iterations: 3000, BurnIn: 1500, InitialSd: []float64{0.1}, Seed: 3, ChainIndex: 0}
	a, _ := RunChain(opts)
	b, _ := RunChain(opts)
	opts.ChainIndex = 1
	c, _ := RunChain(opts)
	if len(a.AdaptationIterations) == 0 {
		t.Error("the proposal must adapt during burn-in")
	}
	for _, it := range a.AdaptationIterations {
		if it >= 1500 {
			t.Errorf("adaptation at iteration %d, after burn-in", it)
		}
	}
	same := func(x, y ChainResult) bool {
		for i := range x.Samples {
			if x.Samples[i] != y.Samples[i] {
				return false
			}
		}
		return true
	}
	if !same(a, b) || same(a, c) {
		t.Error("same seed and chain index reproduce exactly; different chain indexes differ")
	}
	opts.ChainIndex, opts.Thin = 0, 5
	th, _ := RunChain(opts)
	if len(th.LogPosterior) != 600 || th.Dim != 1 {
		t.Errorf("thinning keeps every 5th draw: %d", len(th.LogPosterior))
	}
	if _, err := RunChain(ChainOptions{LogPosterior: func(u []float64) float64 { return math.Inf(-1) }, Start: []float64{0}, Iterations: 10, InitialSd: []float64{1}}); err == nil {
		t.Error("an impossible start must be rejected")
	}
	if _, err := RunChain(ChainOptions{LogPosterior: stdNormal, Start: []float64{0}, Iterations: 10, InitialSd: []float64{1, 2}}); err == nil {
		t.Error("a wrong number of initial sds must be rejected")
	}
	if Cholesky([][]float64{{4, 2}, {2, 3}}) == nil || Cholesky([][]float64{{1, 2}, {2, 1}}) != nil {
		t.Error("cholesky factors a PD matrix and rejects a non-PD one")
	}
	inv := InvertSpd([][]float64{{4, 2}, {2, 3}})
	near(t, "inverse", inv[0][0], 3.0/8, 1e-14)
	near(t, "inverse off-diagonal", inv[0][1], -2.0/8, 1e-14)
}

// ar1 makes an autoregressive chain with stationary variance 1.
func ar1(phi float64, n int, seed, stream uint32, offset float64) []float64 {
	rng := ForStream(seed, stream)
	out := make([]float64, n)
	x := rng.Normal()
	for i := range out {
		x = phi*x + math.Sqrt(1-phi*phi)*rng.Normal()
		out[i] = x + offset
	}
	return out
}

func TestRhatAndEssBehaveSensibly(t *testing.T) {
	good := [][]float64{ar1(0, 2000, 21, 0, 0), ar1(0, 2000, 21, 1, 0), ar1(0, 2000, 21, 2, 0), ar1(0, 2000, 21, 3, 0)}
	if SplitRhat(good) >= 1.01 {
		t.Error("independent chains: R-hat near 1")
	}
	if e := EffectiveSampleSize(good); e <= 0.8*8000 || e >= 1.6*8000 {
		t.Errorf("ESS of independent draws %.0f", e)
	}
	corr := [][]float64{ar1(0.9, 2000, 22, 0, 0), ar1(0.9, 2000, 22, 1, 0), ar1(0.9, 2000, 22, 2, 0), ar1(0.9, 2000, 22, 3, 0)}
	if e := EffectiveSampleSize(corr); e <= 421/1.5 || e >= 421*1.5 {
		t.Errorf("ESS of phi = 0.9 chains %.0f, want about 421", e)
	}
	var bad [][]float64
	for i, off := range []float64{0, 3, 6, 9} {
		bad = append(bad, ar1(0.5, 1000, 23, uint32(i), off))
	}
	rhat := SplitRhat(bad)
	v := ConvergenceVerdict([]ParamDiagnostics{{Name: "R0", Rhat: rhat, Ess: EffectiveSampleSize(bad)}}, []float64{0.3})
	if rhat <= 2 || v.Converged || !strings.Contains(strings.Join(v.Reasons, " "), "R-hat") {
		t.Errorf("stuck chains must be flagged: rhat %.2f %+v", rhat, v)
	}
	drift := [][]float64{ar1(0, 1000, 24, 0, 0), ar1(0, 1000, 24, 1, 0)}
	for _, c := range drift {
		for i := range c {
			c[i] = c[i]*0.3 + float64(i)/250
		}
	}
	if SplitRhat(drift) <= RhatMax {
		t.Error("a drifting chain is caught by splitting chains in half")
	}
	ok := []ParamDiagnostics{{Name: "a", Rhat: 1.01, Ess: 500}}
	if !ConvergenceVerdict(ok, []float64{0.25}).Converged ||
		ConvergenceVerdict([]ParamDiagnostics{{Name: "a", Rhat: 1.01, Ess: EssMin - 1}}, []float64{0.25}).Converged ||
		ConvergenceVerdict([]ParamDiagnostics{{Name: "a", Rhat: RhatMax, Ess: 500}}, []float64{0.25}).Converged {
		t.Error("verdict thresholds")
	}
	w := ConvergenceVerdict(ok, []float64{AcceptRange[0] - 0.05})
	if !w.Converged || len(w.Warnings) != 1 {
		t.Error("odd acceptance only warns")
	}
	if ConvergenceVerdict([]ParamDiagnostics{{Name: "a", Rhat: math.NaN(), Ess: math.NaN()}}, nil).Converged {
		t.Error("undefined diagnostics are not converged")
	}
	c2 := make([]float64, 100)
	c3 := make([]float64, 100)
	for i := range c2 {
		c2[i], c3[i] = 2, 3
	}
	if SplitRhat([][]float64{c2, c2}) != 1 || !math.IsInf(SplitRhat([][]float64{c2, c3}), 1) || !math.IsNaN(SplitRhat([][]float64{{1, 2}})) || !math.IsNaN(EffectiveSampleSize([][]float64{{1, 2, 3}, {2, 3, 4}})) {
		t.Error("degenerate inputs")
	}
	s := Summarize([][]float64{{1, 2, 3, 4, 5}})
	if s.Mean != 3 || s.Median != 3 {
		t.Error("summarize")
	}
	near(t, "correlation +1", Correlation([]float64{1, 2, 3, 4}, []float64{2, 4, 6, 8}), 1, 1e-14)
	near(t, "correlation -1", Correlation([]float64{1, 2, 3, 4}, []float64{8, 6, 4, 2}), -1, 1e-14)
}

func testConfig(over func(*FitConfig)) FitConfig {
	c := FitConfig{
		Model: SEIR, Population: 1_000_000,
		Values: NaturalParams{R0: 2, I0: 20, Rho: 0.3, Dispersion: 20, IncubationDays: 3, InfectiousDays: 5},
		Fitted: []FitParamName{ParamR0, ParamI0, ParamRho}, Likelihood: Poisson, Priors: DefaultPriors(),
	}
	if over != nil {
		over(&c)
	}
	return c
}

func testTruth(over func(*NaturalParams)) NaturalParams {
	p := NaturalParams{R0: 2.2, I0: 20, Rho: 0.3, Dispersion: 20, IncubationDays: 3, InfectiousDays: 5}
	if over != nil {
		over(&p)
	}
	return p
}

func TestObservationModel(t *testing.T) {
	c := testConfig(func(c *FitConfig) { c.Model = SIR })
	ivs := make([]DayInterval, 400)
	for i := range ivs {
		ivs[i] = DayInterval{StartDay: float64(i), EndDay: float64(i + 1)}
	}
	mu := ExpectedCounts(c, testTruth(func(p *NaturalParams) { p.R0, p.Rho, p.I0 = 2, 1, 1 }), ivs)
	total := 0.0
	for _, m := range mu {
		total += m
	}
	z, _ := FinalSizeFraction(2)
	if math.Abs(total/c.Population-z) > 1e-4 {
		t.Errorf("summed expected counts %.6f of N, want final size %.6f", total/c.Population, z)
	}
	half := ExpectedCounts(c, testTruth(func(p *NaturalParams) { p.R0, p.Rho, p.I0 = 2, 0.5, 1 }), ivs)
	for i := range half {
		near(t, "rho scales linearly", half[i], 0.5*mu[i], 1e-9)
	}
	c.ReportingDelayDays = 3
	delayed := ExpectedCounts(c, testTruth(func(p *NaturalParams) { p.R0, p.Rho, p.I0 = 2, 1, 1 }), ivs)
	for i := 0; i < 3; i++ {
		if delayed[i] > mu[0]+1e-9 && i == 0 {
			t.Error("delay shifts the curve")
		}
	}
	near(t, "shifted by 3 days", delayed[10], mu[7], 1e-6*mu[7]+1e-9)
	for _, bad := range []NaturalParams{testTruth(func(p *NaturalParams) { p.R0 = -1 }), testTruth(func(p *NaturalParams) { p.Rho = 1.5 }), testTruth(func(p *NaturalParams) { p.R0, p.InfectiousDays = 50, 0.1 }), testTruth(func(p *NaturalParams) { p.I0 = math.NaN() })} {
		if ExpectedCounts(testConfig(nil), bad, ivs[:5]) != nil {
			t.Error("invalid or too-stiff parameters give nil (probability zero), not garbage")
		}
	}
}

func TestPriorsAndTransforms(t *testing.T) {
	defs := ParamSpace(testConfig(func(c *FitConfig) {
		c.Likelihood = NegBin
		c.Fitted = []FitParamName{ParamR0, ParamI0, ParamRho, ParamDispersion, ParamInfectious}
	}))
	if len(defs) != 5 {
		t.Fatalf("expected 5 fitted parameters, got %d", len(defs))
	}
	for _, d := range defs {
		// the prior density in the unbounded coordinate integrates to 1
		sum, h := 0.0, 0.001
		for u := -30.0; u < 30; u += h {
			sum += math.Exp(LogPriorU(d, u)) * h
		}
		near(t, string(d.Name)+" prior integrates to 1", sum, 1, 2e-3)
		// prior sd matches sampled sd
		rng := ForStream(5, 5)
		var s, ss float64
		const n = 100_000
		for i := 0; i < n; i++ {
			u := SamplePriorU(d, rng)
			s += u
			ss += u * u
		}
		mean := s / n
		sd := math.Sqrt(ss/n - mean*mean)
		if math.Abs(sd-PriorSdU(d))/PriorSdU(d) > 0.03 {
			t.Errorf("%s prior sd %.4f vs sampled %.4f", d.Name, PriorSdU(d), sd)
		}
		near(t, string(d.Name)+" transform round trip", ToUnbounded(d, ToNaturalValue(d, 0.37)), 0.37, 1e-12)
	}
}

var quickRun = FitRunOptions{Seed: 99, Restarts: 5, Chains: 3, BurnIn: 1500, Iterations: 2500, Thin: 5}

func synth(t *testing.T, c FitConfig, truth NaturalParams, intervalDays, obs int, seed uint32) ObservedSeries {
	t.Helper()
	s, err := GenerateSynthetic(SyntheticSpec{Config: c, Truth: truth, IntervalDays: intervalDays, Observations: obs, Seed: seed})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSyntheticDataAndLikelihoodSurface(t *testing.T) {
	c := testConfig(nil)
	truth := testTruth(nil)
	a, b, d := synth(t, c, truth, 7, 26, 5), synth(t, c, truth, 7, 26, 5), synth(t, c, truth, 7, 26, 6)
	same, differ := true, false
	for i := range a.Counts {
		same = same && a.Counts[i] == b.Counts[i]
		differ = differ || a.Counts[i] != d.Counts[i]
	}
	if !same || !differ {
		t.Error("synthetic data are reproducible from the seed and differ across seeds")
	}
	ev := NewFitEvaluator(c, a)
	u := func(r0, i0, rho float64) []float64 {
		return []float64{math.Log(r0), math.Log(i0), Logit(rho)}
	}
	best := ev.LogPosterior(u(2.2, 20, 0.3))
	for _, wrong := range [][]float64{u(1.4, 20, 0.3), u(3.5, 20, 0.3), u(2.2, 20, 0.05), u(2.2, 2000, 0.3)} {
		if ev.LogPosterior(wrong) >= best {
			t.Error("the log posterior must be higher at the true parameters than at clearly wrong ones")
		}
	}
	nb := testConfig(func(c *FitConfig) { c.Likelihood = NegBin })
	nbSeries := synth(t, nb, testTruth(func(p *NaturalParams) { p.Dispersion = 3 }), 7, 40, 8)
	po := synth(t, c, truth, 7, 40, 8)
	disp := func(s ObservedSeries, cfg FitConfig, p NaturalParams) float64 {
		mu := ExpectedCounts(cfg, p, SeriesIntervals(s))
		sum := 0.0
		for i, y := range s.Counts {
			sum += (y - mu[i]) * (y - mu[i]) / mu[i]
		}
		return sum / float64(len(mu))
	}
	if disp(nbSeries, nb, testTruth(nil)) <= 2*disp(po, c, truth) {
		t.Error("negative-binomial synthetic data are over-dispersed relative to Poisson")
	}
}

func TestFitRecoversKnownParameters(t *testing.T) {
	c := testConfig(nil)
	series := synth(t, c, testTruth(func(p *NaturalParams) { p.R0, p.I0, p.Rho = 2.4, 15, 0.25 }), 7, 26, 31)
	fit, err := FitSeries(c, series, quickRun)
	if err != nil {
		t.Fatal(err)
	}
	m := fit.ModeParams()
	if math.Abs(m.R0-2.4)/2.4 >= 0.12 || math.Abs(m.Rho-0.25)/0.25 >= 0.25 || !fit.Verdict.Converged {
		t.Errorf("mode R0 %.3f rho %.3f converged %v", m.R0, m.Rho, fit.Verdict.Converged)
	}
}

func TestFitCoverageOverRepeatedTrials(t *testing.T) {
	c := testConfig(nil)
	hits := map[FitParamName]int{}
	rng := ForStream(404, 1)
	converged := 0
	for k := 0; k < 6; k++ {
		truth := testTruth(func(p *NaturalParams) {
			p.R0, p.I0, p.Rho = 1.8+1.2*rng.NextFloat(), 10+20*rng.NextFloat(), 0.15+0.3*rng.NextFloat()
		})
		series := synth(t, c, truth, 7, 26, uint32(1000+k))
		o := quickRun
		o.Seed = uint32(500 + k)
		fit, err := FitSeries(c, series, o)
		if err != nil {
			t.Fatal(err)
		}
		if fit.Verdict.Converged {
			converged++
		}
		for j, d := range fit.Defs {
			want := map[FitParamName]float64{ParamR0: truth.R0, ParamI0: truth.I0, ParamRho: truth.Rho}[d.Name]
			if want >= fit.Summaries[j].Q025 && want <= fit.Summaries[j].Q975 {
				hits[d.Name]++
			}
		}
	}
	t.Logf("coverage hits out of 6: %v, converged fits: %d", hits, converged)
	for _, n := range []FitParamName{ParamR0, ParamI0, ParamRho} {
		if hits[n] < 5 {
			t.Errorf("%s: 95%% interval contained the truth in only %d of 6 trials", n, hits[n])
		}
	}
	if converged < 5 {
		t.Errorf("only %d of 6 fits converged", converged)
	}
}

func TestNegBinFitFindsFiniteDispersion(t *testing.T) {
	c := testConfig(func(c *FitConfig) {
		c.Likelihood = NegBin
		c.Fitted = []FitParamName{ParamR0, ParamI0, ParamRho, ParamDispersion}
	})
	series := synth(t, c, testTruth(func(p *NaturalParams) { p.R0, p.I0, p.Rho, p.Dispersion = 2.3, 15, 0.3, 5 }), 7, 30, 21)
	fit, err := FitSeries(c, series, quickRun)
	if err != nil {
		t.Fatal(err)
	}
	for j, d := range fit.Defs {
		if d.Name == ParamDispersion && (fit.Summaries[j].Median < 1 || fit.Summaries[j].Median > 60) {
			t.Errorf("dispersion median %.2f", fit.Summaries[j].Median)
		}
	}
}

func TestIdentifiabilityWarnings(t *testing.T) {
	c := testConfig(func(c *FitConfig) { c.Priors.I0 = LogNormalPrior{Median: 100, SigmaLog: 2} })
	// 16 days of daily data: cumulative infections stay far below 1% of N, so counts ~ rho * I0 * exp(r t) and only the product rho * I0 (and r) is determined.
	series := synth(t, c, testTruth(func(p *NaturalParams) { p.R0, p.I0, p.Rho = 2.2, 300, 0.1 }), 1, 16, 12)
	o := quickRun
	o.Chains, o.BurnIn, o.Iterations, o.Thin = 3, 3000, 4000, 5
	fit, err := FitSeries(c, series, o)
	if err != nil {
		t.Fatal(err)
	}
	foundPair, foundWide := false, false
	for _, w := range fit.Warnings {
		if w.Kind == "correlation" && len(w.Params) == 2 && strings.Contains(w.Message, "strongly linked") {
			foundPair = true
		}
		if w.Kind == "prior-dominated" || w.Kind == "wide" {
			foundWide = true
		}
	}
	if !foundPair || !foundWide {
		t.Errorf("early-phase data cannot separate I0 from rho: warnings %+v", fit.Warnings)
	}
}

func TestMisfitWarningsAndPredictiveBands(t *testing.T) {
	quiet := GoodnessOfFit{Coverage95: 0.95, PearsonPerObservation: 1, R2: 0.9}
	if len(MisfitWarnings(quiet, Poisson)) != 0 {
		t.Error("stays quiet for a good fit")
	}
	bad := GoodnessOfFit{Coverage95: 0.5, PearsonPerObservation: 5, R2: 0.2}
	w := MisfitWarnings(bad, Poisson)
	if len(w) != 3 || !strings.Contains(w[1], "negative-binomial") || strings.Contains(MisfitWarnings(bad, NegBin)[1], "negative-binomial") {
		t.Errorf("misfit warnings: %v", w)
	}
	c := testConfig(nil)
	series := synth(t, c, testTruth(func(p *NaturalParams) { p.R0, p.I0, p.Rho = 2.4, 15, 0.25 }), 7, 26, 31)
	fit, _ := FitSeries(c, series, quickRun)
	ev := NewFitEvaluator(c, series)
	pred := PosteriorPredictive(ev, fit.Draws, SeriesIntervals(series), 3, 0)
	for i := range pred.Observed.Median {
		o, e := pred.Observed, pred.Expected
		if !(o.Q025[i] <= o.Q25[i] && o.Q25[i] <= o.Median[i] && o.Median[i] <= o.Q75[i] && o.Q75[i] <= o.Q975[i]) || e.Q025[i] > e.Q975[i] {
			t.Fatalf("bands out of order at %d", i)
		}
	}
	g := ComputeGoodnessOfFit(series, pred, Poisson, math.Inf(1))
	if g.Coverage95 < 0.85 || g.R2 < 0.9 || len(g.Residuals) != 26 || len(MisfitWarnings(g, Poisson)) != 0 {
		t.Errorf("a good fit covers most observations: %+v", g)
	}
}

func TestParallelFitEqualsSequentialFitAndCanBeCancelled(t *testing.T) {
	c := testConfig(nil)
	series := synth(t, c, testTruth(func(p *NaturalParams) { p.R0, p.I0, p.Rho = 2.4, 15, 0.25 }), 7, 26, 31)
	o := quickRun.WithLength("quick")
	seq, err := FitSeries(c, series, o)
	if err != nil {
		t.Fatal(err)
	}
	var lastFraction float64
	par, err := RunFit(context.Background(), c, series, o, func(f float64, stage string) { lastFraction = f })
	if err != nil {
		t.Fatal(err)
	}
	if lastFraction != 1 {
		t.Errorf("progress must end at 1, got %v", lastFraction)
	}
	for i := range seq.Draws {
		for j := range seq.Draws[i] {
			if seq.Draws[i][j] != par.Draws[i][j] {
				t.Fatal("the parallel fit must equal the sequential fit exactly")
			}
		}
	}
	long := quickRun.WithLength("long")
	ctx, cancel := context.WithCancel(context.Background())
	_, err = RunFit(ctx, c, series, long, func(f float64, stage string) {
		if stage == "Sampling the posterior" && f > 0.2 {
			cancel()
		}
	})
	if err != context.Canceled {
		t.Errorf("a cancelled fit must return context.Canceled, got %v", err)
	}
}

func TestSuggestConfigAndParamSpace(t *testing.T) {
	s := ObservedSeries{Counts: []float64{0, 0, 4, 9, 20}, EndDays: []float64{7, 14, 21, 28, 35}, IntervalDays: 7}
	c := SuggestConfig(s, SuggestOptions{})
	if c.Model != SEIR || c.Population != 1_000_000 || len(c.Fitted) != 3 || c.Values.I0 < 1 || c.Values.Rho <= 0 || c.Values.Rho > 0.9 {
		t.Errorf("suggested config: %+v", c)
	}
	sir := testConfig(func(c *FitConfig) { c.Model = SIR; c.Fitted = []FitParamName{ParamIncubation} })
	for _, d := range ParamSpace(sir) {
		if d.Name == ParamIncubation {
			t.Error("SIR has no incubation parameter")
		}
	}
	if toPrecision(0.00123, 2) != "0.0012" || toPrecision(12345, 2) != "1.2e+4" || toPrecision(0.5, 2) != "0.50" {
		t.Errorf("toPrecision: %s %s %s", toPrecision(0.00123, 2), toPrecision(12345, 2), toPrecision(0.5, 2))
	}
}
