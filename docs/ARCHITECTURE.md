# Architecture

How OutbreakScope is put together, and where to look when you want to change something. For the maths itself (equations, solver accuracy, the observation model, diagnostics) read [MODEL.md](../MODEL.md); for sources of presets and data read [DATA-SOURCES.md](../DATA-SOURCES.md); for the rules for contributions read [CONTRIBUTING.md](../CONTRIBUTING.md).

## The big picture

OutbreakScope is an Electron app written in strict TypeScript. It has no backend and makes no network requests at runtime. Everything is computed on the user's machine.

```
┌───────────────────────── Electron main process (Node) ─────────────────────────┐
│ electron/main.ts      window, app:// protocol, CSP, single-instance lock       │
│ electron/security.ts  block network, popups, navigation, permissions           │
│ electron/ipc.ts       4 validated handlers: open file, save file, open link,   │
│                       app info                                                 │
│ electron/menu.ts, windowState.ts, allowlist.ts, appPath.ts                     │
└───────────────▲────────────────────────────────────────────────────────────────┘
                │ IPC (4 channels, zod-validated both sides)
┌───────────────┴─────── Sandboxed preload (electron/preload.ts) ────────────────┐
│ exposes window.outbreakscope = { openFile, saveFile, openExternal, getAppInfo } │
└───────────────▲────────────────────────────────────────────────────────────────┘
                │ contextBridge
┌───────────────┴──────────────── Renderer (src/, Vite) ─────────────────────────┐
│ src/main.ts  view router, menu events, shortcuts, theme                        │
│ src/ui/*     views, charts, controls (plain DOM + Chart.js, no framework)      │
│ src/io/*     CSV parsing, scenario files, exports, preferences                 │
│ src/sim/*    the numerical core (pure TypeScript, no DOM, no Electron)         │
└───────────────▲────────────────────────────────────────────────────────────────┘
                │ typed messages (postMessage)
┌───────────────┴──────────────── Module Web Workers (src/workers/) ─────────────┐
│ ensemble.worker   fit.worker (optimiser)   mcmc.worker (one chain)   ping      │
│ Each one just imports src/sim/* and runs it off the UI thread.                 │
└────────────────────────────────────────────────────────────────────────────────┘
```

The design rule behind the layout: **`src/sim` is pure.** It imports nothing from the DOM, Electron or Node, so the same code runs in unit tests (plain Node), in Web Workers, and on the UI thread. That is what makes the maths testable against analytical results and SciPy.

## Folder map

- `electron/`: main process and preload. Node APIs live only here.
- `src/shared/`: `types.ts` (every type that crosses a process or worker boundary, the IPC channel names, the size limits) and `schemas.ts` (zod schemas used to validate untrusted input). Main, preload, renderer and workers all import from here, so each message boundary is type-checked on both sides.
- `src/sim/`: the numerical core (see below).
- `src/io/`: everything that reads or writes user data: `csv.ts` (tolerant CSV import with a problem report), `session.ts` (scenario JSON), `export.ts` (CSV exports), `datasets.ts` (bundled sample datasets), `storage.ts` (preferences).
- `src/workers/`: thin worker entry points, one file each.
- `src/ui/`: the views and widgets.
- `src/styles/`: `tokens.css` (colours, spacing, light and dark themes), `base.css`, `components.css`.
- `datasets/`: bundled sample CSVs plus `manifest.json`, which records source, license and columns for each file.
- `tests/`: `unit/` (Vitest), `e2e/` (Playwright driving the real Electron app), `fixtures/` (SciPy reference values, PRNG known answers, CSV edge cases).
- `tools/`: Python used to generate the reference fixtures and to cross-check the app's exports independently, plus the icon generator.
- `build/`: app icons. `docs/`: screenshots, demo GIF and this file.

## Process model and security

The window is created in `electron/main.ts` with `contextIsolation: true`, `nodeIntegration: false`, `sandbox: true` and `webSecurity: true`.

- **Custom `app://` protocol.** The packaged app is not loaded from `file://`. `protocol.handle('app', …)` serves files from the renderer build directory, resolves paths through `appPath.ts` (which rejects path traversal), and attaches the Content-Security-Policy and `nosniff` headers to every response. In development the Vite dev server origin is also allowed.
- **Content-Security-Policy.** `default-src 'self'`, `script-src 'self'`, `style-src 'self'`, `worker-src 'self'`, `connect-src 'none'`, and no `unsafe-*` anywhere. The CSP string is defined in `main.ts`.
- **Session hardening** (`security.ts`): every `http(s)`, `ws(s)` and `ftp` request is cancelled at the session level, permission prompts are denied, new windows and navigation away are blocked. Links the user clicks open in the system browser only if they are `https` and on the host allowlist in `allowlist.ts`.
- **The preload exposes exactly four functions.** `openFile`, `saveFile`, `openExternal`, `getAppInfo`. Their types are `OutbreakScopeApi` in `src/shared/types.ts`.
- **IPC is validated in the main process.** `ipc.ts` parses each request with zod (`schemas.ts`), checks that the sender's page URL is ours, enforces the size limits (5 MB for reads, 50 MB for writes, defined in `types.ts`), restricts file types by dialog filter, and sanitises suggested file names. Text read from disk is returned unparsed; the renderer validates it again, because the renderer treats the main process's output as untrusted input too.
- **Native menu** (`menu.ts`): menu clicks become one of a fixed list of `MenuAction` values and are delivered to the page as an `outbreakscope:menu` event. The payload never contains user text.
- **Other main-process pieces.** `windowState.ts` remembers window geometry in `userData/window-state.json` (validated on read). `main.ts` takes a single-instance lock.
- **Test hooks.** `OUTBREAKSCOPE_USER_DATA` points the app at a throwaway profile, and `OUTBREAKSCOPE_HIDDEN=1` keeps the window hidden and the Dock icon away, so end-to-end tests never steal focus.

Tests that guard this: `tests/e2e/security.spec.ts` (records every request during a click-through, checks the sandbox and CSP), and `tests/unit/allowlist.test.ts`, `appPath.test.ts`, `policy.test.ts` (scans the source for forbidden APIs such as `eval` and `Math.random`).

## The numerical core (`src/sim`)

Data flows from parameters to results like this:

```
Scenario ──validate──► interventions.buildSchedule ──► constant-rate segments
                                                          │
models.makeRhs (per segment) ──► rk4 (exact stops at every boundary and output time)
                                                          │
                                     scenario.runScenario ──► ScenarioResult + KeyNumbers (derived.ts)
```

- **`params.ts`, `errors.ts`.** Converts the plain-language inputs (R0, days, people) to internal rates, and defines `ParamError` (bad input, collected and shown to the user) and `NumericalError` (the integration went wrong). Bad input never produces silent garbage.
- **`models.ts`.** SIR, SEIR and SEIR with a leaky vaccine. All three share one 8-number state vector (S, E, I, R, V, cumulative infections, cumulative onsets, cumulative vaccinations) so a single integrator serves every model. `makeRhs` returns an allocation-free derivative function for one constant-parameter segment.
- **`interventions.ts`.** Turns the list of timed events into piecewise-constant segments. Contact reductions combine multiplicatively and vaccination campaigns add; events are active on `[start, end)`.
- **`rk4.ts`.** Classical fixed-step RK4 with a reusable workspace. Step size is capped at the smaller of 0.1 day and 0.02 divided by the fastest rate, and the integrator steps exactly onto intervention boundaries and output times.
- **`derived.ts`.** Closed-form and derived numbers: herd-immunity threshold, final size (Newton on `z = 1 − exp(−R0 z)`), early growth rate, doubling time, peak.
- **`scenario.ts`.** `runScenario` is the one entry point the UI uses: validate, solve on a daily grid, compute key numbers. It never throws on bad input. `describeDifference` produces the "peak reduced by 42%, delayed by 11 days" text used by compare mode.
- **`presets.ts`.** Illustrative presets with sources and ranges. Anything derived rather than quoted is flagged in the data.
- **`rng.ts`.** xoshiro128\*\* seeded from `(seed, stream)` through the murmur3 finalizer, plus binomial, Poisson, normal, gamma and negative-binomial samplers. `special.ts` holds log-factorial and similar helpers. There is no `Math.random` anywhere in the simulation code (lint and a test enforce this).
- **`stochastic.ts`, `ensemble.ts`.** Exact Gillespie for populations up to 20,000 and chain-binomial steps above that. **Realization `i` always uses PRNG stream `i`**, so results are identical no matter how the work is split across workers. `ensemble.ts` stores realizations in flat typed arrays and summarises them (median, 50% and 95% bands, peaks, fizzle fraction).

### Fit mode

The fit pipeline lives in `src/sim/` as well, and is split into stages so the app can run each stage in a worker while tests run the same code sequentially:

- **`fit.ts`.** The parameter space (log and logit transforms so every parameter stays in its valid range, with Jacobians), priors, synthetic-data generation, posterior predictive bands, goodness of fit, and identifiability warnings.
- **`likelihood.ts`.** The observation model (reported cases = reporting fraction × delayed onsets) with Poisson and negative-binomial likelihoods. Reported cases are not infections; the UI says so on every fit.
- **`optimize.ts`.** Nelder–Mead with restarts (`multiStart`).
- **`mcmc.ts`.** Random-walk Metropolis whose proposal covariance adapts during burn-in only, starting from the inverse finite-difference Hessian at the mode. After burn-in the proposal is frozen, so the retained chain is a valid Markov chain.
- **`diagnostics.ts`.** Split R-hat (must be below 1.05), effective sample size (at least 200), acceptance-rate range, and a verdict. A fit that fails is shown as NOT converged with its numbers hidden behind "Show anyway (unreliable)".
- **`fitRun.ts`.** Glues the stages: `optimizeFit` (stage 1), `sampleChain` (stage 2, one call per chain), `assembleFit` (stage 3: diagnostics and summaries), and `fitSeries` to do all of it sequentially.

## Workers and messages

Workers are module workers served from `'self'` (the CSP allows this). Messages are typed discriminated unions in `src/shared/types.ts` (`EnsembleWorkerRequest`/`Response`, `FitWorkerRequest`/`Response`, `PingRequest`/`Response`).

- **Ensembles.** `src/ui/ensembleClient.ts` splits the realizations over up to 4 `ensemble.worker`s, collects progress, and reassembles the chunks into one `EnsembleData`.
- **Fits.** `src/ui/fitClient.ts` runs stage 1 in one `fit.worker`, then stage 2 as one `mcmc.worker` per chain in parallel (4 chains), then assembles the result on the UI thread.
- **Cancel** is implemented by terminating the workers. There is no cooperative cancellation to get wrong.
- **`ping.worker`** exists for the shell self-checks: a worker must start under the strict CSP.

## The renderer

There is no UI framework. Views are built with small DOM helpers (`dom.ts`) and charts use Chart.js, wrapped by `lineChart.ts`, `ensembleChart.ts` and `fitCharts.ts`.

- **Bootstrap and routing** (`src/main.ts`): the left rail switches between Simulator, How this works, Fit to data and About; back and forward between views use the same `History<T>` class as undo and redo. It also routes menu events and keyboard shortcuts, applies the theme, and runs the shell self-checks the e2e tests read.
- **Scenario state** (`store.ts`): `ScenarioStore` holds the current scenario with two kinds of changes, `preview` (while a slider is being dragged, no undo step) and `commit` (one undo step), over the bounded `History` in `history.ts`. Views subscribe and re-render.
- **Simulator view** (`simulator.ts`, `controls.ts`, `timeline.ts`, `resultsPanel.ts`, `compare.ts`): on each change it calls `runScenario`, redraws the active chart, and updates the key-number cards. Stochastic runs go through `ensembleClient`. Compare mode keeps up to three saved scenarios and overlays them.
- **Fit view** (`fitView.ts`, `importDialog.ts`, `fitResults.ts`, `diagnosticsView.ts`, `fitCharts.ts`): data selection and import, model and prior setup, then the results panels.
- **Explainer** (`explainer.ts`, `mathml.ts`, `rk4Demo.ts`): MathML equations filled with the user's numbers and an interactive RK4 step.
- **Accessibility conventions:** every chart has a "Show data as a table" fallback (`dataTable.ts`), colours come from the Okabe–Ito palette in `palette.ts` plus distinct dash patterns, and theme colours are CSS custom properties from `tokens.css` so light and dark are checked for contrast by a test that reads the real CSS.

## Data in and out

- **Opening files.** The renderer asks main for a file through `openFile`, gets raw text back, and parses it with `csv.ts` (BOM, delimiters, quotes, missing values, unsorted rows, weekly versus daily, bad values, all reported rather than silently dropped) or `session.ts` (zod, then the usual scenario validation, with a friendly message for corrupted, wrong-type or newer-version files).
- **Saving.** `export.ts` builds deterministic CSV text (the seed and settings are included so a run can be reproduced); charts are exported as PNG (base64). Main shows the save dialog and writes the file.
- **Bundled datasets.** `src/ui/datasetFiles.ts` uses Vite's `import.meta.glob` with `?raw` so the CSVs and manifest are compiled into the app. No file reads or network access happen at runtime. `datasets.ts` validates the manifest and converts an entry into a fit-ready series.
- **Preferences** (theme and similar) go through `storage.ts`: typed access to `localStorage`, validated with zod, and every access is guarded because storage can be unavailable.
- **What is stored on disk.** Only `window-state.json` in the app's user-data folder, `localStorage` preferences, and Chromium's own cache files. Simulation results and fits are never saved unless the user exports them.

## Build, typecheck and packaging

- **Build.** `electron-vite` builds three bundles into `out/`: main (ESM), preload (a single CommonJS file, `preload.cjs`, because sandboxed preloads cannot be ESM), and renderer (Vite, module workers, `target: chrome140`). See `electron.vite.config.ts`.
- **Typecheck.** `npm run typecheck` runs four TypeScript projects so each part only sees the APIs it may use: renderer (DOM), worker (WebWorker, plus `src/sim` and `src/shared`), node (`electron/`, `src/shared`, and the config files), and test. `src/sim` compiling under the worker project is a check that it really is DOM-free.
- **Packaging.** `electron-builder.yml` produces NSIS and portable `.exe` for Windows, `.dmg` for macOS (arm64 and x64 separately, not universal), and AppImage and `.deb` for Linux. Builds are unsigned.
- **CI** (`.github/workflows/ci.yml`): lint, typecheck, unit tests, build, then the end-to-end tests under a virtual display on Ubuntu with the Electron sandbox kept on. **Release** (`release.yml`) runs on tags matching `v*`, builds on all three operating systems, publishes to GitHub Releases, and adds `SHA256SUMS`.

## Testing strategy

The tests are the main story of this project, so each layer has its own kind:

- **Unit** (`tests/unit`, Vitest, plain Node): maths against analytical results (final size, herd immunity, growth rate, RK4 convergence order), against SciPy reference values (`tests/fixtures/reference`, regenerated with `npm run ref:generate`), PRNG known answers, statistical checks for the samplers and simulators, parameter-recovery tests for fitting, CSV edge cases, and design checks such as colour contrast.
- **End to end** (`tests/e2e`, Playwright in Electron mode, hidden window): scenario flows, fit flows, accessibility and keyboard use, security and network recording, responsiveness (long tasks, with looser limits when `CI` is set), an independent cross-check of exported CSVs against SciPy (`tools/crosscheck.py`), and a smoke test of the packaged app.
- **What is not covered:** the Windows and Linux installers and the Intel macOS build are only built and checked by CI; nobody has run them by hand yet (tracked in the open issues).

## Where to change things

- **Add a disease preset.** `src/sim/presets.ts`, plus its source in `DATA-SOURCES.md`. Add a test if the values are derived.
- **Add a sample dataset.** Put the CSV in `datasets/`, add an entry with source, license and columns to `datasets/manifest.json`, document it in `DATA-SOURCES.md`.
- **Add a model.** Add its right-hand side in `models.ts` (keep the 8-number state layout), parameters in `params.ts`, validation, derived numbers in `derived.ts`, and the equations in `MODEL.md` and the explainer. Cover it with analytical tests first.
- **Add an intervention type.** `interventions.ts` (schedule and overlap rules), then the controls in `controls.ts` and `timeline.ts`.
- **Add a new native capability.** Think twice: the preload is deliberately four functions. A new one needs a type in `types.ts`, a zod schema in `schemas.ts`, a handler with validation in `ipc.ts`, the preload entry, and a security test.
- **Add a long-running computation.** Put the logic in `src/sim`, add a worker in `src/workers`, message types in `types.ts`, and a client in `src/ui` that supports cancel by terminating the worker.
- **Add an export format.** `src/io/export.ts` builds the text, and the file kind must also exist in `OpenKind` or `SaveKind` and the dialog filters in `ipc.ts`.
