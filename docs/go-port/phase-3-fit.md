# Phase 3: fit mode in Go

Date: 2026-12-02. Machine: Apple M2, 8 cores, 16 GB, macOS.

## What was ported

In `go/internal/sim`:

- Likelihoods (Poisson and negative binomial), the observation model (reported cases = reporting fraction × delayed onsets), parameter transforms and priors, synthetic data generation, posterior predictive bands, goodness of fit, identifiability and misfit warnings, and the suggested starting configuration.
- The **Nelder–Mead optimiser** with restarts, the **adaptive Metropolis sampler** (proposal learned during burn-in only, frozen afterwards), **split R-hat**, **effective sample size**, and the convergence verdict with the same stated thresholds (R-hat < 1.05, ESS ≥ 200).
- **`RunFit`**: the optimiser, then the four chains on four goroutines, then the diagnostics. It reports overall progress and can be cancelled through a Go `context` (this replaces the optimiser worker plus one web worker per chain). The result is identical to running the stages one after another.

One detail worth knowing: the JavaScript sampler has an option for a starting proposal covariance that its own code never uses. The Go port leaves it out instead of copying a dead option, so the two programs behave the same.

## Tests (ran and passed)

- **The whole Go package passes** (all tests from phases 1 to 3, about 40 seconds), coverage 94.5%. The parallel tests also pass under Go's race detector. The race detector found one real problem on its first run: progress callbacks from the four chains could run at the same time. They are now serialized and the progress fraction never goes backwards.
- Likelihoods match hand-computed values (Poisson and negative-binomial pmfs sum to 1, correct mean and variance); Nelder–Mead finds the minima of a quadratic, Rosenbrock and Himmelblau functions and handles NaN and infinite values; the sampler recovers a standard normal and a correlated bivariate normal; R-hat and ESS behave correctly on independent, autocorrelated, stuck and drifting chains; the verdict flags non-convergence.
- **Parameter recovery on synthetic data:** the posterior mode is within the stated tolerances, and over six repeated trials the 95% intervals contain the true value in at least 5 of 6 trials for R0, I0 and the reporting fraction, with at least 5 of 6 fits converging.
- Identifiability: early-phase data cannot separate I0 from the reporting fraction, and the warnings appear. Misfit warnings, predictive bands (ordered) and goodness of fit behave as in the JavaScript tests. A fit can be cancelled.
- **Same answers as JavaScript.** The benchmark fit gives posterior medians **R0 2.39386, I0 15.6627, reporting fraction 0.25030** in both programs, equal to 9 or 10 digits (they differ at the 1e-10 level because the two math libraries round a few `exp` and `log` results differently). R-hat (1.0009, 1.0012, 1.0034) and ESS (2206, 2184, 1289) are identical, and both fits are judged converged.

## Speed (measured)

A full standard-length fit of the bundled synthetic data (SEIR, 26 weekly points, optimiser with 6 starts, then 4 chains of 3,000 burn-in and 6,000 kept iterations). Two alternating rounds of JavaScript and Go, from a copy of the repo outside the synced folder.

- **One thread, everything in sequence:** JavaScript 25.5 to 26.4 s; Go 10.9 s (**2.4 times faster**).
- **Optimiser alone:** JavaScript 1.1 s; Go 0.46 s (2.4 times).
- **One chain:** JavaScript 6.0 to 6.3 s; Go 2.6 s (2.4 times).
- **As the app runs it (chains in parallel):** JavaScript about 7.3 to 7.5 s (optimiser plus the longest chain; each chain on its own thread); Go `RunFit` **3.3 s** (measured end to end, with real goroutines). That is about **2.3 times faster**.
- For comparison, the real Electron app measured 12.75 s for this fit in its responsiveness test on this Mac, including the interface and drawing, and while the machine was busy; that is not a like-for-like figure.
- With only 4 chains the parallel time is limited by the slowest chain, so extra CPU cores do not help here; the speed-up comes from faster code, not more threads.

## Size

No change from Phase 0 (the core is not linked into the app yet): 8.3 MB empty Go app against 267 MB unpacked Electron.

## Caveats

- Same busy-machine caveat as Phase 2: the ratios were stable across rounds, but the absolute times would be lower on a quiet machine. The earlier JavaScript fit time (68 s sequential, 20 s parallel) was inflated and has been replaced.
- The Go benchmark reads the bundled CSV with a few lines of code; the proper CSV importer (all the edge cases) comes in Phase 4.

## Next

Phase 4: input and output in Go: the tolerant CSV importer with its problem report, scenario files, CSV and PNG exports, and the bundled datasets with their manifest validation.
