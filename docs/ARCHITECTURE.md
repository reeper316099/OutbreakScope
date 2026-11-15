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


## Diagram

```mermaid
%% Generated by https://gitdiagram.com/reeper316099/outbreakscope
flowchart TD

subgraph group_desktop["Desktop shell"]
  node_shell["Electron shell<br/>[main.ts]"]
  node_ipc["Native IPC<br/>[ipc.ts]"]
end

subgraph group_experience["Scenario experience"]
  node_bootstrap["Renderer router<br/>[main.ts]"]
  node_simui["Scenario controls<br/>[simulator.ts]"]
  node_charts["Charts and results<br/>[resultsPanel.ts]"]
  node_compare["Scenario comparison<br/>[compare.ts]"]
  node_explainer["Model explainer<br/>[explainer.ts]"]
  node_workers["Ensemble client<br/>[ensembleClient.ts]"]
end

subgraph group_simulation["Simulation engine"]
  node_ensembleworker["Ensemble worker<br/>[ensemble.worker.ts]"]
  node_ensemble["Stochastic ensemble<br/>[ensemble.ts]"]
  node_stochastic["Stochastic models<br/>[stochastic.ts]"]
  node_rk4["ODE integration<br/>[rk4.ts]"]
  node_models["Compartment models<br/>[models.ts]"]
  node_interventions["Intervention schedule<br/>[interventions.ts]"]
  node_derived["Derived metrics<br/>[derived.ts]"]
  node_rng["Seeded random<br/>[rng.ts]"]
  node_params["Parameter conversion<br/>[params.ts]"]
end

subgraph group_fitting["Data fitting"]
  node_fitview["Fit workspace<br/>[fitView.ts]"]
  node_fitclient["Fit coordinator<br/>[fitClient.ts]"]
  node_fitworker["Optimizer worker<br/>[fit.worker.ts]"]
  node_mcmcworker["Chain workers<br/>[mcmc.worker.ts]"]
  node_fitrun["Fit orchestration<br/>[fitRun.ts]"]
  node_fit["Fit evaluator<br/>[fit.ts]"]
  node_optimize["Nelder-Mead<br/>[optimize.ts]"]
  node_mcmc["MCMC sampler<br/>[mcmc.ts]"]
  node_diagnostics["Fit diagnostics<br/>[diagnostics.ts]"]
end

subgraph group_data["Data and contracts"]
  node_csv["CSV import<br/>[csv.ts]"]
  node_datasets["Bundled datasets<br/>[datasets.ts]"]
  node_export["Data export<br/>[export.ts]"]
  node_session["Scenario sessions<br/>[session.ts]"]
  node_storage[("Preferences storage<br/>[storage.ts]")]
  node_schema["Runtime schemas<br/>[schemas.ts]"]
  node_types["Shared contracts<br/>[types.ts]"]
end

node_user(("User"))

node_user -->|"uses"| node_bootstrap
node_bootstrap -->|"routes to"| node_simui
node_bootstrap -->|"routes to"| node_fitview
node_simui -->|"starts runs"| node_workers
node_workers -->|"dispatches"| node_ensembleworker
node_ensembleworker -->|"runs"| node_stochastic
node_ensemble -->|"aggregates"| node_stochastic
node_stochastic -->|"uses grid"| node_rk4
node_rk4 -->|"builds rates"| node_models
node_rk4 -->|"selects segment"| node_interventions
node_stochastic -->|"selects segment"| node_interventions
node_simui -.->|"renders results"| node_charts
node_simui -->|"supports overlays"| node_compare
node_bootstrap -->|"routes to"| node_explainer
node_fitview -->|"parses imports"| node_csv
node_fitview -->|"loads samples"| node_datasets
node_fitview -->|"starts fit"| node_fitclient
node_fitclient -->|"optimizes first"| node_fitworker
node_fitclient -->|"launches chains"| node_mcmcworker
node_fitworker -->|"runs fit stage"| node_fitrun
node_mcmcworker -->|"runs chain stage"| node_fitrun
node_fitrun -->|"evaluates model"| node_fit
node_fitrun -->|"calls optimizer"| node_optimize
node_fitrun -->|"samples chains"| node_mcmc
node_fitrun -->|"computes diagnostics"| node_diagnostics
node_fit -->|"simulates cases"| node_rk4
node_fit -->|"checks identifiability"| node_diagnostics
node_simui -->|"saves scenarios"| node_session
node_simui -->|"exports results"| node_export
node_fitview -->|"exports fit"| node_export
node_shell -->|"registers"| node_ipc
node_ipc -->|"validates requests"| node_schema
node_session -->|"validates files"| node_schema
node_storage -->|"validates preferences"| node_schema
node_ensembleworker -->|"seeds realizations"| node_rng
node_stochastic -->|"draws events"| node_rng
node_rk4 -->|"sets step rates"| node_params

click node_shell "https://github.com/reeper316099/outbreakscope/blob/main/electron/main.ts"
click node_ipc "https://github.com/reeper316099/outbreakscope/blob/main/electron/ipc.ts"
click node_bootstrap "https://github.com/reeper316099/outbreakscope/blob/main/src/main.ts"
click node_simui "https://github.com/reeper316099/outbreakscope/blob/main/src/ui/simulator.ts"
click node_charts "https://github.com/reeper316099/outbreakscope/blob/main/src/ui/resultsPanel.ts"
click node_compare "https://github.com/reeper316099/outbreakscope/blob/main/src/ui/compare.ts"
click node_explainer "https://github.com/reeper316099/outbreakscope/blob/main/src/ui/explainer.ts"
click node_workers "https://github.com/reeper316099/outbreakscope/blob/main/src/ui/ensembleClient.ts"
click node_ensembleworker "https://github.com/reeper316099/outbreakscope/blob/main/src/workers/ensemble.worker.ts"
click node_ensemble "https://github.com/reeper316099/outbreakscope/blob/main/src/sim/ensemble.ts"
click node_stochastic "https://github.com/reeper316099/outbreakscope/blob/main/src/sim/stochastic.ts"
click node_rk4 "https://github.com/reeper316099/outbreakscope/blob/main/src/sim/rk4.ts"
click node_models "https://github.com/reeper316099/outbreakscope/blob/main/src/sim/models.ts"
click node_interventions "https://github.com/reeper316099/outbreakscope/blob/main/src/sim/interventions.ts"
click node_derived "https://github.com/reeper316099/outbreakscope/blob/main/src/sim/derived.ts"
click node_fitview "https://github.com/reeper316099/outbreakscope/blob/main/src/ui/fitView.ts"
click node_csv "https://github.com/reeper316099/outbreakscope/blob/main/src/io/csv.ts"
click node_datasets "https://github.com/reeper316099/outbreakscope/blob/main/src/io/datasets.ts"
click node_fitclient "https://github.com/reeper316099/outbreakscope/blob/main/src/ui/fitClient.ts"
click node_fitworker "https://github.com/reeper316099/outbreakscope/blob/main/src/workers/fit.worker.ts"
click node_mcmcworker "https://github.com/reeper316099/outbreakscope/blob/main/src/workers/mcmc.worker.ts"
click node_fitrun "https://github.com/reeper316099/outbreakscope/blob/main/src/sim/fitRun.ts"
click node_fit "https://github.com/reeper316099/outbreakscope/blob/main/src/sim/fit.ts"
click node_optimize "https://github.com/reeper316099/outbreakscope/blob/main/src/sim/optimize.ts"
click node_mcmc "https://github.com/reeper316099/outbreakscope/blob/main/src/sim/mcmc.ts"
click node_diagnostics "https://github.com/reeper316099/outbreakscope/blob/main/src/sim/diagnostics.ts"
click node_export "https://github.com/reeper316099/outbreakscope/blob/main/src/io/export.ts"
click node_session "https://github.com/reeper316099/outbreakscope/blob/main/src/io/session.ts"
click node_storage "https://github.com/reeper316099/outbreakscope/blob/main/src/io/storage.ts"
click node_schema "https://github.com/reeper316099/outbreakscope/blob/main/src/shared/schemas.ts"
click node_types "https://github.com/reeper316099/outbreakscope/blob/main/src/shared/types.ts"
click node_rng "https://github.com/reeper316099/outbreakscope/blob/main/src/sim/rng.ts"
click node_params "https://github.com/reeper316099/outbreakscope/blob/main/src/sim/params.ts"

classDef toneNeutral fill:#f8fafc,stroke:#334155,stroke-width:1.5px,color:#0f172a
classDef toneBlue fill:#dbeafe,stroke:#2563eb,stroke-width:1.5px,color:#172554
classDef toneAmber fill:#fef3c7,stroke:#d97706,stroke-width:1.5px,color:#78350f
classDef toneMint fill:#dcfce7,stroke:#16a34a,stroke-width:1.5px,color:#14532d
classDef toneRose fill:#ffe4e6,stroke:#e11d48,stroke-width:1.5px,color:#881337
classDef toneIndigo fill:#e0e7ff,stroke:#4f46e5,stroke-width:1.5px,color:#312e81
classDef toneTeal fill:#ccfbf1,stroke:#0f766e,stroke-width:1.5px,color:#134e4a
class node_shell,node_ipc,node_user toneBlue
class node_bootstrap,node_simui,node_charts,node_compare,node_explainer,node_workers toneAmber
class node_ensembleworker,node_ensemble,node_stochastic,node_rk4,node_models,node_interventions,node_derived,node_rng,node_params toneMint
class node_fitview,node_fitclient,node_fitworker,node_mcmcworker,node_fitrun,node_fit,node_optimize,node_mcmc,node_diagnostics toneRose
class node_csv,node_datasets,node_export,node_session,node_storage,node_schema,node_types toneIndigo
```
