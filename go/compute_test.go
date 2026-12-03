package main

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/reeper316099/outbreakscope/internal/sim"
)

func TestComputeRepliesAreValidatedAndEncodable(t *testing.T) {
	c := &Compute{app: &App{}}
	scenario := sim.Scenario{Params: sim.UserParams{Model: sim.SEIR, R0: 2.5, IncubationDays: 5, InfectiousDays: 7, Population: 5000, InitialInfected: 5, HorizonDays: 60}, Seed: 1, EnsembleSize: 8}
	r := c.RunEnsemble(1, scenario)
	if r.Status != "done" || len(r.Major) != 8 || len(r.I) != 8*61 || r.Method != "gillespie" {
		t.Fatalf("ensemble: %s %s", r.Status, r.Message)
	}
	if b, err := json.Marshal(r); err != nil || !strings.Contains(string(b), `"major":[`) {
		t.Errorf("flags must be sent as numbers, not base64: %v", err)
	}
	scenario.EnsembleSize = 100000
	if c.RunEnsemble(2, scenario).Status != "error" {
		t.Error("too many runs must be refused")
	}
	scenario.EnsembleSize, scenario.Params.R0 = 5, -1
	if c.RunEnsemble(3, scenario).Status != "error" {
		t.Error("invalid parameters must be refused")
	}

	series := sim.ObservedSeries{Counts: []float64{3, 9, 20, 45, 80, 120, 140, 110}, EndDays: []float64{7, 14, 21, 28, 35, 42, 49, 56}, IntervalDays: 7}
	config := sim.SuggestConfig(series, sim.SuggestOptions{})
	options := sim.FitRunOptions{Seed: 1, Restarts: 2, Chains: 2, BurnIn: 150, Iterations: 200, Thin: 1}
	fit := c.RunFit(4, config, series, options)
	if fit.Status != "done" || len(fit.Chains) != 2 || len(fit.Chains[0].LogPosterior) != 200 || fit.Optim == nil {
		t.Fatalf("fit: %s %s", fit.Status, fit.Message)
	}
	fit.Optim.All[0].Value = optionalFloat(math.Inf(1))
	if b, err := json.Marshal(fit); err != nil || !strings.Contains(string(b), `"value":null`) {
		t.Errorf("infinite values must not break the reply: %v", err)
	}
	options.Chains = 100
	if c.RunFit(5, config, series, options).Status != "error" {
		t.Error("limits must be enforced")
	}
	c.Cancel(999) // cancelling an unknown job is harmless
}
