// bench times the Go numerical core on the same workloads as bench/js/core.bench-run.ts and writes bench/results/go-core.json.
// Usage (from the go/ folder): go run ./cmd/bench
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"sort"
	"time"

	"github.com/reeper316099/outbreakscope/internal/sim"
)

// scenario is the benchmark scenario (identical to the JavaScript one).
func scenario() sim.Scenario {
	return sim.Scenario{
		Params: sim.UserParams{
			Model: sim.SEIR, R0: 2.5, IncubationDays: 5, InfectiousDays: 7,
			Population: 1_000_000, InitialInfected: 10, VaccineEfficacy: 0.8, HorizonDays: 365,
		},
		Interventions: []sim.Intervention{{Type: sim.ContactReduction, StartDay: 30, EndDay: 120, Strength: 0.4}},
		Seed:          12345,
		EnsembleSize:  100,
	}
}

// median returns the median of xs.
func median(xs []float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	return s[len(s)/2]
}

// minOf returns the smallest of xs.
func minOf(xs []float64) float64 {
	m := xs[0]
	for _, x := range xs {
		if x < m {
			m = x
		}
	}
	return m
}

// ms converts a duration to fractional milliseconds.
func ms(d time.Duration) float64 { return float64(d.Nanoseconds()) / 1e6 }

func main() {
	out := map[string]any{
		"runtime": runtime.Version() + " " + runtime.GOOS + "/" + runtime.GOARCH,
		"cpus":    runtime.NumCPU(),
		"date":    time.Now().UTC().Format(time.RFC3339),
	}
	s := scenario()

	// B1: one deterministic scenario (validate + solve + key numbers), after warm-up.
	for i := 0; i < 300; i++ {
		_, _ = sim.RunScenario(s)
	}
	var reps []float64
	peak := 0.0
	for rep := 0; rep < 5; rep++ {
		t := time.Now()
		for i := 0; i < 1000; i++ {
			o, err := sim.RunScenario(s)
			if err != nil || o.Result == nil {
				fmt.Fprintln(os.Stderr, "scenario failed", err)
				os.Exit(1)
			}
			peak = o.Result.Numbers.PeakInfectious
		}
		reps = append(reps, ms(time.Since(t))/1000)
	}
	out["B1_solve_ms_per_scenario"] = median(reps)
	out["B1_digest_peak_infectious"] = peak

	// stochOptions builds the ensemble options exactly as the JavaScript benchmark does.
	stochOptions := func(population, i0 int64) sim.StochasticOptions {
		o, err := sim.StochasticOptionsFor(s)
		if err != nil {
			panic(err)
		}
		o.Population, o.InitialInfected = population, i0
		return o
	}
	// digest summarises the realizations (major outbreaks and mean peak) so results can be compared across languages.
	digest := func(runs []sim.StochasticRun) (major int, meanPeak float64) {
		for _, r := range runs {
			if r.Major {
				major++
			}
			best := 0.0
			for _, v := range r.I {
				if v > best {
					best = v
				}
			}
			meanPeak += best
		}
		return major, meanPeak / float64(len(runs))
	}

	// B2: 1000 chain-binomial realizations, N = 1,000,000, I0 = 20, on one goroutine and on all CPUs.
	big := stochOptions(1_000_000, 20)
	if _, err := sim.RunEnsembleSequential(big, 0, 20); err != nil {
		panic(err)
	}
	var seq []float64
	var runs []sim.StochasticRun
	var err error
	for rep := 0; rep < 5; rep++ {
		t2 := time.Now()
		runs, err = sim.RunEnsembleSequential(big, 0, 1000)
		if err != nil {
			panic(err)
		}
		seq = append(seq, ms(time.Since(t2)))
	}
	out["B2_chain_binomial_1000_runs_ms"] = median(seq)
	out["B2_chain_binomial_1000_runs_best_ms"] = minOf(seq)
	major, meanPeak := digest(runs)
	out["B2_digest_major_outbreaks"] = major
	out["B2_digest_mean_peak_I"] = meanPeak
	var par []float64
	for rep := 0; rep < 5; rep++ {
		t := time.Now()
		if _, err := sim.RunEnsembleWith(context.Background(), big, 1000, 0, nil); err != nil {
			panic(err)
		}
		par = append(par, ms(time.Since(t)))
	}
	out["B2_chain_binomial_1000_runs_parallel_ms"] = median(par)
	out["B2_chain_binomial_1000_runs_parallel_best_ms"] = minOf(par)
	par = nil
	for rep := 0; rep < 5; rep++ {
		t := time.Now()
		if _, err := sim.RunEnsembleWith(context.Background(), big, 1000, 4, nil); err != nil {
			panic(err)
		}
		par = append(par, ms(time.Since(t)))
	}
	out["B2_chain_binomial_1000_runs_4_workers_ms"] = median(par)

	// B3: 200 exact Gillespie realizations, N = 10,000, I0 = 5.
	small := stochOptions(10_000, 5)
	if _, err := sim.RunEnsembleSequential(small, 0, 5); err != nil {
		panic(err)
	}
	seq = nil
	for rep := 0; rep < 5; rep++ {
		t3 := time.Now()
		runs, err = sim.RunEnsembleSequential(small, 0, 200)
		if err != nil {
			panic(err)
		}
		seq = append(seq, ms(time.Since(t3)))
	}
	out["B3_gillespie_200_runs_ms"] = median(seq)
	out["B3_gillespie_200_runs_best_ms"] = minOf(seq)
	major, _ = digest(runs)
	out["B3_digest_major_outbreaks"] = major
	par = nil
	for rep := 0; rep < 5; rep++ {
		t := time.Now()
		if _, err := sim.RunEnsembleWith(context.Background(), small, 200, 0, nil); err != nil {
			panic(err)
		}
		par = append(par, ms(time.Since(t)))
	}
	out["B3_gillespie_200_runs_parallel_ms"] = median(par)

	b, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(b))
	if len(os.Args) > 1 {
		_ = os.WriteFile(os.Args[1], append(b, '\n'), 0o644)
	}
}
