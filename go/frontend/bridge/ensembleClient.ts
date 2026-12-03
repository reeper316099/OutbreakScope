// Go-backed replacement for src/ui/ensembleClient.ts (swapped in by cmd/buildfrontend): same interface, but the stochastic
// realizations run in Go on all CPU cores instead of in web workers.
import { emptyEnsemble } from '../../../src/sim/ensemble';
import type { EnsembleData } from '../../../src/sim/ensemble';
import type { Scenario } from '../../../src/shared/types';
import { compute, nextJobId, onProgress as watch } from './compute';

export type EnsembleOutcome =
  | { status: 'done'; data: EnsembleData; method: 'gillespie' | 'chain_binomial' }
  | { status: 'cancelled' }
  | { status: 'error'; message: string };

export interface EnsembleJob {
  result: Promise<EnsembleOutcome>;
  cancel: () => void;
}

/** Starts a job in Go; reports progress and supports cancel. */
export function startEnsemble(
  scenario: Scenario,
  onProgress: (fraction: number) => void,
): EnsembleJob {
  const id = nextJobId();
  const stop = watch(id, onProgress);
  let cancelled = false;
  let settle: (o: EnsembleOutcome) => void = () => undefined;
  const result = new Promise<EnsembleOutcome>((resolve) => {
    settle = resolve;
  });
  void compute()
    .RunEnsemble(id, scenario)
    .then((reply) => {
      if (cancelled || reply.status === 'cancelled') return settle({ status: 'cancelled' });
      if (reply.status !== 'done') return settle({ status: 'error', message: reply.message });
      const data = emptyEnsemble(Float64Array.from(reply.times), reply.major.length);
      data.I.set(reply.I);
      data.cumInfections.set(reply.cumInfections);
      data.major.set(reply.major);
      data.extinct.set(reply.extinct);
      settle({ status: 'done', data, method: reply.method });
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
