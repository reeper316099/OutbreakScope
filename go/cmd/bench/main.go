// bench times the Go numerical core on the same workloads as bench/js/core.bench-run.ts and writes bench/results/go-core.json.
// Usage (from the go/ folder): go run ./cmd/bench
package main

import (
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

	b, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(b))
	if len(os.Args) > 1 {
		_ = os.WriteFile(os.Args[1], append(b, '\n'), 0o644)
	}
}
