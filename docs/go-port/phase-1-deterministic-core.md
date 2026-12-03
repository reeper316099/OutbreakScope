# Phase 1: deterministic core in Go

Date: 2026-12-02. Same machine as Phase 0 (Apple M2, 8 cores, 16 GB, macOS).

## What was ported

In `go/internal/sim` (about 2,400 lines of Go, plus 1,000 lines of tests):

- The seeded PRNG (xoshiro128** with the same seed and stream derivation, and the same binomial, Poisson, gamma, normal, negative-binomial and exponential samplers).
- Parameter conversion and validation, the SIR, SEIR and SEIR+vaccine models, the intervention schedule, the RK4 solver with exact stepping onto boundaries and output times, the derived numbers (herd immunity, final size, growth rate, doubling time, peak, R_eff), scenario runs and the plain-English comparison text.
- The seven sourced presets. They are exported unchanged from the TypeScript data into `presets.json` (generator: `bench/js/export-presets.bench-run.ts`), so the Go app shows exactly the same sourced values and no number was retyped by hand.
- Special functions (log-gamma, trigamma, log-beta, logit).

Not yet ported (later phases): stochastic simulators, fitting, file input and output.

## Tests (ran and passed)

- **29 Go tests pass, 0 fail.** Statement coverage of the package: 94.5%.
- The Go tests read the same fixture files as the JavaScript tests (`tests/fixtures`), so there is one source of truth.
- **PRNG known answers:** the raw generator and the seed and stream derivation match the vectors from the independent Python implementation **bit for bit**, including the 53-bit floats.
- **SciPy reference match** (9 cases, DOP853 with rtol 1e-10): worst error per case between 1.4e-13 and 1.6e-9 of the population, the limit being 1e-7. These are the same worst-case numbers the JavaScript version gets (1.6e-9 for the fast SIR case), as expected for the same algorithm.
- **Analytical checks:** final size matches the root of z = 1 − exp(−R0 z) to 1e-6, early growth matches the closed-form eigenvalue, S/N = 1/R0 and R_eff = 1 at the peak of E+I, RK4 convergence order about 4, population conserved to 1e-9, nothing negative.
- **Same answer as JavaScript:** the benchmark scenario's peak infectious count is **131315.89907069944 in both**, identical to every printed digit.
- Statistical tests for the samplers (chi-square, moments, binomial pmf) pass.

## Speed (measured, corrected in Phase 2)

Deterministic scenario: validate, solve 365 days with one intervention, compute all key numbers. Median of 5 repetitions of 1,000 runs, after warm-up; three alternating rounds of JavaScript and Go.

- **JavaScript (Node 22, one thread): 1.10 ms** (rounds: 1.10, 1.13, 1.16).
- **Go (one goroutine): 0.45 ms** in all three rounds.
- Go is about **2.5 times faster** on this workload.

**Correction:** the first version of this report said 2.93 ms for JavaScript and "3.7 times faster". That JavaScript number was measured while the Mac was overloaded (see the correction in the Phase 0 report) and was wrong. The 2.5 times figure is from the repeated, alternating runs.

Every slider move recomputes this, so the maths cost per move drops from about 1.1 ms to under 0.5 ms. Both are far below what a person can notice, so the user will not feel the difference on this workload. The gap matters more in the heavy workloads of the later phases.

## Size

Not measured this phase. The core is not linked into the app yet (that happens in Phase 5), so the app size is unchanged from Phase 0: 8.3 MB for the empty shell. The numerical code is small, and the size comparison will be repeated for the real app.

## Caveats

- The two benchmarks run in different runtimes with different warm-up behaviour. JavaScript is measured in steady state after the JIT has warmed up; the first calls are slower in JavaScript than the numbers above, which favours JavaScript, not Go.
- The JavaScript benchmark runs inside Vitest; the timed loops contain only the maths.
- Only one workload (B1) is compared this phase. The others (ensembles, fits) come with their phases.
- Go's math library and V8's can differ in the last bit of results such as `exp` and `log`. The solver results here still matched to every printed digit, but for the stochastic simulators in Phase 2 I will compare results statistically, not bit for bit.

## Next

Phase 2: stochastic simulators (Gillespie and chain-binomial) and ensembles, using goroutines instead of web workers.
