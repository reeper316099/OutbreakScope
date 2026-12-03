# Go port of OutbreakScope

Goal: replace Electron and Node with Go while keeping what the app does, how it is tested, and its security rules. The desktop shell becomes [Wails](https://wails.io) (a Go program that shows the UI in the operating system's own web view), and all the maths, file handling and security move to Go. Each phase ends with a report in this folder that compares the Go version with the JavaScript (Electron) version using **numbers measured on the same machine**.

## Decisions

- **UI:** Wails with the existing HTML/CSS/TypeScript UI, bundled without Node (planned: esbuild, which is a Go library). The UI layer is still JavaScript, so this is a Go backend with a web view, not a 100% Go program. Chosen by the project owner on 2026-12-02.
- **Where it lives:** `go/` in this repository on `main`, next to the existing app. The Electron app keeps working and keeps shipping until the Go app has parity. Nothing is deleted without asking.
- **Benchmarks:** `bench/` holds the JavaScript baseline and the saved results in `bench/results/`.

## Phases

- [Phase 0: baseline and skeleton](phase-0-baseline.md): measure the JavaScript version; build an empty Wails app to see the floor for size, start-up and memory. **Done.**
- [Phase 1: deterministic core in Go](phase-1-deterministic-core.md): PRNG, parameters, models, interventions, RK4, derived numbers, scenarios, presets, tested against the same SciPy fixtures and PRNG known answers. **Done.**
- [Phase 2: stochastic simulators and ensembles](phase-2-stochastic.md): Gillespie, chain-binomial, goroutines instead of web workers. **Done.**
- [Phase 3: fit mode](phase-3-fit.md): likelihoods, Nelder–Mead, Metropolis, diagnostics, parallel chains. **Done.**
- [Phase 4: file input and output](phase-4-io.md): CSV import, scenario files, exports, bundled datasets. **Done.**
- [Phase 5: the Go desktop shell](phase-5-shell.md): Wails window, security rules and the bridge; the full UI runs in a Go app. **Done.**
- [Phase 6: Go does the heavy work in the app](phase-6-compute.md): ensembles and fits in Go, no Node at build time, end-to-end test. **Done** (the light maths and file handling are still TypeScript; see the report).
- [Phase 7: packaging, CI and final comparison](phase-7-packaging-and-final.md). **Done.** Published as the `go-v0.2.0` pre-release.

## How the comparison is measured

- Same machine for both (Apple M2, 16 GB, macOS), same workloads, results saved as JSON in `bench/results/`.
- JavaScript core: `npx vitest run --config bench/vitest.config.ts` (Node 22, one thread, after warm-up). `bench/run-rounds.sh` alternates JavaScript and Go for several rounds, which keeps background load from favouring one side.
- JavaScript app: `node bench/js/app-metrics.cjs <path to the packaged app>` (start-up and memory).
- Go app: `go run ./cmd/appmetrics` from `go/` (same measurements).
- Only numbers that were actually run are reported. Anything not measured is marked as such.
