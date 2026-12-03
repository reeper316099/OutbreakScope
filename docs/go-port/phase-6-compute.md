# Phase 6: Go does the heavy work in the app, and the build no longer needs Node

Date: 2026-12-02. Machine: Apple M2, 8 cores, 16 GB, macOS 27.

## What was done

- **Stochastic ensembles and fits now run in Go inside the app.** The same buttons, progress bar and Cancel call a Go service (`go/compute.go`) that runs on goroutines, instead of starting web workers. Requests are validated and limited in Go.
- **Building needs only Go and the Wails tool.** `go/cmd/buildfrontend` bundles the UI with esbuild, which is a Go library. Chart.js and zod (MIT, licenses included) are vendored in `go/frontend/vendor`. I checked a clean build with no `node` or `npm` on the path.
- The TypeScript in `src/` is shared with the Electron app and unchanged. Three modules are swapped for Go-backed versions from `go/frontend/bridge` at build time.

## What was NOT moved to Go

**This is less than the plan promised.** When you chose Wails, the description said all maths and file handling would move to Go. These still run as TypeScript in the web view:

- the single deterministic scenario solve (every slider move),
- CSV import, scenario file parsing and CSV exports,
- the fit's diagnostics, predictive bands and warnings, computed from the chains Go returns.

Go versions of all of these exist and are tested (phases 1 to 4), but the app does not call them. They are fast already (a scenario solve is about 1 ms), and the interface calls them directly in many places, so switching means rewriting those parts of the UI. That is a separate decision.

So the finished app still contains JavaScript, both for the interface and for part of the maths.

## Tests (ran and passed)

- **End-to-end test of the real app** (`go/e2e`, window hidden): a 1,000-run ensemble, cancelling an ensemble, a full fit that converges, cancelling a fit, opening a CSV and saving a scenario through the real file code (test builds replace only the native dialog), a blocked network request, and a refused link. The saved scenario opens again in Go. 10 of 10 runs passed across the two builds below.
- The start-up smoke test passes on the release build. All Go tests pass.
- The bridge TypeScript was type-checked once by hand. **No automated check does this yet** (Phase 7).

## Speed inside the app (measured)

The honest comparison: **the same app, same window engine, built once with the old web workers and once with Go**, run alternately, five times each.

- **Ensemble, 1,000 runs, N = 1,000,000:** web workers 418 to 464 ms (median 420); Go 274 to 350 ms (median 281). **About 1.5 times faster.**
- **Full standard fit:** web workers 3.91 to 3.95 s (median 3.93); Go 3.51 to 3.71 s (median 3.54). **About 1.1 times faster**, which a user will hardly notice.

**This is much smaller than the earlier phases suggested, and the reason matters.** Phases 2 and 3 compared Go with JavaScript running in Node, where Go was about 1.5 to 2.5 times faster. The app does not run in Node: it runs in the system web view, whose JavaScript engine is much faster on this workload than those Node numbers. Treat the earlier ratios as true for the standalone core, not for what a user sees.

Timings run from the button click until the result is on screen. The test drives the page every 20 ms, so each figure is only good to about that.

I did not re-measure the Electron app here. The 1.10 s ensemble and 12.75 s fit measured earlier were taken on a heavily loaded Mac and should not be compared with these.

## Size

- **Go app: 9.3 MB** on disk, 3.9 MB zipped (Electron: 267 MB unpacked, 117 MB `.dmg`). About 29 times smaller.
- The UI bundle is 0.76 MB.

## Where the port actually pays off

Size (about 29 times smaller) and memory (about 2.3 times less, Phase 5). Start-up is the same, and compute in the app is only modestly faster.

## Limits

- Only macOS on Apple silicon was built and run. Windows and Linux are untested.
- Results of ensembles are passed from Go to the page as text (JSON); that cost is included in the timings.
- The native dialogs and menu clicks are still not tested by hand or automatically.

## Build it

```bash
cd go && go run ./cmd/buildfrontend && wails build
```

## Next

Phase 7: packaging, CI and releases for macOS, Windows and Linux, and the final comparison.
