# Phase 0: baseline and skeleton

Date: 2026-12-02. Machine: Apple M2, 16 GB, macOS 27, Go 1.27.4, Wails 2.17.1, Node 22.15.1, Electron 45.2.3.

## What was done

- Measured the JavaScript version: the maths core (single thread, Node) and the packaged Electron app (size, start-up, memory).
- Created `go/` with an empty Wails app (one window, one bound method) and built it, so the size, start-up and memory floor of the new stack is known before any real code is ported.
- Wrote the tools used to measure both (`bench/`, `go/cmd/appmetrics`).

## Results

### Size (macOS Apple silicon)

- **Electron app, unpacked:** 267 MB. **Electron `.dmg`:** 117 MB.
- **Empty Go/Wails app:** 8.3 MB (the executable is 8.2 MB).
- The Go app is about **32 times smaller** than the unpacked Electron app, but this compares an empty window with the full app. The real UI (a few MB of scripts, styles and data) will be added in Phase 5, so expect roughly 10 MB, not 8. That number is a projection, not a measurement.

### Start-up and memory (hidden window, median of 5 runs, idle after 3 s)

- **Electron (full app, time until the first result is drawn):** about 1.0 s, about 563 MB.
- **Empty Go/Wails app (time until the page tells Go it has loaded):** about 0.4 to 0.5 s (two sets of 5 runs gave 391 and 522 ms), about 177 to 179 MB.
- Memory is the resident memory of every process the app owns, including the web view's helper processes. For Electron that is its own Chromium processes. Resident memory counts shared pages in each process, so both numbers are overstated by the same method, and the ratio is still meaningful.
- The first run after a build is much slower for both (5.1 s for Electron, 2.2 s for Go), so medians are used.
- Not a like-for-like start-up comparison yet: the Go page is empty. Phase 6 repeats this with the full UI.

### Maths core, JavaScript baseline (Node, one thread, after warm-up)

**Correction made in Phase 2.** The first version of this section reported 2.93 ms, 2.80 s and 1.31 s for the first three workloads. Those were measured while the Mac was very busy (iCloud sync, antivirus and Spotlight were all running after the project's `node_modules` was reinstalled; the load average was above 30 on 8 cores) and were inflated by about 2.5 times. In Phase 2 I re-ran the benchmarks three times, alternating JavaScript and Go, from a copy of the repo outside the synced folder. The corrected numbers are below, and Phase 1's speed-up claim was corrected to match. The fit numbers (fourth bullet) were corrected in Phase 3.

- Deterministic scenario (validate, solve 365 days, key numbers): **1.10 ms** each (three rounds: 1.10, 1.13, 1.16).
- 1,000 stochastic realizations, chain-binomial, N = 1,000,000: **1.17 to 1.28 s**.
- 200 exact Gillespie realizations, N = 10,000: **0.43 to 0.44 s**.
- Full standard fit of the bundled synthetic data (re-measured in Phase 3; the first measurement, 68 s sequential and 20 s parallel, was inflated by the same load): optimiser 1.1 s, then four chains of 6.0 to 6.3 s each, **25.5 to 26.4 s** sequentially, or **7.3 to 7.5 s** with the four chains in parallel as the app does it.
- Results that the Go port must reproduce: peak infectious 131,316 for the deterministic scenario; 1,000 of 1,000 major outbreaks and a mean peak of 130,083 for the chain-binomial ensemble; 196 of 200 for Gillespie; fit medians R0 2.394, I0 15.66, reporting fraction 0.2503, all converged.

### Go core

Not ported yet, so there is nothing to compare: **no speed claim is made in this phase**.

## What this does and does not show

- Wails apps use the operating system's own web view (WebKit on macOS, WebView2 on Windows, WebKitGTK on Linux), so they do not ship a browser. That is the main reason for the size and memory difference. The cost is that the UI will run in three different engines instead of one Chromium, and Linux users need WebKitGTK installed.
- The macOS build is unsigned. The build tool tries to ad-hoc sign and fails inside this folder (the desktop folder adds file attributes that codesign rejects), so I strip those and sign ad-hoc by hand. Ad-hoc signing may also make the "app is damaged" message on first launch less likely. This is not tested.
- Windows and Linux builds were not made or run in this phase.
- The JavaScript benchmark runs inside Vitest, which adds a little overhead at start but not in the timed loops.

## Next

Phase 1: the deterministic core in Go, checked against the same SciPy fixtures and PRNG known answers.
