package sim

import "math"

var lanczos = [9]float64{
	0.99999999999980993, 676.5203681218851, -1259.1392167224028, 771.32342877765313,
	-176.61502916214059, 12.507343278686905, -0.13857109526572012, 9.9843695780195716e-6,
	1.5056327351493116e-7,
}

// LogGamma is ln Gamma(x) for x > 0 (Lanczos approximation, g = 7, n = 9); NaN for x <= 0.
func LogGamma(x float64) float64 {
	if !(x > 0) {
		return math.NaN()
	}
	if x < 0.5 {
		return math.Log(math.Pi/math.Sin(math.Pi*x)) - LogGamma(1-x) // reflection formula
	}
	z := x - 1
	a := lanczos[0]
	t := z + 7.5
	for i := 1; i < 9; i++ {
		a += lanczos[i] / (z + float64(i))
	}
	return 0.5*math.Log(2*math.Pi) + (z+0.5)*math.Log(t) - t + math.Log(a)
}

// Trigamma is psi'(x) for x > 0 (recurrence up to x >= 12, then the asymptotic series).
func Trigamma(x float64) float64 {
	acc := 0.0
	y := x
	for y < 12 {
		acc += 1 / (y * y)
		y++
	}
	y2 := y * y
	return acc + 1/y + 1/(2*y2) + 1/(6*y2*y) - 1/(30*y2*y2*y) + 1/(42*y2*y2*y2*y)
}

// LogBeta is ln of the Beta function B(a, b).
func LogBeta(a, b float64) float64 {
	return LogGamma(a) + LogGamma(b) - LogGamma(a+b)
}

// InvLogit is the logistic function 1 / (1 + e^-x).
func InvLogit(x float64) float64 {
	if x >= 0 {
		return 1 / (1 + math.Exp(-x))
	}
	e := math.Exp(x)
	return e / (1 + e)
}

// Logit is ln(p / (1 - p)).
func Logit(p float64) float64 {
	return math.Log(p / (1 - p))
}
