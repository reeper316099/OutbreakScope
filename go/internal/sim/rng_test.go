package sim

import (
	"math"
	"path/filepath"
	"testing"
)

type katStream struct {
	Seed   uint32    `json:"seed"`
	Stream uint32    `json:"stream"`
	State  []uint32  `json:"state"`
	U32    []uint32  `json:"u32"`
	Floats []float64 `json:"floats"`
}

type katFile struct {
	Raw struct {
		State []uint32 `json:"state"`
		U32   []uint32 `json:"u32"`
	} `json:"raw_state_1_2_3_4"`
	Streams []katStream `json:"streams"`
}

// The vectors come from tools/gen_rng_kat.py, an independent Python implementation, so these are exact known answers.
func TestXoshiroKnownAnswers(t *testing.T) {
	var kat katFile
	readJSON(t, filepath.Join(fixturesDir, "rng_kat.json"), &kat)
	rng, err := NewRng(kat.Raw.State[0], kat.Raw.State[1], kat.Raw.State[2], kat.Raw.State[3])
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range kat.Raw.U32 {
		if got := rng.NextU32(); got != want {
			t.Fatalf("raw output %d: got %d want %d", i, got, want)
		}
	}
	for _, v := range kat.Streams {
		st := DeriveState(v.Seed, v.Stream)
		for i := range st {
			if st[i] != v.State[i] {
				t.Fatalf("state(seed %d, stream %d) word %d: got %d want %d", v.Seed, v.Stream, i, st[i], v.State[i])
			}
		}
		r := ForStream(v.Seed, v.Stream)
		for i, want := range v.U32 {
			if got := r.NextU32(); got != want {
				t.Fatalf("seed %d stream %d u32[%d]: got %d want %d", v.Seed, v.Stream, i, got, want)
			}
		}
		r2 := ForStream(v.Seed, v.Stream)
		for i, want := range v.Floats {
			if got := r2.NextFloat(); got != want {
				t.Fatalf("seed %d stream %d float[%d]: got %.17g want %.17g", v.Seed, v.Stream, i, got, want)
			}
		}
	}
}

func TestRngReproducibleAndDistinct(t *testing.T) {
	draw := func(seed, stream uint32) [5]uint32 {
		r := ForStream(seed, stream)
		var xs [5]uint32
		for i := range xs {
			xs[i] = r.NextU32()
		}
		return xs
	}
	if draw(7, 3) != draw(7, 3) {
		t.Error("same (seed, stream) must reproduce")
	}
	if draw(7, 3) == draw(8, 3) || draw(7, 3) == draw(7, 4) {
		t.Error("different seeds or streams must differ")
	}
	if _, err := NewRng(0, 0, 0, 0); err == nil {
		t.Error("all-zero state must be rejected")
	}
}

func TestUniformChiSquareAndSerialCorrelation(t *testing.T) {
	r := ForStream(2024, 0)
	const draws = 200_000
	var bins [10]float64
	prev, sx, sy, sxy, sxx, syy := r.NextFloat(), 0.0, 0.0, 0.0, 0.0, 0.0
	for i := 0; i < draws; i++ {
		x := r.NextFloat()
		bins[int(x*10)]++
		sx += prev
		sy += x
		sxy += prev * x
		sxx += prev * prev
		syy += x * x
		prev = x
	}
	chi2 := 0.0
	for _, c := range bins {
		e := float64(draws) / 10
		chi2 += (c - e) * (c - e) / e
	}
	if chi2 > 27.9 { // critical value at p = 0.001 for 9 degrees of freedom
		t.Errorf("chi-square %.2f exceeds 27.9", chi2)
	}
	n := float64(draws)
	corr := (n*sxy - sx*sy) / math.Sqrt((n*sxx-sx*sx)*(n*syy-sy*sy))
	if math.Abs(corr) > 0.01 {
		t.Errorf("serial correlation %.4f too large", corr)
	}
}

func TestExponentialMean(t *testing.T) {
	r := ForStream(5, 5)
	const draws = 200_000
	s := 0.0
	for i := 0; i < draws; i++ {
		s += r.Exponential(2.5)
	}
	near(t, "mean of Exp(2.5)", s/draws, 0.4, 4*0.4/math.Sqrt(draws))
}

// binomPmf is P(X = k) for Binomial(n, p) via logs.
func binomPmf(n int64, p float64, k int64) float64 {
	if k < 0 || k > n {
		return 0
	}
	return math.Exp(LogFactorial(n) - LogFactorial(k) - LogFactorial(n-k) + float64(k)*math.Log(p) + float64(n-k)*math.Log1p(-p))
}

func TestBinomialMomentsAndPmf(t *testing.T) {
	cases := []struct {
		n int64
		p float64
	}{{10, 0.3}, {100, 0.3}, {1000, 0.5}, {50, 0.9}, {200, 0.05}, {30, 0.5}}
	for _, c := range cases {
		r := ForStream(31337, uint32(c.n))
		const draws = 100_000
		counts := map[int64]int{}
		var s, ss float64
		for i := 0; i < draws; i++ {
			x := r.Binomial(c.n, c.p)
			if x < 0 || x > c.n {
				t.Fatalf("Binomial(%d,%g) returned %d", c.n, c.p, x)
			}
			counts[x]++
			s += float64(x)
			ss += float64(x) * float64(x)
		}
		mean := s / draws
		variance := ss/draws - mean*mean
		sd := math.Sqrt(float64(c.n) * c.p * (1 - c.p))
		if math.Abs(mean-float64(c.n)*c.p) > 4*sd/math.Sqrt(draws) {
			t.Errorf("Binomial(%d,%g) mean %.4f off", c.n, c.p, mean)
		}
		if math.Abs(variance-sd*sd)/(sd*sd) > 0.05 {
			t.Errorf("Binomial(%d,%g) variance %.4f off", c.n, c.p, variance)
		}
		// Pearson chi-square over cells with expected count >= 10 (tail cells pooled).
		chi2, cells, pooledExp, pooledObs := 0.0, 0, 1.0, 0
		for k := int64(0); k <= c.n; k++ {
			e := draws * binomPmf(c.n, c.p, k)
			if e >= 10 {
				d := float64(counts[k]) - e
				chi2 += d * d / e
				cells++
				pooledExp -= e / draws
			} else {
				pooledObs += counts[k]
			}
		}
		if pooledExp*draws > 10 {
			d := float64(pooledObs) - pooledExp*draws
			chi2 += d * d / (pooledExp * draws)
			cells++
		}
		df := float64(cells - 1)
		if chi2 > df+5*math.Sqrt(2*df) { // generous: about p < 1e-5 for a correct sampler
			t.Errorf("Binomial(%d,%g) chi-square %.1f with %v df", c.n, c.p, chi2, df)
		}
	}
}

func TestBinomialLargeNAndEdgeCases(t *testing.T) {
	r := ForStream(1, 1)
	const draws = 20_000
	var s, ss float64
	for i := 0; i < draws; i++ {
		x := float64(r.Binomial(1_000_000, 0.1))
		s += x
		ss += x * x
	}
	mean := s / draws
	sd := math.Sqrt(ss/draws - mean*mean)
	near(t, "mean", mean, 100_000, 4*300/math.Sqrt(draws))
	if math.Abs(sd-300)/300 > 0.03 {
		t.Errorf("sd %.2f, want about 300", sd)
	}
	r = ForStream(1, 0)
	if r.Binomial(0, 0.5) != 0 || r.Binomial(10, 0) != 0 || r.Binomial(10, 1) != 10 {
		t.Error("edge cases")
	}
	for _, bad := range []func(){
		func() { r.Binomial(-1, 0.5) },
		func() { r.Binomial(10, math.NaN()) },
		func() { r.Binomial(10, 1.1) },
	} {
		func() {
			defer func() {
				if _, ok := recover().(*ParamError); !ok {
					t.Error("invalid argument must panic with *ParamError")
				}
			}()
			bad()
		}()
	}
}

func TestGammaPoissonNegBinMoments(t *testing.T) {
	r := ForStream(99, 1)
	const draws = 100_000
	for _, shape := range []float64{0.5, 2, 7.5} {
		s := 0.0
		for i := 0; i < draws; i++ {
			s += r.Gamma(shape)
		}
		near(t, "gamma mean", s/draws, shape, 5*math.Sqrt(shape/draws))
	}
	for _, mu := range []float64{0.3, 4, 120} {
		s := 0.0
		for i := 0; i < draws; i++ {
			s += float64(r.Poisson(mu))
		}
		near(t, "poisson mean", s/draws, mu, 5*math.Sqrt(mu/draws))
	}
	var s, ss float64
	for i := 0; i < draws; i++ {
		x := float64(r.NegativeBinomial(20, 5))
		s += x
		ss += x * x
	}
	mean := s / draws
	near(t, "negbin mean", mean, 20, 0.3)
	near(t, "negbin variance", ss/draws-mean*mean, 20+400.0/5, 4)
}

func TestLogFactorial(t *testing.T) {
	if LogFactorial(0) != 0 {
		t.Error("ln 0! must be 0")
	}
	near(t, "ln 10!", LogFactorial(10), 15.104412573075516, 1e-12)
	for _, n := range []int64{257, 1000, 100000} {
		direct := 0.0
		for i := int64(2); i <= n; i++ {
			direct += math.Log(float64(i))
		}
		if math.Abs(LogFactorial(n)-direct)/direct > 1e-12 {
			t.Errorf("Stirling branch at %d", n)
		}
	}
}

func TestSpecialFunctions(t *testing.T) {
	near(t, "lgamma(0.5)", LogGamma(0.5), math.Log(math.Sqrt(math.Pi)), 1e-14)
	near(t, "lgamma(5)", LogGamma(5), math.Log(24), 1e-13)
	near(t, "trigamma(1)", Trigamma(1), math.Pi*math.Pi/6, 1e-10)
	near(t, "invlogit(logit)", InvLogit(Logit(0.3)), 0.3, 1e-15)
	if !math.IsNaN(LogGamma(-1)) {
		t.Error("lgamma of a non-positive number is NaN")
	}
}
