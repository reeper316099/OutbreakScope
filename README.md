# OutbreakScope

An interactive infectious-disease outbreak simulator for the desktop (Windows, macOS, Linux). Pick a model, set plain-language parameters, add interventions on a timeline, watch the curves update, run stochastic versions to see randomness, and fit the model to real case counts with honest uncertainty. The ODE solver, stochastic simulators, optimiser and sampler are written from scratch in this repo and checked against analytical formulas and SciPy; **the tests are the main story.**

> **Educational use only.** These are simplified teaching models, not forecasts. Do not use them for public-health decisions. Preset values are illustrative values from the literature, not predictions about any current outbreak.

![OutbreakScope demo: move R0, add a contact-reduction intervention, run stochastic simulations, then fit the model to case counts](docs/demo.gif)

| Scenario mode                                      | Stochastic runs                                      | Fit mode                                               |
| -------------------------------------------------- | ---------------------------------------------------- | ------------------------------------------------------ |
| ![Simulator](docs/screenshots/simulator-light.png) | ![Stochastic](docs/screenshots/stochastic-light.png) | ![Fit results](docs/screenshots/fit-results-light.png) |

More screenshots (light and dark) are in [docs/screenshots](docs/screenshots).

## Download

Get the [latest release, 0.2.1](https://github.com/reeper316099/OutbreakScope/releases/tag/go-v0.2.1): a universal macOS `.dmg` (Intel and Apple silicon), a Windows zip, a Linux `tar.gz` and `SHA256SUMS`. It is a Go and [Wails](https://wails.io) app that uses the operating system's web view. **It is not code-signed** (see [Unsigned apps](#unsigned-apps)) and has not yet been tried by hand.

OutbreakScope was first built with Electron ([v0.1.0](https://github.com/reeper316099/OutbreakScope/releases/tag/v0.1.0)); that code has been removed and lives on in the git history. How the two compare is in [docs/go-port](docs/go-port/phase-7-packaging-and-final.md).

## Features

**Milestone A: Scenario mode**

- Models: SIR, SEIR, SEIR with a leaky vaccine. Inputs in R0, days, people. Illustrative presets with sources and ranges.
- Timed interventions (contact reduction, vaccination campaigns) shown as bands on the charts; overlaps have clear rules.
- Compartment curves (counts or percent, log scale, hover values), daily/cumulative new infections, R_eff over time with the R_eff > 1 period shaded, text-table fallbacks for every chart.
- Key numbers: peak and peak day, final size, herd immunity threshold, early growth rate, doubling time, R0, R_eff, total vaccinated.
- Stochastic ensemble in the background on all CPU cores (progress, Cancel): realization lines, median and 50%/95% bands, deterministic curve, and the share of runs that fizzled out next to the theoretical value.
- Save up to three scenarios and overlay them with a differences table ("peak reduced by 42%, delayed by 11 days").
- "How this works": flow diagram, MathML equations filled with your numbers, a worked day-0 example, an interactive RK4 step, and where each assumption breaks.
- Save/open scenario JSON (validated), CSV and PNG export, undo/redo, back/forward between views, light/dark mode, keyboard operable.

**Milestone B: Fit mode**

- Import a CSV (BOM, delimiters, quotes, missing values, unsorted rows, weekly vs daily, bad values all handled and reported, nothing dropped silently) or use a bundled sample or synthetic data.
- Observation model: reported cases = reporting fraction x onsets (optionally delayed). Poisson or negative-binomial likelihood.
- Choose which parameters are fitted and which are fixed; priors are visible and editable.
- Nelder-Mead optimiser with restarts, then 4 Metropolis chains in parallel.
- Results: fitted curve with 50%/95% predictive bands over the data, posterior histograms with priors overlaid, R0-vs-reporting scatter, residuals, goodness of fit, identifiability and misfit warnings, R-hat, effective sample size, trace plots, an optional "illustrative projection (not a forecast)".
- A fit that has not converged is labelled **NOT converged** and its numbers are hidden until you ask for them.
- Reported cases are not infections: this is said on every fit.

## Validation (the headline feature)

All numbers are from real runs; details and tolerances are in [MODEL.md](MODEL.md) section 9.

| Check                                                                                                                                 | Result                                                                                                                                  |
| ------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| RK4 vs SciPy (DOP853, rtol 1e-10): 9 reference cases (slow, fast, R0 = 1.05, 1, 0.8, 15, contact reduction, vaccination window, both) | worst error **1.6e-9** of the population (test tolerance 1e-7)                                                                          |
| Three scenarios exported from the app, re-solved by an independent SciPy script (`tools/crosscheck.py`)                               | worst difference **8.1e-10** of the population                                                                                          |
| RK4 convergence order                                                                                                                 | **4.08, 4.04, 4.02** (linear test); 3.79, 3.90 (nonlinear SIR)                                                                          |
| Population conserved, nothing negative (10 regimes incl. R0 = 1, R0 = 15, N = 50, stiff)                                              | within 1e-9 N                                                                                                                           |
| SIR final size vs root of z = 1 - exp(-R0 z)                                                                                          | within 1e-6                                                                                                                             |
| SEIR early growth rate vs eigenvalue formula                                                                                          | within 1e-4 relative                                                                                                                    |
| Chance an outbreak fizzles vs (1/R0)^k (R0 = 2, 1500 runs)                                                                            | 0.502 vs 0.500; 0.249 vs 0.250; 0.489 vs 0.500 (SEIR); 0.496 vs 0.500 (chain-binomial)                                                  |
| Stochastic runs: same seed identical, independent of worker count, mean tracks the ODE                                                | pass (final size within 1.5%)                                                                                                           |
| PRNG (xoshiro128**)                                                                                                                   | known-answer vectors from an independent Python implementation; uniformity chi-square below the p = 0.001 limit                         |
| MCMC on known normals; R-hat/ESS on good and deliberately bad chains                                                                  | pass                                                                                                                                    |
| Parameter recovery, 6 synthetic trials                                                                                                | 95% intervals contained the truth: R0 6/6, I0 6/6, reporting fraction 5/6; all 6 converged (six trials only catch gross miscalibration) |
| Go tests (core, files, shell rules)                                                                                                   | pass; statement coverage about 89 to 94% on the core, file and shell packages                                                           |
| TypeScript unit tests (the parts of the maths and file handling still in the interface)                                               | **237 passed**                                                                                                                          |
| End-to-end test of the real app, window hidden: ensemble, fit, cancel, open and save, blocked network and links                       | passed on macOS locally; passed on Linux, Windows and macOS in CI                                                                       |

The SciPy cross-check of exported files was run against the Electron version; it is not automated for the Go app.

One finding worth knowing: the peak of _I_ alone is **not** where R_eff = 1 in SEIR; it is the peak of E+I. The original idea ("S/N = 1/R0 at the peak of I") holds for SIR only. The test caught it.

## Run it

The app needs Go and the Wails CLI, not Node; see [go/README.md](go/README.md).

```bash
cd go && go run ./cmd/buildfrontend && wails build
```

```bash
cd go && go test . ./internal/...
```

The interface's TypeScript (in `src/`) has its own checks, which do need Node 22+:

```bash
npm ci && npm run lint && npm run typecheck && npm test
```

Regenerate the SciPy reference fixtures (Python, pinned versions in `tools/requirements.txt`):

```bash
python3 -m pip install -r tools/requirements.txt
npm run ref:generate
```

## Unsigned apps

The downloads are **not signed by a developer or notarized**. Your system will warn you:

- **Windows (SmartScreen):** click **More info**, then **Run anyway**. Needs the WebView2 runtime (preinstalled on Windows 11 and most Windows 10).
- **macOS (Gatekeeper):** drag OutbreakScope to Applications. If it says the app is damaged or cannot be verified, run `xattr -cr /Applications/OutbreakScope.app`.
- **Linux:** needs GTK 3 and WebKitGTK 4.1. Unpack the archive and run `./OutbreakScope`.

## What was tested where

- **macOS (Apple silicon):** unit tests and the hidden end-to-end test, run locally; start-up test of the downloaded `.dmg` app (0.2.0).
- **Linux, Windows, macOS:** unit and end-to-end tests of test builds in CI.
- **Not tested:** the downloaded Windows and Linux packages, the Intel half of the macOS app, the native file dialogs and menus, and any use by hand.

## Manual click-through

Launch; move the R0 slider; add a contact reduction; run the stochastic ensemble twice (identical output) and cancel a long run; save a scenario, quit, relaunch and open it; export a CSV and a PNG; use the menus; fit a sample dataset and read the verdict; switch to dark mode, quit and relaunch.

## Security notes

The page runs in the system web view under a strict Content-Security-Policy (`default-src 'self'`, `connect-src 'none'`, no `unsafe-*`). It can call four functions for files, links and app info, plus the Go compute service; every request is checked again in Go (file type, 5 MB open and 50 MB save limits, no binary files, https links to an allowlist only). There is no backend and no network access by design. A system web view cannot cancel requests at the session level, so blocking relies on the policy, and link clicks are intercepted by a script. All randomness comes from a seeded PRNG.

## Limitations

Homogeneous mixing; no age, space or contact structure; constant parameters apart from your interventions; exponential stage durations; permanent immunity; a leaky, instantly effective vaccine. Fit mode fits one wave without interventions and takes the population and reporting delay as fixed inputs. Reported counts are not infections. On the bundled real hospital-admission series the one-wave model fits poorly, and the app says so. More in [MODEL.md](MODEL.md) and the About page.

Fitting results are **not** saved/loaded as sessions (only scenarios are); fits can be exported as CSV.

## Data and sources

Parameter presets and sample datasets, with links, licences and caveats, are in [DATA-SOURCES.md](DATA-SOURCES.md). The two real datasets are public-domain CDC hospital-admission counts for Utah; the third is synthetic and labelled as such.

## Stretch features (ranked by impact / effort)

1. **Code signing, notarization and auto-update** (high impact, medium effort): removes the scary warnings and delivers updates.
2. **A "test-and-isolate" intervention** (high impact, low effort): move detected cases out of I after a delay.
3. **Age-structured contact matrices** (high impact, high effort): the classic next step, needs sourced contact data.
4. **Fetching live open data** through an allowlisted main-process request (medium impact, medium effort): breaks the no-network rule deliberately, so it needs a clear opt-in.
5. **A spatial / metapopulation model** (medium impact, high effort).

## What I learned

TODO: write this section yourself (what surprised you, what you would do differently, what you can now explain in an interview).

## Licence

MIT for the code ([LICENSE](LICENSE)). Data licences and attributions are in [DATA-SOURCES.md](DATA-SOURCES.md) and on the About page.
