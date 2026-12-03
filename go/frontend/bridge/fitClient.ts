// Go-backed replacement for src/ui/fitClient.ts (swapped in by cmd/buildfrontend): same interface, but the optimiser and the
// chains run in Go on goroutines instead of in web workers.
import type { ObservedSeries } from '../../../src/shared/types';
import type { FitConfig } from '../../../src/sim/fit';
import type { FitRunOptions } from '../../../src/sim/fitRun';
import type { ChainResult } from '../../../src/sim/mcmc';
import type { MultiStartResult, NelderMeadResult } from '../../../src/sim/optimize';
import { compute, nextJobId, onProgress as watch } from './compute';
import type { WireOptimRun } from './compute';

export type FitOutcome =
  | { status: 'done'; optim: MultiStartResult; chains: ChainResult[] }
  | { status: 'cancelled' }
  | { status: 'error'; message: string };

export interface FitJob {
  result: Promise<FitOutcome>;
  cancel: () => void;
}

/** Restores an optimiser result (an infinite value arrives as null). */
const run = (r: WireOptimRun): NelderMeadResult => ({ ...r, value: r.value ?? Infinity });

/** Starts a fit in Go; onProgress receives (overall fraction 0-1, stage description). */
export function startFit(
  config: FitConfig,
  series: ObservedSeries,
  options: FitRunOptions,
  onProgress: (fraction: number, stage: string) => void,
): FitJob {
  const id = nextJobId();
  const stop = watch(id, (f) =>
    onProgress(
      f,
      f <= 0.1
        ? 'Step 1 of 2: finding the best-fitting values'
        : `Step 2 of 2: sampling the uncertainty (${options.chains} chains in parallel)`,
    ),
  );
  let cancelled = false;
  let settle: (o: FitOutcome) => void = () => undefined;
  const result = new Promise<FitOutcome>((resolve) => {
    settle = resolve;
  });
  void compute()
    .RunFit(id, config, series, options)
    .then((reply) => {
      if (cancelled || reply.status === 'cancelled') return settle({ status: 'cancelled' });
      if (reply.status !== 'done' || reply.optim === null)
        return settle({ status: 'error', message: reply.message });
      settle({
        status: 'done',
        optim: {
          ...reply.optim,
          best: run(reply.optim.best),
          all: reply.optim.all.map(run),
        },
        chains: reply.chains.map((c) => ({
          dim: c.dim,
          samples: Float64Array.from(c.samples),
          logPosterior: Float64Array.from(c.logPosterior),
          acceptRateBurnIn: c.acceptRateBurnIn ?? NaN,
          acceptRatePost: c.acceptRatePost ?? NaN,
          adaptationIterations: c.adaptationIterations,
        })),
      });
    })
    .catch((e: unknown) => settle({ status: 'error', message: String(e) }))
    .finally(stop);
  return {
    result,
    cancel: () => {
      cancelled = true;
      void compute().Cancel(id);
      stop();
      settle({ status: 'cancelled' });
    },
  };
}
