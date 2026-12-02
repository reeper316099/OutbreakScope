package sim

import (
	"math"
	"math/bits"
)

// Seeded, documented PRNG. No math/rand anywhere in simulation code.
//
// Generator: xoshiro128** (Blackman & Vigna 2018, public domain; https://prng.di.unimi.it/xoshiro128starstar.c)
// with a 128-bit state of four uint32 words. A user seed and a stream index are absorbed into the state with the
// murmur3 finalizer, exactly as in the JavaScript version, so the same (seed, stream) gives the same raw bits in both.
// Realization i of a run uses stream i, so results do not depend on how realizations are divided among goroutines.

// fmix32 is the murmur3 32-bit finalizer: a bijective bit mixer.
func fmix32(h uint32) uint32 {
	h ^= h >> 16
	h *= 0x85ebca6b
	h ^= h >> 13
	h *= 0xc2b2ae35
	h ^= h >> 16
	return h
}

const (
	golden    = 0x9e3779b9
	twoPow32  = 4294967296.0
	maxLogFac = 256
)

// DeriveState derives four state words from (seed, stream); the same inputs always give the same state.
func DeriveState(seed, stream uint32) [4]uint32 {
	w := [4]uint32{0x243f6a88, 0x85a308d3, 0x13198a2e, 0x03707344} // hex digits of pi: arbitrary non-zero start
	absorb := func(x uint32) {
		for j := 0; j < 4; j++ {
			w[j] = fmix32(w[j] ^ x ^ (uint32(j+1) * golden))
		}
		for round := 0; round < 2; round++ {
			for j := 0; j < 4; j++ {
				next := (j + 1) & 3
				w[next] += bits.RotateLeft32(w[j], 7+j)
			}
		}
	}
	absorb(seed)
	absorb(stream)
	absorb(0x5bd1e995)
	return w
}

var logFactTable = func() [maxLogFac + 1]float64 {
	var t [maxLogFac + 1]float64
	for i := 1; i <= maxLogFac; i++ {
		t[i] = t[i-1] + math.Log(float64(i))
	}
	return t
}()

// LogFactorial is ln(n!) for integer n >= 0; Stirling series with 1/(12n), 1/(360 n^3), 1/(1260 n^5) terms above 256.
func LogFactorial(n int64) float64 {
	if n <= maxLogFac {
		return logFactTable[n]
	}
	x := float64(n)
	n2 := x * x
	return x*math.Log(x) - x + 0.5*math.Log(2*math.Pi*x) + 1/(12*x) - 1/(360*x*n2) + 1/(1260*x*n2*n2)
}

// Rng is a xoshiro128** generator with the sampling methods the simulators need. It is not safe for concurrent use.
type Rng struct {
	s0, s1, s2, s3 uint32
	spare          float64
	hasSpare       bool
}

// NewRng creates a generator from an explicit 128-bit state, which must not be all zero.
func NewRng(s0, s1, s2, s3 uint32) (*Rng, error) {
	if s0|s1|s2|s3 == 0 {
		return nil, newParamError("rng", CodeOutOfRange, "xoshiro state must not be all zero.")
	}
	return &Rng{s0: s0, s1: s1, s2: s2, s3: s3}, nil
}

// ForStream returns the generator for (seed, stream).
func ForStream(seed, stream uint32) *Rng {
	st := DeriveState(seed, stream)
	return &Rng{s0: st[0], s1: st[1], s2: st[2], s3: st[3]}
}

// NextU32 returns the next 32 random bits (one xoshiro128** step).
func (r *Rng) NextU32() uint32 {
	result := bits.RotateLeft32(r.s1*5, 7) * 9
	t := r.s1 << 9
	r.s2 ^= r.s0
	r.s3 ^= r.s1
	r.s1 ^= r.s2
	r.s0 ^= r.s3
	r.s2 ^= t
	r.s3 = bits.RotateLeft32(r.s3, 11)
	return result
}

// NextFloat returns a uniform double in [0, 1) with 53 random bits (two 32-bit draws).
func (r *Rng) NextFloat() float64 {
	hi := r.NextU32() >> 5 // 27 bits
	lo := r.NextU32() >> 6 // 26 bits
	return (float64(hi)*67108864 + float64(lo)) / 9007199254740992
}

// Normal returns a standard normal draw (Box-Muller; the second value of each pair is cached).
func (r *Rng) Normal() float64 {
	if r.hasSpare {
		r.hasSpare = false
		return r.spare
	}
	radius := math.Sqrt(-2 * math.Log(1-r.NextFloat()))
	angle := 2 * math.Pi * r.NextFloat()
	r.spare = radius * math.Sin(angle)
	r.hasSpare = true
	return radius * math.Cos(angle)
}

// Gamma returns a Gamma(shape, scale 1) draw (Marsaglia-Tsang 2000; shape < 1 uses Gamma(a) = Gamma(a+1) * U^(1/a)).
func (r *Rng) Gamma(shape float64) float64 {
	if !(shape > 0) {
		panic(newParamError("shape", CodeOutOfRange, "Gamma shape must be positive."))
	}
	if shape < 1 {
		return r.Gamma(shape+1) * math.Pow(1-r.NextFloat(), 1/shape)
	}
	d := shape - 1.0/3
	c := 1 / math.Sqrt(9*d)
	for {
		var x, v float64
		for {
			x = r.Normal()
			v = 1 + c*x
			if v > 0 {
				break
			}
		}
		v = v * v * v
		u := 1 - r.NextFloat()
		if u < 1-0.0331*x*x*x*x || math.Log(u) < 0.5*x*x+d*(1-v+math.Log(v)) {
			return d * v
		}
	}
}

// Poisson returns a Poisson(mu) draw as Binomial(1e9, mu/1e9): exact up to a total-variation error below mu * 1e-9.
func (r *Rng) Poisson(mu float64) int64 {
	if !(mu >= 0) || math.IsInf(mu, 0) {
		panic(newParamError("mu", CodeOutOfRange, "Poisson mean must be finite and non-negative."))
	}
	if mu == 0 {
		return 0
	}
	const n = 1_000_000_000
	return r.Binomial(n, math.Min(1, mu/n))
}

// NegativeBinomial returns a draw with mean mu and dispersion k (variance mu + mu^2/k) as a gamma-Poisson mixture.
func (r *Rng) NegativeBinomial(mu, k float64) int64 {
	if !(k > 0) {
		panic(newParamError("k", CodeOutOfRange, "Dispersion must be positive."))
	}
	if mu == 0 {
		return 0
	}
	return r.Poisson(r.Gamma(k) * (mu / k))
}

// Exponential returns a waiting time with the given rate (> 0): -ln(1 - U) / rate.
func (r *Rng) Exponential(rate float64) float64 {
	return -math.Log(1-r.NextFloat()) / rate
}

// Binomial returns an exact Binomial(n, p) draw: inversion when n*min(p,1-p) < 10, otherwise BTRS (Hormann 1993).
// It panics with a *ParamError for n < 0 or p outside [0, 1]; callers validate first.
func (r *Rng) Binomial(n int64, p float64) int64 {
	if n < 0 {
		panic(newParamError("n", CodeNotInteger, "Binomial n must be a non-negative integer."))
	}
	if !(p >= 0 && p <= 1) {
		panic(newParamError("p", CodeOutOfRange, "Binomial p must be in [0, 1]."))
	}
	if n == 0 || p == 0 {
		return 0
	}
	if p == 1 {
		return n
	}
	if p > 0.5 {
		return n - r.Binomial(n, 1-p) // symmetry keeps p <= 1/2
	}
	if float64(n)*p < 10 {
		return r.binomialInversion(n, p)
	}
	return r.binomialBTRS(n, p)
}

// binomialInversion is sequential search from 0: P(X=0)=q^n, then P(x)=P(x-1)*((n+1)p/q/x - p/q).
func (r *Rng) binomialInversion(n int64, p float64) int64 {
	q := 1 - p
	s := p / q
	a := float64(n+1) * s
	rr := math.Exp(float64(n) * math.Log1p(-p))
	u := r.NextFloat()
	var x int64
	for u > rr {
		u -= rr
		x++
		if x >= n {
			return n
		}
		rr *= a/float64(x) - s
	}
	return x
}

// binomialBTRS is transformed rejection with squeeze; exact for n*p >= 10, p <= 1/2.
func (r *Rng) binomialBTRS(n int64, p float64) int64 {
	nf := float64(n)
	spq := math.Sqrt(nf * p * (1 - p))
	b := 1.15 + 2.53*spq
	a := -0.0873 + 0.0248*b + 0.01*p
	c := nf*p + 0.5
	vr := 0.92 - 4.2/b
	alpha := (2.83 + 5.1/b) * spq
	lpq := math.Log(p / (1 - p))
	m := int64(math.Floor(float64(n+1) * p))
	h := LogFactorial(m) + LogFactorial(n-m)
	for {
		u := r.NextFloat() - 0.5
		v := r.NextFloat()
		us := 0.5 - math.Abs(u)
		kf := math.Floor((2*a/us+b)*u + c)
		if kf < 0 || kf > nf {
			continue
		}
		k := int64(kf)
		if us >= 0.07 && v <= vr {
			return k
		}
		if v == 0 {
			continue
		}
		v = math.Log(v * alpha / (a/(us*us) + b))
		if v <= h-LogFactorial(k)-LogFactorial(n-k)+float64(k-m)*lpq {
			return k
		}
	}
}
