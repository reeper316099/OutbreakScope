# Architecture

OutbreakScope is a desktop app built with Go and [Wails](https://wails.io): a Go program with a window that shows a TypeScript interface in the operating system's web view. There is no backend and no network access. For the maths read [MODEL.md](../MODEL.md); for data sources [DATA-SOURCES.md](../DATA-SOURCES.md).

## The pieces

```
Go program (go/)
  main.go, menu.go        window, menu, single instance, window position
  app.go                  open file, save file, open link, app info
  compute.go              stochastic ensembles and fits, cancel, progress
  internal/shell          link allowlist, file limits, save validation, security headers
  internal/sim            numerical core
  internal/dataio         CSV import, scenario files, exports, bundled datasets
        ▲ Wails bindings and events
Web view
  cmd/buildfrontend/shim.js   window.outbreakscope, menu events, link guard
  ../src                      interface (plain DOM and Chart.js) and the TypeScript maths it still uses
```

## What runs where

- **In Go:** ensembles, the fit optimiser and chains, file dialogs and file checks, and the security rules.
- **In TypeScript, in the page:** the single deterministic scenario solve, CSV and scenario parsing, CSV exports, and the fit's diagnostics and predictive bands.
- `internal/sim` and `internal/dataio` also contain Go versions of those TypeScript parts. They are tested but the app does not call them yet, so **a change to that maths has to be made in both places**.

The two implementations share the fixtures in `tests/fixtures` and use the same seeded generator (xoshiro128**), so results can be compared directly. Realization `i` of an ensemble always uses stream `i`, so results do not depend on how many cores share the work.

## Building

`go/cmd/buildfrontend` bundles `src/` with esbuild (a Go library) into `go/frontend/dist`, using the vendored Chart.js and zod in `go/frontend/vendor`. `wails build` embeds that folder in the program. Node is only needed to type-check, lint and unit-test the TypeScript.

## Security

Every response carries a strict Content-Security-Policy with `connect-src 'none'` and no inline code. File and link requests are validated in Go. A system web view cannot cancel requests at the session level, so network blocking relies on the policy; link clicks are intercepted by the bridge script. The `testhooks` build tag replaces file dialogs and runs a test script; release builds do not contain it.

## Tests

- `go test . ./internal/...`: maths against SciPy references and analytical results, file handling, shell rules, compute limits.
- `go/e2e`: starts the built app with its window hidden and drives it.
- `npm test`: the TypeScript maths and file handling.
- CI: `go.yml` (Linux, Windows, macOS) and `ci.yml` (TypeScript). `go-release.yml` packages releases.

## Where to change things

- **Preset:** `src/sim/presets.ts` and `go/internal/sim/presets.json`, plus `DATA-SOURCES.md`.
- **Sample dataset:** `datasets/`, its copy in `go/internal/dataio/bundled`, `src/ui/datasetFiles.ts` and `DATA-SOURCES.md`.
- **Model or intervention:** `go/internal/sim` and `src/sim` together, with tests in both.
- **Heavy computation:** logic in `go/internal/sim`, a method in `go/compute.go`, a client in `src/ui`.
