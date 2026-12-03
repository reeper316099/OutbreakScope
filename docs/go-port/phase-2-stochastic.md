# Phase 2: stochastic simulators and ensembles in Go

Date: 2026-12-02. Machine: Apple M2, 8 cores, 16 GB, macOS.

## What was ported

In `go/internal/sim`:

- **Exact Gillespie simulation** (for populations up to 20,000) and the **chain-binomial simulator** (above that), with the same rules as the JavaScript version: realization `i` uses PRNG stream `i`, rates are piecewise constant between intervention boundaries, a run is a "major outbreak" if secondary infections reach 5% of the population.
- **Ensembles** (`RunEnsemble`): the realizations run on goroutines (all CPU cores by default) with progress reporting and cancellation through a Go `context`. This replaces the four web workers and the "cancel by terminating" trick. Workers write straight into the shared result arrays, so there is no copying or message passing.
- Ensemble summaries: per-time mean, median and 50% and 95% bands, peaks, final sizes and the fizzle fraction, and the theoretical fizzle probability.

## Tests (ran and passed)

- **38 Go tests pass, 0 fail**; coverage of the package 93.9%. The stochastic tests also pass under Go's race detector (`go test -race`), which checks that the goroutines do not share data unsafely.
- Same checks as the JavaScript tests: same seed gives identical runs and a different seed or stream differs; results do not depend on how realizations are split; population is conserved and counts are non-negative integers in six regimes (SIR, SEIR, SEIR+V, large N, small N through chain-binomial); R0 < 1 outbreaks die out; the mean of many realizations tracks the deterministic solution (final size within 1.5%); the fraction of outbreaks that fizzle matches the branching-process prediction 1 − (1/R0)^k within 0.05 for k = 1 and 2 (1,500 realizations each).
- New for Go: the parallel ensemble is **identical to the sequential one for any number of goroutines** (1, 3 and 8 tested), and cancelling a run returns `context.Canceled`.
- **Same answers as JavaScript, exactly:** the benchmark ensembles give 1,000 of 1,000 major outbreaks with a mean peak of 130083.356 (chain-binomial) and 196 of 200 major outbreaks (Gillespie), identical to JavaScript to every printed digit. The two programs draw the same random numbers and take the same decisions.

## Speed (measured)

Three alternating rounds of JavaScript (Node 22, one thread) and Go, run from a copy of the repo outside the synced Desktop folder to keep background load (iCloud, antivirus) out of the numbers. The machine was still busy (load average 18 to 39), so these are best read as "about", but the three rounds agree closely.

- **1,000 chain-binomial realizations, N = 1,000,000:** JavaScript 1.17 to 1.28 s; Go one goroutine 0.79 to 0.83 s (**1.5 times faster**); Go with 4 goroutines 0.21 s; Go with all 8 cores **0.14 s**.
- **200 Gillespie realizations, N = 10,000:** JavaScript 0.43 to 0.44 s; Go one goroutine 0.17 to 0.18 s (**2.5 times faster**); Go with 8 cores **0.033 s**.
- The Electron app limits itself to 4 web workers; the Go version uses every core. Compared with the JavaScript one-thread time divided by four (about 0.3 s, an idealised figure, not measured), Go with 4 goroutines is 1.4 times faster and Go with all 8 cores is 2 times faster. The real Electron app took **1.10 s** for the 1,000-run ensemble in its responsiveness test on this Mac, which includes worker start-up, copying results between threads and redrawing. That is not a like-for-like comparison with the Go core numbers; the like-for-like comparison comes when the Go app has the full UI (Phase 6).

Single-thread Go is faster than JavaScript here, but only by 1.5 to 2.5 times: V8 is a very good compiler for this kind of numeric loop. Most of the big wins on this workload come from using all cores with almost no overhead.

## Size

No change from Phase 0 (the Go core is not linked into the app until Phase 5): the empty Go app is 8.3 MB against 267 MB for the unpacked Electron app.

## Caveats

- The machine was under heavy background load throughout (this is also why the earlier Phase 0 and Phase 1 JavaScript numbers had to be corrected; see those reports). Absolute times will be lower on a quiet machine; the ratios were stable across three rounds.
- All results here come from the benchmark programs, not from the UI.

## Next

Phase 3: fit mode (likelihoods, Nelder–Mead, Metropolis sampling, diagnostics) with the four chains on separate goroutines. The old fit numbers in the JavaScript baseline will be re-measured there.
