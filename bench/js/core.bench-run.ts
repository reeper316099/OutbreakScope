import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import { it } from 'vitest';
import { importCsvText } from '../../src/io/csv';
import { loadDataset, parseManifest } from '../../src/io/datasets';
import { makeEvaluator, suggestConfig } from '../../src/sim/fit';
import { assembleFit, optimizeFit, sampleChain } from '../../src/sim/fitRun';
import type { FitRunOptions } from '../../src/sim/fitRun';
import { buildSchedule } from '../../src/sim/interventions';
import { userToInternal } from '../../src/sim/params';
import { uniformGrid } from '../../src/sim/rk4';
import { runScenario } from '../../src/sim/scenario';
import { runRealization } from '../../src/sim/stochastic';
import type { StochasticOptions } from '../../src/sim/stochastic';
import type { Scenario } from '../../src/shared/types';

// Baseline benchmark of the JavaScript numerical core. The Go port runs the same workloads (see go/bench).
// Only the heavy numerical work is timed: no DOM, no Electron, one thread.

const scenario: Scenario = {
  params: {
    model: 'SEIR',
    r0: 2.5,
    incubationDays: 5,
    infectiousDays: 7,
    population: 1_000_000,
    initialInfected: 10,
    vaccineEfficacy: 0.8,
    horizonDays: 365,
  },
  interventions: [{ type: 'contact_reduction', startDay: 30, endDay: 120, strength: 0.4 }],
  seed: 12345,
  ensembleSize: 100,
};

/** Milliseconds from a monotonic clock. */
const now = (): number => performance.now();

/** Median of a list of numbers. */
function median(xs: number[]): number {
  const s = [...xs].sort((a, b) => a - b);
  return s[Math.floor(s.length / 2)] ?? 0;
}

/** Stochastic options exactly as the ensemble worker builds them. */
function stochOptions(s: Scenario, population: number, initialInfected: number): StochasticOptions {
  const p = { ...s.params, population, initialInfected };
  return {
    model: p.model,
    rates: userToInternal(p),
    population,
    initialInfected,
    vaccineEfficacy: p.vaccineEfficacy,
    schedule: buildSchedule(s.interventions, p.horizonDays),
    horizonDays: p.horizonDays,
    seed: s.seed,
    method: 'auto',
    outputTimes: uniformGrid(p.horizonDays),
  };
}

it('benchmarks the JavaScript core', () => {
  const previous = existsSync('bench/results/js-core.json')
    ? (JSON.parse(readFileSync('bench/results/js-core.json', 'utf8')) as Record<string, unknown>)
    : {};
  const out: Record<string, unknown> = {
    ...previous,
    runtime: `node ${process.version}`,
    date: new Date().toISOString(),
  };

  // B1: one deterministic scenario (validate + solve + key numbers), steady state after warm-up.
  for (let i = 0; i < 300; i++) runScenario(scenario);
  const solveMs: number[] = [];
  let peak = 0;
  for (let rep = 0; rep < 5; rep++) {
    const t = now();
    for (let i = 0; i < 1000; i++) {
      const r = runScenario(scenario);
      if (r.ok) peak = r.result.numbers.peakInfectious;
    }
    solveMs.push((now() - t) / 1000);
  }
  out['B1_solve_ms_per_scenario'] = median(solveMs);
  out['B1_digest_peak_infectious'] = peak;

  // B2: 1000 chain-binomial realizations, N = 1,000,000, I0 = 20 (the app's responsiveness test workload); 3 repetitions.
  const big = stochOptions(scenario, 1_000_000, 20);
  for (let i = 0; i < 20; i++) runRealization(big, i); // warm-up
  const b2: number[] = [];
  let major = 0;
  let sumPeak = 0;
  for (let rep = 0; rep < 3; rep++) {
    const t2 = now();
    major = 0;
    sumPeak = 0;
    for (let i = 0; i < 1000; i++) {
      const run = runRealization(big, i);
      if (run.major) major++;
      sumPeak += Math.max(...run.I);
    }
    b2.push(now() - t2);
  }
  out['B2_chain_binomial_1000_runs_ms'] = median(b2);
  out['B2_chain_binomial_1000_runs_best_ms'] = Math.min(...b2);
  out['B2_digest_major_outbreaks'] = major;
  out['B2_digest_mean_peak_I'] = sumPeak / 1000;

  // B3: 200 exact Gillespie realizations, N = 10,000; 3 repetitions.
  const small = stochOptions(scenario, 10_000, 5);
  for (let i = 0; i < 5; i++) runRealization(small, i);
  const b3: number[] = [];
  let major3 = 0;
  for (let rep = 0; rep < 3; rep++) {
    const t3 = now();
    major3 = 0;
    for (let i = 0; i < 200; i++) if (runRealization(small, i).major) major3++;
    b3.push(now() - t3);
  }
  out['B3_gillespie_200_runs_ms'] = median(b3);
  out['B3_gillespie_200_runs_best_ms'] = Math.min(...b3);
  out['B3_digest_major_outbreaks'] = major3;

  // B5: import a 100,000-row daily CSV (about 1.7 MB): parse, detect columns, validate, build the series; 5 repetitions.
  const rowsCsv: string[] = ['date,cases'];
  for (let i = 0; i < 100_000; i++)
    rowsCsv.push(
      `${new Date(Date.UTC(1990, 0, 1 + i)).toISOString().slice(0, 10)},${((i * 37) % 500) + 1}`,
    );
  const bigCsv = rowsCsv.join('\n') + '\n';
  importCsvText(bigCsv, 'warm-up');
  const b5: number[] = [];
  let imported = 0;
  for (let rep = 0; rep < 5; rep++) {
    const t5 = now();
    const r = importCsvText(bigCsv, 'big');
    b5.push(now() - t5);
    imported = r.ok ? r.series.counts.length : -1;
  }
  out['B5_csv_import_100k_rows_ms'] = median(b5);
  out['B5_digest_rows'] = imported;

  // B4 takes about a minute, so it only runs when BENCH_FIT=1 (the previous result is kept otherwise).
  if (process.env['BENCH_FIT'] === '1') {
    // B4: a full standard-length fit of the bundled synthetic data (optimiser, then four chains, then diagnostics).
    const manifest = parseManifest(readFileSync('datasets/manifest.json', 'utf8'));
    if (!manifest.ok) throw new Error('bad manifest');
    const entry = manifest.datasets.find((d) => d.id === 'synthetic-seir-weekly');
    if (entry === undefined) throw new Error('missing dataset');
    const loaded = loadDataset(entry, readFileSync(`datasets/${entry.file}`, 'utf8'));
    if (!loaded.ok) throw new Error('bad dataset');
    const synth = entry.synthetic;
    const config = suggestConfig(loaded.series, {
      population: synth?.population ?? 1_000_000,
      model: synth?.model ?? 'SEIR',
      infectiousDays: synth?.infectiousDays ?? 5,
      incubationDays: synth?.incubationDays ?? 3,
    });
    const opts: FitRunOptions = {
      seed: 12345,
      restarts: 6,
      chains: 4,
      burnIn: 3000,
      iterations: 6000,
      thin: 6,
    };
    const ev = makeEvaluator(config, loaded.series);
    const ta = now();
    const optim = optimizeFit(ev, opts);
    const optimizeMs = now() - ta;
    const chainMs: number[] = [];
    const chains = Array.from({ length: opts.chains }, (_, i) => {
      const tc = now();
      const c = sampleChain(ev, optim.best.x, i, opts);
      chainMs.push(now() - tc);
      return c;
    });
    const tb = now();
    const fit = assembleFit(ev, optim, chains);
    const assembleMs = now() - tb;
    out['B4_fit_optimize_ms'] = optimizeMs;
    out['B4_fit_chain_ms_each'] = chainMs;
    out['B4_fit_assemble_ms'] = assembleMs;
    out['B4_fit_total_sequential_ms'] =
      optimizeMs + chainMs.reduce((a, b) => a + b, 0) + assembleMs;
    out['B4_fit_total_parallel_chains_ms'] = optimizeMs + Math.max(...chainMs) + assembleMs;
    out['B4_digest_converged'] = fit.verdict.converged;
    out['B4_digest_params'] = fit.defs.map((d, i) => ({
      name: d.name,
      median: fit.summaries[i]?.median,
    }));
    out['B4_digest_diagnostics'] = fit.diagnostics.map((d) => ({
      name: d.name,
      rhat: d.rhat,
      ess: d.ess,
    }));
  }

  writeFileSync('bench/results/js-core.json', JSON.stringify(out, null, 2) + '\n');
  console.log(JSON.stringify(out, null, 2));
});
