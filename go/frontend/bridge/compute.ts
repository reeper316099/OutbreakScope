// The page's view of the Go "Compute" object bound by Wails, plus job ids and progress events.
import type { ObservedSeries, Scenario } from '../../../src/shared/types';
import type { FitConfig } from '../../../src/sim/fit';
import type { FitRunOptions } from '../../../src/sim/fitRun';

export interface WireOptimRun {
  x: number[];
  value: number | null;
  iterations: number;
  evaluations: number;
  converged: boolean;
}

export interface EnsembleReply {
  status: 'done' | 'cancelled' | 'error';
  message: string;
  method: 'gillespie' | 'chain_binomial';
  times: number[];
  I: number[];
  cumInfections: number[];
  major: number[];
  extinct: number[];
}

export interface FitReply {
  status: 'done' | 'cancelled' | 'error';
  message: string;
  optim: {
    best: WireOptimRun;
    all: WireOptimRun[];
    agreeing: number;
    agreeTolerance: number;
    reliable: boolean;
  } | null;
  chains: {
    dim: number;
    samples: number[];
    logPosterior: number[];
    acceptRateBurnIn: number | null;
    acceptRatePost: number | null;
    adaptationIterations: number[];
  }[];
}

interface GoCompute {
  RunEnsemble(id: number, scenario: Scenario): Promise<EnsembleReply>;
  RunFit(
    id: number,
    config: FitConfig,
    series: ObservedSeries,
    options: FitRunOptions,
  ): Promise<FitReply>;
  Cancel(id: number): Promise<void>;
}

interface WailsWindow {
  go: { main: { Compute: GoCompute } };
  runtime: { EventsOn(name: string, cb: (id: number, fraction: number) => void): void };
}

const listeners = new Map<number, (fraction: number) => void>();
let subscribed = false;
let lastId = 0;

/** The bound Go object (Wails has injected it by the time the user can start a job). */
export function compute(): GoCompute {
  return (window as unknown as WailsWindow).go.main.Compute;
}

/** A fresh job id. */
export function nextJobId(): number {
  lastId += 1;
  return lastId;
}

/** Registers a progress callback for a job; returns a function that removes it. */
export function onProgress(id: number, callback: (fraction: number) => void): () => void {
  if (!subscribed) {
    subscribed = true;
    (window as unknown as WailsWindow).runtime.EventsOn('job:progress', (job, fraction) =>
      listeners.get(job)?.(fraction),
    );
  }
  listeners.set(id, callback);
  return () => void listeners.delete(id);
}
